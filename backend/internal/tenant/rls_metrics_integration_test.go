package tenant_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/metrics"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// scrapeMetrics renders the metrics text from a registry.
func scrapeMetrics(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

// A duplicate webhook increments deposit_outcome_total{status="DUPLICATE"}; metric labels carry
// no ids. Uses the payment fixture's seeded hold + channel.
func TestMetrics_WebhookDuplicateCounted(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	cipher, err := payment.NewChannelKeyCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	m := metrics.New()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := payment.NewDepositWebhookHandler(payment.NewPayOSChannelStore(e.pool, cipher), e.pool, e.locker, log, payment.WithWebhookMetrics(m))
	mux := http.NewServeMux()
	h.Register(mux)
	body := itBody(t, itKeyA)
	for range 2 { // second delivery is a duplicate
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhooks/payos/"+itTokenA, strings.NewReader(string(body))))
		if rec.Code != http.StatusOK {
			t.Fatalf("webhook = %d", rec.Code)
		}
	}
	out := scrapeMetrics(t, m)
	if !strings.Contains(out, `deposit_outcome_total{status="DUPLICATE"} 1`) {
		t.Fatalf("duplicate not counted:\n%s", grepLines(out, "deposit_outcome_total"))
	}
	if !strings.Contains(out, `webhook_verify_total{result="ok"} 2`) {
		t.Fatalf("verify not counted:\n%s", grepLines(out, "webhook_verify_total"))
	}
}

func grepLines(body, prefix string) string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// Two holds on the same room/nights -> the second is a Redis hold-lock conflict (room_held),
// counted in hold_lock_conflict_total.
func TestMetrics_HoldLockConflictCounted(t *testing.T) {
	e := setupWeek4IT(t)
	m := metrics.New()
	mux := http.NewServeMux()
	payment.NewHoldCreateHandler(e.pool, e.locker, slog.New(slog.NewTextHandler(io.Discard, nil)), payment.WithHoldConflictMetrics(m)).Register(mux)
	post := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/holds", strings.NewReader(holdBody(11, 2, vnDay(80), vnDay(82))))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(tenant.WithSubject(tenant.WithRole(tenant.WithHostID(req.Context(), ctvA1.host), ctvA1.role), ctvA1.sub))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := post(); code != http.StatusCreated {
		t.Fatalf("first hold = %d", code)
	}
	if code := post(); code != http.StatusConflict {
		t.Fatalf("second hold = %d (want 409 room_held)", code)
	}
	out := scrapeMetrics(t, m)
	if !strings.Contains(out, "hold_lock_conflict_total 1") {
		t.Fatalf("conflict not counted:\n%s", grepLines(out, "hold_lock_conflict_total"))
	}
}
