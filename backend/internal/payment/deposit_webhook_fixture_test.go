package payment

import (
	"context"
	"encoding/json"
	"fmt"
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

	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	whHost    = int64(1)
	whHoldID  = int64(9)
	whProp    = int64(101)
	whMask    = uint64(0b0011)
	whIdem    = "idem-1"
	whRef     = "VS7K3M9QX2"
	whBankRef = "FT26103000001"
	whEventID = "payos:1:FT26103000001"
)

var (
	whNights = []string{"20261030", "20261031"}
	whTxAt   = time.Date(2026, 10, 26, 10, 16, 0, 0, time.FixedZone("ICT", 7*3600))
)

type fakeChannels struct{}

func (fakeChannels) ResolvePayOSChannel(_ context.Context, token string) (PayOSChannel, error) {
	if token != testToken {
		return PayOSChannel{}, ErrUnknownChannel
	}
	return PayOSChannel{HostID: whHost, ChecksumKey: []byte(kavChecksumKey)}, nil
}

type whFixture struct {
	mock   pgxmock.PgxPoolIface
	locker *holdlock.DualTTLLocker
	mux    *http.ServeMux
}

// newWHFixture: real Lua hold in miniredis + pgxmock DB; webhook arrives 1' after the transfer.
func newWHFixture(t *testing.T) *whFixture {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	locker := holdlock.NewDualTTLLocker(client, "test")
	if err := locker.Acquire(context.Background(), whProp, whMask, whNights, whIdem); err != nil {
		t.Fatalf("acquire hold: %v", err)
	}
	mock := newMockDB(t)
	t.Cleanup(mock.Close)
	h := NewDepositWebhookHandler(fakeChannels{}, mock, locker, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return whTxAt.Add(time.Minute) }
	mux := http.NewServeMux()
	h.Register(mux)
	return &whFixture{mock: mock, locker: locker, mux: mux}
}

func whData(amount int64) string {
	return fmt.Sprintf(`{"orderCode":1,"amount":%d,"description":"CK %s coc","accountNumber":"0123456789","reference":"%s","transactionDateTime":"%s","currency":"VND","paymentLinkId":"x","code":"00","desc":"ok"}`,
		amount, whRef, whBankRef, whTxAt.Format("2006-01-02 15:04:05"))
}

func (f *whFixture) post(t *testing.T, token string, body []byte) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/payos/"+token, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return rec.Code, resp["status"] + resp["error"]
}

// expectHold: BEGIN -> RLS host -> dedupe insert -> hold FOR UPDATE -> verified account -> received += amount.
func (f *whFixture) expectHold(hardExpires time.Time, amount, received int64) {
	f.mock.ExpectBegin()
	f.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	f.mock.ExpectExec(regexp.QuoteMeta(insertWebhookEventSQL)).WithArgs("payos", whEventID, pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	f.mock.ExpectQuery(regexp.QuoteMeta(selectHoldByRefSQL)).WithArgs(whRef).
		WillReturnRows(pgxmock.NewRows([]string{"id", "property_id", "room_mask", "check_in", "check_out", "guest_name",
			"hard_expires_at", "status", "required_amount", "received_amount", "idempotency_key"}).
			AddRow(whHoldID, whProp, int64(whMask), "2026-10-30", "2026-11-01", "Guest A",
				hardExpires, "ACTIVE", int64(500000), int64(0), whIdem))
	f.mock.ExpectQuery(regexp.QuoteMeta(checkVerifiedBankAccountSQL)).WithArgs("0123456789").
		WillReturnRows(pgxmock.NewRows([]string{"?column?"}).AddRow(1))
	f.mock.ExpectQuery(regexp.QuoteMeta(addReceivedAmountSQL)).WithArgs(amount, whHoldID).
		WillReturnRows(pgxmock.NewRows([]string{"received_amount"}).AddRow(received))
}

func (f *whFixture) expectEventDone(status string) {
	f.mock.ExpectExec(regexp.QuoteMeta(markWebhookEventSQL)).WithArgs(whEventID, status).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	f.mock.ExpectCommit()
}

func (f *whFixture) held(t *testing.T) bool {
	t.Helper()
	active, err := f.locker.IsActive(context.Background(), whProp, whNights[0], whMask)
	if err != nil {
		t.Fatalf("is active: %v", err)
	}
	return active
}

func (f *whFixture) verifyMock(t *testing.T) {
	t.Helper()
	if err := f.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("db expectations: %v", err)
	}
}
