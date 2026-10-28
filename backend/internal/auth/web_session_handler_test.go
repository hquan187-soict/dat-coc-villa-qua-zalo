package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const refreshCookie = "__Host-vs_refresh"

// rotatorFake implements WebSessionRotator; it rotates to a counter token and can force reuse.
type rotatorFake struct {
	n       int
	rotErr  error
	revoked []string
}

func (r *rotatorFake) Rotate(_ context.Context, token string) (WebSession, error) {
	if r.rotErr != nil {
		return WebSession{}, r.rotErr
	}
	r.n++
	return WebSession{Token: "rotated", HostID: 7, UserID: webUser}, nil
}

func (r *rotatorFake) Revoke(_ context.Context, token string) error {
	r.revoked = append(r.revoked, token)
	return nil
}

func newSessionFixture(t *testing.T, rot *rotatorFake) (*http.ServeMux, KeySet, *bytes.Buffer) {
	t.Helper()
	spec, pub := newSigningSpec(t, "s1")
	keys := KeySet{"s1": pub}
	iss, err := ParseSigningKey(spec, keys)
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}
	logs := &bytes.Buffer{}
	mem := &fakeMembers{rows: map[string][]members.Membership{webUser: {{HostID: 7, HostName: "A", Role: tenant.RoleHost}}}}
	h := NewWebSessionHandler(rot, iss, mem, []string{adminURL}, true, slog.New(slog.NewJSONHandler(logs, nil)))
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, keys, logs
}

func refreshReq(origin, cookieVal string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/auth/session/refresh", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookieVal != "" {
		req.AddCookie(&http.Cookie{Name: refreshCookie, Value: cookieVal})
	}
	return req
}

func TestRefresh_RotatesAndIssuesJWT(t *testing.T) {
	rot := &rotatorFake{}
	mux, keys, _ := newSessionFixture(t, rot)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, refreshReq(adminURL, "refresh-tok-1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh = %d %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["role"] != "host" || out["hostId"] != float64(7) {
		t.Fatalf("body = %v", out)
	}
	tok, _ := out["token"].(string)
	if p, err := NewVerifier(keys).Verify(tok); err != nil || p.HostID != 7 || p.Role != tenant.RoleHost {
		t.Fatalf("jwt = %+v, %v", p, err)
	}
	// A rotated refresh cookie is set.
	rc := cookie(rec, refreshCookie)
	if rc == nil || rc.Value != "rotated" || !rc.Secure || !rc.HttpOnly {
		t.Fatalf("new refresh cookie = %+v", rc)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing no-store")
	}
}

func TestRefresh_Rejections(t *testing.T) {
	t.Run("foreign origin", func(t *testing.T) {
		rot := &rotatorFake{}
		mux, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq("https://evil.example", "refresh-tok-1"))
		if rec.Code != http.StatusForbidden || rot.n != 0 {
			t.Fatalf("foreign origin = %d, rotated=%d", rec.Code, rot.n)
		}
	})
	t.Run("missing origin", func(t *testing.T) {
		mux, _, _ := newSessionFixture(t, &rotatorFake{})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq("", "refresh-tok-1"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing origin = %d", rec.Code)
		}
	})
	t.Run("no cookie", func(t *testing.T) {
		mux, _, _ := newSessionFixture(t, &rotatorFake{})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, ""))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("no cookie = %d", rec.Code)
		}
	})
	t.Run("reuse detected clears cookie", func(t *testing.T) {
		rot := &rotatorFake{rotErr: ErrReuseDetected}
		mux, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, "stolen"))
		rc := cookie(rec, refreshCookie)
		if rec.Code != http.StatusUnauthorized || rc == nil || rc.MaxAge >= 0 {
			t.Fatalf("reuse = %d, cookie cleared=%v", rec.Code, rc != nil && rc.MaxAge < 0)
		}
	})
	t.Run("invalid session", func(t *testing.T) {
		rot := &rotatorFake{rotErr: ErrSessionInvalid}
		mux, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, "expired"))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("invalid = %d", rec.Code)
		}
	})
}

func TestLogout_RevokesAndClears(t *testing.T) {
	rot := &rotatorFake{}
	mux, _, _ := newSessionFixture(t, rot)
	req := httptest.NewRequest(http.MethodPost, "/auth/session/logout", nil)
	req.Header.Set("Origin", adminURL)
	req.AddCookie(&http.Cookie{Name: refreshCookie, Value: "refresh-tok-1"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || len(rot.revoked) != 1 {
		t.Fatalf("logout = %d, revoked=%v", rec.Code, rot.revoked)
	}
	if rc := cookie(rec, refreshCookie); rc == nil || rc.MaxAge >= 0 {
		t.Fatalf("logout cookie not cleared: %+v", rc)
	}
}
