package inventory

import (
	"context"
	"errors"
	"testing"
)

func TestPopCount(t *testing.T) {
	tests := []struct {
		mask uint64
		want int
	}{
		{0b0000, 0},
		{0b0001, 1},
		{0b1111, 4},
		{0b1010_1010, 4},
		{^uint64(0), 64},
	}
	for _, tt := range tests {
		if got := PopCount(tt.mask); got != tt.want {
			t.Errorf("PopCount(0b%b) = %d, want %d", tt.mask, got, tt.want)
		}
	}
}

func TestHasCapacity(t *testing.T) {
	p := Property{
		AllowedMask:  0b1111_1111,
		OccupiedMask: 0b0000_1111,
	}
	if !HasCapacity(p, 4) {
		t.Error("expected capacity for 4 rooms")
	}
	if HasCapacity(p, 5) {
		t.Error("should not have capacity for 5 rooms")
	}
}

func TestAllocateRooms(t *testing.T) {
	ctx := context.Background()
	p := Property{
		AllowedMask:  0b1111_1111,
		OccupiedMask: 0b0000_0000,
	}

	err := AllocateRooms(ctx, &p, 0b0000_0011)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.OccupiedMask != 0b0000_0011 {
		t.Errorf("occupied = 0b%b, want 0b11", p.OccupiedMask)
	}
}

func TestAllocateRoomsOverlap(t *testing.T) {
	ctx := context.Background()
	p := Property{
		AllowedMask:  0b1111_1111,
		OccupiedMask: 0b0000_0011,
	}

	err := AllocateRooms(ctx, &p, 0b0000_0011)
	if !errors.Is(err, ErrInvalidMask) {
		t.Errorf("expected ErrInvalidMask, got %v", err)
	}
}

func TestReleaseRooms(t *testing.T) {
	ctx := context.Background()
	p := Property{
		AllowedMask:  0b1111_1111,
		OccupiedMask: 0b0000_1111,
	}

	err := ReleaseRooms(ctx, &p, 0b0000_0011)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.OccupiedMask != 0b0000_1100 {
		t.Errorf("occupied = 0b%b, want 0b1100", p.OccupiedMask)
	}
}

func TestFindLowestNBits(t *testing.T) {
	result, err := FindLowestNBits(0b1010_1100, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if PopCount(result) != 3 {
		t.Errorf("expected 3 bits set, got %d", PopCount(result))
	}
}

func TestFindLowestNBitsInsufficient(t *testing.T) {
	_, err := FindLowestNBits(0b0011, 3)
	if !errors.Is(err, ErrNoAvailableRooms) {
		t.Errorf("expected ErrNoAvailableRooms, got %v", err)
	}
}

func TestAllocateRoomsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := Property{AllowedMask: 0b1111, OccupiedMask: 0}

	err := AllocateRooms(ctx, &p, 0b0001)
	if err == nil {
		t.Error("expected context cancellation error")
	}
}
