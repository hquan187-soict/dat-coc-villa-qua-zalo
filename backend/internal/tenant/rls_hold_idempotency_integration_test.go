package tenant_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/payment"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const itClientKey = "c0ffee00-1111-4222-8333-444455556666"

type keyedResult struct {
	code     int
	holdID   float64
	errCode  string
	replayed string
}

func createHoldWithKey(t *testing.T, e *itEnv, host, property int64, rooms, key string) keyedResult {
	t.Helper()
	in, out, _ := holdDates()
	body := fmt.Sprintf(`{"propertyId":%d,"rooms":%s,"checkIn":"%s","checkOut":"%s","guestName":"Guest Key","depositAmount":400000}`,
		property, rooms, in, out)
	mux := http.NewServeMux()
	payment.NewHoldCreateHandler(e.pool, e.locker, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/holds", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(payment.IdempotencyKeyHeader, key)
	req = req.WithContext(tenant.WithHostID(req.Context(), host))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Errorf("decode response: %v", err)
	}
	holdID, _ := resp["holdId"].(float64)
	errCode, _ := resp["error"].(string)
	return keyedResult{rec.Code, holdID, errCode, rec.Header().Get("Idempotent-Replayed")}
}

// Two concurrent retries with one key -> one hold row, both 201 with the same holdId.
func TestHoldIdempotency_ConcurrentSameKey_OneHold(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	results := make([]keyedResult, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = createHoldWithKey(t, e, 1, 11, "[2]", itClientKey)
		}()
	}
	wg.Wait()

	a, b := results[0], results[1]
	if a.code != http.StatusCreated || b.code != http.StatusCreated || a.holdID == 0 || a.holdID != b.holdID {
		t.Fatalf("results = %+v, want both 201 with one holdId", results)
	}
	if (a.replayed == "true") == (b.replayed == "true") {
		t.Fatalf("exactly one response must be a replay: %+v", results)
	}
	if n := countAs(t, e, 1, countHoldsSQL); n != 2 { // seeded itRef hold + one keyed hold
		t.Fatalf("host A holds = %d, want 2", n)
	}
}

func TestHoldIdempotency_KeyReusedWithOtherRooms_422(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	if r := createHoldWithKey(t, e, 1, 11, "[2]", itClientKey); r.code != http.StatusCreated {
		t.Fatalf("first: %+v", r)
	}
	if r := createHoldWithKey(t, e, 1, 11, "[3]", itClientKey); r.code != http.StatusUnprocessableEntity || r.errCode != "idempotency_key_reused" {
		t.Fatalf("reuse: %+v, want 422 idempotency_key_reused", r)
	}
	if n := countAs(t, e, 1, countHoldsSQL); n != 2 {
		t.Fatalf("host A holds = %d, want 2", n)
	}
}

// Keys are scoped per Host: host B reusing host A's key gets its own hold.
func TestHoldIdempotency_SameKeyTwoHosts_Independent(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	seedBankAccount(t, e, 2, "970415", "333333", true)
	a := createHoldWithKey(t, e, 1, 11, "[2]", itClientKey)
	b := createHoldWithKey(t, e, 2, 22, "[2]", itClientKey)
	if a.code != http.StatusCreated || b.code != http.StatusCreated || a.holdID == b.holdID || b.replayed != "" {
		t.Fatalf("host A %+v, host B %+v; want two independent 201", a, b)
	}
}
