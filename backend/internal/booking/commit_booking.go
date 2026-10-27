// Package booking is the authoritative double-booking guard: inside the tenant's RLS transaction
// it locks the property row (SELECT ... FOR UPDATE), reads the rooms already CONFIRMED for the
// requested nights and inserts the booking only if the room bitmasks do not overlap.
package booking

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var ErrRoomUnavailable = errors.New("requested rooms already occupied for property")

// TxBeginner aliases tenant.TxBeginner so callers keep the booking-level name.
type TxBeginner = tenant.TxBeginner

// CommitParams carries pre-encrypted guest data only; raw CCCD never reaches this layer.
type CommitParams struct {
	HostID        int64
	PropertyID    int64
	RoomMask      uint64
	GuestName     string
	IDNumberEnc   []byte
	IDNumberHMAC  []byte
	CheckIn       string
	CheckOut      string
	DepositAmount int64
}

// setHostSQL is issued by tenant.WithHostTx; kept here as the txn-sequence contract.
const setHostSQL = tenant.SetHostSQL

// FOR UPDATE on the property row = the real serialization point against double-booking.
// The lock is held to COMMIT; occupancy is then read per night (SelectBookedOverlapSQL).
const selectForUpdateSQL = `SELECT allowed_mask FROM properties WHERE id = $1 FOR UPDATE`

const insertBookingSQL = `INSERT INTO bookings (property_id, host_id, guest_name, id_number_enc, id_number_hmac, check_in, check_out, room_mask, status, deposit_amount) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'CONFIRMED', $9) RETURNING id`

// CommitBooking is the authoritative layer-2 lock: tenant.WithHostTx (BEGIN -> set RLS host) ->
// CommitBookingTx -> COMMIT. Any failure rolls back.
func CommitBooking(ctx context.Context, db TxBeginner, p CommitParams) (bookingID int64, err error) {
	err = tenant.WithHostTx(ctx, db, p.HostID, func(ctx context.Context, tx pgx.Tx) error {
		var txErr error
		bookingID, txErr = CommitBookingTx(ctx, tx, p)
		return txErr
	})
	if err != nil {
		return 0, fmt.Errorf("commit booking: %w", err)
	}
	return bookingID, nil
}

// CommitBookingTx runs inside a caller-owned host txn (already RLS-scoped via tenant.WithHostTx):
// SELECT FOR UPDATE -> rooms booked on the same nights (separate statement, fresh snapshot) ->
// bitmask check -> INSERT booking CONFIRMED.
// ErrRoomUnavailable is returned before any write, so the caller's txn stays usable.
func CommitBookingTx(ctx context.Context, tx pgx.Tx, p CommitParams) (int64, error) {
	var allowed int64
	if err := tx.QueryRow(ctx, selectForUpdateSQL, p.PropertyID).Scan(&allowed); err != nil {
		return 0, fmt.Errorf("select property for update: %w", err)
	}
	booked, err := BookedMask(ctx, tx, p.PropertyID, p.CheckIn, p.CheckOut)
	if err != nil {
		return 0, err
	}

	available := inventory.AvailableMask(inventory.Property{
		AllowedMask:  uint64(allowed),
		OccupiedMask: booked,
	})
	if p.RoomMask == 0 || p.RoomMask&available != p.RoomMask {
		return 0, ErrRoomUnavailable
	}

	var bookingID int64
	if err := tx.QueryRow(ctx, insertBookingSQL,
		p.PropertyID, p.HostID, p.GuestName, p.IDNumberEnc, p.IDNumberHMAC,
		p.CheckIn, p.CheckOut, int64(p.RoomMask), p.DepositAmount,
	).Scan(&bookingID); err != nil {
		return 0, fmt.Errorf("insert booking: %w", err)
	}
	return bookingID, nil
}
