package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Writes run inside tenant.WithHostTx, so host_id is the caller's and RLS re-checks it: the policy
// on properties has only USING, which Postgres also applies as the INSERT WITH CHECK. A row for
// another tenant is therefore impossible even if $1 were wrong.
//
// occupied_mask is left at its default 0: nothing is booked at creation. address is stored NULL
// when absent so the ASM export prints an empty cell instead of an empty string.
const (
	insertPropertySQL = `INSERT INTO properties (host_id, name, room_count, allowed_mask, address)
VALUES ($1, $2, $3, $4, NULLIF($5, '')) RETURNING id`

	updatePropertySQL = `UPDATE properties SET name = $1, address = NULLIF($2, '')
WHERE id = $3 RETURNING room_count, allowed_mask`

	selectPropertyRoomCountSQL = `SELECT room_count FROM properties WHERE id = $1 FOR UPDATE`

	updatePropertyWithMaskSQL = `UPDATE properties SET name = $1, address = NULLIF($2, ''), allowed_mask = $3
WHERE id = $4`
)

// CreateProperty inserts one property for the caller's tenant and returns it with its new id.
func CreateProperty(ctx context.Context, db tenant.TxBeginner, hostID int64, in PropertyInput) (Property, error) {
	out := Property{Name: in.Name, RoomCount: in.RoomCount, AllowedMask: in.AllowedMask(), Address: in.Address}
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, insertPropertySQL,
			hostID, in.Name, in.RoomCount, int64(in.AllowedMask()), in.Address).Scan(&out.ID)
	})
	if err != nil {
		return Property{}, fmt.Errorf("insert property: %w", err)
	}
	return out, nil
}

// UpdateProperty renames a property and sets its address. RLS limits the UPDATE to the caller's
// tenant, so another Host's id matches no row -> ErrPropertyNotFound (never 403-by-existence).
func UpdateProperty(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, in PropertyInput) (Property, error) {
	out := Property{ID: propertyID, Name: in.Name, Address: in.Address}
	var mask int64
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if in.AllowedList == nil {
			return tx.QueryRow(ctx, updatePropertySQL, in.Name, in.Address, propertyID).
				Scan(&out.RoomCount, &mask)
		}
		if err := tx.QueryRow(ctx, selectPropertyRoomCountSQL, propertyID).Scan(&out.RoomCount); err != nil {
			return err
		}
		nextMask, mErr := in.MaskForRoomCount(out.RoomCount)
		if mErr != nil {
			return mErr
		}
		mask = int64(nextMask)
		_, err := tx.Exec(ctx, updatePropertyWithMaskSQL, in.Name, in.Address, mask, propertyID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Property{}, ErrPropertyNotFound
	}
	if errors.Is(err, ErrInvalidRooms) {
		return Property{}, ErrInvalidRooms
	}
	if err != nil {
		return Property{}, fmt.Errorf("update property: %w", err)
	}
	out.AllowedMask = uint64(mask)
	return out, nil
}
