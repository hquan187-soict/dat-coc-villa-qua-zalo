package auth

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/pashagolub/pgxmock/v4"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// ctvClaims = a 15' CTV token for sub, in host 7, issued at fixtureNow.
func ctvClaims(sub string) jwt.MapClaims {
	c := validClaims()
	c["sub"] = sub
	c["role"] = string(tenant.RoleCTV)
	c["hid"] = 7
	return c
}

func get(t *testing.T, srv *httptest.Server, path, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	return resp
}

// statusOf does a GET, closes the body, and returns the status code.
func statusOf(t *testing.T, srv *httptest.Server, path, token string) int {
	t.Helper()
	resp := get(t, srv, path, token)
	st := resp.StatusCode
	if err := resp.Body.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
	return st
}

// TestRevoke_E2E_KillsLiveJWTWithin15m wires the real chain end-to-end over HTTP: Require ->
// real Redis denylist -> SessionRevokeHandler. A host revokes one CTV; that CTV's STILL-VALID JWT
// is refused on the very next request (kill-switch, < 15'), while other subjects keep in.
// Only the Postgres membership row is mocked (pgxmock), like the other revoke-handler tests.
func TestRevoke_E2E_KillsLiveJWTWithin15m(t *testing.T) {
	f := newFixture(t)

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() {
		if cerr := rdb.Close(); cerr != nil {
			t.Errorf("redis close: %v", cerr)
		}
	}()
	deny := NewDenylist(rdb, "test")

	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	defer mock.Close()
	// Host 7 revoking member 7770001: BEGIN -> set_config -> SELECT 1 -> COMMIT.
	expectMemberLookup(mock, "7", "7770001", pgxmock.NewRows([]string{"?column?"}).AddRow(1), nil)

	revoke := NewSessionRevokeHandler(mock, deny, testLog())
	ping := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	mux := http.NewServeMux()
	mux.Handle("GET /api/ping", Require(f.v, deny, testLog(), ping))
	mux.Handle(sessionRevokeRoute, Require(f.v, deny, testLog(), revoke))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	hostJWT := f.good(t, validClaims())         // sub zalo_123, role host, hid 7
	ctvJWT := f.good(t, ctvClaims("7770001"))   // the member to be revoked
	otherJWT := f.good(t, ctvClaims("7770002")) // an unrelated member

	// 1) Before revoke, the CTV's valid JWT is admitted.
	if st := statusOf(t, srv, "/api/ping", ctvJWT); st != http.StatusOK {
		t.Fatalf("pre-revoke ping=%d want 200", st)
	}

	// 2) Host revokes the CTV.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/sessions/revoke", strings.NewReader(`{"userId":"7770001"}`))
	req.Header.Set("Authorization", "Bearer "+hostJWT)
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("revoke do: %v", err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke=%d want 204", resp.StatusCode)
	}
	if cerr := resp.Body.Close(); cerr != nil {
		t.Errorf("close: %v", cerr)
	}

	// 3) The SAME still-valid JWT is now refused -> 401 invalid_token (no oracle).
	resp = get(t, srv, "/api/ping", ctvJWT)
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("post-revoke ping=%d want 401", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !regexp.MustCompile(`"error"\s*:\s*"invalid_token"`).Match(body) {
		t.Fatalf("post-revoke body=%s want invalid_token", body)
	}

	// 4) A different member is unaffected (only the revoked sub is killed).
	if st := statusOf(t, srv, "/api/ping", otherJWT); st != http.StatusOK {
		t.Fatalf("other ping=%d want 200", st)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet pg expectations: %v", err)
	}
}
