package payment

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/pashagolub/pgxmock/v4"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/booking"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// hcNow = 10:00 Vietnam time on 2026-10-26; the hold is for nights 30 and 31 Oct.
var hcNow = time.Date(2026, 10, 26, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))

// No depositAmount: the server quotes it. Fri + Sat nights x 2 rooms x 1,250,000 weekend rate
// = 5,000,000 total; 10% deposit = 500,000.
const hcValidBody = `{"propertyId":101,"rooms":[0,1],"checkIn":"2026-10-30","checkOut":"2026-11-01","guestName":"Guest A"}`

type hcHarness struct {
	mock   pgxmock.PgxPoolIface
	locker *holdlock.DualTTLLocker
	mux    *http.ServeMux
}

func newHCHarness(t *testing.T) *hcHarness {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	locker := holdlock.NewDualTTLLocker(client, "test")
	mock := newMockDB(t)
	t.Cleanup(mock.Close)
	h := NewHoldCreateHandler(mock, locker, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return hcNow }
	mux := http.NewServeMux()
	h.Register(mux)
	return &hcHarness{mock: mock, locker: locker, mux: mux}
}

func (hc *hcHarness) do(t *testing.T, host int64, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/holds", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if host > 0 {
		req = req.WithContext(tenant.WithHostID(req.Context(), host))
	}
	rec := httptest.NewRecorder()
	hc.mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return rec.Code, resp
}

// expectProperty: BEGIN -> RLS host 1 -> property 101 allowed mask (absent when found=false) ->
// rooms booked on the requested nights (occupied).
func (hc *hcHarness) expectProperty(found bool, allowed, occupied int64) {
	hc.mock.ExpectBegin()
	hc.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	rows := pgxmock.NewRows([]string{"allowed_mask"})
	if found {
		rows.AddRow(allowed)
	}
	hc.mock.ExpectQuery(regexp.QuoteMeta(selectPropertyAllowedSQL)).WithArgs(int64(101)).WillReturnRows(rows)
	if found {
		hc.mock.ExpectQuery(regexp.QuoteMeta(booking.SelectBookedOverlapSQL)).WithArgs(int64(101), "2026-10-30", "2026-11-01").
			WillReturnRows(pgxmock.NewRows([]string{"booked"}).AddRow(occupied))
	}
}

// expectPricing: property_pricing row (absent when found=false) + no rate overrides.
func (hc *hcHarness) expectPricing(found bool) {
	rows := pgxmock.NewRows([]string{"weekday_rate", "weekend_rate", "deposit_percent"})
	if found {
		rows.AddRow(int64(1_000_000), int64(1_250_000), int64(10))
	}
	hc.mock.ExpectQuery(regexp.QuoteMeta(selectPricingSQL)).WithArgs(int64(101)).WillReturnRows(rows)
	if found {
		hc.mock.ExpectQuery(regexp.QuoteMeta(selectRateOverridesSQL)).WithArgs(int64(101), "2026-10-30", "2026-11-01").
			WillReturnRows(pgxmock.NewRows([]string{"night", "rate"}))
	}
}

func (hc *hcHarness) expectAccount(found bool) {
	rows := pgxmock.NewRows([]string{"bank_bin", "account_no"})
	if found {
		rows.AddRow("970436", "0123456789")
	}
	hc.mock.ExpectQuery(regexp.QuoteMeta(selectVerifiedBankAccountSQL)).WithArgs(int64(0)).WillReturnRows(rows)
}

// expectInsert: one INSERT ... ON CONFLICT (payment_ref) DO NOTHING; id 0 = ref collision.
// No Idempotency-Key header -> client key and request hash are NULL.
func (hc *hcHarness) expectInsert(id int64) *pgxmock.ExpectedQuery {
	rows := pgxmock.NewRows([]string{"id"})
	if id > 0 {
		rows.AddRow(id)
	}
	return hc.mock.ExpectQuery(regexp.QuoteMeta(insertHoldSQL)).
		WithArgs(int64(101), int64(1), int64(0b11), "2026-10-30", "2026-11-01",
			hcNow.Add(holdlock.SoftTTL), hcNow.Add(holdlock.HardTTL),
			pgxmock.AnyArg(), "Guest A", pgxmock.AnyArg(), int64(500000), int64(5_000_000), nil, nil, nil).
		WillReturnRows(rows)
}

// held reports whether room 0 of property 101 is locked for the first night.
func (hc *hcHarness) held(t *testing.T) bool {
	t.Helper()
	active, err := hc.locker.IsActive(context.Background(), 101, "20261030", 0b01)
	if err != nil {
		t.Fatalf("is active: %v", err)
	}
	return active
}

func (hc *hcHarness) verify(t *testing.T) {
	t.Helper()
	if err := hc.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("db expectations: %v", err)
	}
}
