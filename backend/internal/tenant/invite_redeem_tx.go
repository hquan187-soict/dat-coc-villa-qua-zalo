package tenant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidInviteHash: not a SHA-256 digest, so no query is attempted.
var ErrInvalidInviteHash = errors.New("tenant invite hash invalid")

// SetRedeemSQL opens the invite-redeem scope (migration 010, Y3): host 0 (owns nothing), the
// proven user (own memberships, X1) and the hex SHA-256 of one invite code, which is the only
// ctv_invites row the policy ctv_invites_redeem_* exposes.
const SetRedeemSQL = `SELECT set_config('app.current_host_id', '0', true), set_config('app.current_user_id', $1, true), set_config('app.invite_code_sha256', $2, true)`

// EnterHostFunc switches the running redeem txn to one host's tenant scope.
type EnterHostFunc func(ctx context.Context, hostID int64) error

// WithRedeemTx runs an invite redemption in ONE txn: fn consumes the invite (learning its host),
// calls enterHost, then writes tenant rows. Any error rolls everything back, so a failed
// membership write never burns the invite.
func WithRedeemTx(ctx context.Context, db TxBeginner, userID string, codeSHA256 []byte, fn func(ctx context.Context, tx pgx.Tx, enterHost EnterHostFunc) error) error {
	if !userIDPattern.MatchString(userID) {
		return ErrInvalidUserID
	}
	if len(codeSHA256) != sha256.Size {
		return ErrInvalidInviteHash
	}
	return withScopedTx(ctx, db, "redeem", SetRedeemSQL, []any{userID, hex.EncodeToString(codeSHA256)}, func(ctx context.Context, tx pgx.Tx) error {
		enter := func(ctx context.Context, hostID int64) error {
			if hostID <= 0 {
				return ErrInvalidHostID
			}
			if _, err := tx.Exec(ctx, SetHostSQL, strconv.FormatInt(hostID, 10)); err != nil {
				return fmt.Errorf("set rls host: %w", err)
			}
			return nil
		}
		return fn(ctx, tx, enter)
	})
}
