package payment

import (
	"testing"
	"time"
)

func TestDeriveHoldStatus(t *testing.T) {
	now := time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)
	soft, hard := now.Add(time.Minute), now.Add(4*time.Minute)
	cases := []struct {
		name         string
		status, flag string
		soft, hard   time.Time
		owed         int64
		want         string
		wantPayable  bool
	}{
		{"active payable", "ACTIVE", "", soft, hard, 100, "ACTIVE", true},
		{"active past soft", "ACTIVE", "", now.Add(-time.Second), hard, 100, "ACTIVE", false},
		{"active nothing owed", "ACTIVE", "", soft, hard, 0, "ACTIVE", false},
		{"past hard", "ACTIVE", "", now.Add(-4 * time.Minute), now, 100, "EXPIRED", false},
		{"stored expired", "EXPIRED", "", soft, hard, 100, "EXPIRED", false},
		{"late flag", "ACTIVE", FlagLatePayment, now.Add(-time.Hour), now.Add(-time.Hour), 0, "LATE_PAYMENT", false},
		{"confirmed", "CONFIRMED", "", soft, hard, 0, "CONFIRMED", false},
		{"confirmed overpaid", "CONFIRMED", FlagOverpaid, soft, hard, -5, "CONFIRMED", false},
	}
	for _, c := range cases {
		got, payable := DeriveHoldStatus(c.status, c.flag, c.soft, c.hard, c.owed, now)
		if got != c.want || payable != c.wantPayable {
			t.Errorf("%s: got (%s, %v), want (%s, %v)", c.name, got, payable, c.want, c.wantPayable)
		}
	}
}
