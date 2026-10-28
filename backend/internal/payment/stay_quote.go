package payment

import (
	"errors"
	"fmt"
	"time"
)

var ErrInvalidStayQuote = errors.New("stay cannot be quoted")

// depositRounding: deposits are rounded UP to whole thousands of VND (never above the total).
const depositRounding = 1_000

// StayPricing is a property's per-room nightly rates. Overrides are keyed "YYYY-MM-DD".
type StayPricing struct {
	WeekdayRate    int64
	WeekendRate    int64
	DepositPercent int64
	Overrides      map[string]int64
}

type StayQuote struct {
	Total   int64
	Deposit int64
}

// QuoteStay prices nights from checkIn for rooms: per night override > weekend (Fri/Sat night)
// > weekday, times rooms. Deposit = ceil(total * percent / 100) rounded up to 1,000, capped at
// total. Totals over 13 digits cannot be printed in VietQR Tag 54 and are refused.
func QuoteStay(p StayPricing, checkIn string, nights, rooms int) (StayQuote, error) {
	if p.WeekdayRate <= 0 || p.WeekendRate <= 0 || p.DepositPercent < 1 || p.DepositPercent > 100 ||
		nights <= 0 || rooms <= 0 {
		return StayQuote{}, fmt.Errorf("%w: pricing or stay size out of range", ErrInvalidStayQuote)
	}
	day, err := time.Parse(holdDateLayout, checkIn)
	if err != nil {
		return StayQuote{}, fmt.Errorf("%w: check-in date", ErrInvalidStayQuote)
	}

	var perRoom int64
	for range nights {
		perRoom += nightRate(p, day)
		day = day.AddDate(0, 0, 1)
	}
	total := perRoom * int64(rooms)
	if total > maxDepositAmount {
		return StayQuote{}, fmt.Errorf("%w: total exceeds 13 digits", ErrInvalidStayQuote)
	}

	deposit := (total*p.DepositPercent + 99) / 100
	deposit = (deposit + depositRounding - 1) / depositRounding * depositRounding
	return StayQuote{Total: total, Deposit: min(deposit, total)}, nil
}

func nightRate(p StayPricing, night time.Time) int64 {
	if rate, ok := p.Overrides[night.Format(holdDateLayout)]; ok {
		return rate
	}
	if wd := night.Weekday(); wd == time.Friday || wd == time.Saturday {
		return p.WeekendRate
	}
	return p.WeekdayRate
}
