package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	selectHostIDsSQL     = `SELECT id FROM hosts`
	selectActiveHoldsSQL = `SELECT property_id, room_mask, to_char(check_in, 'YYYY-MM-DD'), to_char(check_out, 'YYYY-MM-DD'), hard_expires_at, idempotency_key FROM hold_locks WHERE status = 'ACTIVE' AND hard_expires_at > now()`
)

type activeHoldRow struct {
	propertyID int64
	roomMask   int64
	checkIn    string
	checkOut   string
	hardExp    time.Time
	idemKey    string
}

// recoverActiveHolds re-hydrates unexpired Postgres ACTIVE holds into Redis on startup so a Redis
// flush or container restart never exposes held rooms to double-holds.
func recoverActiveHolds(ctx context.Context, pool *pgxpool.Pool, locker *holdlock.DualTTLLocker, log *slog.Logger) error {
	rctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	hostRows, err := pool.Query(rctx, selectHostIDsSQL)
	if err != nil {
		return fmt.Errorf("list hosts for hold recovery: %w", err)
	}
	hostIDs, err := pgx.CollectRows(hostRows, pgx.RowTo[int64])
	if err != nil {
		return fmt.Errorf("scan hosts for hold recovery: %w", err)
	}

	var restored int
	for _, hostID := range hostIDs {
		var rows []activeHoldRow
		err := tenant.WithHostTx(rctx, pool, hostID, func(txCtx context.Context, tx pgx.Tx) error {
			q, qErr := tx.Query(txCtx, selectActiveHoldsSQL)
			if qErr != nil {
				return qErr
			}
			var r activeHoldRow
			_, qErr = pgx.ForEachRow(q, []any{&r.propertyID, &r.roomMask, &r.checkIn, &r.checkOut, &r.hardExp, &r.idemKey}, func() error {
				rows = append(rows, r)
				return nil
			})
			return qErr
		})
		if err != nil {
			return fmt.Errorf("query active holds for host %d: %w", hostID, err)
		}
		for _, h := range rows {
			rem := time.Until(h.hardExp)
			if rem <= 0 {
				continue
			}
			nights, nErr := expandStayNights(h.checkIn, h.checkOut)
			if nErr != nil || len(nights) == 0 {
				continue
			}
			if lErr := locker.Restore(rctx, h.propertyID, uint64(h.roomMask), nights, h.idemKey, rem); lErr != nil && !errors.Is(lErr, holdlock.ErrRoomConflict) {
				return fmt.Errorf("restore hold lock: %w", lErr)
			}
			restored++
		}
	}
	if restored > 0 {
		log.InfoContext(rctx, "recovered active holds into redis", "count", restored)
	}
	return nil
}

func expandStayNights(checkIn, checkOut string) ([]string, error) {
	in, err := time.Parse("2006-01-02", checkIn)
	if err != nil {
		return nil, err
	}
	out, err := time.Parse("2006-01-02", checkOut)
	if err != nil {
		return nil, err
	}
	var nights []string
	for d := in; d.Before(out); d = d.AddDate(0, 0, 1) {
		nights = append(nights, d.Format("2006-01-02"))
	}
	return nights, nil
}
