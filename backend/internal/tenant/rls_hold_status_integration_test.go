package tenant_test

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"time"
)

// CTV sees only holds they created; the Host sees all; another Host sees nothing.
func TestHoldStatus_OwnershipAndTenant(t *testing.T) {
	e := setupWeek4IT(t)
	code, created := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 3, vnDay(70), vnDay(72)))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, created)
	}
	id, _ := created["holdId"].(float64)
	path := "/api/holds/" + strconv.FormatInt(int64(id), 10)
	cases := []struct {
		c    caller
		want int
	}{{ctvA1, http.StatusOK}, {hostAOwner, http.StatusOK}, {ctvA2, http.StatusNotFound}, {hostBOwner, http.StatusNotFound}}
	for _, c := range cases {
		if code, resp := e.call(t, c.c, http.MethodGet, path, ""); code != c.want {
			t.Errorf("%s: %d %v", c.c.sub, code, resp)
		}
	}
	code, resp := e.call(t, ctvA1, http.MethodGet, path, "")
	if code != http.StatusOK || resp["status"] != "ACTIVE" || resp["payable"] != true ||
		resp["paymentRef"] != created["paymentRef"] || resp["remainingAmount"] != created["amount"] ||
		resp["paymentFlag"] != nil || resp["bookingId"] != nil {
		t.Fatalf("status: %v", resp)
	}
	server, err := time.Parse(time.RFC3339Nano, resp["serverTime"].(string))
	if err != nil || time.Since(server).Abs() > time.Minute {
		t.Fatalf("serverTime %v: %v", resp["serverTime"], err)
	}
}

// A paid hold reads CONFIRMED with its booking; past hard TTL unpaid reads EXPIRED.
func TestHoldStatus_DerivedStates(t *testing.T) {
	e := setupWeek4IT(t)
	if code, status := e.post(t, itTokenA, itBody(t, itKeyA)); code != http.StatusOK || status != payment.StatusConfirmed {
		t.Fatalf("pay seeded hold: %d %s", code, status)
	}
	var paidID, oldID int64
	e.execAs(t, 1, insertExpiredHoldSQL, int64(0b1000), vnDay(80), vnDay(81), "idem-exp-st", "VS0000W4AC")
	paidID, oldID = e.holdID(t, 1, itRef), e.holdID(t, 1, "VS0000W4AC")
	code, resp := e.call(t, hostAOwner, http.MethodGet, "/api/holds/"+strconv.FormatInt(paidID, 10), "")
	if code != http.StatusOK || resp["status"] != "CONFIRMED" || resp["bookingId"] == nil || resp["payable"] != false {
		t.Fatalf("paid hold: %d %v", code, resp)
	}
	code, resp = e.call(t, hostAOwner, http.MethodGet, "/api/holds/"+strconv.FormatInt(oldID, 10), "")
	if code != http.StatusOK || resp["status"] != "EXPIRED" || resp["payable"] != false {
		t.Fatalf("expired hold: %d %v", code, resp)
	}
}
