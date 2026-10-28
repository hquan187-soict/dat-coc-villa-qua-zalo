package payment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Derived hold states for UIs. Stored status never becomes EXPIRED on its own (no reaper),
// so expiry is computed from hard_expires_at at read time.
const (
	HoldStateActive      = "ACTIVE"
	HoldStateConfirmed   = "CONFIRMED"
	HoldStateLatePayment = "LATE_PAYMENT"
	HoldStateExpired     = "EXPIRED"
	HoldStateCancelled   = "CANCELLED"
)

// RLS limits the read to the tenant; created_by ownership is enforced in Go (CTV -> own only).
const selectHoldStatusSQL = `SELECT property_id, room_mask, to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), payment_ref, status, COALESCE(payment_flag, ''), required_amount, received_amount, total_amount, soft_expires_at, hard_expires_at, booking_id, COALESCE(created_by, '') FROM hold_locks WHERE id = $1`

// HoldStatus is one hold as the CTV/Host UI polls it. No guest name, no account data.
type HoldStatus struct {
	HoldID, PropertyID           int64
	RoomMask                     uint64
	CheckIn, CheckOut            string
	PaymentRef                   string
	State, Flag                  string
	Required, Received, Total    int64
	SoftExpiresAt, HardExpiresAt time.Time
	BookingID                    *int64
	Payable                      bool
}

// DeriveHoldStatus maps stored status + flag + time to the UI state. owed = required - received.
// Order: CONFIRMED (even if OVERPAID) > LATE_PAYMENT > EXPIRED (hard TTL passed) > ACTIVE.
// payable = a QR may still be issued: ACTIVE, before soft TTL, something owed.
func DeriveHoldStatus(status, flag string, soft, hard time.Time, owed int64, now time.Time) (string, bool) {
	switch {
	case status == holdStatusConfirmed:
		return HoldStateConfirmed, false
	case status == holdStatusCancelled && flag != FlagLatePayment:
		return HoldStateCancelled, false
	case flag == FlagLatePayment:
		return HoldStateLatePayment, false
	case flag == FlagRoomUnavailable || status != holdStatusActive || !now.Before(hard):
		return HoldStateExpired, false
	default:
		return HoldStateActive, now.Before(soft) && owed > 0
	}
}

// GetHoldStatus reads one hold as c. A CTV asking for another user's hold gets ErrHoldNotFound,
// the same answer as a hold of another Host (no existence oracle).
func GetHoldStatus(ctx context.Context, db tenant.TxBeginner, c tenant.Caller, holdID int64, now time.Time) (HoldStatus, error) {
	h := HoldStatus{HoldID: holdID}
	var status, createdBy string
	var mask int64
	err := tenant.WithHostTx(ctx, db, c.HostID, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectHoldStatusSQL, holdID).Scan(&h.PropertyID, &mask, &h.CheckIn, &h.CheckOut,
			&h.PaymentRef, &status, &h.Flag, &h.Required, &h.Received, &h.Total, &h.SoftExpiresAt, &h.HardExpiresAt,
			&h.BookingID, &createdBy)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return HoldStatus{}, ErrHoldNotFound
	}
	if err != nil {
		return HoldStatus{}, fmt.Errorf("select hold status: %w", err)
	}
	if !c.Is(tenant.RoleHost) && createdBy != c.Subject {
		return HoldStatus{}, ErrHoldNotFound
	}
	h.RoomMask = uint64(mask)
	h.State, h.Payable = DeriveHoldStatus(status, h.Flag, h.SoftExpiresAt, h.HardExpiresAt, h.Required-h.Received, now)
	return h, nil
}
