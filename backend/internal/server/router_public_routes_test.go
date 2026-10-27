package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

func publicRouter(guard func(http.Handler) http.Handler) (http.Handler, *bool) {
	sawDeadline := new(bool)
	pub := registrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("GET /public/truststay/{token}", func(w http.ResponseWriter, r *http.Request) {
			_, *sawDeadline = r.Context().Deadline()
			w.WriteHeader(http.StatusOK)
		})
	})
	return NewRouter(RouterConfig{
		Verifier: auth.NewVerifier(auth.KeySet{}), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Public: []Registrar{pub}, PublicGuard: guard,
	}), sawDeadline
}

func TestRouter_PublicRoutesNoBearerGuardAndTimeout(t *testing.T) {
	guarded := 0
	h, sawDeadline := publicRouter(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			guarded++
			next.ServeHTTP(w, r)
		})
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/truststay/abc", nil))
	if rec.Code != http.StatusOK || guarded != 1 || !*sawDeadline {
		t.Fatalf("code=%d guarded=%d deadline=%v", rec.Code, guarded, *sawDeadline)
	}
}

func TestRouter_PublicRoutesNeedGuard(t *testing.T) {
	h, _ := publicRouter(nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/public/truststay/abc", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unguarded public route = %d", rec.Code)
	}
}
