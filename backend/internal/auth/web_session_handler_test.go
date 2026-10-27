package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const refreshCookie = "__Secure-vs_refresh"

// rotatorFake implements WebSessionRotator; it rotates to a counter token and can force reuse.
type rotatorFake struct {
	n       int
	rotErr  error
	revoked []string
}

func (r *rotatorFake) RotateChecked(ctx context.Context, _ string, check func(ctx context.Context, hostID int64, userID string) error) (WebSession, error) {
	if r.rotErr != nil {
		return WebSession{}, r.rotErr
	}
	if check != nil {
		if err := check(ctx, 7, webUser); err != nil {
			return WebSession{}, err
		}
	}
	r.n++
	return WebSession{Token: "rotated", HostID: 7, UserID: webUser}, nil
}

func (r *rotatorFake) RevokeSession(_ context.Context, token string) (int64, string, error) {
	r.revoked = append(r.revoked, token)
	return 7, webUser, nil
}

func newSessionFixture(t *testing.T, rot *rotatorFake) (*http.ServeMux, *denyFake, KeySet, *bytes.Buffer) {
	t.Helper()
	spec, pub := newSigningSpec(t, "s1")
	keys := KeySet{"s1": pub}
	iss, err := ParseSigningKey(spec, keys)
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}
	logs := &bytes.Buffer{}
	mem := &fakeMembers{rows: map[string][]members.Membership{webUser: {{HostID: 7, HostName: "A", Role: tenant.RoleHost}}}}
	deny := newDenyFake()
	h := NewWebSessionHandler(rot, iss, mem, deny, []string{adminURL}, true, slog.New(slog.NewJSONHandler(logs, nil)))
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, deny, keys, logs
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
	mux, _, keys, _ := newSessionFixture(t, rot)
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
		mux, _, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq("https://evil.example", "refresh-tok-1"))
		if rec.Code != http.StatusForbidden || rot.n != 0 {
			t.Fatalf("foreign origin = %d, rotated=%d", rec.Code, rot.n)
		}
	})
	t.Run("missing origin", func(t *testing.T) {
		mux, _, _, _ := newSessionFixture(t, &rotatorFake{})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq("", "refresh-tok-1"))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("missing origin = %d", rec.Code)
		}
	})
	t.Run("no cookie", func(t *testing.T) {
		mux, _, _, _ := newSessionFixture(t, &rotatorFake{})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, ""))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("no cookie = %d", rec.Code)
		}
	})
	t.Run("reuse detected clears cookie", func(t *testing.T) {
		rot := &rotatorFake{rotErr: ErrReuseDetected}
		mux, _, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, "stolen"))
		rc := cookie(rec, refreshCookie)
		if rec.Code != http.StatusUnauthorized || rc == nil || rc.MaxAge >= 0 {
			t.Fatalf("reuse = %d, cookie cleared=%v", rec.Code, rc != nil && rc.MaxAge < 0)
		}
	})
	t.Run("invalid session", func(t *testing.T) {
		rot := &rotatorFake{rotErr: ErrSessionInvalid}
		mux, _, _, _ := newSessionFixture(t, rot)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, refreshReq(adminURL, "expired"))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("invalid = %d", rec.Code)
		}
	})
}

func TestLogout_RevokesAndClears(t *testing.T) {
	rot := &rotatorFake{}
	mux, deny, _, _ := newSessionFixture(t, rot)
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
	// Logout also kills the live JWT by denylisting the session's sub for 15' on its host.
	if ttl, ok := deny.ttl(7, webUser); !ok || ttl != MaxTokenLifetime {
		t.Fatalf("logout denylist ttl=%v ok=%v want %v", ttl, ok, MaxTokenLifetime)
	}
}
