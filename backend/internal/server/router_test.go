package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func TestRouter_HealthzNoAuth(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodGet, "/healthz", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz code=%d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers=%v", rec.Header())
	}
}

func TestRouter_Healthz503WhenCheckFails(t *testing.T) {
	r := NewRouter(RouterConfig{
		Log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Prod:        true,
		HealthCheck: func(context.Context) error { return errors.New("redis down") },
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("code=%d want 503", rec.Code)
	}
	if rec.Header().Get("Strict-Transport-Security") == "" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing prod security headers: %v", rec.Header())
	}
}

func TestRouter_WebhookGuardApplied(t *testing.T) {
	var guarded bool
	r := NewRouter(RouterConfig{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Webhooks: []Registrar{stubRegistrar{pattern: "POST /webhooks/payos/{token}", status: http.StatusOK}},
		WebhookGuard: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				guarded = true
				next.ServeHTTP(w, req)
			})
		},
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhooks/payos/abc", nil))
	if rec.Code != http.StatusOK || !guarded {
		t.Fatalf("code=%d guarded=%v", rec.Code, guarded)
	}
}

type stubRegistrar struct {
	pattern string
	status  int
}

func (s stubRegistrar) Register(mux *http.ServeMux) {
	mux.HandleFunc(s.pattern, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(s.status) })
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
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control=%q", path, rec.Header().Get("Cache-Control"))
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
