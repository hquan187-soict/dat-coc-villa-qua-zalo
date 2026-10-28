package payment

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// staleSpy is a metrics sink that also implements the optional StaleTimestampObserver.
type staleSpy struct{ actions []string }

func (*staleSpy) WebhookVerify(string, time.Duration) {}
func (*staleSpy) DepositOutcome(string)               {}
func (*staleSpy) BookingCommit(time.Duration)         {}
func (s *staleSpy) WebhookStaleTimestamp(action string) {
	s.actions = append(s.actions, action)
}

// staleFixture: the webhook arrives 30 minutes after the signed transfer time (a PayOS retry after
// an outage). opts decide the policy; logs are captured to prove what is and is not written.
func staleFixture(t *testing.T, opts ...WebhookOption) (*whFixture, *staleSpy, *bytes.Buffer) {
	t.Helper()
	f := newWHFixture(t)
	spy, logs := &staleSpy{}, &bytes.Buffer{}
	h := NewDepositWebhookHandler(fakeChannels{}, f.mock, f.locker, slog.New(slog.NewTextHandler(logs, nil)),
		append([]WebhookOption{WithWebhookMetrics(spy)}, opts...)...)
	h.now = func() time.Time { return whTxAt.Add(30 * time.Minute) }
	f.mux = http.NewServeMux()
	h.Register(f.mux)
	return f, spy, logs
}

// Without the option the handler keeps the 5' window: 401, no DB access, hold untouched.
func TestWebhookTime_StrictByDefault_RejectsStale(t *testing.T) {
	f, spy, _ := staleFixture(t)
	code, reason := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000)))
	if code != http.StatusUnauthorized || reason != "unauthorized" {
		t.Fatalf("got %d %q, want 401 unauthorized", code, reason)
	}
	if len(spy.actions) != 1 || spy.actions[0] != "rejected" {
		t.Errorf("stale metric = %v, want [rejected]", spy.actions)
	}
	if !f.held(t) {
		t.Error("hold released by a rejected webhook")
	}
	f.verifyMock(t) // no expectation was set: the DB must not be touched
}

// Lenient mode processes the same webhook. The hold's hard TTL had passed when the money
// was sent, so it is recorded as LATE_PAYMENT: lateness is still judged, on the signed time.
func TestWebhookTime_Lenient_ProcessesStaleWithWarningAndMetric(t *testing.T) {
	f, spy, logs := staleFixture(t, WithLenientWebhookTime())
	f.expectHold(whTxAt.Add(-time.Minute), 500000, 500000)
	f.mock.ExpectExec(regexp.QuoteMeta(flagHoldSQL)).WithArgs(whHoldID, FlagLatePayment).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	f.expectEventDone(StatusLatePayment)

	body := signedBody(t, kavChecksumKey, whData(500000))
	code, status := f.post(t, testToken, body)
	if code != http.StatusOK || status != StatusLatePayment {
		t.Fatalf("got %d %q, want 200 %s", code, status, StatusLatePayment)
	}
	if len(spy.actions) != 1 || spy.actions[0] != "accepted" {
		t.Errorf("stale metric = %v, want [accepted]", spy.actions)
	}
	out := logs.String()
	if !strings.Contains(out, "stale timestamp accepted") || !strings.Contains(out, "drift_seconds=1800") {
		t.Errorf("missing stale warning with the drift: %s", out)
	}
	var env struct {
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	// The event id (which embeds the bank reference) is logged by design; the signature, the
	// checksum key and the account number never are.
	for _, secret := range []string{env.Signature, kavChecksumKey, "0123456789"} {
		if strings.Contains(out, secret) {
			t.Errorf("log leaks request data %q", secret)
		}
	}
	f.verifyMock(t)
}

// Lenient time never relaxes authenticity: a body whose time was edited after signing is refused.
func TestWebhookTime_Lenient_StillRejectsBadSignature(t *testing.T) {
	f, spy, _ := staleFixture(t, WithLenientWebhookTime())
	good := whData(500000)
	sig, err := PayOSSignature([]byte(kavChecksumKey), json.RawMessage(good))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	edited := strings.Replace(good, whTxAt.Format("2006-01-02 15:04:05"), whTxAt.Add(29*time.Minute).Format("2006-01-02 15:04:05"), 1)
	if code, _ := f.post(t, testToken, envelope(edited, sig)); code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", code)
	}
	if len(spy.actions) != 0 {
		t.Errorf("stale metric = %v for a forged body, want none", spy.actions)
	}
	f.verifyMock(t)
}

// Lenient time leaves replay protection where it always was: the durable per-event dedupe.
func TestWebhookTime_Lenient_ReplayIsStillDeduplicated(t *testing.T) {
	f, _, _ := staleFixture(t, WithLenientWebhookTime())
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

// A sink without the optional capability (every pre-existing fake) must keep working.
func TestWebhookTime_NoMetricsSink_DoesNotPanic(t *testing.T) {
	f := newWHFixture(t)
	h := NewDepositWebhookHandler(fakeChannels{}, f.mock, f.locker, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return whTxAt.Add(30 * time.Minute) }
	f.mux = http.NewServeMux()
	h.Register(f.mux)
	if code, _ := f.post(t, testToken, signedBody(t, kavChecksumKey, whData(500000))); code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", code)
	}
}
