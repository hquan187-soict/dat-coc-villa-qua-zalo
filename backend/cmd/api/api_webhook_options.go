package main

import (
	"github.com/hquan187-soict/villasync-truststay/backend/internal/metrics"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

// webhookOptions maps WEBHOOK_STRICT_TIME onto the deposit webhook handler. The handler itself is
// strict. The API defaults to lenient checks pending PayOS timestamp verification.
func webhookOptions(cfg apiConfig, m *metrics.Metrics) []payment.WebhookOption {
	opts := []payment.WebhookOption{payment.WithWebhookMetrics(m)}
	if !cfg.WebhookStrictTime {
		opts = append(opts, payment.WithLenientWebhookTime())
	}
	return opts
}
