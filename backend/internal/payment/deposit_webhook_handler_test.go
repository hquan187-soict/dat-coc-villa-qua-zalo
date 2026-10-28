package payment

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/booking"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Transfer at minute 16 of the hold (hard TTL ends at 18') -> booking committed + Redis released.
func TestDepositWebhook_LateWithinHardTTL_Confirms(t *testing.T) {
	f := newWHFixture(t)
	f.expectHold(whTxAt.Add(2*time.Minute), 500000, 500000)
	f.mock.ExpectQuery("SELECT allowed_mask FROM properties").WithArgs(whProp).
		WillReturnRows(pgxmock.NewRows([]string{"allowed_mask"}).AddRow(int64(0b1111)))
	f.mock.ExpectQuery(regexp.QuoteMeta(booking.SelectBookedOverlapSQL)).WithArgs(whProp, "2026-10-30", "2026-11-01").
		WillReturnRows(pgxmock.NewRows([]string{"booked"}).AddRow(int64(0)))
	f.mock.ExpectQuery("INSERT INTO bookings").WithArgs(whProp, whHost, "Guest A", []byte(nil), []byte(nil),
		"2026-10-30", "2026-11-01", int64(whMask), int64(500000)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(777)))
	f.mock.ExpectExec(regexp.QuoteMeta(confirmHoldSQL)).WithArgs(whHoldID, int64(777), "").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	f.expectEventDone(StatusConfirmed)

	code, status := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000)))
	if code != http.StatusOK || status != StatusConfirmed {
		t.Fatalf("got %d %q, want 200 %s", code, status, StatusConfirmed)
	}
	if f.held(t) {
		t.Error("redis hold still active after confirm")
	}
	f.verifyMock(t)
}

// Transfer after hard TTL (minute 19) -> money recorded, LATE_PAYMENT flag, no booking.
func TestDepositWebhook_AfterHardTTL_FlagsLatePayment(t *testing.T) {
	f := newWHFixture(t)
	f.expectHold(whTxAt.Add(-time.Minute), 500000, 500000)
	f.mock.ExpectExec(regexp.QuoteMeta(flagHoldSQL)).WithArgs(whHoldID, FlagLatePayment).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	f.expectEventDone(StatusLatePayment)

	code, status := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000)))
	if code != http.StatusOK || status != StatusLatePayment {
		t.Fatalf("got %d %q, want 200 %s", code, status, StatusLatePayment)
	}
	f.verifyMock(t)
}

// Old signature + new transactionDateTime -> 401 before any DB or Redis access.
func TestDepositWebhook_ReplayedTimestamp_Unauthorized(t *testing.T) {
	f := newWHFixture(t)
	good := whData(500000)
	sig, err := PayOSSignature([]byte(kavChecksumKey), json.RawMessage(good))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	replayed := strings.Replace(good, whTxAt.Format("2006-01-02 15:04:05"), whTxAt.Add(time.Minute).Format("2006-01-02 15:04:05"), 1)

	for name, tc := range map[string]struct {
		token string
		body  []byte
	}{
		"replayed timestamp": {testToken, envelope(replayed, sig)},
		"unknown channel":    {"tok_unknown_0123456789abcdefghijklmnopqr", envelope(good, sig)},
	} {
		if code, _ := f.post(t, tc.token, tc.body); code != http.StatusUnauthorized {
			t.Errorf("%s: code = %d, want 401", name, code)
		}
	}
	if !f.held(t) {
		t.Error("hold released by rejected webhook")
	}
	f.verifyMock(t)
}

func TestDepositWebhook_Duplicate_200Skip(t *testing.T) {
	f := newWHFixture(t)
	f.mock.ExpectBegin()
	f.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	f.mock.ExpectExec(regexp.QuoteMeta(insertWebhookEventSQL)).WithArgs("payos", whEventID, pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 0))
	f.mock.ExpectCommit()

	code, status := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000)))
	if code != http.StatusOK || status != StatusDuplicate {
		t.Fatalf("got %d %q, want 200 %s", code, status, StatusDuplicate)
	}
	f.verifyMock(t)
}

// Infra failure -> rollback (dedupe row undone) + 500 so PayOS retries.
func TestDepositWebhook_DBError_RollsBack500(t *testing.T) {
	f := newWHFixture(t)
	f.mock.ExpectBegin()
	f.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	f.mock.ExpectExec(regexp.QuoteMeta(insertWebhookEventSQL)).WithArgs("payos", whEventID, pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	f.mock.ExpectQuery(regexp.QuoteMeta(selectHoldByRefSQL)).WithArgs(whRef).WillReturnError(errors.New("conn reset"))
	f.mock.ExpectRollback()

	if code, _ := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000))); code != http.StatusInternalServerError {
		t.Fatalf("code = %d, want 500", code)
	}
	f.verifyMock(t)
}

// Paid into an unverified/unknown accountNumber -> ACCOUNT_MISMATCH, zero received_amount credited.
func TestDepositWebhook_AccountMismatch_FailsClosed(t *testing.T) {
	f := newWHFixture(t)
	f.mock.ExpectBegin()
	f.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	f.mock.ExpectExec(regexp.QuoteMeta(insertWebhookEventSQL)).WithArgs("payos", whEventID, pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	f.mock.ExpectQuery(regexp.QuoteMeta(selectHoldByRefSQL)).WithArgs(whRef).
		WillReturnRows(pgxmock.NewRows([]string{"id", "property_id", "room_mask", "check_in", "check_out", "guest_name",
			"hard_expires_at", "status", "required_amount", "received_amount", "idempotency_key"}).
			AddRow(whHoldID, whProp, int64(whMask), "2026-10-30", "2026-11-01", "Guest A",
				whTxAt.Add(2*time.Minute), "ACTIVE", int64(500000), int64(0), whIdem))
	f.mock.ExpectQuery(regexp.QuoteMeta(checkVerifiedBankAccountSQL)).WithArgs("0123456789").
		WillReturnError(errors.New("no rows in result set"))
	f.mock.ExpectRollback()

	// Also verify pgx.ErrNoRows returns 200 ACCOUNT_MISMATCH without crediting received_amount.
	f2 := newWHFixture(t)
	f2.mock.ExpectBegin()
	f2.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	f2.mock.ExpectExec(regexp.QuoteMeta(insertWebhookEventSQL)).WithArgs("payos", whEventID, pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	f2.mock.ExpectQuery(regexp.QuoteMeta(selectHoldByRefSQL)).WithArgs(whRef).
		WillReturnRows(pgxmock.NewRows([]string{"id", "property_id", "room_mask", "check_in", "check_out", "guest_name",
			"hard_expires_at", "status", "required_amount", "received_amount", "idempotency_key"}).
			AddRow(whHoldID, whProp, int64(whMask), "2026-10-30", "2026-11-01", "Guest A",
				whTxAt.Add(2*time.Minute), "ACTIVE", int64(500000), int64(0), whIdem))
	f2.mock.ExpectQuery(regexp.QuoteMeta(checkVerifiedBankAccountSQL)).WithArgs("0123456789").
		WillReturnRows(pgxmock.NewRows([]string{"?column?"}))
	f2.expectEventDone(StatusAccountMismatch)

	if code, _ := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000))); code != http.StatusInternalServerError {
		t.Fatalf("db err code = %d, want 500", code)
	}
	code, status := f2.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000)))
	if code != http.StatusOK || status != StatusAccountMismatch {
		t.Fatalf("mismatch got %d %q, want 200 %s", code, status, StatusAccountMismatch)
	}
	f.verifyMock(t)
	f2.verifyMock(t)
}
