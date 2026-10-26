package booking

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/inventory"
)

var ErrRoomUnavailable = errors.New("requested rooms already occupied for property")

// TxBeginner is the subset of pgxpool.Pool needed to open a transaction (mockable).
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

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

// set_config (parameterized) sets the RLS tenant for the txn; SET LOCAL cannot bind params.
const setHostSQL = `SELECT set_config('app.current_host_id', $1, true)`

// FOR UPDATE on the property row = the real serialization point against double-booking (§7).
const selectForUpdateSQL = `SELECT allowed_mask, occupied_mask FROM properties WHERE id = $1 FOR UPDATE`

const updateOccupiedSQL = `UPDATE properties SET occupied_mask = $1 WHERE id = $2`

const insertBookingSQL = `INSERT INTO bookings (property_id, host_id, guest_name, id_number_enc, id_number_hmac, check_in, check_out, room_mask, status, deposit_amount) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'CONFIRMED', $9) RETURNING id`

// CommitBooking is the authoritative layer-2 lock: BEGIN -> set RLS host -> SELECT FOR UPDATE ->
// bitmask check -> UPDATE occupied -> INSERT booking CONFIRMED -> COMMIT. Any failure rolls back.
func CommitBooking(ctx context.Context, db TxBeginner, p CommitParams) (bookingID int64, err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin booking txn: %w", err)
	}
	defer func() {
		if err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
			}
		}
	}()

	if _, err = tx.Exec(ctx, setHostSQL, strconv.FormatInt(p.HostID, 10)); err != nil {
		return 0, fmt.Errorf("set rls host: %w", err)
	}

	var allowed, occupied int64
	if err = tx.QueryRow(ctx, selectForUpdateSQL, p.PropertyID).Scan(&allowed, &occupied); err != nil {
		return 0, fmt.Errorf("select property for update: %w", err)
	}

	available := inventory.AvailableMask(inventory.Property{
		AllowedMask:  uint64(allowed),
		OccupiedMask: uint64(occupied),
	})
	if p.RoomMask == 0 || p.RoomMask&available != p.RoomMask {
		err = ErrRoomUnavailable
		return 0, err
	}

	newOccupied := uint64(occupied) | p.RoomMask
	if _, err = tx.Exec(ctx, updateOccupiedSQL, int64(newOccupied), p.PropertyID); err != nil {
		return 0, fmt.Errorf("update occupied mask: %w", err)
	}

	if err = tx.QueryRow(ctx, insertBookingSQL,
		p.PropertyID, p.HostID, p.GuestName, p.IDNumberEnc, p.IDNumberHMAC,
		p.CheckIn, p.CheckOut, int64(p.RoomMask), p.DepositAmount,
	).Scan(&bookingID); err != nil {
		return 0, fmt.Errorf("insert booking: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit booking txn: %w", err)
	}
	return bookingID, nil
}
