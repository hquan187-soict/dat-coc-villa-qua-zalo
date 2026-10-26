package checkin

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// ErrBookingNotFound covers both "no such booking" and "booking of another host" (hidden by RLS).
var ErrBookingNotFound = errors.New("booking not found for host")

// GuestIdentity carries only encrypted CCCD material; plaintext never reaches the store.
type GuestIdentity struct {
	FullName     string
	IDNumberEnc  []byte
	IDNumberHMAC []byte
}

// Store persists the guest identity on a booking of the given host.
type Store interface {
	SaveGuestIdentity(ctx context.Context, hostID, bookingID int64, g GuestIdentity) error
}

// RLS restricts the UPDATE to the tenant's rows; no host_id filter is needed in SQL.
const updateGuestIdentitySQL = `UPDATE bookings SET guest_name = $1, id_number_enc = $2, id_number_hmac = $3 WHERE id = $4`

// PGStore writes through tenant.WithHostTx so the update is always tenant-scoped.
type PGStore struct {
	DB tenant.TxBeginner
}

func (s *PGStore) SaveGuestIdentity(ctx context.Context, hostID, bookingID int64, g GuestIdentity) error {
	err := tenant.WithHostTx(ctx, s.DB, hostID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, updateGuestIdentitySQL, g.FullName, g.IDNumberEnc, g.IDNumberHMAC, bookingID)
		if err != nil {
			return fmt.Errorf("update guest identity: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrBookingNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save guest identity: %w", err)
	}
	return nil
}
