package inventory

import (
	"reflect"
	"testing"
)

// JSON clients get index arrays, never a uint64 (JS loses precision above 2^53).
func TestRoomIndexes(t *testing.T) {
	cases := map[uint64][]int{
		0:       {},
		0b1:     {0},
		0b1010:  {1, 3},
		1 << 63: {63},
	}
	for mask, want := range cases {
		if got := RoomIndexes(mask); !reflect.DeepEqual(got, want) || got == nil {
			t.Errorf("RoomIndexes(%b) = %#v, want %#v (non-nil)", mask, got, want)
		}
	}
}
