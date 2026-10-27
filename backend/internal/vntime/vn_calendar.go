// Package vntime is the Vietnam calendar (UTC+7, no DST) used for nights, check-in days and
// report ranges. Dates on the wire are YYYY-MM-DD.
package vntime

import "time"

const DayLayout = "2006-01-02"

// Location = Asia/Ho_Chi_Minh as a fixed zone (no tzdata dependency in containers).
var Location = time.FixedZone("ICT", 7*3600)

// ParseDay accepts exactly YYYY-MM-DD for a real calendar day, at 00:00 Vietnam time.
func ParseDay(s string) (time.Time, bool) {
	d, err := time.ParseInLocation(DayLayout, s, Location)
	if err != nil || d.Format(DayLayout) != s {
		return time.Time{}, false
	}
	return d, true
}

// Nights lists each day in [from, to) as YYYY-MM-DD; empty when to <= from.
func Nights(from, to time.Time) []string {
	var out []string
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(DayLayout))
	}
	return out
}

// Today is the Vietnam calendar day of now.
func Today(now time.Time) string {
	return now.In(Location).Format(DayLayout)
}
