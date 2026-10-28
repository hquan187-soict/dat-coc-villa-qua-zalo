package main

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/your-username/villasync-truststay/backend/internal/metrics"
	"github.com/your-username/villasync-truststay/backend/internal/ratelimit"
	"github.com/your-username/villasync-truststay/backend/internal/server"
	"github.com/your-username/villasync-truststay/backend/internal/truststay"
)

// V11: /public/* allows 60 requests per minute per client IP (CF-Connecting-IP forwarded by
// the Next SSR page is trusted only from TRUSTED_PROXY_CIDRS, Z7).
const (
	publicRateLimit  = 60
	publicRateWindow = time.Minute
)

// trustStayRoutes returns the /api/ registrars, the /public/ registrars and their guard; all
// empty when TrustStay is disabled (dev/staging without keys).
func trustStayRoutes(cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, log *slog.Logger, m *metrics.Metrics) (api, public []server.Registrar, guard func(http.Handler) http.Handler) {
	ts := cfg.TrustStay
	if ts == nil {
		log.Warn("truststay disabled: TRUSTSTAY_* unset")
		return nil, nil, nil
	}
	limiter := ratelimit.NewFixedWindow(rdb, cfg.Env, "public", publicRateLimit, publicRateWindow)
	clientIP := ratelimit.NewClientIP(cfg.TrustedProxies)
	guard = func(next http.Handler) http.Handler { return ratelimit.Middleware(limiter, clientIP, log, next, m) }
	api = []server.Registrar{
		truststay.NewBadgeHandler(pool, ts.Signer, ts.PublicBaseURL, log),
		truststay.NewTicketHandler(pool, ts.Signer, ts.PublicBaseURL, log),
	}
	return api, []server.Registrar{truststay.NewPublicHandler(pool, ts.Verifier, log)}, guard
}
