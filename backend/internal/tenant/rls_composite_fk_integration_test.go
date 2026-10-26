package tenant_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// All writes below run scoped to host A (RLS host_id = 1), so RLS WITH CHECK passes:
// only the composite (…, host_id) FKs can tell that property 22 / booking 222 belong to host B.
const (
	insertBookingOnSQL = `INSERT INTO bookings (property_id, host_id, guest_name, check_in, check_out, room_mask) VALUES ($1, 1, 'FK Probe', '2026-12-10', '2026-12-11', 8)`
	insertHoldOnB22SQL = `INSERT INTO hold_locks (property_id, host_id, room_mask, check_in, check_out, soft_expires_at, hard_expires_at, idempotency_key, guest_name, payment_ref, required_amount, total_amount)
VALUES (22, 1, 8, '2026-12-10', '2026-12-11', NOW() + interval '15 minutes', NOW() + interval '18 minutes', 'idem-fk-probe', 'FK Probe', 'VSFKPR0BE0', 100000, 1000000)`
	linkHoldToB222SQL = `UPDATE hold_locks SET booking_id = 222 WHERE payment_ref = $1`
	// I2: the single-column FKs are gone; exactly one 2-column FK per (table -> parent) remains.
	countFKSQL = `SELECT count(*), count(*) FILTER (WHERE cardinality(conkey) = 2) FROM pg_constraint WHERE contype = 'f' AND conrelid = $1::regclass AND confrelid = $2::regclass`
)

func TestCompositeFK_CrossHostWritesRefused(t *testing.T) {
	e := setupPaymentIT(t)
	ctx := context.Background()
	cases := map[string]struct {
		sql  string
		args []any
	}{
		"booking of A on B's property":    {insertBookingOnSQL, []any{22}},
		"hold of A on B's property":       {insertHoldOnB22SQL, nil},
		"hold of A linked to B's booking": {linkHoldToB222SQL, []any{itRef}},
	}
	for name, c := range cases {
		if err := execAs(ctx, e, 1, c.sql, c.args...); sqlState(err) != fkViolationSQLState {
			t.Errorf("%s: err = %v, want SQLSTATE %s", name, err, fkViolationSQLState)
		}
	}
	// Control: the same booking on A's own property is accepted.
	if err := execAs(ctx, e, 1, insertBookingOnSQL, 11); err != nil {
		t.Fatalf("booking on own property refused: %v", err)
	}
}

func TestCompositeFK_SingleColumnFKsReplaced(t *testing.T) {
	e := setupPaymentIT(t)
	for _, pair := range [][2]string{{"hold_locks", "properties"}, {"bookings", "properties"}, {"hold_locks", "bookings"}} {
		var all, composite int64
		err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, countFKSQL, pair[0], pair[1]).Scan(&all, &composite)
		})
		if err != nil || all != 1 || composite != 1 {
			t.Errorf("%s -> %s: %d foreign keys, %d composite (%v); want exactly 1 composite", pair[0], pair[1], all, composite, err)
		}
	}
}
