package tenant_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const insertExpiredHoldSQL = `INSERT INTO hold_locks (property_id, host_id, room_mask, check_in, check_out, soft_expires_at, hard_expires_at, idempotency_key, guest_name, payment_ref, required_amount, total_amount)
VALUES (11, 1, $1, $2, $3, NOW() - interval '20 minutes', NOW() - interval '1 minute', $4, 'Guest Old', $5, 100000, 1000000)`

const insertActiveHoldSQL = `INSERT INTO hold_locks (property_id, host_id, room_mask, check_in, check_out, soft_expires_at, hard_expires_at, idempotency_key, guest_name, payment_ref, required_amount, total_amount, created_by)
VALUES (11, 1, $1, $2, $3, NOW() + interval '15 minutes', NOW() + interval '18 minutes', $4, 'Guest PG', $5, 100000, 1000000, $6)`

func TestCatalog_PropertiesScopedToHost(t *testing.T) {
	e := setupWeek4IT(t)
	for _, c := range []caller{hostAOwner, ctvA1} {
		code, resp := e.call(t, c, http.MethodGet, "/api/properties", "")
		list, _ := resp["properties"].([]any)
		if code != http.StatusOK || len(list) != 1 {
			t.Fatalf("%s: %d %v", c.sub, code, resp)
		}
		p, _ := list[0].(map[string]any)
		if p["id"] != float64(11) || p["name"] != "Villa A" || p["roomCount"] != float64(4) ||
			!reflect.DeepEqual(rooms(p["allowedRooms"]), []float64{0, 1, 2, 3}) {
			t.Fatalf("%s: property = %v", c.sub, p)
		}
	}
}

// Calendar = Postgres bookings + Redis holds + active PG holds; booked wins over held;
// expired PG holds are free again.
func TestCatalog_AvailabilityMergesSources(t *testing.T) {
	e := setupWeek4IT(t)
	d0, d1, d2, d3 := vnDay(60), vnDay(61), vnDay(62), vnDay(63)
	night := func(d string) string { return strings.ReplaceAll(d, "-", "") }
	if err := e.book(t, 1, 11, 0b0001, d0, d2); err != nil { // room 0 booked d0,d1
		t.Fatalf("book: %v", err)
	}
	// Redis-only hold room 1 on d0; stale Redis hold room 0 on d0 (Postgres booking must win).
	if err := e.locker.Acquire(context.Background(), 11, 0b0011, []string{night(d0)}, "idem-redis-w4"); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	e.execAs(t, 1, insertActiveHoldSQL, int64(0b0100), d1, d3, "idem-pg-w4", "VS0000W4AA", "ctv_a1") // room 2 d1,d2
	e.execAs(t, 1, insertExpiredHoldSQL, int64(0b1000), d0, d3, "idem-old-w4", "VS0000W4AB")         // room 3 expired

	code, resp := e.call(t, ctvA1, http.MethodGet, "/api/properties/11/availability?from="+d0+"&to="+d3, "")
	nights, _ := resp["nights"].([]any)
	if code != http.StatusOK || len(nights) != 3 || !reflect.DeepEqual(rooms(resp["allowedRooms"]), []float64{0, 1, 2, 3}) {
		t.Fatalf("availability: %d %v", code, resp)
	}
	want := []struct {
		night        string
		booked, held []float64
	}{
		{d0, []float64{0}, []float64{1}},
		{d1, []float64{0}, []float64{2}},
		{d2, []float64{}, []float64{2}},
	}
	for i, w := range want {
		n, _ := nights[i].(map[string]any)
		if n["night"] != w.night || !reflect.DeepEqual(rooms(n["bookedRooms"]), w.booked) || !reflect.DeepEqual(rooms(n["heldRooms"]), w.held) {
			t.Errorf("night %d = %v; want %+v", i, n, w)
		}
	}
}

func TestCatalog_AvailabilityForeignAndInvalid(t *testing.T) {
	e := setupWeek4IT(t)
	from, to := vnDay(1), vnDay(3)
	cases := []struct {
		name string
		c    caller
		path string
		want int
		code string
	}{
		{"host B on A's property", hostBOwner, "/api/properties/11/availability?from=" + from + "&to=" + to, http.StatusNotFound, "property_not_found"},
		{"range > 62 nights", hostAOwner, "/api/properties/11/availability?from=" + vnDay(0) + "&to=" + vnDay(63), http.StatusBadRequest, "invalid_range"},
		{"to before from", hostAOwner, "/api/properties/11/availability?from=" + to + "&to=" + from, http.StatusBadRequest, "invalid_range"},
		{"bad date", hostAOwner, "/api/properties/11/availability?from=2026-13-01&to=" + to, http.StatusBadRequest, "invalid_range"},
		{"no role", caller{1, "", "x"}, "/api/properties/11/availability?from=" + from + "&to=" + to, http.StatusForbidden, "forbidden"},
	}
	for _, c := range cases {
		if code, resp := e.call(t, c.c, http.MethodGet, c.path, ""); code != c.want || resp["error"] != c.code {
			t.Errorf("%s: %d %v", c.name, code, resp)
		}
	}
}
