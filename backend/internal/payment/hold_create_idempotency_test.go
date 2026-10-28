package payment

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/booking"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const hcKey = "2f1c9a7e-5b3d-4e8a-9c11-0d6f3a2b7e44"

// hcParams mirrors hcValidBody after validation (nights do not enter the hash).
var hcParams = HoldParams{PropertyID: 101, RoomMask: 0b11, CheckIn: "2026-10-30", CheckOut: "2026-11-01",
	GuestName: "Guest A"}

func (hc *hcHarness) doKey(t *testing.T, key, body string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/holds", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(IdempotencyKeyHeader, key)
	req = req.WithContext(tenant.WithHostID(req.Context(), 1))
	rec := httptest.NewRecorder()
	hc.mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return rec.Code, resp, rec.Header().Get("Idempotent-Replayed")
}

// expectKeyLookup: BEGIN -> RLS host -> advisory lock on (host, key) -> hold by client key.
func (hc *hcHarness) expectKeyLookup(rows *pgxmock.Rows) {
	hc.mock.ExpectBegin()
	hc.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	hc.mock.ExpectExec(regexp.QuoteMeta(holdKeyLockSQL)).WithArgs(holdKeyLockID(1, hcKey)).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	hc.mock.ExpectQuery(regexp.QuoteMeta(selectHoldByClientKeySQL)).WithArgs(hcKey).WillReturnRows(rows)
}

func keyedHoldRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id", "payment_ref", "status", "required_amount", "received_amount",
		"total_amount", "soft_expires_at", "hard_expires_at", "request_hash"})
}

// First use of a key: normal create, key + payload hash stored with the hold.
func TestCreateHoldKey_FirstUse_StoresKeyAndHash(t *testing.T) {
	hc := newHCHarness(t)
	hc.expectKeyLookup(keyedHoldRows())
	hc.mock.ExpectQuery(regexp.QuoteMeta(selectPropertyAllowedSQL)).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"allowed_mask"}).AddRow(int64(0b1111)))
	hc.mock.ExpectQuery(regexp.QuoteMeta(booking.SelectBookedOverlapSQL)).WithArgs(int64(101), "2026-10-30", "2026-11-01").
		WillReturnRows(pgxmock.NewRows([]string{"booked"}).AddRow(int64(0)))
	hc.expectPricing(true)
	hc.expectAccount(true)
	hc.mock.ExpectQuery(regexp.QuoteMeta(insertHoldSQL)).
		WithArgs(int64(101), int64(1), int64(0b11), "2026-10-30", "2026-11-01",
			hcNow.Add(holdlock.SoftTTL), hcNow.Add(holdlock.HardTTL),
			pgxmock.AnyArg(), "Guest A", pgxmock.AnyArg(), int64(500000), int64(5_000_000), hcKey, holdRequestHash(hcParams), nil).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(9)))
	hc.mock.ExpectCommit()

	code, resp, replayed := hc.doKey(t, hcKey, hcValidBody)
	if code != http.StatusCreated || resp["holdId"] != float64(9) || replayed != "" {
		t.Fatalf("got %d %v replayed=%q", code, resp, replayed)
	}
	if !hc.held(t) {
		t.Error("redis hold not acquired")
	}
	hc.verify(t)
}

// Retry with the same key + payload: same hold back, no new Redis lock, no INSERT.
// [1,0] and [0,1] are the same rooms -> same payload.
func TestCreateHoldKey_Replay_NoSecondLock(t *testing.T) {
	hc := newHCHarness(t)
	hc.expectKeyLookup(keyedHoldRows().AddRow(int64(9), whRef, "ACTIVE", int64(500000), int64(0), int64(5_000_000),
		hcNow.Add(10*time.Minute), hcNow.Add(13*time.Minute), holdRequestHash(hcParams)))
	hc.expectAccount(true)
	hc.mock.ExpectCommit()

	body := strings.Replace(hcValidBody, "[0,1]", "[1,0]", 1)
	code, resp, replayed := hc.doKey(t, hcKey, body)
	if code != http.StatusCreated || resp["holdId"] != float64(9) || resp["paymentRef"] != whRef ||
		resp["amount"] != float64(500000) || resp["totalAmount"] != float64(5_000_000) || replayed != "true" {
		t.Fatalf("got %d %v replayed=%q", code, resp, replayed)
	}
	if hc.held(t) {
		t.Error("replay acquired a Redis lock")
	}
	hc.verify(t)
}

func TestCreateHoldKey_ReplayRefusals(t *testing.T) {
	other := hcParams
	other.RoomMask = 0b100
	cases := map[string]struct {
		hash   []byte
		status string
		soft   time.Time
		code   int
		errMsg string
	}{
		"different payload": {holdRequestHash(other), "ACTIVE", hcNow.Add(time.Minute), http.StatusUnprocessableEntity, "idempotency_key_reused"},
		"past soft TTL":     {holdRequestHash(hcParams), "ACTIVE", hcNow.Add(-time.Second), http.StatusConflict, "hold_not_payable"},
		"already confirmed": {holdRequestHash(hcParams), "CONFIRMED", hcNow.Add(time.Minute), http.StatusConflict, "hold_not_payable"},
	}
	for name, c := range cases {
		hc := newHCHarness(t)
		hc.expectKeyLookup(keyedHoldRows().AddRow(int64(9), whRef, c.status, int64(500000), int64(0), int64(5_000_000),
			c.soft, c.soft.Add(3*time.Minute), c.hash))
		hc.mock.ExpectRollback()
		if code, resp, _ := hc.doKey(t, hcKey, hcValidBody); code != c.code || resp["error"] != c.errMsg {
			t.Errorf("%s: got %d %v, want %d %s", name, code, resp, c.code, c.errMsg)
		}
		hc.verify(t)
	}
}

func TestCreateHoldKey_InvalidFormat_400(t *testing.T) {
	for _, key := range []string{"short", strings.Repeat("a", 65), "has space key", "uuid/with/slash"} {
		hc := newHCHarness(t)
		if code, resp, _ := hc.doKey(t, key, hcValidBody); code != http.StatusBadRequest || resp["error"] != "invalid_idempotency_key" {
			t.Errorf("%q: got %d %v", key, code, resp)
		}
		hc.verify(t)
	}
}

// Lock id is per (host, key): the same key from two Hosts never serializes or collides.
func TestHoldKeyLockIDScopedByHost(t *testing.T) {
	first, again, otherHost := holdKeyLockID(1, hcKey), holdKeyLockID(1, hcKey), holdKeyLockID(2, hcKey)
	if first == otherHost {
		t.Fatal("lock id ignores host")
	}
	if first != again {
		t.Fatal("lock id not deterministic")
	}
}
