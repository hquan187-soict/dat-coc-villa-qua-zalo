package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	client := &http.Client{Timeout: time.Second}
	ctx := context.Background()

	t.Run("200 -> nil", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()
		if err := check(ctx, srv.URL, client); err != nil {
			t.Fatalf("want nil, got %v", err)
		}
	})

	t.Run("503 -> error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()
		if err := check(ctx, srv.URL, client); err == nil {
			t.Fatal("want error for 503, got nil")
		}
	})

	t.Run("unreachable -> error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		url := srv.URL
		srv.Close() // now refuses connections
		if err := check(ctx, url, client); err == nil {
			t.Fatal("want error for closed server, got nil")
		}
	})
}
