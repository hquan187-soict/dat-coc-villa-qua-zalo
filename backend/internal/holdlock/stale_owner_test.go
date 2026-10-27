package holdlock

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A later hold on another room re-arms the night key's EXPIRE. Room 0's own hold must still
// end at its 18' hard TTL: after that, another CTV can acquire room 0 for that night.
func TestAcquire_StaleOwnerPastOwnHardTTL_Overwritten(t *testing.T) {
	l, mr := newMiniLocker(t)
	ctx := context.Background()
	t0 := time.Unix(1_800_000_000, 0)
	night := []string{"20261101"}
	mr.SetTime(t0)
	if err := l.Acquire(ctx, 5, 0b01, night, "old"); err != nil {
		t.Fatalf("acquire old: %v", err)
	}
	mr.SetTime(t0.Add(10 * time.Minute))
	mr.FastForward(10 * time.Minute)
	if err := l.Acquire(ctx, 5, 0b10, night, "other-room"); err != nil {
		t.Fatalf("acquire other room: %v", err)
	}
	// Still inside old's hard TTL -> conflict.
	mr.SetTime(t0.Add(HardTTL - time.Second))
	mr.FastForward(HardTTL - time.Second - 10*time.Minute)
	if err := l.Acquire(ctx, 5, 0b01, night, "new"); !errors.Is(err, ErrRoomConflict) {
		t.Fatalf("inside old hard TTL: err = %v, want ErrRoomConflict", err)
	}
	// Past old's hard TTL while the key lives on (re-armed by other-room) -> acquirable.
	mr.SetTime(t0.Add(HardTTL + time.Second))
	mr.FastForward(2 * time.Second)
	if !mr.Exists(l.keyFor(5, night[0])) {
		t.Fatal("precondition: key must still exist")
	}
	if err := l.Acquire(ctx, 5, 0b01, night, "new"); err != nil {
		t.Fatalf("after old hard TTL: %v", err)
	}
	// other-room's bit is untouched.
	if err := l.Acquire(ctx, 5, 0b10, night, "thief"); !errors.Is(err, ErrRoomConflict) {
		t.Fatalf("live neighbour taken: %v", err)
	}
}
