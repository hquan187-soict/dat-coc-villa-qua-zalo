package vntime

import (
	"testing"
	"time"
)

func TestParseDay(t *testing.T) {
	for _, bad := range []string{"", "2026-1-01", "2026-13-01", "2026-02-30", "20261101", "2026-11-01T00:00:00Z", " 2026-11-01"} {
		if _, ok := ParseDay(bad); ok {
			t.Errorf("ParseDay(%q) accepted", bad)
		}
	}
	d, ok := ParseDay("2026-11-01")
	if !ok || !d.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, Location)) {
		t.Fatalf("ParseDay = %v, %v", d, ok)
	}
}

func TestNights(t *testing.T) {
	from, _ := ParseDay("2026-10-31")
	to, _ := ParseDay("2026-11-02")
	got := Nights(from, to)
	if len(got) != 2 || got[0] != "2026-10-31" || got[1] != "2026-11-01" {
		t.Fatalf("Nights = %v", got)
	}
	if n := Nights(to, from); len(n) != 0 {
		t.Fatalf("reversed range = %v", n)
	}
}

// 23:30 UTC on Oct 31 is already Nov 1 in Vietnam.
func TestToday(t *testing.T) {
	if got := Today(time.Date(2026, 10, 31, 17, 30, 0, 0, time.UTC)); got != "2026-11-01" {
		t.Fatalf("Today = %s", got)
	}
}
