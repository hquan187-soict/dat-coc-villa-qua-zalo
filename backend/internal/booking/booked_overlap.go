package booking

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SelectBookedOverlapSQL = rooms of CONFIRMED bookings sharing at least one night with
// [$2, $3) (half-open: a stay checking out on $2 does not overlap). properties.occupied_mask
// is date-less and no longer consulted (W0): occupancy is always per night range.
// Callers that decide a booking must run it as its own statement AFTER the property row lock,
// so READ COMMITTED gives it a snapshot that includes the previous lock holder's commit.
const SelectBookedOverlapSQL = `SELECT COALESCE(bit_or(room_mask), 0) FROM bookings WHERE property_id = $1 AND status = 'CONFIRMED' AND check_in < $3::date AND check_out > $2::date`

// RowQuerier is the subset of pgx.Tx used for single-row reads.
type RowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// BookedMask returns the rooms already booked on any night of [checkIn, checkOut).
func BookedMask(ctx context.Context, q RowQuerier, propertyID int64, checkIn, checkOut string) (uint64, error) {
	var booked int64
	if err := q.QueryRow(ctx, SelectBookedOverlapSQL, propertyID, checkIn, checkOut).Scan(&booked); err != nil {
		return 0, fmt.Errorf("select booked rooms: %w", err)
	}
	return uint64(booked), nil
}
