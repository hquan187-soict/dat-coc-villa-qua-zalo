package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/bankaccount"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/booking"
)

const (
	holdStatusActive    = "ACTIVE"
	holdStatusConfirmed = "CONFIRMED"
	holdStatusCancelled = "CANCELLED"
	holdDateLayout      = "2006-01-02"
	holdNightLayout     = "20060102" // holdlock Redis key night format
)

// RLS on hold_locks: a ref owned by another Host is simply not found.
const selectHoldByRefSQL = `SELECT id, property_id, room_mask, to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), guest_name, hard_expires_at, status, required_amount, received_amount, idempotency_key FROM hold_locks WHERE payment_ref = $1 FOR UPDATE`

// Non-custodial guard: the credited bank account must be an active,
// verified account of this Host before any money is applied to the hold.
const checkVerifiedBankAccountSQL = `SELECT 1 FROM host_bank_accounts WHERE account_no = $1 AND verified_at IS NOT NULL AND revoked_at IS NULL LIMIT 1`

// Atomic accumulate: partial transfers add up under the row lock.
const addReceivedAmountSQL = `UPDATE hold_locks SET received_amount = received_amount + $1 WHERE id = $2 RETURNING received_amount`

const flagHoldSQL = `UPDATE hold_locks SET payment_flag = $2 WHERE id = $1`

const confirmHoldSQL = `UPDATE hold_locks SET status = 'CONFIRMED', booking_id = $2, payment_flag = NULLIF($3, '') WHERE id = $1`

type depositHold struct {
	id, propertyID, roomMask int64
	checkIn, checkOut, guest string
	hardExpiresAt            time.Time
	status                   string
	required, received       int64
	idempotencyKey           string
}

// applyDeposit: a VF code means STK verification (deposit_bank_verify.go). Otherwise it
// records the money first (it is a fact either way), then decides:
// already confirmed -> OVERPAID; after hard TTL -> LATE_PAYMENT (never auto-confirm);
// short -> PARTIAL; enough -> CommitBookingTx in the same txn.
func applyDeposit(ctx context.Context, tx pgx.Tx, hostID int64, d PayOSDeposit, out *DepositOutcome) error {
	if code, ok := bankaccount.FindVerifyCode(d.Description); ok {
		return applyBankVerify(ctx, tx, d, code, out)
	}
	ref, ok := FindPaymentRef(d.Description)
	if !ok {
		out.Status = StatusRefNotFound
		return nil
	}
	var h depositHold
	err := tx.QueryRow(ctx, selectHoldByRefSQL, ref).Scan(&h.id, &h.propertyID, &h.roomMask, &h.checkIn,
		&h.checkOut, &h.guest, &h.hardExpiresAt, &h.status, &h.required, &h.received, &h.idempotencyKey)
	if errors.Is(err, pgx.ErrNoRows) {
		out.Status = StatusRefNotFound
		return nil
	}
	if err != nil {
		return fmt.Errorf("select hold for update: %w", err)
	}
	acct := strings.ToUpper(strings.TrimSpace(d.AccountNumber))
	if acct == "" {
		out.Status = StatusAccountMismatch
		return nil
	}
	var verifiedOne int
	switch vErr := tx.QueryRow(ctx, checkVerifiedBankAccountSQL, acct).Scan(&verifiedOne); {
	case errors.Is(vErr, pgx.ErrNoRows):
		out.Status = StatusAccountMismatch
		return nil
	case vErr != nil:
		return fmt.Errorf("verify destination account: %w", vErr)
	}
	out.HoldID, out.Required = h.id, h.required
	if err := tx.QueryRow(ctx, addReceivedAmountSQL, d.Amount, h.id).Scan(&out.Received); err != nil {
		return fmt.Errorf("add received amount: %w", err)
	}

	switch {
	case h.status == holdStatusConfirmed:
		return flagHold(ctx, tx, h.id, FlagOverpaid, StatusOverpaid, out)
	case h.status != holdStatusActive || d.TransactionAt.After(h.hardExpiresAt):
		return flagHold(ctx, tx, h.id, FlagLatePayment, StatusLatePayment, out)
	}

	res, err := ProcessDeposit(ctx, out.Received, h.required)
	if errors.Is(err, ErrPartialDeposit) {
		out.Status, out.Remainder = StatusPartial, res.Remainder
		return nil
	}
	if err != nil {
		return fmt.Errorf("process deposit: %w", err)
	}
	return confirmHold(ctx, tx, hostID, h, out)
}

func confirmHold(ctx context.Context, tx pgx.Tx, hostID int64, h depositHold, out *DepositOutcome) error {
	nights, err := holdNights(h.checkIn, h.checkOut)
	if err != nil {
		return err
	}
	bookingID, err := booking.CommitBookingTx(ctx, tx, booking.CommitParams{
		HostID: hostID, PropertyID: h.propertyID, RoomMask: uint64(h.roomMask), GuestName: h.guest,
		CheckIn: h.checkIn, CheckOut: h.checkOut, DepositAmount: out.Received,
	})
	if errors.Is(err, booking.ErrRoomUnavailable) {
		return flagHold(ctx, tx, h.id, FlagRoomUnavailable, StatusRoomUnavailable, out)
	}
	if err != nil {
		return err
	}
	if out.Received > h.required {
		out.Flag = FlagOverpaid
	}
	if _, err := tx.Exec(ctx, confirmHoldSQL, h.id, bookingID, out.Flag); err != nil {
		return fmt.Errorf("confirm hold: %w", err)
	}
	out.Status, out.BookingID = StatusConfirmed, bookingID
	out.Release = &HoldRelease{PropertyID: h.propertyID, RoomMask: uint64(h.roomMask), Nights: nights, IdempotencyKey: h.idempotencyKey}
	return nil
}

func flagHold(ctx context.Context, tx pgx.Tx, holdID int64, flag, status string, out *DepositOutcome) error {
	if _, err := tx.Exec(ctx, flagHoldSQL, holdID, flag); err != nil {
		return fmt.Errorf("flag hold: %w", err)
	}
	out.Status, out.Flag = status, flag
	return nil
}

// holdNights lists each night in [checkIn, checkOut) in holdlock's key format.
func holdNights(checkIn, checkOut string) ([]string, error) {
	in, errIn := time.Parse(holdDateLayout, checkIn)
	end, errOut := time.Parse(holdDateLayout, checkOut)
	if err := errors.Join(errIn, errOut); err != nil {
		return nil, fmt.Errorf("hold dates: %w", err)
	}
	var nights []string
	for d := in; d.Before(end); d = d.AddDate(0, 0, 1) {
		nights = append(nights, d.Format(holdNightLayout))
	}
	if len(nights) == 0 {
		return nil, errors.New("hold dates: check_out must be after check_in")
	}
	return nights, nil
}
