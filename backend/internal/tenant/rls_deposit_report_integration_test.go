package tenant_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

// Host-only deposit report: own holds only, LATE_PAYMENT/OVERPAID flags, keyset pages that
// neither repeat nor skip rows.
func TestDepositReport_FlagsTenantAndPaging(t *testing.T) {
	e := setupWeek4IT(t)
	// Seeded itRef: pay 600k of 500k -> CONFIRMED + OVERPAID.
	if code, status := e.post(t, itTokenA, signedDeposit(t, itKeyA, itRef, "FT-W4-OVER", 600000)); code != http.StatusOK || status != payment.StatusConfirmed {
		t.Fatalf("overpay: %d %s", code, status)
	}
	// Expired hold, then money arrives -> LATE_PAYMENT.
	e.execAs(t, 1, insertExpiredHoldSQL, int64(0b1000), vnDay(90), vnDay(91), "idem-late-rep", "VS0000W4AD")
	if code, status := e.post(t, itTokenA, signedDeposit(t, itKeyA, "VS0000W4AD", "FT-W4-LATE", 100000)); code != http.StatusOK || status != payment.StatusLatePayment {
		t.Fatalf("late: %d %s", code, status)
	}
	// One ACTIVE hold per host (host B's must never show up for A).
	if code, resp := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 2, vnDay(92), vnDay(93))); code != http.StatusCreated {
		t.Fatalf("hold A: %d %v", code, resp)
	}
	if code, resp := e.call(t, hostBOwner, http.MethodPost, "/api/holds", holdBody(22, 2, vnDay(92), vnDay(93))); code != http.StatusCreated {
		t.Fatalf("hold B: %d %v", code, resp)
	}

	q := url.Values{"from": {vnDay(-1)}, "to": {vnDay(0)}, "limit": {"2"}}
	seen := map[string]map[string]any{}
	pages := 0
	for {
		code, resp := e.call(t, hostAOwner, http.MethodGet, "/api/reports/deposits?"+q.Encode(), "")
		if code != http.StatusOK {
			t.Fatalf("report page %d: %d %v", pages, code, resp)
		}
		items, _ := resp["items"].([]any)
		for _, it := range items {
			row, _ := it.(map[string]any)
			ref, _ := row["paymentRef"].(string)
			if _, dup := seen[ref]; dup {
				t.Fatalf("row %s repeated across pages", ref)
			}
			seen[ref] = row
		}
		pages++
		next, _ := resp["nextCursor"].(string)
		if next == "" {
			break
		}
		q.Set("cursor", next)
	}
	if len(seen) != 3 || pages != 2 {
		t.Fatalf("rows=%d pages=%d: %v", len(seen), pages, seen)
	}
	if r := seen[itRef]; r["status"] != "CONFIRMED" || r["paymentFlag"] != "OVERPAID" || r["receivedAmount"] != float64(600000) || r["bookingId"] == nil || r["propertyName"] != "Villa A" {
		t.Errorf("overpaid row = %v", r)
	}
	if r := seen["VS0000W4AD"]; r["status"] != "LATE_PAYMENT" || r["paymentFlag"] != "LATE_PAYMENT" {
		t.Errorf("late row = %v", r)
	}
	for _, r := range seen {
		if _, leak := r["guestName"]; leak {
			t.Fatalf("report must not carry guest names: %v", r)
		}
	}
}

func TestDepositReport_RoleAndValidation(t *testing.T) {
	e := setupWeek4IT(t)
	ok := "/api/reports/deposits?from=" + vnDay(-7) + "&to=" + vnDay(0)
	cases := []struct {
		name string
		c    caller
		path string
		want int
	}{
		{"ctv forbidden", ctvA1, ok, http.StatusForbidden},
		{"host ok", hostAOwner, ok, http.StatusOK},
		{"range > 366 days", hostAOwner, "/api/reports/deposits?from=" + vnDay(-400) + "&to=" + vnDay(0), http.StatusBadRequest},
		{"limit 0", hostAOwner, ok + "&limit=0", http.StatusBadRequest},
		{"limit 201", hostAOwner, ok + "&limit=201", http.StatusBadRequest},
		{"tampered cursor", hostAOwner, ok + "&cursor=zzz", http.StatusBadRequest},
	}
	for _, c := range cases {
		if code, resp := e.call(t, c.c, http.MethodGet, c.path, ""); code != c.want {
			t.Errorf("%s: %d %v", c.name, code, resp)
		}
	}
}
