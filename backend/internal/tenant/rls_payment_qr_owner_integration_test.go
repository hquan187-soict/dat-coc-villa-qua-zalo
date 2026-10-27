package tenant_test

import (
	"net/http"
	"strconv"
	"testing"
)

// A CTV may only fetch the QR of a hold they created; the Host may fetch any; another Host none.
func TestPaymentQR_CTVOwnHoldOnly(t *testing.T) {
	e := setupWeek4IT(t)
	code, created := e.call(t, ctvA1, http.MethodPost, "/api/holds", holdBody(11, 3, vnDay(100), vnDay(101)))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, created)
	}
	id, _ := created["holdId"].(float64)
	path := "/api/holds/" + strconv.FormatInt(int64(id), 10) + "/payment-qr"
	cases := []struct {
		c    caller
		want int
	}{{ctvA2, http.StatusNotFound}, {hostBOwner, http.StatusNotFound}, {ctvA1, http.StatusOK}, {hostAOwner, http.StatusOK}}
	for _, c := range cases {
		code, resp := e.call(t, c.c, http.MethodPost, path, `{}`)
		if code != c.want {
			t.Errorf("%s: %d %v; want %d", c.c.sub, code, resp, c.want)
		}
		if code == http.StatusNotFound && resp["error"] != "hold_not_found" {
			t.Errorf("%s: error = %v", c.c.sub, resp["error"])
		}
	}
}
