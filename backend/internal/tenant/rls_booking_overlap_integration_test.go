package tenant_test

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/booking"
)

func holdBody(property int64, room int, in, out string) string {
	return fmt.Sprintf(`{"propertyId":%d,"rooms":[%d],"checkIn":"%s","checkOut":"%s","guestName":"Guest W0"}`, property, room, in, out)
}

// W0: a booking occupies only its own nights. Room 0 booked d40-d42 stays sellable from d42.
func TestW0_BookingBlocksOnlyItsNights(t *testing.T) {
	e := setupWeek4IT(t)
	if err := e.book(t, 1, 11, 0b0001, vnDay(40), vnDay(42)); err != nil {
		t.Fatalf("book d40-d42: %v", err)
	}
	if code, resp := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 0, vnDay(42), vnDay(44))); code != http.StatusCreated {
		t.Fatalf("hold on later nights: %d %v (room must not be blocked forever)", code, resp)
	}
	if code, resp := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 0, vnDay(41), vnDay(43))); code != http.StatusConflict || resp["error"] != "rooms_unavailable" {
		t.Fatalf("overlapping hold: %d %v", code, resp)
	}
	if err := e.book(t, 1, 11, 0b0001, vnDay(39), vnDay(41)); !errors.Is(err, booking.ErrRoomUnavailable) {
		t.Fatalf("overlapping booking err = %v", err)
	}
	if err := e.book(t, 1, 11, 0b0001, vnDay(38), vnDay(40)); err != nil {
		t.Fatalf("adjacent earlier booking: %v", err)
	}
}

// Concurrent overlapping commits on one room: exactly one wins. The occupancy read must run
// after the property FOR UPDATE lock in its own statement (fresh READ COMMITTED snapshot).
func TestW0_ConcurrentOverlappingCommits_OneWins(t *testing.T) {
	e := setupWeek4IT(t)
	const workers = 8
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// ranges d50-d52, d51-d53, ... all overlap their neighbour; i%2 pairs overlap all.
			results <- e.book(t, 1, 11, 0b0100, vnDay(50+i%2), vnDay(52+i%2))
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, booking.ErrRoomUnavailable):
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("successful overlapping commits = %d, want 1", ok)
	}
}
