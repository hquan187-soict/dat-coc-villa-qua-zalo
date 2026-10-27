package ratelimit

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
)

// Observer counts rate-limit rejections (satisfied by *metrics.Metrics, nil-safe via the caller).
type Observer interface {
	RateLimitRejected(route string)
}

// Middleware answers 429 + Retry-After over the limit. Redis failure fails closed (503): a
// public endpoint is never left unlimited. Logs carry the limiter route + status only: never
// the IP, never the path (/public/truststay/{token} carries a token).
func Middleware(l *FixedWindow, ip *ClientIP, log *slog.Logger, next http.Handler, obs ...Observer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, retry, err := l.Allow(r.Context(), ip.Of(r))
		if err != nil {
			log.ErrorContext(r.Context(), "rate limit unavailable", "limiter", l.route, "status", http.StatusServiceUnavailable, "error", err)
			httpjson.Write(w, r, log, http.StatusServiceUnavailable, map[string]string{"error": "rate_limit_unavailable"})
			return
		}
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
			log.WarnContext(r.Context(), "request rejected", "limiter", l.route, "status", http.StatusTooManyRequests, "reason", "rate_limited")
			for _, o := range obs {
				o.RateLimitRejected(l.route)
			}
			httpjson.Write(w, r, log, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
