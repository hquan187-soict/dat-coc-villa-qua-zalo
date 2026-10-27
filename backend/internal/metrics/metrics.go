// Package metrics exposes VillaSync's Prometheus metrics on a private registry (not the global
// default). Every label is a fixed enum — route pattern, method, status class, reason, result,
// status — never an id, subject, bank account, payment ref or any other PII.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics is nil-safe: a nil *Metrics makes every Observe a no-op, so handlers that are not
// wired for metrics (and their tests) need no changes.
type Metrics struct {
	reg                   *prometheus.Registry
	httpDuration          *prometheus.HistogramVec
	authRejected          *prometheus.CounterVec
	zaloExchange          *prometheus.CounterVec
	webhookVerify         *prometheus.CounterVec
	webhookVerifyDuration prometheus.Histogram
	webhookStaleTimestamp *prometheus.CounterVec
	depositOutcome        *prometheus.CounterVec
	holdLockConflict      prometheus.Counter
	bookingCommitDuration prometheus.Histogram
	ratelimitRejected     *prometheus.CounterVec
	denylistUnavailable   prometheus.Counter
}

// New builds the registry and registers the Go/process collectors plus the business metrics.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := &Metrics{
		reg: reg,
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "Request latency by matched route pattern, method and status class.",
			Buckets: prometheus.DefBuckets,
		}, []string{"route", "method", "code_class"}),
		authRejected:  counterVec("auth_rejected_total", "Bearer-token rejections by reason.", "reason"),
		zaloExchange:  counterVec("zalo_exchange_total", "Zalo login exchanges by result.", "result"),
		webhookVerify: counterVec("webhook_verify_total", "PayOS webhook verifications by result.", "result"),
		webhookVerifyDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "webhook_verify_duration_seconds", Help: "PayOS webhook verification latency.", Buckets: prometheus.DefBuckets,
		}),
		webhookStaleTimestamp: counterVec("payment_webhook_stale_timestamp_total",
			"Authentic PayOS webhooks whose signed time was outside the 5-minute window, by action (accepted|rejected).", "action"),
		depositOutcome:   counterVec("deposit_outcome_total", "Deposit webhook outcomes by status.", "status"),
		holdLockConflict: prometheus.NewCounter(prometheus.CounterOpts{Name: "hold_lock_conflict_total", Help: "Hold creations rejected because rooms were already held."}),
		bookingCommitDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "booking_commit_duration_seconds", Help: "Deposit-confirm booking commit latency.", Buckets: prometheus.DefBuckets,
		}),
		ratelimitRejected: counterVec("ratelimit_rejected_total", "Requests rejected by the rate limiter, by route.", "route"),
		denylistUnavailable: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "auth_denylist_unavailable_total", Help: "Denylist checks that failed open because Redis was unreachable (R3)."}),
	}
	reg.MustRegister(m.httpDuration, m.authRejected, m.zaloExchange, m.webhookVerify, m.webhookVerifyDuration, m.webhookStaleTimestamp,
		m.depositOutcome, m.holdLockConflict, m.bookingCommitDuration, m.ratelimitRejected, m.denylistUnavailable)
	return m
}

func counterVec(name, help string, labels ...string) *prometheus.CounterVec {
	return prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
}

// Handler serves the metrics in the Prometheus text format (internal listener only).
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.reg, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(route, method string, code int, d time.Duration) {
	if m == nil {
		return
	}
	m.httpDuration.WithLabelValues(route, method, codeClass(code)).Observe(d.Seconds())
}

func (m *Metrics) AuthRejected(reason string) {
	if m != nil {
		m.authRejected.WithLabelValues(reason).Inc()
	}
}

// DenylistUnavailable records one fail-open: Require admitted a request because the Redis denylist
// could not be reached.
func (m *Metrics) DenylistUnavailable() {
	if m != nil {
		m.denylistUnavailable.Inc()
	}
}

func (m *Metrics) ZaloExchange(result string) {
	if m != nil {
		m.zaloExchange.WithLabelValues(result).Inc()
	}
}

func (m *Metrics) WebhookVerify(result string, d time.Duration) {
	if m != nil {
		m.webhookVerify.WithLabelValues(result).Inc()
		m.webhookVerifyDuration.Observe(d.Seconds())
	}
}

// WebhookStaleTimestamp counts an authentic webhook outside the time window; action is
// "accepted" (lenient mode) or "rejected" (WEBHOOK_STRICT_TIME=true).
func (m *Metrics) WebhookStaleTimestamp(action string) {
	if m != nil {
		m.webhookStaleTimestamp.WithLabelValues(action).Inc()
	}
}

func (m *Metrics) DepositOutcome(status string) {
	if m != nil {
		m.depositOutcome.WithLabelValues(status).Inc()
	}
}

func (m *Metrics) HoldLockConflict() {
	if m != nil {
		m.holdLockConflict.Inc()
	}
}

func (m *Metrics) BookingCommit(d time.Duration) {
	if m != nil {
		m.bookingCommitDuration.Observe(d.Seconds())
	}
}

func (m *Metrics) RateLimitRejected(route string) {
	if m != nil {
		m.ratelimitRejected.WithLabelValues(route).Inc()
	}
}

// codeClass buckets a status into 2xx..5xx so the status number never becomes a label value.
func codeClass(code int) string {
	switch {
	case code >= 500:
		return "5xx"
	case code >= 400:
		return "4xx"
	case code >= 300:
		return "3xx"
	case code >= 200:
		return "2xx"
	default:
		return "1xx"
	}
}
