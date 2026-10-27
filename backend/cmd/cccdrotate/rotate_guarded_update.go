package main

import (
	"context"
	"errors"
	"fmt"
)

// Both ciphertexts move in ONE UPDATE: if the profile were left behind, retiring the old key would
// make it unreadable. Each UPDATE is a compare-and-swap on the ciphertexts the rotator READ (the
// last two parameters). The api keeps serving while a rotation runs, so a check-in can rewrite a
// booking between the batch SELECT and this UPDATE; without the guard the rotator would write the
// re-encrypted OLD guest back over the new one. IS NOT DISTINCT FROM makes a NULL profile compare
// equal to NULL.
const (
	updateEncSQL = `UPDATE bookings SET id_number_enc = $1, guest_profile_enc = $2
WHERE id = $3 AND id_number_enc = $4 AND guest_profile_enc IS NOT DISTINCT FROM $5`
	updateEncHMACSQL = `UPDATE bookings SET id_number_enc = $1, guest_profile_enc = $2,
  id_number_hmac = $3
WHERE id = $4 AND id_number_enc = $5 AND guest_profile_enc IS NOT DISTINCT FROM $6`
)

// outcome is what happened to one booking.
type outcome int

const (
	skipped    outcome = iota // both ciphertexts already on the next version
	rotated                   // re-written under the next key
	conflicted                // changed (or deleted) since it was read: nothing written
)

// write runs one guarded UPDATE. Zero rows is not an error: the guard refused a stale write, the
// booking keeps whatever the concurrent writer stored, and the next run picks it up.
func (r *Rotator) write(ctx context.Context, sql string, args ...any) (outcome, error) {
	tag, err := r.db.Exec(ctx, sql, args...)
	if err != nil {
		return skipped, fmt.Errorf("update booking: %w", err)
	}
	switch tag.RowsAffected() {
	case 1:
		return rotated, nil
	case 0:
		return conflicted, nil
	default:
		return skipped, errors.New("update booking: more than 1 row")
	}
}
