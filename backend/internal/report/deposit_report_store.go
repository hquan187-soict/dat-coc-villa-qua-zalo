// Package report serves the Host's deposit report: holds with required/received/total, derived
// status and payment flags, keyset-paginated by creation time or by a single stay night.
package report

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const selectDepositsSQL = `SELECT h.id, h.payment_ref, h.property_id, p.name, to_char(h.check_in, 'YYYY-MM-DD'), to_char(h.check_out, 'YYYY-MM-DD'), h.room_mask, h.required_amount, h.received_amount, h.total_amount, h.status, COALESCE(h.payment_flag, ''), h.booking_id, h.created_by, h.created_at, h.soft_expires_at, h.hard_expires_at
FROM hold_locks h JOIN properties p ON p.id = h.property_id AND p.host_id = h.host_id
WHERE h.created_at >= $1 AND h.created_at < $2 AND ($6::bigint = 0 OR h.property_id = $6) AND (h.created_at, h.id) < ($3, $4)
ORDER BY h.created_at DESC, h.id DESC LIMIT $5`

const selectDepositsByStaySQL = `SELECT h.id, h.payment_ref, h.property_id, p.name, to_char(h.check_in, 'YYYY-MM-DD'), to_char(h.check_out, 'YYYY-MM-DD'), h.room_mask, h.required_amount, h.received_amount, h.total_amount, h.status, COALESCE(h.payment_flag, ''), h.booking_id, h.created_by, h.created_at, h.soft_expires_at, h.hard_expires_at
FROM hold_locks h JOIN properties p ON p.id = h.property_id AND p.host_id = h.host_id
WHERE h.check_in <= $1::date AND h.check_out > $1::date AND ($2::bigint = 0 OR h.property_id = $2) AND (h.created_at, h.id) < ($3, $4)
ORDER BY h.created_at DESC, h.id DESC LIMIT $5`

type DepositRow struct {
	HoldID, PropertyID        int64
	PaymentRef, PropertyName  string
	CheckIn, CheckOut         string
	RoomMask                  uint64
	Required, Received, Total int64
	State, Flag               string
	BookingID                 *int64
	CreatedBy                 *string
	CreatedAt                 time.Time
}

type depositQuery struct {
	start, end time.Time
	stayNight  string
	propertyID int64
	after      *cursor
	limit      int
}

func listDeposits(ctx context.Context, db tenant.TxBeginner, hostID int64, q depositQuery, now time.Time) ([]DepositRow, string, error) {
	posAt, posID := q.end, int64(math.MaxInt64)
	if q.stayNight != "" {
		posAt = now.Add(365 * 24 * time.Hour)
	}
	if q.after != nil {
		posAt, posID = q.after.createdAt, q.after.id
	}
	out := []DepositRow{}
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var (
			rows pgx.Rows
			err  error
		)
		if q.stayNight != "" {
			rows, err = tx.Query(ctx, selectDepositsByStaySQL, q.stayNight, q.propertyID, posAt, posID, q.limit+1)
		} else {
			rows, err = tx.Query(ctx, selectDepositsSQL, q.start, q.end, posAt, posID, q.limit+1, q.propertyID)
		}
		if err != nil {
			return fmt.Errorf("select deposits: %w", err)
		}
		var d DepositRow
		var mask int64
		var status string
		var soft, hard time.Time
		_, err = pgx.ForEachRow(rows, []any{&d.HoldID, &d.PaymentRef, &d.PropertyID, &d.PropertyName, &d.CheckIn,
			&d.CheckOut, &mask, &d.Required, &d.Received, &d.Total, &status, &d.Flag, &d.BookingID, &d.CreatedBy,
			&d.CreatedAt, &soft, &hard}, func() error {
			d.RoomMask = uint64(mask)
			d.State, _ = payment.DeriveHoldStatus(status, d.Flag, soft, hard, d.Required-d.Received, now)
			out = append(out, d)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, "", fmt.Errorf("list deposits: %w", err)
	}
	if len(out) <= q.limit {
		return out, "", nil
	}
	out = out[:q.limit]
	last := out[len(out)-1]
	return out, encodeCursor(last.CreatedAt, last.HoldID), nil
}
