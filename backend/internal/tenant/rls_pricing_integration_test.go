package tenant_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	selectPricingPropertiesSQL = `SELECT property_id FROM property_pricing ORDER BY property_id`
	insertOverrideSQL          = `INSERT INTO property_rate_overrides (property_id, host_id, night, rate) VALUES ($1, $2, $3::date, $4)`
	selectHoldAmountsSQL       = `SELECT required_amount, total_amount FROM hold_locks WHERE payment_ref = $1`
	fkViolationSQLState        = "23503"
	rlsViolationState          = "42501"
)

func execAs(ctx context.Context, e *itEnv, host int64, sql string, args ...any) error {
	return tenant.WithHostTx(ctx, e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// Host A sees only its own pricing and can neither price host B's property nor write as B.
func TestPricing_HostIsolation(t *testing.T) {
	e := setupPaymentIT(t)
	ctx := context.Background()

	var seen []int64
	err := tenant.WithHostTx(ctx, e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectPricingPropertiesSQL)
		if err != nil {
			return err
		}
		seen, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		return err
	})
	if err != nil || len(seen) != 1 || seen[0] != 11 {
		t.Fatalf("host A pricing rows = %v, %v; want [11]", seen, err)
	}

	_, _, night := holdDates()
	day := night[:4] + "-" + night[4:6] + "-" + night[6:]
	// host_id = A on B's property: RLS passes, the composite FK (property_id, host_id) refuses it.
	if err := execAs(ctx, e, 1, insertOverrideSQL, 22, 1, day, 5_000_000); sqlState(err) != fkViolationSQLState {
		t.Errorf("A pricing B's property: err = %v, want SQLSTATE %s", err, fkViolationSQLState)
	}
	// host_id = B while scoped to A: RLS WITH CHECK refuses it.
	if err := execAs(ctx, e, 1, insertOverrideSQL, 22, 2, day, 5_000_000); sqlState(err) != rlsViolationState {
		t.Errorf("A writing as B: err = %v, want SQLSTATE %s", err, rlsViolationState)
	}
}

// A holiday override on the first night flows into required_amount and total_amount.
func TestPricing_OverrideFlowsIntoHold(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	in, _, _ := holdDates()
	if err := execAs(context.Background(), e, 1, insertOverrideSQL, 11, 1, in, 3_000_000); err != nil {
		t.Fatalf("seed override: %v", err)
	}

	code, resp := createHold(t, e, 1, 11)
	ref, _ := resp["paymentRef"].(string)
	// 1 room: 3,000,000 (override) + 2,000,000 (flat) = 5,000,000; 10% = 500,000.
	if code != http.StatusCreated || resp["amount"] != float64(500_000) || resp["totalAmount"] != float64(5_000_000) {
		t.Fatalf("create: %d %v", code, resp)
	}
	var required, total int64
	err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectHoldAmountsSQL, ref).Scan(&required, &total)
	})
	if err != nil || required != 500_000 || total != 5_000_000 {
		t.Fatalf("hold row = %d / %d, %v; want 500000 / 5000000", required, total, err)
	}
}
