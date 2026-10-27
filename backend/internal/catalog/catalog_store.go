// Package catalog serves the tenant's properties: the list and per-night availability (booked /
// held / free) for the CTV calendar and the Host admin, plus the Host-only create and update of a
// property (name, address; the room count is fixed at creation).
package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var ErrPropertyNotFound = errors.New("property not found for host")

const maxProperties = 200

// All reads run under RLS: other Hosts' rows are invisible, so no host_id filter in SQL.
const (
	selectPropertiesSQL      = `SELECT id, name, room_count, allowed_mask, COALESCE(address, '') FROM properties ORDER BY id LIMIT $1`
	selectPropertyAllowedSQL = `SELECT allowed_mask FROM properties WHERE id = $1`
	// Ranges overlapping [$2, $3): bookings that are CONFIRMED, holds that are ACTIVE and still
	// inside their hard TTL ($4 = now). Expired holds free their rooms without a reaper.
	selectBookedRangesSQL = `SELECT to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), room_mask FROM bookings WHERE property_id = $1 AND status = 'CONFIRMED' AND check_in < $3::date AND check_out > $2::date`
	selectHeldRangesSQL   = `SELECT to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), room_mask FROM hold_locks WHERE property_id = $1 AND status = 'ACTIVE' AND hard_expires_at > $4 AND check_in < $3::date AND check_out > $2::date`
)

// Property is one sellable villa; AllowedMask = rooms the Host sells. Address is the stay's own
// address (ASM column 11, "Địa chỉ hiện tại"); empty when the Host has not set it.
type Property struct {
	ID          int64
	Name        string
	RoomCount   int16
	AllowedMask uint64
	Address     string
}

// stayRange is a [CheckIn, CheckOut) night range with its rooms.
type stayRange struct {
	CheckIn, CheckOut string
	Mask              uint64
}

func ListProperties(ctx context.Context, db tenant.TxBeginner, hostID int64) ([]Property, error) {
	var out []Property
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectPropertiesSQL, maxProperties)
		if err != nil {
			return fmt.Errorf("select properties: %w", err)
		}
		var p Property
		var mask int64
		_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.Name, &p.RoomCount, &mask, &p.Address}, func() error {
			p.AllowedMask = uint64(mask)
			out = append(out, p)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list properties: %w", err)
	}
	return out, nil
}

// pgOccupancy is what Postgres knows about [from, to): sellable rooms, bookings, live holds.
type pgOccupancy struct {
	allowed        uint64
	booked, holdPG []stayRange
}

func loadOccupancy(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, from, to string, now time.Time) (pgOccupancy, error) {
	var o pgOccupancy
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var allowed int64
		err := tx.QueryRow(ctx, selectPropertyAllowedSQL, propertyID).Scan(&allowed)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPropertyNotFound
		}
		if err != nil {
			return fmt.Errorf("select property: %w", err)
		}
		o.allowed = uint64(allowed)
		if o.booked, err = queryRanges(ctx, tx, selectBookedRangesSQL, propertyID, from, to); err != nil {
			return err
		}
		o.holdPG, err = queryRanges(ctx, tx, selectHeldRangesSQL, propertyID, from, to, now)
		return err
	})
	return o, err
}

func queryRanges(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]stayRange, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("select ranges: %w", err)
	}
	var out []stayRange
	var r stayRange
	var mask int64
	_, err = pgx.ForEachRow(rows, []any{&r.CheckIn, &r.CheckOut, &mask}, func() error {
		r.Mask = uint64(mask)
		out = append(out, r)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan ranges: %w", err)
	}
	return out, nil
}
