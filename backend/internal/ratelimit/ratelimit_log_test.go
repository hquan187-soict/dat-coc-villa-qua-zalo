package ratelimit

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Paths may carry secrets (/public/truststay/{token}): rejections log the limiter route, never
// the request path.
func TestMiddleware_LogsNeverCarryThePath(t *testing.T) {
	const secretPath = "/public/truststay/SECRETtoken.SIGpart"
	mr, rdb := newRedis(t)
	logs := &bytes.Buffer{}
	l := NewFixedWindow(rdb, "test", "public", 1, time.Minute)
	h := Middleware(l, NewClientIP(nil), slog.New(slog.NewJSONHandler(logs, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for range 2 { // second -> 429
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, secretPath, nil))
	}
	mr.Close() // -> 503 path
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, secretPath, nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(logs.String(), `"status":429`) {
		t.Fatalf("code=%d logs=%s", rec.Code, logs.String())
	}
	if strings.Contains(logs.String(), "SECRETtoken") || strings.Contains(logs.String(), "truststay/") {
		t.Fatalf("path logged: %s", logs.String())
	}
	if !strings.Contains(logs.String(), `"limiter":"public"`) {
		t.Fatalf("limiter route missing from logs: %s", logs.String())
	}
}
