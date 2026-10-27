// Package inventory is the pure 64-bit room bitmask arithmetic (available = allowed &^ occupied,
// popcount capacity, lowest-N allocation, mask <-> room index list). No I/O.
package inventory

import (
	"context"
	"errors"
	"math/bits"
)

var (
	ErrNoAvailableRooms = errors.New("no available rooms matching required units")
	ErrInvalidMask      = errors.New("invalid bitmask: overlaps with occupied rooms")
)

type Property struct {
	ID           int64
	HostID       int64
	RoomCount    int
	AllowedMask  uint64
	OccupiedMask uint64
}

func AvailableMask(p Property) uint64 {
	return p.AllowedMask & (^p.OccupiedMask)
}

func PopCount(mask uint64) int {
	return bits.OnesCount64(mask)
}

func HasCapacity(p Property, requiredUnits int) bool {
	return PopCount(AvailableMask(p)) >= requiredUnits
}

func AllocateRooms(ctx context.Context, p *Property, requestMask uint64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	available := AvailableMask(*p)
	if requestMask&available != requestMask {
		return ErrInvalidMask
	}

	if PopCount(requestMask) == 0 {
		return ErrNoAvailableRooms
	}

	p.OccupiedMask |= requestMask
	return nil
}

func ReleaseRooms(ctx context.Context, p *Property, releaseMask uint64) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	p.OccupiedMask &= ^releaseMask
	return nil
}

func FindLowestNBits(available uint64, n int) (uint64, error) {
	if PopCount(available) < n {
		return 0, ErrNoAvailableRooms
	}

	var result uint64
	remaining := available
	for i := 0; i < n; i++ {
		lowest := remaining & (-remaining)
		result |= lowest
		remaining &= ^lowest
	}
	return result, nil
}
