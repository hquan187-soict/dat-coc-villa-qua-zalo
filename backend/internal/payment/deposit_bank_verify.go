package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/bankaccount"
)

// One statement: the pending code must belong to the very account that received the money,
// still be valid at the SIGNED transaction time, and the account must not be revoked. RLS
// limits rows to the channel's Host, so a code sent through another Host's channel matches
// nothing. Success clears the code (single use).
const verifyBankAccountSQL = `UPDATE host_bank_accounts SET verified_at = now(), verify_code_sha256 = NULL, verify_expires_at = NULL
WHERE verify_code_sha256 = $1 AND account_no = $2 AND verify_expires_at > $3 AND verified_at IS NULL AND revoked_at IS NULL RETURNING id`

// applyBankVerify handles a transfer whose content carries a VF code. The
// money is the Host's own (non-custodial): nothing is refunded or booked.
// Assumption pending PayOS API verification: PayOS reports direct transfers with the real account number.
func applyBankVerify(ctx context.Context, tx pgx.Tx, d PayOSDeposit, code string, out *DepositOutcome) error {
	out.Status = StatusVerifyRejected
	acct := strings.ToUpper(strings.TrimSpace(d.AccountNumber))
	if d.Amount < bankaccount.VerifyAmount || acct == "" {
		return nil
	}
	var id int64
	err := tx.QueryRow(ctx, verifyBankAccountSQL, bankaccount.VerifyCodeHash(code), acct, d.TransactionAt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("verify bank account: %w", err)
	}
	out.Status = StatusBankVerified
	return nil
}
