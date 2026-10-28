package tenant_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const cccdBody = `{"idNumber":"001099012345","fullName":"Nguyễn Văn A"}`

// Only the tenant's own confirmed bookings can be checked in; another host's id is 404.
func TestCheckin_TenantScopedAndStoresEncrypted(t *testing.T) {
	e := setupCheckinIT(t)
	e.seedBooking(t, 1, 701, 11, "Khach A", 0, 2) // today..+2, in window
	e.seedBooking(t, 2, 702, 22, "Khach B", 0, 2)

	if code, out := e.call(t, ctvA1, http.MethodPost, "/api/bookings/702/checkin", cccdBody); code != http.StatusNotFound || out["error"] != "booking_not_found" {
		t.Fatalf("cross-host checkin = %d %v", code, out)
	}
	if code, _ := e.call(t, ctvA1, http.MethodPost, "/api/bookings/701/checkin", cccdBody); code != http.StatusNoContent {
		t.Fatalf("ctv checkin own tenant = %d", code)
	}
	if ok, by := e.checkinState(t, 1, 701); !ok || by != "ctv_a1" {
		t.Fatalf("checked_in = %v by %q", ok, by)
	}
	// CCCD stored encrypted, not plaintext (read within the tenant scope: RLS needs the host GUC).
	var enc []byte
	if err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id_number_enc FROM bookings WHERE id = 701`).Scan(&enc)
	}); err != nil {
		t.Fatalf("read enc: %v", err)
	}
	if len(enc) == 0 || strings.Contains(string(enc), "001099012345") {
		t.Fatalf("CCCD not stored encrypted: %q", enc)
	}
	if strings.Contains(e.logs.String(), "001099012345") || strings.Contains(e.logs.String(), "Nguyễn Văn A") {
		t.Fatalf("logs leak PII: %s", e.logs.String())
	}
}

// V8/C3: CTV cannot re-check-in; Host can overwrite.
func TestCheckin_RecheckInRules(t *testing.T) {
	e := setupCheckinIT(t)
	e.seedBooking(t, 1, 710, 11, "Khach", 0, 2)
	if code, _ := e.call(t, ctvA1, http.MethodPost, "/api/bookings/710/checkin", cccdBody); code != http.StatusNoContent {
		t.Fatalf("first checkin = %d", code)
	}
	if code, out := e.call(t, ctvA2, http.MethodPost, "/api/bookings/710/checkin", cccdBody); code != http.StatusConflict || out["error"] != "already_checked_in" {
		t.Fatalf("ctv recheck = %d %v", code, out)
	}
	if code, _ := e.call(t, hostAOwner, http.MethodPost, "/api/bookings/710/checkin", cccdBody); code != http.StatusNoContent {
		t.Fatalf("host overwrite = %d", code)
	}
	if _, by := e.checkinState(t, 1, 710); by != "host_a" {
		t.Fatalf("overwrite by = %q", by)
	}
}

// C2: outside [check_in-1, check_out) the booking is not checkable.
func TestCheckin_WindowEnforced(t *testing.T) {
	e := setupCheckinIT(t)
	e.seedBooking(t, 1, 720, 11, "Future", 3, 5) // starts in 3 days: too early
	e.seedBooking(t, 1, 721, 11, "Past", -5, -1) // already ended
	e.seedBooking(t, 1, 722, 11, "Eve", 1, 3)    // check_in tomorrow: eve allowed (check_in-1 = today)
	for _, id := range []int64{720, 721} {
		if code, out := e.call(t, ctvA1, http.MethodPost, fmt.Sprintf("/api/bookings/%d/checkin", id), cccdBody); code != http.StatusConflict || out["error"] != "checkin_not_allowed" {
			t.Fatalf("booking %d out of window = %d %v", id, code, out)
		}
	}
	if code, _ := e.call(t, ctvA1, http.MethodPost, "/api/bookings/722/checkin", cccdBody); code != http.StatusNoContent {
		t.Fatalf("eve-of check-in = %d", code)
	}
}

// Two CTVs checking the same booking at once -> exactly one succeeds (row lock).
func TestCheckin_ConcurrentOneWins(t *testing.T) {
	e := setupCheckinIT(t)
	e.seedBooking(t, 1, 730, 11, "Khach", 0, 2)
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i], _ = e.call(t, ctvA1, http.MethodPost, "/api/bookings/730/checkin", cccdBody)
		}()
	}
	wg.Wait()
	ok, conflict := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusNoContent:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 3 {
		t.Fatalf("concurrent: ok=%d conflict=%d codes=%v", ok, conflict, codes)
	}
}

// Arrivals: confirmed stays for a VN day, own tenant only, no CCCD/checked_in_by.
func TestArrivals_TenantDayScoped(t *testing.T) {
	e := setupCheckinIT(t)
	e.seedBooking(t, 1, 740, 11, "Khach Nay", 0, 2)
	e.seedBooking(t, 1, 741, 11, "Khach Mai", 1, 3)
	e.seedBooking(t, 2, 742, 22, "Khach B", 0, 2)
	e.call(t, ctvA1, http.MethodPost, "/api/bookings/740/checkin", cccdBody)

	code, out := e.call(t, ctvA1, http.MethodGet, "/api/bookings/arrivals", "")
	arr, _ := out["arrivals"].([]any)
	if code != http.StatusOK || len(arr) != 1 {
		t.Fatalf("arrivals today = %d %v", code, out)
	}
	a, _ := arr[0].(map[string]any)
	// 740 was checked in above, so guest_name is now the name from the CCCD, and checkedInAt is set.
	if a["bookingId"] != float64(740) || a["propertyName"] != "Villa A" || a["guestName"] != "Nguyễn Văn A" || a["checkedInAt"] == nil {
		t.Fatalf("arrival = %v", a)
	}
	if _, hasCccd := a["idNumber"]; hasCccd {
		t.Fatal("arrivals leak CCCD")
	}
	if _, hasBy := a["checkedInBy"]; hasBy {
		t.Fatal("arrivals leak checked_in_by")
	}
	// Explicit date within the allowed window.
	tomorrow := vnDay(1)
	if code, out := e.call(t, hostAOwner, http.MethodGet, "/api/bookings/arrivals?date="+tomorrow, ""); code != http.StatusOK || len(out["arrivals"].([]any)) != 1 {
		t.Fatalf("arrivals tomorrow = %d %v", code, out)
	}
	// Dates outside [yesterday, tomorrow] are refused.
	if code, _ := e.call(t, hostAOwner, http.MethodGet, "/api/bookings/arrivals?date="+vnDay(5), ""); code != http.StatusBadRequest {
		t.Fatalf("far date = %d", code)
	}
}

// Arrivals require Host or CTV role.
func TestArrivals_RoleGate(t *testing.T) {
	e := setupCheckinIT(t)
	req := caller{1, "", "nobody"}
	if code, out := e.call(t, req, http.MethodGet, "/api/bookings/arrivals", ""); code != http.StatusForbidden || out["error"] != "forbidden" {
		t.Fatalf("no role = %d %v", code, out)
	}
}
