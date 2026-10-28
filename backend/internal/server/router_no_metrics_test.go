package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/auth"
)

// /metrics must never be reachable on the public API router (M5): it lives on the internal
// listener only.
func TestRouter_MetricsNotOnPublicSurface(t *testing.T) {
	h := NewRouter(RouterConfig{
		Verifier: auth.NewVerifier(auth.KeySet{}),
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/metrics on public router = %d, want 404", rec.Code)
	}
}
