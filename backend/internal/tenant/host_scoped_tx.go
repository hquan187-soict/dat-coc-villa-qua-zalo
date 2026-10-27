// Package tenant scopes every business query to one host via Postgres RLS.
// Business code receives a pgx.Tx only through WithHostTx, never the raw pool,
// so no tenant-bound query can run before app.current_host_id is set.
package tenant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrInvalidHostID = errors.New("tenant host id must be positive")

// TxBeginner is the subset of pgxpool.Pool needed to open a transaction (mockable).
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// SetHostSQL sets the RLS tenant txn-locally (is_local=true = SET LOCAL semantics):
// the value dies with the txn, so it never leaks to the next pool borrower.
// set_config is used because SET LOCAL cannot bind parameters.
const SetHostSQL = `SELECT set_config('app.current_host_id', $1, true)`

// WithHostTx runs fn inside BEGIN -> set tenant -> fn -> COMMIT. Any error or panic
// rolls back; the original error is kept and rollback failures are joined, not dropped.
func WithHostTx(ctx context.Context, db TxBeginner, hostID int64, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if hostID <= 0 {
		return ErrInvalidHostID
	}
	return withScopedTx(ctx, db, "host", SetHostSQL, []any{strconv.FormatInt(hostID, 10)}, fn)
}

// withScopedTx = BEGIN -> setSQL(args) -> fn -> COMMIT, shared by the host, user and redeem scopes.
func withScopedTx(ctx context.Context, db TxBeginner, scope, setSQL string, args []any, fn func(ctx context.Context, tx pgx.Tx) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin %s txn: %w", scope, err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
		}
	}()
	if _, err = tx.Exec(ctx, setSQL, args...); err != nil {
		return fmt.Errorf("set rls %s: %w", scope, err)
	}
	if err = fn(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit %s txn: %w", scope, err)
	}
	committed = true
	return nil
}
