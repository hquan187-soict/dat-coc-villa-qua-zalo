// Package payment is the non-custodial deposit flow (NĐ 52/2024): it creates holds with a
// server-side deposit quote, builds the VietQR that pays the Host's own bank account directly, and
// applies signed PayOS webhooks idempotently (full deposit -> booking, partial -> remainder QR).
// The platform never holds the money; it only reads the bank's signed notification.
package payment

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const payOSProvider = "payos"

// Outcome statuses (also stored in webhook_events.status). All are answered 200: the event is
// recorded, so a provider retry would only hit dedupe.
const (
	StatusDuplicate       = "DUPLICATE"
	StatusRefNotFound     = "REF_NOT_FOUND"
	StatusConfirmed       = "DEPOSIT_CONFIRMED"
	StatusPartial         = "PARTIAL_DEPOSIT_HOLD"
	StatusLatePayment     = "LATE_PAYMENT"
	StatusOverpaid        = "OVERPAID"
	StatusRoomUnavailable = "ROOM_UNAVAILABLE"
	StatusAccountMismatch = "ACCOUNT_MISMATCH"
	StatusBankVerified    = "BANK_VERIFIED"
	StatusVerifyRejected  = "VERIFY_REJECTED"
)

// hold_locks.payment_flag values: Host settles these by hand (non-custodial: no auto-refund).
const (
	FlagLatePayment     = "LATE_PAYMENT"
	FlagOverpaid        = "OVERPAID"
	FlagRoomUnavailable = "ROOM_UNAVAILABLE"
)

const markWebhookEventSQL = `UPDATE webhook_events SET status = $2, processed_at = NOW() WHERE event_id = $1`

// HoldRelease identifies the Redis hold to drop once the booking is committed.
type HoldRelease struct {
	PropertyID     int64
	RoomMask       uint64
	Nights         []string
	IdempotencyKey string
}

type DepositOutcome struct {
	EventID   string
	Status    string
	Flag      string
	HoldID    int64
	BookingID int64
	Received  int64
	Required  int64
	Remainder int64
	Release   *HoldRelease // non-nil only after DEPOSIT_CONFIRMED
}

// ProcessPayOSDeposit runs in ONE host txn: dedupe insert -> hold FOR UPDATE -> received +=
// amount -> confirm/flag -> mark event. Infra errors roll back everything, the dedupe row
// included, so the provider's retry is processed instead of silently swallowed.
func ProcessPayOSDeposit(ctx context.Context, db tenant.TxBeginner, hostID int64, d PayOSDeposit, rawBody []byte) (DepositOutcome, error) {
	// Host in the key: bank references are only unique per bank, not across Hosts.
	eventID := payOSProvider + ":" + strconv.FormatInt(hostID, 10) + ":" + d.Reference
	var out DepositOutcome
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		out = DepositOutcome{EventID: eventID}
		if err := RecordWebhookEvent(ctx, tx, payOSProvider, eventID, rawBody); err != nil {
			if errors.Is(err, ErrDuplicateWebhook) {
				out.Status = StatusDuplicate
				return nil
			}
			return err
		}
		if err := applyDeposit(ctx, tx, hostID, d, &out); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, markWebhookEventSQL, eventID, out.Status); err != nil {
			return fmt.Errorf("mark webhook event: %w", err)
		}
		return nil
	})
	if err != nil {
		return DepositOutcome{EventID: eventID}, fmt.Errorf("process payos deposit: %w", err)
	}
	return out, nil
}
