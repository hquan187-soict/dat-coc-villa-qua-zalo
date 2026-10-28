package metrics

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// scrape renders the current /metrics text.
func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics = %d", rec.Code)
	}
	return rec.Body.String()
}

func TestMetrics_AllNamesPresentAfterObserving(t *testing.T) {
	m := New()
	m.ObserveHTTP("GET /api/me", http.MethodGet, 200, 5*time.Millisecond)
	m.AuthRejected("expired")
	m.ZaloExchange("session")
	m.WebhookVerify("ok", 2*time.Millisecond)
	m.DepositOutcome("DEPOSIT_CONFIRMED")
	m.HoldLockConflict()
	m.BookingCommit(3 * time.Millisecond)
	m.RateLimitRejected("auth")
	body := scrape(t, m)
	for _, name := range []string{
		"http_request_duration_seconds",
		"auth_rejected_total",
		"zalo_exchange_total",
		"webhook_verify_total",
		"webhook_verify_duration_seconds",
		"deposit_outcome_total",
		"hold_lock_conflict_total",
		"booking_commit_duration_seconds",
		"ratelimit_rejected_total",
		"go_goroutines",
		"process_cpu_seconds_total",
	} {
		if !strings.Contains(body, name) {
			t.Errorf("metric %q missing", name)
		}
	}
}

// No label VALUE may contain a digit: ids, subjects, STKs and refs must never become labels.
func TestMetrics_LabelsHaveNoDigits(t *testing.T) {
	m := New()
	m.ObserveHTTP("GET /api/holds/{id}", http.MethodGet, 404, time.Millisecond)
	m.AuthRejected("unknown_key")
	m.DepositOutcome("PARTIAL_DEPOSIT_HOLD")
	m.RateLimitRejected("public")
	m.ZaloExchange("choose_host")
	labelValue := regexp.MustCompile(`[a-z_]+="([^"]*)"`)
	for _, line := range strings.Split(scrape(t, m), "\n") {
		if strings.HasPrefix(line, "#") || !strings.Contains(line, "{") {
			continue
		}
		// Only inspect our business metrics (Go/process metrics carry version strings with digits).
		if !strings.HasPrefix(line, "http_request_duration_seconds") && !strings.HasPrefix(line, "auth_rejected_total") &&
			!strings.HasPrefix(line, "deposit_outcome_total") && !strings.HasPrefix(line, "ratelimit_rejected_total") &&
			!strings.HasPrefix(line, "zalo_exchange_total") {
			continue
		}
		for _, mm := range labelValue.FindAllStringSubmatch(line, -1) {
			// code_class (2xx..5xx) and histogram le bucket bounds are deliberately numeric; every
			// other label value must be a word enum (no ids/subjects/refs).
			if strings.HasPrefix(mm[0], "code_class=") || strings.HasPrefix(mm[0], "le=") {
				continue
			}
			if strings.ContainsAny(mm[1], "0123456789") {
				t.Errorf("label value has a digit (possible PII): %q in %q", mm[1], line)
			}
		}
	}
}

func TestMetrics_HTTPCodeClass(t *testing.T) {
	m := New()
	m.ObserveHTTP("GET /api/me", http.MethodGet, 503, time.Millisecond)
	body := scrape(t, m)
	if !strings.Contains(body, `code_class="5xx"`) || strings.Contains(body, `code_class="503"`) {
		t.Fatalf("code_class not bucketed: %s", firstLines(body, "http_request_duration"))
	}
}

func TestMetrics_CountersIncrement(t *testing.T) {
	m := New()
	m.HoldLockConflict()
	m.HoldLockConflict()
	if got := counterValue(t, scrape(t, m), "hold_lock_conflict_total"); got != 2 {
		t.Fatalf("hold_lock_conflict_total = %v, want 2", got)
	}
}

// Nil *Metrics is a no-op (handlers without metrics wired in still work).
func TestMetrics_NilSafe(t *testing.T) {
	var m *Metrics
	m.ObserveHTTP("GET /x", "GET", 200, time.Millisecond)
	m.AuthRejected("x")
	m.HoldLockConflict()
	m.WebhookVerify("ok", time.Millisecond)
}

func firstLines(body, prefix string) string {
	var out []string
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func counterValue(t *testing.T, body, name string) float64 {
	t.Helper()
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, name+" ") {
			var v float64
			if _, err := fmtSscan(l[len(name)+1:], &v); err != nil {
				t.Fatalf("parse %q: %v", l, err)
			}
			return v
		}
	}
	t.Fatalf("metric %q not found", name)
	return 0
}
