package payment

import (
	"errors"
	"testing"
)

// 2026-10-29 Thu, 30 Fri, 31 Sat, 11-01 Sun. Weekend rate applies to Friday and Saturday nights.
var testPricing = StayPricing{WeekdayRate: 1_000_000, WeekendRate: 1_250_000, DepositPercent: 10}

func TestQuoteStay(t *testing.T) {
	holiday := testPricing
	holiday.Overrides = map[string]int64{"2026-10-31": 3_000_000, "2026-10-29": 1_500_000}
	cases := []struct {
		name         string
		pricing      StayPricing
		checkIn      string
		nights       int
		rooms        int
		total, depos int64
	}{
		{"weekday nights", testPricing, "2026-10-26", 2, 2, 4_000_000, 400_000},
		{"fri + sat nights", testPricing, "2026-10-30", 2, 2, 5_000_000, 500_000},
		{"thu..sun mixes rates", testPricing, "2026-10-29", 4, 1, 4_500_000, 450_000},
		{"override beats weekend and weekday", holiday, "2026-10-29", 3, 1, 5_750_000, 575_000},
		{"deposit rounds up to 1,000", StayPricing{WeekdayRate: 1_234_567, WeekendRate: 1_234_567, DepositPercent: 30}, "2026-10-26", 1, 1, 1_234_567, 371_000},
		{"100% deposit never exceeds total", StayPricing{WeekdayRate: 1_234_567, WeekendRate: 1_234_567, DepositPercent: 100}, "2026-10-26", 1, 1, 1_234_567, 1_234_567},
	}
	for _, c := range cases {
		q, err := QuoteStay(c.pricing, c.checkIn, c.nights, c.rooms)
		if err != nil || q.Total != c.total || q.Deposit != c.depos {
			t.Errorf("%s: got %+v, %v; want total %d deposit %d", c.name, q, err, c.total, c.depos)
		}
	}
}

func TestQuoteStayRejects(t *testing.T) {
	huge := StayPricing{WeekdayRate: 9_000_000_000_000, WeekendRate: 9_000_000_000_000, DepositPercent: 50}
	cases := map[string]struct {
		p      StayPricing
		in     string
		nights int
		rooms  int
	}{
		"total over 13 digits": {huge, "2026-10-26", 2, 1},
		"bad date":             {testPricing, "26/10/2026", 1, 1},
		"zero nights":          {testPricing, "2026-10-26", 0, 1},
		"zero rooms":           {testPricing, "2026-10-26", 1, 0},
		"percent 0":            {StayPricing{WeekdayRate: 1, WeekendRate: 1, DepositPercent: 0}, "2026-10-26", 1, 1},
		"rate 0":               {StayPricing{WeekdayRate: 0, WeekendRate: 1, DepositPercent: 10}, "2026-10-26", 1, 1},
	}
	for name, c := range cases {
		if _, err := QuoteStay(c.p, c.in, c.nights, c.rooms); !errors.Is(err, ErrInvalidStayQuote) {
			t.Errorf("%s: err = %v, want ErrInvalidStayQuote", name, err)
		}
	}
}
