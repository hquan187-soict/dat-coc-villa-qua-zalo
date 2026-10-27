package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

// authRouter mounts one stub /auth/ route; guard counts the requests it saw.
func authRouter(t *testing.T, guard func(http.Handler) http.Handler) (http.Handler, *bool) {
	t.Helper()
	sawDeadline := new(bool)
	login := registrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("POST /auth/zalo/exchange", func(w http.ResponseWriter, r *http.Request) {
			_, *sawDeadline = r.Context().Deadline()
			w.WriteHeader(http.StatusOK)
		})
	})
	return NewRouter(RouterConfig{
		Verifier:       auth.NewVerifier(auth.KeySet{}),
		Log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:           []Registrar{login},
		AuthGuard:      guard,
		AllowedOrigins: []string{testOrigin},
	}), sawDeadline
}

func TestRouter_AuthRoutesSkipBearerButPassGuardAndTimeout(t *testing.T) {
	guarded := 0
	h, sawDeadline := authRouter(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			guarded++
			next.ServeHTTP(w, r)
		})
	})
	req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil)
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || guarded != 1 || !*sawDeadline {
		t.Fatalf("code=%d guarded=%d deadline=%v", rec.Code, guarded, *sawDeadline)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != testOrigin {
		t.Fatalf("missing CORS echo on /auth/")
	}
}

// Preflight is answered by CORS before the guard: it never consumes the rate limit.
func TestRouter_AuthPreflightBeforeGuard(t *testing.T) {
	guarded := 0
	h, _ := authRouter(t, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			guarded++
			next.ServeHTTP(w, r)
		})
	})
	req := httptest.NewRequest(http.MethodOptions, "/auth/zalo/exchange", nil)
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || guarded != 0 {
		t.Fatalf("preflight code=%d guarded=%d", rec.Code, guarded)
	}
}

// Without a guard the /auth/ surface is not mounted at all (fail closed, no unlimited login).
func TestRouter_AuthRoutesNeedGuard(t *testing.T) {
	h, _ := authRouter(t, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unguarded auth route = %d", rec.Code)
	}
}
