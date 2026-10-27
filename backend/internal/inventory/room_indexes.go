package inventory

import "math/bits"

// RoomIndexes lists the set bits of mask in ascending order (never nil: JSON "[]", not "null").
// APIs send rooms as index arrays because JS numbers lose precision above 2^53.
func RoomIndexes(mask uint64) []int {
	out := make([]int, 0, bits.OnesCount64(mask))
	for mask != 0 {
		i := bits.TrailingZeros64(mask)
		out = append(out, i)
		mask &^= 1 << uint(i)
	}
	return out
}
