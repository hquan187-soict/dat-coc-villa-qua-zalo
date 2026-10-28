package tenant

import (
	"context"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"
)

// ErrInvalidUserID: the id does not match host_members.user_id, so no query is attempted.
var ErrInvalidUserID = errors.New("tenant user id invalid")

var userIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// SetUserSQL scopes a txn to one proven user and to host 0, which owns no row: the only
// readable tenant rows are that user's own host_members rows (policy host_members_self_lookup,
// migration 009). Setting the host also keeps the host policies' casts valid on reused sessions.
const SetUserSQL = `SELECT set_config('app.current_host_id', '0', true), set_config('app.current_user_id', $1, true)`

// WithUserTx is the one scope used before a host is known (Zalo login, X1). userID must come
// from a verified identity (Graph `me`), never from the request body.
func WithUserTx(ctx context.Context, db TxBeginner, userID string, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if !userIDPattern.MatchString(userID) {
		return ErrInvalidUserID
	}
	return withScopedTx(ctx, db, "user", SetUserSQL, []any{userID}, fn)
}
