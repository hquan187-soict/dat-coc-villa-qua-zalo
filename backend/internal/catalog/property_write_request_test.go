package catalog

import (
	"errors"
	"strings"
	"testing"
)

func TestParsePropertyInput_Valid(t *testing.T) {
	in, err := ParsePropertyInput("  Villa Sóc Sơn  ", 4, "  Thôn X, Sóc Sơn, Hà Nội ")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if in.Name != "Villa Sóc Sơn" || in.Address != "Thôn X, Sóc Sơn, Hà Nội" {
		t.Fatalf("not trimmed: %+v", in)
	}
	if in.RoomCount != 4 {
		t.Fatalf("roomCount = %d", in.RoomCount)
	}
}

// Every room is sellable at creation; the Host narrows allowed_mask later.
func TestPropertyInput_AllowedMask(t *testing.T) {
	cases := map[int16]uint64{1: 0b1, 4: 0b1111, 8: 0xFF, 63: (uint64(1) << 63) - 1, 64: ^uint64(0)}
	for rooms, want := range cases {
		got := PropertyInput{RoomCount: rooms}.AllowedMask()
		if got != want {
			t.Errorf("rooms=%d mask=%#x, want %#x", rooms, got, want)
		}
	}
}

// An absent address is legal and stays empty: the ASM export then prints a blank cell.
func TestParsePropertyInput_AddressOptional(t *testing.T) {
	for _, raw := range []string{"", "   "} {
		in, err := ParsePropertyInput("Villa", 2, raw)
		if err != nil || in.Address != "" {
			t.Fatalf("raw=%q -> %+v, %v", raw, in, err)
		}
	}
}

func TestParsePropertyInput_Rejects(t *testing.T) {
	cases := []struct {
		name      string
		in        func() (PropertyInput, error)
		wantError error
	}{
		{"tên rỗng", func() (PropertyInput, error) { return ParsePropertyInput("   ", 4, "") }, ErrInvalidName},
		{"tên quá dài", func() (PropertyInput, error) {
			return ParsePropertyInput(strings.Repeat("a", 121), 4, "")
		}, ErrInvalidName},
		{"tên có ký tự điều khiển", func() (PropertyInput, error) { return ParsePropertyInput("Villa\nX", 4, "") }, ErrInvalidName},
		{"0 phòng", func() (PropertyInput, error) { return ParsePropertyInput("Villa", 0, "") }, ErrInvalidRoomCount},
		{"65 phòng", func() (PropertyInput, error) { return ParsePropertyInput("Villa", 65, "") }, ErrInvalidRoomCount},
		{"phòng âm", func() (PropertyInput, error) { return ParsePropertyInput("Villa", -1, "") }, ErrInvalidRoomCount},
		{"địa chỉ quá dài", func() (PropertyInput, error) {
			return ParsePropertyInput("Villa", 4, strings.Repeat("đ", 301))
		}, ErrInvalidAddress},
		{"địa chỉ có ký tự điều khiển", func() (PropertyInput, error) {
			return ParsePropertyInput("Villa", 4, "Hà Nội\t\x00")
		}, ErrInvalidAddress},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := c.in(); !errors.Is(err, c.wantError) {
				t.Fatalf("err = %v, want %v", err, c.wantError)
			}
		})
	}
}

// room_count is not updatable: every stored room bitmask is indexed against it.
func TestParsePropertyUpdate_IgnoresRoomCount(t *testing.T) {
	in, err := ParsePropertyUpdate("Villa Mới", "Ba Vì", nil)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if in.RoomCount != 0 {
		t.Fatalf("update must not carry a room count: %+v", in)
	}
	dup := []int{0, 1, 1}
	if _, err := ParsePropertyUpdate("Villa Mới", "Ba Vì", &dup); !errors.Is(err, ErrInvalidRooms) {
		t.Fatalf("duplicate rooms err = %v, want ErrInvalidRooms", err)
	}
}
