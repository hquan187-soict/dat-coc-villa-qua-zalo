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

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const qrURL = "/api/holds/55/payment-qr"

var qrNow = time.Date(2026, 10, 26, 10, 10, 0, 0, time.UTC)

type qrHarness struct {
	mock pgxmock.PgxPoolIface
	mux  *http.ServeMux
}

func newQRHarness(t *testing.T) *qrHarness {
	t.Helper()
	mock := newMockDB(t)
	t.Cleanup(mock.Close)
	h := NewHoldPaymentQRHandler(mock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return qrNow }
	mux := http.NewServeMux()
	h.Register(mux)
	return &qrHarness{mock: mock, mux: mux}
}

// do sends body as host (0 = unauthenticated) and returns status + decoded JSON.
func (q *qrHarness) do(t *testing.T, host int64, contentType, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, qrURL, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if host > 0 {
		req = req.WithContext(tenant.WithHostID(req.Context(), host))
	}
	rec := httptest.NewRecorder()
	q.mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return rec.Code, resp
}

// expectHold returns a hold whose soft TTL (UI countdown, QR cut-off) ends at softExpires;
// hard TTL = soft + 3' grace for late bank webhooks.
func (q *qrHarness) expectHold(status string, received int64, softExpires time.Time) {
	q.mock.ExpectBegin()
	q.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	q.mock.ExpectQuery(regexp.QuoteMeta(selectPayableHoldSQL)).WithArgs(int64(55)).
		WillReturnRows(pgxmock.NewRows([]string{"payment_ref", "status", "required_amount", "received_amount", "soft_expires_at", "hard_expires_at"}).
			AddRow(whRef, status, int64(500000), received, softExpires, softExpires.Add(3*time.Minute)))
}

func (q *qrHarness) verify(t *testing.T) {
	t.Helper()
	if err := q.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("db expectations: %v", err)
	}
}

// Deposit 300k of 500k -> QR for the 200k remainder to the Host's VERIFIED account.
func TestHoldPaymentQR_Remainder(t *testing.T) {
	q := newQRHarness(t)
	q.expectHold("ACTIVE", 300000, qrNow.Add(5*time.Minute))
	q.mock.ExpectQuery(regexp.QuoteMeta(selectVerifiedBankAccountSQL)).WithArgs(int64(0)).
		WillReturnRows(pgxmock.NewRows([]string{"bank_bin", "account_no"}).AddRow("970436", "0123456789"))
	q.mock.ExpectCommit()

	code, resp := q.do(t, 7, "application/json", `{}`)
	if code != http.StatusOK || resp["amount"] != float64(200000) || resp["paymentRef"] != whRef ||
		resp["softExpiresAt"] != qrNow.Add(5*time.Minute).Format(time.RFC3339) {
		t.Fatalf("got %d %v", code, resp)
	}
	qr, _ := resp["qr"].(string)
	if err := VerifyCRC16(qr); err != nil {
		t.Fatalf("crc: %v", err)
	}
	fields, err := ParseTLV(context.Background(), qr)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for path, want := range map[string]string{"54": "200000", "62.08": whRef, "38.01.01": "0123456789", "38.01.00": "970436"} {
		got, err := ExtractNestedTag(context.Background(), fields, strings.Split(path, ".")...)
		if err != nil || got != want {
			t.Errorf("tag %s = %q, %v; want %q", path, got, err, want)
		}
	}
	q.verify(t)
}

func TestHoldPaymentQR_RejectsBeforeDB(t *testing.T) {
	cases := []struct {
		name, ct, body string
		host           int64
		status         int
	}{
		{"no host", "application/json", `{}`, 0, http.StatusUnauthorized},
		{"ctv account number", "application/json", `{"accountNo":"999999"}`, 7, http.StatusBadRequest},
		{"account smuggled next to id", "application/json", `{"bankAccountId":1,"bankBin":"970436"}`, 7, http.StatusBadRequest},
		{"negative account id", "application/json", `{"bankAccountId":-1}`, 7, http.StatusBadRequest},
		{"form upload", "multipart/form-data; boundary=x", `{}`, 7, http.StatusUnsupportedMediaType},
	}
	for _, c := range cases {
		q := newQRHarness(t)
		if code, _ := q.do(t, c.host, c.ct, c.body); code != c.status {
			t.Errorf("%s: code = %d, want %d", c.name, code, c.status)
		}
		q.verify(t)
	}
}

func TestHoldPaymentQR_NotPayable(t *testing.T) {
	cases := map[string]struct {
		status   string
		received int64
		soft     time.Time
	}{
		"confirmed": {"CONFIRMED", 500000, qrNow.Add(time.Minute)},
		// After the 15' countdown no new QR, even inside the 3' webhook grace: a transfer
		// started now would land after hard TTL -> LATE_PAYMENT.
		"past soft TTL":  {"ACTIVE", 300000, qrNow.Add(-time.Second)},
		"past hard TTL":  {"ACTIVE", 300000, qrNow.Add(-3*time.Minute - time.Second)},
		"nothing to pay": {"ACTIVE", 500000, qrNow.Add(time.Minute)},
	}
	for name, c := range cases {
		q := newQRHarness(t)
		q.expectHold(c.status, c.received, c.soft)
		q.mock.ExpectRollback()
		if code, resp := q.do(t, 7, "application/json", `{}`); code != http.StatusConflict || resp["error"] != "hold_not_payable" {
			t.Errorf("%s: got %d %v, want 409 hold_not_payable", name, code, resp)
		}
		q.verify(t)
	}
}

func TestHoldPaymentQR_NoVerifiedAccountOrHold(t *testing.T) {
	q := newQRHarness(t)
	q.expectHold("ACTIVE", 0, qrNow.Add(time.Minute))
	q.mock.ExpectQuery(regexp.QuoteMeta(selectVerifiedBankAccountSQL)).WithArgs(int64(3)).WillReturnError(pgx.ErrNoRows)
	q.mock.ExpectRollback()
	if code, resp := q.do(t, 7, "application/json", `{"bankAccountId":3}`); code != http.StatusConflict || resp["error"] != "no_verified_bank_account" {
		t.Errorf("no account: got %d %v", code, resp)
	}
	q.verify(t)

	q = newQRHarness(t)
	q.mock.ExpectBegin()
	q.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	q.mock.ExpectQuery(regexp.QuoteMeta(selectPayableHoldSQL)).WithArgs(int64(55)).WillReturnError(pgx.ErrNoRows)
	q.mock.ExpectRollback()
	if code, resp := q.do(t, 7, "application/json", `{}`); code != http.StatusNotFound || resp["error"] != "hold_not_found" {
		t.Errorf("no hold: got %d %v", code, resp)
	}
	q.verify(t)
}
