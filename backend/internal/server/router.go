// Package server wires handlers into the HTTP surface: /api/* behind bearer auth + CORS,
// /webhooks/* authenticated by provider signatures only, and an unauthenticated /healthz.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/auth"
)

// apiRequestTimeout bounds every authenticated request's DB/Redis work via ctx.
const apiRequestTimeout = 10 * time.Second

// Registrar is implemented by every handler package (Register(mux)).
type Registrar interface {
	Register(mux *http.ServeMux)
}

type RouterConfig struct {
	Verifier       auth.TokenVerifier
	Log            *slog.Logger
	API            []Registrar // routes under /api/, user auth required
	Webhooks       []Registrar // routes under /webhooks/, verified by the handler itself
	AllowedOrigins []string    // exact origins for CORS (Zalo Mini App webview)
}

func NewRouter(c RouterConfig) http.Handler {
	api := http.NewServeMux()
	for _, r := range c.API {
		r.Register(api)
	}
	webhooks := http.NewServeMux()
	for _, r := range c.Webhooks {
		r.Register(webhooks)
	}
	root := http.NewServeMux()
	root.Handle("/api/", corsMiddleware(c.AllowedOrigins, auth.Require(c.Verifier, c.Log, withTimeout(api))))
	root.Handle("/webhooks/", webhooks)
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return root
}

func withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), apiRequestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
