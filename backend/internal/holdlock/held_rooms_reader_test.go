package holdlock

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newMiniLocker(t *testing.T) (*DualTTLLocker, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return NewDualTTLLocker(client, "test"), mr
}

// HeldRooms returns one mask per night, in order; nights without a key are 0.
func TestHeldRooms_PerNightMasks(t *testing.T) {
	l, mr := newMiniLocker(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	mr.SetTime(now) // Lua TIME -> soft expiry stamps relative to now
	if err := l.Acquire(ctx, 5, 0b0101, []string{"20261101", "20261102"}, "a"); err != nil {
		t.Fatalf("acquire a: %v", err)
	}
	if err := l.Acquire(ctx, 5, 0b1000, []string{"20261102"}, "b"); err != nil {
		t.Fatalf("acquire b: %v", err)
	}
	if err := l.Acquire(ctx, 6, 0b0010, []string{"20261101"}, "other-property"); err != nil {
		t.Fatalf("acquire other: %v", err)
	}
	got, err := l.HeldRooms(ctx, 5, []string{"20261101", "20261102", "20261103"}, now)
	if err != nil {
		t.Fatalf("HeldRooms: %v", err)
	}
	want := []uint64{0b0101, 0b1101, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("night %d mask = %b, want %b", i, got[i], want[i])
		}
	}
}

// A room bit whose own hard TTL has passed does not count, even if a later hold on another
// room re-armed the key's EXPIRE (key TTL is per night, not per room).
func TestHeldRooms_IgnoresBitsPastOwnHardTTL(t *testing.T) {
	l, mr := newMiniLocker(t)
	ctx := context.Background()
	start := time.Unix(1_800_000_000, 0)
	mr.SetTime(start)
	if err := l.Acquire(ctx, 5, 0b0001, []string{"20261101"}, "old"); err != nil {
		t.Fatalf("acquire old: %v", err)
	}
	later := start.Add(HardTTL + time.Second)
	got, err := l.HeldRooms(ctx, 5, []string{"20261101"}, later)
	if err != nil || got[0] != 0 {
		t.Fatalf("HeldRooms after own hard TTL = %b, %v; want 0", got, err)
	}
}

func TestHeldRooms_EmptyNights(t *testing.T) {
	l, _ := newMiniLocker(t)
	got, err := l.HeldRooms(context.Background(), 5, nil, time.Now())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
