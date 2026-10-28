package payment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var (
	ErrHoldNotFound          = errors.New("hold not found for host")
	ErrHoldNotPayable        = errors.New("hold is not awaiting payment")
	ErrNoVerifiedBankAccount = errors.New("host has no matching verified bank account")
)

// Both reads run under RLS: another Host's hold or account is simply invisible.
const selectPayableHoldSQL = `SELECT payment_ref, status, required_amount, received_amount, soft_expires_at, hard_expires_at FROM hold_locks WHERE id = $1`

// CTV callers: same columns, restricted to holds they created ($2 = JWT sub). Another CTV's
// hold reads as not found, exactly like another Host's.
const selectPayableOwnHoldSQL = `SELECT payment_ref, status, required_amount, received_amount, soft_expires_at, hard_expires_at FROM hold_locks WHERE id = $1 AND created_by = $2`

// $1 = 0 -> most recently verified account; otherwise that account, and only if verified.
const selectVerifiedBankAccountSQL = `SELECT bank_bin, account_no FROM host_bank_accounts WHERE verified_at IS NOT NULL AND revoked_at IS NULL AND ($1::BIGINT = 0 OR id = $1) ORDER BY verified_at DESC, id DESC LIMIT 1`

// HoldPaymentQR is the VietQR for what is still owed on a hold (full deposit or remainder).
type HoldPaymentQR struct {
	HoldID        int64
	PaymentRef    string
	Amount        int64
	TotalAmount   int64 // quoted stay total; 0 where the caller does not report it
	QR            string
	SoftExpiresAt time.Time // UI countdown end = last moment a QR is issued
	HardExpiresAt time.Time
}

// BuildHoldPaymentQR reads the hold + a VERIFIED Host account inside tenant.WithHostTx and
// renders a VietQR for required - received. No QR after soft TTL (15'): the 3' hard-TTL grace
// only absorbs late bank webhooks, a transfer started then would be LATE_PAYMENT.
// Account data never comes from the caller (non-custodial, Decree 52/2024):
// bankAccountID only selects among the Host's verified rows. owner != "" (CTV caller) limits
// the hold to one that owner created.
func BuildHoldPaymentQR(ctx context.Context, db tenant.TxBeginner, hostID, holdID, bankAccountID int64, owner string, now time.Time) (HoldPaymentQR, error) {
	out := HoldPaymentQR{HoldID: holdID}
	sql, args := selectPayableHoldSQL, []any{holdID}
	if owner != "" {
		sql, args = selectPayableOwnHoldSQL, []any{holdID, owner}
	}
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		var required, received int64
		err := tx.QueryRow(ctx, sql, args...).
			Scan(&out.PaymentRef, &status, &required, &received, &out.SoftExpiresAt, &out.HardExpiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrHoldNotFound
		}
		if err != nil {
			return fmt.Errorf("select hold: %w", err)
		}
		out.Amount = required - received
		if status != holdStatusActive || !now.Before(out.SoftExpiresAt) || out.Amount <= 0 {
			return ErrHoldNotPayable
		}

		p, err := selectVerifiedAccount(ctx, tx, bankAccountID)
		if err != nil {
			return err
		}
		p.Amount, p.Ref = out.Amount, out.PaymentRef
		if out.QR, err = BuildVietQR(p); err != nil {
			return fmt.Errorf("build vietqr: %w", err)
		}
		return nil
	})
	if err != nil {
		return HoldPaymentQR{}, err
	}
	return out, nil
}

// selectVerifiedAccount returns the Host's chosen (or latest) VERIFIED account as QR params
// without amount/ref. Must run inside the Host's RLS txn.
func selectVerifiedAccount(ctx context.Context, tx pgx.Tx, bankAccountID int64) (VietQRParams, error) {
	var p VietQRParams
	err := tx.QueryRow(ctx, selectVerifiedBankAccountSQL, bankAccountID).Scan(&p.BankBIN, &p.AccountNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return VietQRParams{}, ErrNoVerifiedBankAccount
	}
	if err != nil {
		return VietQRParams{}, fmt.Errorf("select verified bank account: %w", err)
	}
	return p, nil
}
