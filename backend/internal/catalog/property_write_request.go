package catalog

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits mirror the schema so a bad body is refused at the edge instead of by a CHECK violation
// (migration 001: room_count BETWEEN 1 AND 64; migration 014: address 1..300 chars).
const (
	maxPropertyNameRunes = 120
	maxAddressRunes      = 300
	MinRoomCount         = 1
	MaxRoomCount         = 64
	maxPropertyBody      = 1 << 10
)

var (
	ErrInvalidName      = errors.New("property name invalid")
	ErrInvalidRoomCount = errors.New("room count out of range")
	ErrInvalidAddress   = errors.New("property address invalid")
	ErrInvalidRooms     = errors.New("allowed rooms invalid")
)

// PropertyInput is a validated create/update payload. Address is optional and stored as NULL when
// empty, so the ASM export leaves column 11 blank rather than printing an empty-looking value.
type PropertyInput struct {
	Name        string
	RoomCount   int16
	Address     string
	AllowedList *[]int
}

// AllowedMask is every room sellable by default: bits 0..RoomCount-1. The Host narrows it later.
// RoomCount 64 yields all ones, which Postgres stores as BIGINT -1 and the readers convert back
// with uint64(mask) — the same round-trip the existing rows use.
func (p PropertyInput) AllowedMask() uint64 {
	if p.RoomCount >= MaxRoomCount {
		return ^uint64(0)
	}
	return (uint64(1) << uint(p.RoomCount)) - 1
}

// validateName trims, then refuses empty, over-long and control-character names.
func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if !utf8.ValidString(name) {
		return "", ErrInvalidName
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > maxPropertyNameRunes {
		return "", ErrInvalidName
	}
	if hasControl(name) {
		return "", ErrInvalidName
	}
	return name, nil
}

// validateAddress accepts an absent address; a present one must survive the same checks.
func validateAddress(raw string) (string, error) {
	addr := strings.TrimSpace(raw)
	if addr == "" {
		return "", nil
	}
	if !utf8.ValidString(addr) || utf8.RuneCountInString(addr) > maxAddressRunes || hasControl(addr) {
		return "", ErrInvalidAddress
	}
	return addr, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// ParsePropertyInput validates a create payload. roomCount is required here because the room
// bitmask is derived from it once, at creation.
func ParsePropertyInput(name string, roomCount int16, address string) (PropertyInput, error) {
	cleanName, err := validateName(name)
	if err != nil {
		return PropertyInput{}, err
	}
	if roomCount < MinRoomCount || roomCount > MaxRoomCount {
		return PropertyInput{}, ErrInvalidRoomCount
	}
	cleanAddr, err := validateAddress(address)
	if err != nil {
		return PropertyInput{}, err
	}
	return PropertyInput{Name: cleanName, RoomCount: roomCount, Address: cleanAddr}, nil
}

// ParsePropertyUpdate validates an update payload. room_count is deliberately NOT updatable: the
// allowed/occupied bitmasks and every stored booking mask are indexed against it, so shrinking it
// would silently orphan rooms that already carry stays.
func ParsePropertyUpdate(name, address string, allowedRooms *[]int) (PropertyInput, error) {
	cleanName, err := validateName(name)
	if err != nil {
		return PropertyInput{}, err
	}
	cleanAddr, err := validateAddress(address)
	if err != nil {
		return PropertyInput{}, err
	}
	if allowedRooms != nil {
		seen := make(map[int]struct{}, len(*allowedRooms))
		for _, idx := range *allowedRooms {
			if idx < 0 || idx >= MaxRoomCount {
				return PropertyInput{}, ErrInvalidRooms
			}
			if _, dup := seen[idx]; dup {
				return PropertyInput{}, ErrInvalidRooms
			}
			seen[idx] = struct{}{}
		}
	}
	return PropertyInput{Name: cleanName, Address: cleanAddr, AllowedList: allowedRooms}, nil
}

// MaskForRoomCount converts AllowedList into a 64-bit bitmask bounded by roomCount.
func (p PropertyInput) MaskForRoomCount(roomCount int16) (uint64, error) {
	if p.AllowedList == nil {
		return 0, nil
	}
	var mask uint64
	for _, idx := range *p.AllowedList {
		if idx < 0 || int16(idx) >= roomCount {
			return 0, ErrInvalidRooms
		}
		mask |= uint64(1) << uint(idx)
	}
	return mask, nil
}
