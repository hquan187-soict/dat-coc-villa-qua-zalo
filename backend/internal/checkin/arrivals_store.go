package checkin

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// RLS scopes to the tenant. Arrivals = confirmed stays whose check-in day is `day`. guest_name
// is included so the CTV can greet by name at the door; it is never logged.
const selectArrivalsSQL = `SELECT b.id, b.property_id, p.name, b.room_mask,
  to_char(b.check_in, 'YYYY-MM-DD'), to_char(b.check_out, 'YYYY-MM-DD'), b.guest_name, b.checked_in_at
  FROM bookings b JOIN properties p ON p.id = b.property_id
  WHERE b.status = 'CONFIRMED' AND b.check_in = $1::date
  ORDER BY p.name, b.id
  LIMIT 500`

// ArrivalStore reads arrivals through tenant.WithHostTx.
type ArrivalStore struct {
	DB tenant.TxBeginner
}

func (s *ArrivalStore) Arrivals(ctx context.Context, hostID int64, day string) ([]Arrival, error) {
	out := []Arrival{}
	err := tenant.WithHostTx(ctx, s.DB, hostID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectArrivalsSQL, day)
		if err != nil {
			return fmt.Errorf("select arrivals: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var a Arrival
			var mask int64
			var checkedInAt *time.Time
			if err := rows.Scan(&a.BookingID, &a.PropertyID, &a.PropertyName, &mask, &a.CheckIn, &a.CheckOut, &a.GuestName, &checkedInAt); err != nil {
				return fmt.Errorf("scan arrival: %w", err)
			}
			a.Rooms = inventory.RoomIndexes(uint64(mask))
			if checkedInAt != nil {
				s := checkedInAt.UTC().Format(time.RFC3339)
				a.CheckedInAt = &s
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("arrivals: %w", err)
	}
	return out, nil
}
