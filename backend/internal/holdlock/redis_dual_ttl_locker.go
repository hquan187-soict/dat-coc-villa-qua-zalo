package holdlock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	SoftTTL = 900 * time.Second
	HardTTL = 1080 * time.Second
)

var (
	ErrLockExists  = errors.New("hold lock already exists for this slot")
	ErrLockExpired = errors.New("hold lock has expired")
)

var acquireLockScript = redis.NewScript(`
local key = KEYS[1]
local idempotency = ARGV[1]
local soft_ttl = tonumber(ARGV[2])
local hard_ttl = tonumber(ARGV[3])

if redis.call("EXISTS", key) == 1 then
    return redis.error("LOCK_EXISTS")
end

redis.call("HSET", key,
    "idempotency", idempotency,
    "soft_expires", tostring(redis.call("TIME")[1] + soft_ttl),
    "status", "ACTIVE"
)
redis.call("EXPIRE", key, hard_ttl)
return "OK"
`)

var releaseLockScript = redis.NewScript(`
local key = KEYS[1]
local idempotency = ARGV[1]

local stored = redis.call("HGET", key, "idempotency")
if stored ~= idempotency then
    return redis.error("IDEMPOTENCY_MISMATCH")
end

redis.call("DEL", key)
return "OK"
`)

type DualTTLLocker struct {
	client *redis.Client
	env    string
}

func NewDualTTLLocker(client *redis.Client, env string) *DualTTLLocker {
	return &DualTTLLocker{client: client, env: env}
}

func (l *DualTTLLocker) keyFor(propertyID int64, date string) string {
	return fmt.Sprintf("%s:villasync:hold_lock:%d_%s", l.env, propertyID, date)
}

func (l *DualTTLLocker) Acquire(ctx context.Context, propertyID int64, date, idempotencyKey string) error {
	key := l.keyFor(propertyID, date)
	result, err := acquireLockScript.Run(ctx, l.client, []string{key},
		idempotencyKey,
		int(SoftTTL.Seconds()),
		int(HardTTL.Seconds()),
	).Result()
	if err != nil {
		if err.Error() == "LOCK_EXISTS" {
			return ErrLockExists
		}
		return fmt.Errorf("acquire hold lock: %w", err)
	}
	if result != "OK" {
		return fmt.Errorf("unexpected lock result: %v", result)
	}
	return nil
}

func (l *DualTTLLocker) Release(ctx context.Context, propertyID int64, date, idempotencyKey string) error {
	key := l.keyFor(propertyID, date)
	_, err := releaseLockScript.Run(ctx, l.client, []string{key}, idempotencyKey).Result()
	if err != nil {
		return fmt.Errorf("release hold lock: %w", err)
	}
	return nil
}

func (l *DualTTLLocker) IsActive(ctx context.Context, propertyID int64, date string) (bool, error) {
	key := l.keyFor(propertyID, date)
	exists, err := l.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("check hold lock: %w", err)
	}
	return exists == 1, nil
}
