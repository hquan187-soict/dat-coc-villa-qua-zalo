package metrics

import (
	"net/http"
	"time"
)

// unmatchedRoute labels requests that no ServeMux pattern handled (never the raw path, M2).
const unmatchedRoute = "unmatched"

// statusRecorder captures the response status for the duration metric.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Middleware records http_request_duration_seconds{route,method,code_class} for every request.
// route = r.Pattern, read AFTER next so the ServeMux has matched; empty -> "unmatched".
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = unmatchedRoute
		}
		m.ObserveHTTP(route, r.Method, rec.status, time.Since(start))
	})
}
