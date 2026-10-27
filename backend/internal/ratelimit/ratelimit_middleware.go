package ratelimit

import (
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
)

// Middleware answers 429 + Retry-After over the limit. Redis failure fails closed (503): a
// public endpoint is never left unlimited. Logs carry path + status only, never the IP.
func Middleware(l *FixedWindow, ip *ClientIP, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, retry, err := l.Allow(r.Context(), ip.Of(r))
		if err != nil {
			log.ErrorContext(r.Context(), "rate limit unavailable", "path", r.URL.Path, "status", http.StatusServiceUnavailable, "error", err)
			httpjson.Write(w, r, log, http.StatusServiceUnavailable, map[string]string{"error": "rate_limit_unavailable"})
			return
		}
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
			httpjson.Error(w, r, log, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next.ServeHTTP(w, r)
	})
}
