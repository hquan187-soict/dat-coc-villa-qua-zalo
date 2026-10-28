package ratelimit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis start: %v", err)
	}
	t.Cleanup(mr.Close)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("redis close: %v", err)
		}
	})
	return mr, client
}

func TestFixedWindow_AllowsLimitThenRejectsWithRetryAfter(t *testing.T) {
	_, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "test", "auth_zalo", 20, time.Minute)
	ctx := context.Background()
	for i := 1; i <= 20; i++ {
		ok, _, err := l.Allow(ctx, "203.0.113.7")
		if err != nil || !ok {
			t.Fatalf("request %d: ok=%v err=%v", i, ok, err)
		}
	}
	ok, retry, err := l.Allow(ctx, "203.0.113.7")
	if err != nil || ok || retry <= 0 || retry > time.Minute {
		t.Fatalf("21st: ok=%v retry=%v err=%v", ok, retry, err)
	}
	if ok, _, err := l.Allow(ctx, "203.0.113.8"); err != nil || !ok {
		t.Fatalf("other client blocked: ok=%v err=%v", ok, err)
	}
}

func TestFixedWindow_ResetsAfterWindow(t *testing.T) {
	mr, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "test", "auth_zalo", 2, time.Minute)
	ctx := context.Background()
	for range 3 {
		if _, _, err := l.Allow(ctx, "198.51.100.1"); err != nil {
			t.Fatalf("allow: %v", err)
		}
	}
	mr.FastForward(61 * time.Second)
	if ok, _, err := l.Allow(ctx, "198.51.100.1"); err != nil || !ok {
		t.Fatalf("after window: ok=%v err=%v", ok, err)
	}
}

// Keys follow <env>:villasync:ratelimit:<route>:<hash> and never hold the raw IP.
func TestFixedWindow_KeyIsNamespacedAndHashed(t *testing.T) {
	mr, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "prod", "auth_zalo", 5, time.Minute)
	if _, _, err := l.Allow(context.Background(), "192.0.2.55"); err != nil {
		t.Fatalf("allow: %v", err)
	}
	keys := mr.Keys()
	if len(keys) != 1 || !strings.HasPrefix(keys[0], "prod:villasync:ratelimit:auth_zalo:") || strings.Contains(keys[0], "192.0.2.55") {
		t.Fatalf("keys = %v", keys)
	}
	if ttl := mr.TTL(keys[0]); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("ttl = %v", ttl)
	}
}

func TestFixedWindow_RedisDownIsAnError(t *testing.T) {
	mr, rdb := newRedis(t)
	l := NewFixedWindow(rdb, "test", "auth_zalo", 5, time.Minute)
	mr.Close()
	if ok, _, err := l.Allow(context.Background(), "192.0.2.1"); err == nil || ok {
		t.Fatalf("redis down: ok=%v err=%v", ok, err)
	}
}
