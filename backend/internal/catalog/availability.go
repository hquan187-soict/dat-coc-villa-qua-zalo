package catalog

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

// MaxAvailabilityNights bounds one calendar request (about two months).
const MaxAvailabilityNights = 62

// HeldRoomsReader is satisfied by *holdlock.DualTTLLocker (nights as YYYYMMDD).
type HeldRoomsReader interface {
	HeldRooms(ctx context.Context, propertyID int64, nights []string, now time.Time) ([]uint64, error)
}

// NightAvailability: Booked = confirmed bookings; Held = live holds not already booked.
type NightAvailability struct {
	Night        string
	Booked, Held uint64
}

type Availability struct {
	Allowed uint64
	Nights  []NightAvailability
}

// parseRange: from/to are YYYY-MM-DD, to exclusive, 1..MaxAvailabilityNights nights.
func parseRange(from, to string) ([]string, bool) {
	f, okF := vntime.ParseDay(from)
	t, okT := vntime.ParseDay(to)
	if !okF || !okT {
		return nil, false
	}
	nights := vntime.Nights(f, t)
	if len(nights) == 0 || len(nights) > MaxAvailabilityNights {
		return nil, false
	}
	return nights, true
}

// GetAvailability merges Postgres (bookings + ACTIVE holds in hard TTL) with Redis holds.
// Property ownership is proven via RLS BEFORE Redis is read (Redis keys carry no host).
// Postgres wins on conflict: a booked room is never reported as held. If Redis is down the
// calendar still answers from Postgres, which records every hold (logged as degraded).
func GetAvailability(ctx context.Context, db tenant.TxBeginner, holds HeldRoomsReader, log *slog.Logger,
	hostID, propertyID int64, nights []string, now time.Time) (Availability, error) {
	from, to := nights[0], dayAfter(nights[len(nights)-1])
	o, err := loadOccupancy(ctx, db, hostID, propertyID, from, to, now)
	if err != nil {
		return Availability{}, err
	}
	keys := make([]string, len(nights))
	for i, n := range nights {
		keys[i] = strings.ReplaceAll(n, "-", "")
	}
	redisHeld, err := holds.HeldRooms(ctx, propertyID, keys, now)
	if err != nil {
		log.WarnContext(ctx, "availability degraded: hold cache unreadable", "property_id", propertyID, "error", err)
		redisHeld = make([]uint64, len(nights))
	}
	out := Availability{Allowed: o.allowed, Nights: make([]NightAvailability, len(nights))}
	for i, n := range nights {
		booked := maskOn(o.booked, n)
		held := (redisHeld[i] | maskOn(o.holdPG, n)) &^ booked
		out.Nights[i] = NightAvailability{Night: n, Booked: booked, Held: held}
	}
	return out, nil
}

// maskOn ORs the rooms of every range that includes night (check_in <= night < check_out).
func maskOn(ranges []stayRange, night string) uint64 {
	var m uint64
	for _, r := range ranges {
		if r.CheckIn <= night && night < r.CheckOut {
			m |= r.Mask
		}
	}
	return m
}

func dayAfter(day string) string {
	d, _ := vntime.ParseDay(day) // day came from vntime.Nights: always valid
	return d.AddDate(0, 0, 1).Format(vntime.DayLayout)
}
