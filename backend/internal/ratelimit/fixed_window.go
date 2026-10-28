// Package ratelimit guards public endpoints (/auth/*, later /public/*) with a Redis fixed
// window per (route, client IP) (V11). The window starts at a client's first hit. Keys hold a
// truncated SHA-256 of the IP, never the IP itself.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// INCR then arm the expiry on the first hit (or if a previous EXPIRE was lost); returns
// {count, remaining ms} atomically.
var fixedWindowScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
local ttl = redis.call('PTTL', KEYS[1])
if n == 1 or ttl < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
  ttl = tonumber(ARGV[1])
end
return {n, ttl}
`)

var errScriptReply = errors.New("ratelimit: unexpected script reply")

// FixedWindow allows limit requests per window per client key.
type FixedWindow struct {
	rdb    redis.Scripter
	route  string // log label; also part of the key namespace
	prefix string
	limit  int64
	window time.Duration
}

// NewFixedWindow: env and route form the namespace <env>:villasync:ratelimit:<route>:.
func NewFixedWindow(rdb redis.Scripter, env, route string, limit int64, window time.Duration) *FixedWindow {
	return &FixedWindow{rdb: rdb, route: route, prefix: env + ":villasync:ratelimit:" + route + ":", limit: limit, window: window}
}

// Allow counts one request. Over the limit -> false + time until the window resets.
func (l *FixedWindow) Allow(ctx context.Context, clientKey string) (bool, time.Duration, error) {
	sum := sha256.Sum256([]byte(clientKey))
	key := l.prefix + hex.EncodeToString(sum[:8])
	res, err := fixedWindowScript.Run(ctx, l.rdb, []string{key}, l.window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("ratelimit script: %w", err)
	}
	if len(res) != 2 {
		return false, 0, errScriptReply
	}
	if res[0] > l.limit {
		return false, time.Duration(res[1]) * time.Millisecond, nil
	}
	return true, 0, nil
}
