// Package server wires handlers into the HTTP surface: /api/* behind bearer auth + CORS,
// /auth/* (login, no bearer) behind CORS + rate limit, /public/* (TrustStay check pages) behind
// a rate limit, /webhooks/* authenticated by provider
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
	Public    []Registrar // routes under /public/: no bearer token, PublicGuard required
	// PublicGuard (rate limit, V11) wraps /public/; nil -> /public/ is not mounted.
	PublicGuard func(http.Handler) http.Handler
	// AuthObserver counts bearer-token rejections; nil = no metrics.
	AuthObserver auth.Observer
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
	root.Handle("/api/", corsMiddleware(c.AllowedOrigins, authRequire(c, withTimeout(api))))
	if len(c.Auth) > 0 && c.AuthGuard != nil {
		login := http.NewServeMux()
		for _, r := range c.Auth {
			r.Register(login)
		}
		root.Handle("/auth/", corsMiddleware(c.AllowedOrigins, c.AuthGuard(withTimeout(login))))
	}
	if len(c.Public) > 0 && c.PublicGuard != nil {
		public := http.NewServeMux()
		for _, r := range c.Public {
			r.Register(public)
		}
		// Server-to-server (Next SSR) and direct guests: no bearer, no CORS needed.
		root.Handle("/public/", publicHeaders(c.PublicGuard(withTimeout(public))))
	}
	root.Handle("/webhooks/", webhooks)
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return root
}

// publicHeaders marks every /public/ answer (429/503 from the guard included) as uncacheable
// and not indexable: links carry tokens and statuses change.
func publicHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

// authRequire adds the metrics observer only when configured (keeps Require variadic clean).
func authRequire(c RouterConfig, next http.Handler) http.Handler {
	if c.AuthObserver != nil {
		return auth.Require(c.Verifier, c.Log, next, c.AuthObserver)
	}
	return auth.Require(c.Verifier, c.Log, next)
}

func withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), apiRequestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
