package holdlock

import (
	"context"
	"errors"
	"fmt"
	"math/bits"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	SoftTTL = 900 * time.Second
	HardTTL = 1080 * time.Second
)

var (
	ErrRoomConflict = errors.New("room already held for one of the requested nights")
	ErrLockExpired  = errors.New("hold lock has expired")
	ErrNoNights     = errors.New("no nights provided")
	ErrNoRooms      = errors.New("empty room mask")
)

type DualTTLLocker struct {
	client *redis.Client
	env    string
}

func NewDualTTLLocker(client *redis.Client, env string) *DualTTLLocker {
	return &DualTTLLocker{client: client, env: env}
}

func (l *DualTTLLocker) keyFor(propertyID int64, night string) string {
	return fmt.Sprintf("%s:villasync:hold_lock:%d_%s", l.env, propertyID, night)
}

// maskBits decomposes a 64-bit room mask into its set bit indices (as script args).
func maskBits(roomMask uint64) []interface{} {
	out := make([]interface{}, 0, bits.OnesCount64(roomMask))
	for i := 0; i < 64; i++ {
		if roomMask&(1<<uint(i)) != 0 {
			out = append(out, i)
		}
	}
	return out
}

func (l *DualTTLLocker) keysFor(propertyID int64, nights []string) []string {
	keys := make([]string, len(nights))
	for i, n := range nights {
		keys[i] = l.keyFor(propertyID, n)
	}
	return keys
}

// Acquire holds roomMask across every night atomically (all-or-nothing).
// Any night where a requested room bit is owned by a different booking -> ErrRoomConflict, nothing written.
func (l *DualTTLLocker) Acquire(ctx context.Context, propertyID int64, roomMask uint64, nights []string, idempotencyKey string) error {
	if len(nights) == 0 {
		return ErrNoNights
	}
	if roomMask == 0 {
		return ErrNoRooms
	}
	argv := append([]interface{}{
		idempotencyKey,
		int(SoftTTL.Seconds()),
		int(HardTTL.Seconds()),
	}, maskBits(roomMask)...)

	result, err := acquireMultiNightScript.Run(ctx, l.client, l.keysFor(propertyID, nights), argv...).Result()
	if err != nil {
		if strings.Contains(err.Error(), "ROOM_CONFLICT") {
			return ErrRoomConflict
		}
		return fmt.Errorf("acquire hold lock: %w", err)
	}
	if result != "OK" {
		return fmt.Errorf("unexpected lock result: %v", result)
	}
	return nil
}

// Release clears only the bits owned by idempotencyKey across the given nights (model A).
func (l *DualTTLLocker) Release(ctx context.Context, propertyID int64, roomMask uint64, nights []string, idempotencyKey string) error {
	if len(nights) == 0 {
		return ErrNoNights
	}
	if roomMask == 0 {
		return ErrNoRooms
	}
	argv := append([]interface{}{idempotencyKey}, maskBits(roomMask)...)
	if _, err := releaseMultiNightScript.Run(ctx, l.client, l.keysFor(propertyID, nights), argv...).Result(); err != nil {
		return fmt.Errorf("release hold lock: %w", err)
	}
	return nil
}

// IsActive reports whether any bit of roomMask is currently held for the night.
func (l *DualTTLLocker) IsActive(ctx context.Context, propertyID int64, night string, roomMask uint64) (bool, error) {
	key := l.keyFor(propertyID, night)
	for _, b := range maskBits(roomMask) {
		field := fmt.Sprintf("r:%d", b)
		held, err := l.client.HExists(ctx, key, field).Result()
		if err != nil {
			return false, fmt.Errorf("check hold lock: %w", err)
		}
		if held {
			return true, nil
		}
	}
	return false, nil
}
