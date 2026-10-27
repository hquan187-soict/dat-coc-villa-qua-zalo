package checkin

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// ErrBookingNotFound covers both "no such booking" and "booking of another host" (hidden by RLS).
var (
	ErrBookingNotFound   = errors.New("booking not found for host")
	ErrAlreadyCheckedIn  = errors.New("booking already checked in")
	ErrCheckinNotAllowed = errors.New("booking not in check-in window")
)

// GuestIdentity carries only encrypted CCCD material; plaintext never reaches the store.
// CheckedInBy is the acting user's JWT sub; AllowOverwrite lets a Host re-record over an
// existing check-in (a CTV cannot).
type GuestIdentity struct {
	FullName       string
	IDNumberEnc    []byte
	IDNumberHMAC   []byte
	ProfileEnc     []byte // sealed GuestProfile for the ASM columns; nil when no QR profile came in
	CheckedInBy    string
	AllowOverwrite bool
}

// Store persists the guest identity on a booking of the given host.
type Store interface {
	SaveGuestIdentity(ctx context.Context, hostID, bookingID int64, g GuestIdentity) error
}

// RLS restricts both statements to the tenant's rows; no host_id filter is needed in SQL.
// The window probe locks the row, reads whether the stay is checkable today (status CONFIRMED and
// today within [check_in-1, check_out) in Vietnam time) and whether it was already checked in.
const (
	selectBookingForCheckinSQL = `SELECT status = 'CONFIRMED'
    AND check_in - interval '1 day' <= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
    AND (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date < check_out,
  checked_in_at IS NOT NULL
  FROM bookings WHERE id = $1 FOR UPDATE`
	updateGuestIdentitySQL = `UPDATE bookings SET guest_name = $1, id_number_enc = $2, id_number_hmac = $3,
  guest_profile_enc = $4, checked_in_at = now(), checked_in_by = $5 WHERE id = $6`
)

// PGStore writes through tenant.WithHostTx so the update is always tenant-scoped.
type PGStore struct {
	DB tenant.TxBeginner
}

func (s *PGStore) SaveGuestIdentity(ctx context.Context, hostID, bookingID int64, g GuestIdentity) error {
	err := tenant.WithHostTx(ctx, s.DB, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var inWindow, alreadyCheckedIn bool
		err := tx.QueryRow(ctx, selectBookingForCheckinSQL, bookingID).Scan(&inWindow, &alreadyCheckedIn)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBookingNotFound
		}
		if err != nil {
			return fmt.Errorf("select booking for checkin: %w", err)
		}
		if !inWindow {
			return ErrCheckinNotAllowed
		}
		if alreadyCheckedIn && !g.AllowOverwrite {
			return ErrAlreadyCheckedIn
		}
		if _, err := tx.Exec(ctx, updateGuestIdentitySQL, g.FullName, g.IDNumberEnc, g.IDNumberHMAC,
			g.ProfileEnc, g.CheckedInBy, bookingID); err != nil {
			return fmt.Errorf("update guest identity: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save guest identity: %w", err)
	}
	return nil
}
