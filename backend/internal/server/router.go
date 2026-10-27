// Package server wires handlers into the HTTP surface: /api/* behind bearer auth + CORS,
// /auth/* (login, no bearer) behind CORS + rate limit, /webhooks/* authenticated by provider
// signatures only, and an unauthenticated /healthz.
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
	Auth           []Registrar // routes under /auth/: no bearer token
	// AuthGuard (rate limit, V11) wraps /auth/; nil -> /auth/ is not mounted (fail closed).
	AuthGuard func(http.Handler) http.Handler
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
	if len(c.Auth) > 0 && c.AuthGuard != nil {
		login := http.NewServeMux()
		for _, r := range c.Auth {
			r.Register(login)
		}
		root.Handle("/auth/", corsMiddleware(c.AllowedOrigins, c.AuthGuard(withTimeout(login))))
	}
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
