package metrics

import (
	"strings"
	"testing"
)

func TestMetrics_WebhookStaleTimestamp_CountsByAction(t *testing.T) {
	m := New()
	m.WebhookStaleTimestamp("accepted")
	m.WebhookStaleTimestamp("accepted")
	m.WebhookStaleTimestamp("rejected")
	body := scrape(t, m)
	for _, want := range []string{
		`payment_webhook_stale_timestamp_total{action="accepted"} 2`,
		`payment_webhook_stale_timestamp_total{action="rejected"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, firstLines(body, "payment_webhook_stale_timestamp_total"))
		}
	}
	var none *Metrics
	none.WebhookStaleTimestamp("accepted") // nil-safe like every other observer
}
