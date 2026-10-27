package server

import (
	"net/http"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

func TestRouter_HealthzNoAuth(t *testing.T) {
	f := newRouterFixture(t)
	if rec := f.do(http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz code=%d", rec.Code)
	}
}

// Webhooks authenticate by provider signature, never by a user token.
func TestRouter_WebhookBypassesUserAuth(t *testing.T) {
	f := newRouterFixture(t)
	if rec := f.do(http.MethodPost, "/webhooks/payos/abc", nil); rec.Code != http.StatusOK {
		t.Fatalf("webhook code=%d", rec.Code)
	}
}

func TestRouter_APIRequiresToken(t *testing.T) {
	f := newRouterFixture(t)
	for _, path := range []string{"/api/ping", "/api/me", "/api/unknown"} {
		rec := f.do(http.MethodGet, path, nil)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: code=%d www=%q", path, rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
	}
}

// Authenticated API requests run under a bounded context (no unbounded DB/Redis calls).
func TestRouter_APIWithTokenHasDeadline(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodGet, "/api/ping", map[string]string{"Authorization": "Bearer " + f.token(t, tenant.RoleCTV)})
	if rec.Code != http.StatusNoContent || !f.deadline {
		t.Fatalf("code=%d deadline=%v", rec.Code, f.deadline)
	}
}

func TestRouter_UnknownRoot404(t *testing.T) {
	f := newRouterFixture(t)
	if rec := f.do(http.MethodGet, "/admin", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("code=%d", rec.Code)
	}
}
