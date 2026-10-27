package tenant_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// Create and payment-qr answers carry serverTime (ms precision) so the countdown starts on
// server time; the Date header alone is truncated to whole seconds.
func TestHoldResponses_CarryServerTime(t *testing.T) {
	e := setupWeek4IT(t)
	code, created := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 3, vnDay(110), vnDay(111)))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, created)
	}
	id, _ := created["holdId"].(float64)
	code, qr := e.call(t, ctvA1, http.MethodPost, "/api/holds/"+strconv.FormatInt(int64(id), 10)+"/payment-qr", `{}`)
	if code != http.StatusOK {
		t.Fatalf("payment-qr: %d %v", code, qr)
	}
	for name, resp := range map[string]map[string]any{"create": created, "payment-qr": qr} {
		raw, _ := resp["serverTime"].(string)
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil || time.Since(at).Abs() > time.Minute {
			t.Errorf("%s serverTime = %q (%v)", name, raw, err)
		}
		soft, err := time.Parse(time.RFC3339Nano, resp["softExpiresAt"].(string))
		if err != nil || soft.Sub(at) > 15*time.Minute {
			t.Errorf("%s: softExpiresAt %v is more than 15' after serverTime %v", name, soft, at)
		}
	}
}
