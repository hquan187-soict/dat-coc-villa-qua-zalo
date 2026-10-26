package payment

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// Happy path: RLS property + verified account -> Redis hold -> INSERT -> 201 with deposit QR.
func TestCreateHold_Created(t *testing.T) {
	hc := newHCHarness(t)
	hc.expectProperty(true, 0b1111, 0b0100)
	hc.expectPricing(true)
	hc.expectAccount(true)
	hc.expectInsert(9)
	hc.mock.ExpectCommit()

	code, resp := hc.do(t, 1, hcValidBody)
	if code != http.StatusCreated || resp["holdId"] != float64(9) || resp["amount"] != float64(500000) ||
		resp["totalAmount"] != float64(5_000_000) {
		t.Fatalf("got %d %v", code, resp)
	}
	ref, _ := resp["paymentRef"].(string)
	if !paymentRefFormat.MatchString(ref) {
		t.Fatalf("paymentRef %q not VS + 8 Crockford", ref)
	}
	qr, _ := resp["qr"].(string)
	fields, err := ParseTLV(context.Background(), qr)
	if err != nil || VerifyCRC16(qr) != nil {
		t.Fatalf("qr invalid: %v", err)
	}
	for path, want := range map[string][]string{"500000": {"54"}, ref: {"62", "08"}} {
		if got, err := ExtractNestedTag(context.Background(), fields, want...); err != nil || got != path {
			t.Errorf("tag %v = %q, %v; want %q", want, got, err, path)
		}
	}
	if !hc.held(t) {
		t.Error("redis hold not acquired")
	}
	hc.verify(t)
}

// 40-bit ref collided with an existing hold -> fresh ref, same transaction, still 201.
func TestCreateHold_RetriesPaymentRefCollision(t *testing.T) {
	hc := newHCHarness(t)
	hc.expectProperty(true, 0b1111, 0)
	hc.expectPricing(true)
	hc.expectAccount(true)
	hc.expectInsert(0)
	hc.expectInsert(10)
	hc.mock.ExpectCommit()

	if code, resp := hc.do(t, 1, hcValidBody); code != http.StatusCreated || resp["holdId"] != float64(10) {
		t.Fatalf("got %d %v", code, resp)
	}
	hc.verify(t)
}

func TestCreateHold_RejectsBeforeDB(t *testing.T) {
	cases := []struct {
		name   string
		host   int64
		body   string
		status int
		code   string
	}{
		{"no host", 0, hcValidBody, http.StatusUnauthorized, "unauthorized"},
		{"raw mask", 1, strings.Replace(hcValidBody, `"rooms":[0,1]`, `"roomMask":3`, 1), http.StatusBadRequest, "invalid_body"},
		{"ctv bank account", 1, strings.Replace(hcValidBody, `}`, `,"accountNo":"1"}`, 1), http.StatusBadRequest, "invalid_body"},
		{"room 64", 1, strings.Replace(hcValidBody, `[0,1]`, `[0,64]`, 1), http.StatusUnprocessableEntity, "invalid_rooms"},
		{"room duplicate", 1, strings.Replace(hcValidBody, `[0,1]`, `[1,1]`, 1), http.StatusUnprocessableEntity, "invalid_rooms"},
		{"no rooms", 1, strings.Replace(hcValidBody, `[0,1]`, `[]`, 1), http.StatusUnprocessableEntity, "invalid_rooms"},
		{"past check-in", 1, strings.Replace(hcValidBody, "2026-10-30", "2026-10-25", 1), http.StatusUnprocessableEntity, "invalid_dates"},
		{"checkout before", 1, strings.Replace(hcValidBody, "2026-11-01", "2026-10-30", 1), http.StatusUnprocessableEntity, "invalid_dates"},
		{"31 nights", 1, strings.Replace(hcValidBody, "2026-11-01", "2026-11-30", 1), http.StatusUnprocessableEntity, "invalid_dates"},
		{"bad date", 1, strings.Replace(hcValidBody, "2026-10-30", "30/10/2026", 1), http.StatusUnprocessableEntity, "invalid_dates"},
		{"blank guest", 1, strings.Replace(hcValidBody, "Guest A", "  ", 1), http.StatusUnprocessableEntity, "invalid_guest_name"},
		{"ctv sets deposit", 1, strings.Replace(hcValidBody, `}`, `,"depositAmount":1000}`, 1), http.StatusBadRequest, "invalid_body"},
		{"property 0", 1, strings.Replace(hcValidBody, `"propertyId":101`, `"propertyId":0`, 1), http.StatusUnprocessableEntity, "invalid_property_id"},
	}
	for _, c := range cases {
		hc := newHCHarness(t)
		if code, resp := hc.do(t, c.host, c.body); code != c.status || resp["error"] != c.code {
			t.Errorf("%s: got %d %v, want %d %s", c.name, code, resp, c.status, c.code)
		}
		if hc.held(t) {
			t.Errorf("%s: redis locked by rejected request", c.name)
		}
		hc.verify(t)
	}
}

