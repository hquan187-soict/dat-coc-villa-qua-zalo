// Package guest finds returning guests by CCCD blind index (HMAC), never by decrypting rows.
package guest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// HMACSize = length of id_number_hmac (HMAC-SHA256).
const HMACSize = sha256.Size

var ErrInvalidIDHMAC = errors.New("id number hmac must be 32 bytes")

// Served by idx_bookings_host_id_number_hmac; RLS adds the host_id predicate.
const selectBookingIDsByHMACSQL = `SELECT id FROM bookings WHERE id_number_hmac = $1 ORDER BY id`

// FindBookingIDsByIDHMAC returns the current tenant's bookings for a guest blind index.
// tx must come from tenant.WithHostTx so RLS scopes the lookup to one host.
func FindBookingIDsByIDHMAC(ctx context.Context, tx pgx.Tx, idHMAC []byte) ([]int64, error) {
	if len(idHMAC) != HMACSize {
		return nil, ErrInvalidIDHMAC
	}
	rows, err := tx.Query(ctx, selectBookingIDsByHMACSQL, idHMAC)
	if err != nil {
		return nil, fmt.Errorf("query bookings by id hmac: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("collect bookings by id hmac: %w", err)
	}
	return ids, nil
}
