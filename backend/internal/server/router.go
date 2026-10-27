// Package server wires handlers into the HTTP surface: /api/* behind bearer auth + CORS,
// /auth/* (login, no bearer) behind CORS + rate limit, /public/* (TrustStay check pages) behind
// a rate limit, /webhooks/* authenticated by provider signatures (+ optional rate limit), and /healthz.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

const (
	apiRequestTimeout = 10 * time.Second
	healthTimeout     = 2 * time.Second
)

// Registrar is implemented by every handler package (Register(mux)).
type Registrar interface {
	Register(mux *http.ServeMux)
}

type RouterConfig struct {
	Verifier       auth.TokenVerifier
	Log            *slog.Logger
	API            []Registrar
	Webhooks       []Registrar
	WebhookGuard   func(http.Handler) http.Handler
	AllowedOrigins []string
	Auth           []Registrar
	AuthGuard      func(http.Handler) http.Handler
	Public         []Registrar
	PublicGuard    func(http.Handler) http.Handler
	AuthObserver   auth.Observer
	Denylist       auth.DenyChecker
	Prod           bool
	HealthCheck    func(context.Context) error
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
	root.Handle("/api/", corsMiddleware(c.AllowedOrigins, noStoreHeaders(authRequire(c, withTimeout(api)))))
	if len(c.Auth) > 0 && c.AuthGuard != nil {
		login := http.NewServeMux()
		for _, r := range c.Auth {
			r.Register(login)
		}
		root.Handle("/auth/", corsMiddleware(c.AllowedOrigins, noStoreHeaders(c.AuthGuard(withTimeout(login)))))
	}
	if len(c.Public) > 0 && c.PublicGuard != nil {
		public := http.NewServeMux()
		for _, r := range c.Public {
			r.Register(public)
		}
		root.Handle("/public/", publicHeaders(c.PublicGuard(withTimeout(public))))
	}
	var wh http.Handler = webhooks
	if c.WebhookGuard != nil {
		wh = c.WebhookGuard(wh)
	}
	root.Handle("/webhooks/", wh)
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if c.HealthCheck != nil {
			hctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
			defer cancel()
			if err := c.HealthCheck(hctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	})
	return securityHeaders(c.Prod, root)
}

func securityHeaders(prod bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if prod {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func noStoreHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func publicHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		next.ServeHTTP(w, r)
	})
}

func authRequire(c RouterConfig, next http.Handler) http.Handler {
	if c.AuthObserver != nil {
		return auth.Require(c.Verifier, c.Denylist, c.Log, next, c.AuthObserver)
	}
	return auth.Require(c.Verifier, c.Denylist, c.Log, next)
}

func withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), apiRequestTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
