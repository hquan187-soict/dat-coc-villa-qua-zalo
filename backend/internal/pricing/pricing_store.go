package pricing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var (
	ErrPropertyNotFound = errors.New("property not found for host")
	ErrOverrideNotFound = errors.New("no rate override for that night")
)

// RLS probe first: another Host's property reads as absent -> 404, independent of whether the
// write would later trip the composite FK (23503) or an RLS upsert check (42501).
const selectOwnPropertySQL = `SELECT 1 FROM properties WHERE id = $1`

const upsertPricingSQL = `INSERT INTO property_pricing (property_id, host_id, weekday_rate, weekend_rate, deposit_percent) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (property_id) DO UPDATE SET weekday_rate = EXCLUDED.weekday_rate, weekend_rate = EXCLUDED.weekend_rate, deposit_percent = EXCLUDED.deposit_percent, updated_at = NOW() RETURNING updated_at`

// One statement for the whole batch: parallel arrays unnested server-side, fully parameterized.
const upsertOverridesSQL = `INSERT INTO property_rate_overrides (property_id, host_id, night, rate) SELECT $1, $2, n.night::date, n.rate FROM unnest($3::text[], $4::bigint[]) AS n(night, rate) ON CONFLICT (property_id, night) DO UPDATE SET rate = EXCLUDED.rate`

const deleteOverrideSQL = `DELETE FROM property_rate_overrides WHERE property_id = $1 AND night = $2::date`

const selectPricingSQL = `SELECT weekday_rate, weekend_rate, deposit_percent, updated_at FROM property_pricing WHERE property_id = $1`

const selectUpcomingOverridesSQL = `SELECT to_char(night, 'YYYY-MM-DD'), rate FROM property_rate_overrides WHERE property_id = $1 AND night >= $2::date ORDER BY night LIMIT 366`

type Pricing struct {
	WeekdayRate    int64     `json:"weekdayRate"`
	WeekendRate    int64     `json:"weekendRate"`
	DepositPercent int64     `json:"depositPercent"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Override struct {
	Night string `json:"night"`
	Rate  int64  `json:"rate"`
}

// withOwnProperty runs fn in the Host's RLS txn after proving propertyID is the Host's.
func withOwnProperty(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var one int32
		err := tx.QueryRow(ctx, selectOwnPropertySQL, propertyID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPropertyNotFound
		}
		if err != nil {
			return fmt.Errorf("select property: %w", err)
		}
		return fn(ctx, tx)
	})
}

func SetPricing(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, req pricingRequest) (Pricing, error) {
	p := Pricing{WeekdayRate: req.WeekdayRate, WeekendRate: req.WeekendRate, DepositPercent: req.DepositPercent}
	err := withOwnProperty(ctx, db, hostID, propertyID, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, upsertPricingSQL, propertyID, hostID, p.WeekdayRate, p.WeekendRate,
			p.DepositPercent).Scan(&p.UpdatedAt); err != nil {
			return fmt.Errorf("upsert pricing: %w", err)
		}
		return nil
	})
	if err != nil {
		return Pricing{}, err
	}
	return p, nil
}

func UpsertOverrides(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, nights []string, rates []int64) (int64, error) {
	var n int64
	err := withOwnProperty(ctx, db, hostID, propertyID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, upsertOverridesSQL, propertyID, hostID, nights, rates)
		if err != nil {
			return fmt.Errorf("upsert overrides: %w", err)
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func DeleteOverride(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, night string) error {
	return withOwnProperty(ctx, db, hostID, propertyID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, deleteOverrideSQL, propertyID, night)
		if err != nil {
			return fmt.Errorf("delete override: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrOverrideNotFound
		}
		return nil
	})
}

// GetPricing returns the current pricing (nil if never set) and overrides from today onward.
func GetPricing(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64, today string) (*Pricing, []Override, error) {
	var p *Pricing
	overrides := []Override{}
	err := withOwnProperty(ctx, db, hostID, propertyID, func(ctx context.Context, tx pgx.Tx) error {
		var got Pricing
		err := tx.QueryRow(ctx, selectPricingSQL, propertyID).Scan(&got.WeekdayRate, &got.WeekendRate, &got.DepositPercent, &got.UpdatedAt)
		switch {
		case err == nil:
			p = &got
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("select pricing: %w", err)
		}
		rows, err := tx.Query(ctx, selectUpcomingOverridesSQL, propertyID, today)
		if err != nil {
			return fmt.Errorf("select overrides: %w", err)
		}
		var o Override
		_, err = pgx.ForEachRow(rows, []any{&o.Night, &o.Rate}, func() error {
			overrides = append(overrides, o)
			return nil
		})
		if err != nil {
			return fmt.Errorf("scan overrides: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return p, overrides, nil
}
