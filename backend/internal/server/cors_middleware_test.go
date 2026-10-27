package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Browsers send preflight without Authorization -> it must be answered before auth.
func TestCORS_PreflightAllowedOrigin(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodOptions, "/api/holds", map[string]string{
		"Origin": testOrigin, "Access-Control-Request-Method": "POST",
		"Access-Control-Request-Headers": "authorization,content-type,idempotency-key",
	})
	h := rec.Header()
	if rec.Code != http.StatusNoContent || h.Get("Access-Control-Allow-Origin") != testOrigin {
		t.Fatalf("code=%d acao=%q", rec.Code, h.Get("Access-Control-Allow-Origin"))
	}
	for _, want := range []string{"Authorization", "Content-Type", "Idempotency-Key"} {
		if !strings.Contains(h.Get("Access-Control-Allow-Headers"), want) {
			t.Errorf("allow-headers %q lacks %s", h.Get("Access-Control-Allow-Headers"), want)
		}
	}
	if h.Get("Access-Control-Allow-Credentials") != "" {
		t.Errorf("credentials must not be allowed (bearer tokens only)")
	}
}

func TestCORS_PreflightForeignOrigin403(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodOptions, "/api/holds", map[string]string{
		"Origin": "https://evil.example", "Access-Control-Request-Method": "POST",
	})
	if rec.Code != http.StatusForbidden || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("code=%d acao=%q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

// Countdown reads the server Date header cross-origin -> it must be exposed.
func TestCORS_SimpleRequestExposesDate(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodGet, "/api/ping", map[string]string{
		"Origin": testOrigin, "Authorization": "Bearer " + f.token(t, tenant.RoleCTV),
	})
	h := rec.Header()
	if rec.Code != http.StatusNoContent || h.Get("Access-Control-Allow-Origin") != testOrigin ||
		!strings.Contains(h.Get("Access-Control-Expose-Headers"), "Date") || h.Get("Vary") != "Origin" {
		t.Fatalf("code=%d headers=%v", rec.Code, h)
	}
}

// A 401 to a foreign origin carries no ACAO, so the browser hides it from that page.
func TestCORS_ForeignOriginNoACAO(t *testing.T) {
	f := newRouterFixture(t)
	rec := f.do(http.MethodGet, "/api/ping", map[string]string{"Origin": "https://evil.example"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("acao=%q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}