// Every refusal before Acquire leaves Redis untouched: a foreign property id can never be locked.
func TestCreateHold_RefusedBeforeRedis(t *testing.T) {
	cases := map[string]struct {
		setup  func(hc *hcHarness)
		status int
		code   string
	}{
		"other host's property": {func(hc *hcHarness) { hc.expectProperty(false, 0, 0) }, http.StatusNotFound, "property_not_found"},
		"room already booked":   {func(hc *hcHarness) { hc.expectProperty(true, 0b1111, 0b0001) }, http.StatusConflict, "rooms_unavailable"},
		"room not sellable":     {func(hc *hcHarness) { hc.expectProperty(true, 0b0001, 0) }, http.StatusConflict, "rooms_unavailable"},
		"no pricing configured": {func(hc *hcHarness) {
			hc.expectProperty(true, 0b1111, 0)
			hc.expectPricing(false)
		}, http.StatusConflict, "pricing_not_configured"},
		"no verified account": {func(hc *hcHarness) {
			hc.expectProperty(true, 0b1111, 0)
			hc.expectPricing(true)
			hc.expectAccount(false)
		}, http.StatusConflict, "no_verified_bank_account"},
	}
	for name, c := range cases {
		hc := newHCHarness(t)
		c.setup(hc)
		hc.mock.ExpectRollback()
		if code, resp := hc.do(t, 1, hcValidBody); code != c.status || resp["error"] != c.code {
			t.Errorf("%s: got %d %v, want %d %s", name, code, resp, c.status, c.code)
		}
		if hc.held(t) {
			t.Errorf("%s: redis locked", name)
		}
		hc.verify(t)
	}
}

func TestCreateHold_RoomHeldByAnotherHold_409(t *testing.T) {
	hc := newHCHarness(t)
	if err := hc.locker.Acquire(context.Background(), 101, 0b10, []string{"20261031"}, "other-hold"); err != nil {
		t.Fatalf("seed other hold: %v", err)
	}
	hc.expectProperty(true, 0b1111, 0)
	hc.expectPricing(true)
	hc.expectAccount(true)
	hc.mock.ExpectRollback()
	if code, resp := hc.do(t, 1, hcValidBody); code != http.StatusConflict || resp["error"] != "room_held" {
		t.Fatalf("got %d %v, want 409 room_held", code, resp)
	}
	if hc.held(t) {
		t.Error("partial redis lock left behind")
	}
	hc.verify(t)
}

// INSERT fails after Redis was acquired -> rollback + compensating Release + 500.
func TestCreateHold_InsertError_ReleasesRedis(t *testing.T) {
	hc := newHCHarness(t)
	hc.expectProperty(true, 0b1111, 0)
	hc.expectPricing(true)
	hc.expectAccount(true)
	hc.expectInsert(1).WillReturnError(errors.New("conn reset"))
	hc.mock.ExpectRollback()
	if code, _ := hc.do(t, 1, hcValidBody); code != http.StatusInternalServerError {
		t.Fatalf("code = %d, want 500", code)
	}
	if hc.held(t) {
		t.Error("redis hold leaked after failed insert")
	}
	active, err := hc.locker.IsActive(context.Background(), 101, "20261031", 0b10)
	if err != nil || active {
		t.Errorf("night 2 still held: %v %v", active, err)
	}
	hc.verify(t)
}
