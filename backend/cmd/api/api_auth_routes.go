package main

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/metrics"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/ratelimit"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

// /auth/* allows 20 requests per minute per client IP.
const (
	authRateLimit  = 20
	authRateWindow = time.Minute
	graphTimeout   = 5 * time.Second
)

// authRoutes builds the /auth/ surface; nil registrars when Zalo login is disabled.
func authRoutes(cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, denylist auth.DenySetter, log *slog.Logger, m *metrics.Metrics) ([]server.Registrar, func(http.Handler) http.Handler, error) {
	if cfg.ZaloLogin == nil {
		log.Warn("zalo login disabled: ZALO_APP_SECRET and AUTH_JWT_SIGNING_KEY unset")
		return nil, nil, nil
	}
	graph, err := zalo.NewGraphClient(cfg.ZaloLogin.GraphBaseURL, cfg.ZaloLogin.AppSecret, &http.Client{Timeout: graphTimeout})
	if err != nil {
		return nil, nil, err
	}
	limiter := ratelimit.NewFixedWindow(rdb, cfg.Env, "auth", authRateLimit, authRateWindow)
	clientIP := ratelimit.NewClientIP(cfg.TrustedProxies)
	guard := func(next http.Handler) http.Handler { return ratelimit.Middleware(limiter, clientIP, log, next, m) }
	memberStore := members.NewMembershipStore(pool)
	exchange := auth.NewZaloExchangeHandler(graph, memberStore, cfg.ZaloLogin.Issuer, log, auth.WithExchangeMetrics(m))
	join := auth.NewZaloJoinHandler(graph, members.NewInviteStore(pool, rand.Reader), cfg.ZaloLogin.Issuer, log)
	routes := []server.Registrar{exchange, join}
	if cfg.WebLogin != nil {
		web, err := webLoginRoutes(cfg, pool, rdb, graph, memberStore, denylist, log)
		if err != nil {
			return nil, nil, err
		}
		routes = append(routes, web...)
	}
	return routes, guard, nil
}
