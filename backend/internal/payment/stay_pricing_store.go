package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrPricingNotConfigured = errors.New("property has no pricing configured")

// Both reads run in the Host's RLS txn: another Host's prices are invisible.
const selectPricingSQL = `SELECT weekday_rate, weekend_rate, deposit_percent FROM property_pricing WHERE property_id = $1`

const selectRateOverridesSQL = `SELECT to_char(night, 'YYYY-MM-DD'), rate FROM property_rate_overrides WHERE property_id = $1 AND night >= $2::date AND night < $3::date`

// loadStayPricing reads the property's rates plus overrides for nights in [checkIn, checkOut).
func loadStayPricing(ctx context.Context, tx pgx.Tx, propertyID int64, checkIn, checkOut string) (StayPricing, error) {
	var p StayPricing
	err := tx.QueryRow(ctx, selectPricingSQL, propertyID).Scan(&p.WeekdayRate, &p.WeekendRate, &p.DepositPercent)
	if errors.Is(err, pgx.ErrNoRows) {
		return StayPricing{}, ErrPricingNotConfigured
	}
	if err != nil {
		return StayPricing{}, fmt.Errorf("select pricing: %w", err)
	}

	rows, err := tx.Query(ctx, selectRateOverridesSQL, propertyID, checkIn, checkOut)
	if err != nil {
		return StayPricing{}, fmt.Errorf("select rate overrides: %w", err)
	}
	p.Overrides = make(map[string]int64)
	var night string
	var rate int64
	if _, err := pgx.ForEachRow(rows, []any{&night, &rate}, func() error {
		p.Overrides[night] = rate
		return nil
	}); err != nil {
		return StayPricing{}, fmt.Errorf("scan rate overrides: %w", err)
	}
	return p, nil
}
