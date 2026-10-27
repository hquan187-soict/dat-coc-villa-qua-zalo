// Package pricing is the Host-only admin API for per-property rates and dated overrides.
// The deposit quote that consumes them lives in package payment (QuoteStay).
package pricing

import (
	"time"
)

const (
	maxRate               = 1_000_000_000 // = DB CHECK; keeps any 64-room x 30-night total in 13 digits
	maxOverridesPerPut    = 90
	overrideHorizonDays   = 730
	maxPricingBodyBytes   = 1 << 10
	maxOverridesBodyBytes = 16 << 10
	nightLayout           = "2006-01-02"
)

var vietnamTime = time.FixedZone("ICT", 7*3600)

type pricingRequest struct {
	WeekdayRate    int64 `json:"weekdayRate"`
	WeekendRate    int64 `json:"weekendRate"`
	DepositPercent int64 `json:"depositPercent"`
}

type overrideItem struct {
	Night string `json:"night"`
	Rate  int64  `json:"rate"`
}

type overridesRequest struct {
	Overrides []overrideItem `json:"overrides"`
}

// requestError carries a fixed code (422 unless the handler maps otherwise).
type requestError struct{ code string }

func validRate(r int64) bool { return r >= 1 && r <= maxRate }

func validatePricing(req pricingRequest) *requestError {
	if !validRate(req.WeekdayRate) || !validRate(req.WeekendRate) {
		return &requestError{"invalid_rate"}
	}
	if req.DepositPercent < 1 || req.DepositPercent > 100 {
		return &requestError{"invalid_deposit_percent"}
	}
	return nil
}

// validateOverrides: 1..90 distinct nights within [today, today+730] (Vietnam calendar),
// each with a valid rate. Returns parallel slices for the unnest() batch upsert.
func validateOverrides(req overridesRequest, now time.Time) ([]string, []int64, *requestError) {
	switch n := len(req.Overrides); {
	case n == 0:
		return nil, nil, &requestError{"no_overrides"}
	case n > maxOverridesPerPut:
		return nil, nil, &requestError{"too_many_overrides"}
	}
	today := now.In(vietnamTime).Format(nightLayout)
	last := now.In(vietnamTime).AddDate(0, 0, overrideHorizonDays).Format(nightLayout)
	nights := make([]string, 0, len(req.Overrides))
	rates := make([]int64, 0, len(req.Overrides))
	seen := make(map[string]struct{}, len(req.Overrides))
	for _, o := range req.Overrides {
		if !validNightFormat(o.Night) || o.Night < today || o.Night > last {
			return nil, nil, &requestError{"invalid_night"}
		}
		if _, dup := seen[o.Night]; dup {
			return nil, nil, &requestError{"duplicate_night"}
		}
		if !validRate(o.Rate) {
			return nil, nil, &requestError{"invalid_rate"}
		}
		seen[o.Night] = struct{}{}
		nights = append(nights, o.Night)
		rates = append(rates, o.Rate)
	}
	return nights, rates, nil
}

// validNightFormat: a real calendar date as YYYY-MM-DD (string order = date order).
func validNightFormat(night string) bool {
	d, err := time.Parse(nightLayout, night)
	return err == nil && d.Format(nightLayout) == night
}
