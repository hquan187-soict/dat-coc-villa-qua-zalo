package ratelimit

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMiddleware_429WithRetryAfterOnceLimitHit(t *testing.T) {
	_, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "test", "auth_zalo", 20, time.Minute)
	served := 0
	h := Middleware(l, NewClientIP(nil), slog.New(slog.NewTextHandler(io.Discard, nil)), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served++
		w.WriteHeader(http.StatusNoContent)
	}))
	var last *httptest.ResponseRecorder
	for range 21 {
		req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil)
		req.RemoteAddr = "203.0.113.20:1234"
		last = httptest.NewRecorder()
		h.ServeHTTP(last, req)
	}
	if served != 20 || last.Code != http.StatusTooManyRequests || !strings.Contains(last.Body.String(), `"rate_limited"`) {
		t.Fatalf("served=%d last=%d %q", served, last.Code, last.Body.String())
	}
	secs, err := strconv.Atoi(last.Header().Get("Retry-After"))
	if err != nil || secs < 1 || secs > 60 {
		t.Fatalf("Retry-After = %q", last.Header().Get("Retry-After"))
	}
}

// Redis down -> fail closed (503), never an unlimited login endpoint; the IP is not logged.
func TestMiddleware_RedisDownFailsClosed(t *testing.T) {
	mr, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "test", "auth_zalo", 20, time.Minute)
	mr.Close()
	logs := &bytes.Buffer{}
	served := false
	h := Middleware(l, NewClientIP(nil), slog.New(slog.NewTextHandler(logs, nil)), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		served = true
	}))
	req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil)
	req.RemoteAddr = "203.0.113.21:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if served || rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"rate_limit_unavailable"`) {
		t.Fatalf("served=%v code=%d body=%q", served, rec.Code, rec.Body.String())
	}
	if strings.Contains(logs.String(), "203.0.113.21") {
		t.Fatalf("client IP logged: %s", logs.String())
	}
}
