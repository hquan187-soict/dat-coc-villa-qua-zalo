package payment

import "context"

// Stale-timestamp actions reported to StaleTimestampObserver.
const (
	staleAccepted = "accepted"
	staleRejected = "rejected"
)

// StaleTimestampObserver is an optional capability of the metrics sink (satisfied by
// *metrics.Metrics). It is a separate interface so existing WebhookObserver fakes keep compiling.
type StaleTimestampObserver interface {
	WebhookStaleTimestamp(action string)
}

// WithLenientWebhookTime makes the handler PROCESS an authentic webhook whose signed
// transactionDateTime is outside the 5-minute window, with a warning and a metric, instead of
// refusing it with 401. Why: PayOS signs the time of the TRANSFER, not of the delivery.
// A retry after the home-lab or the Tunnel was down for more than five minutes carries the
// original time, so a strict window refuses it forever although the guest has paid.
// What still protects the endpoint: the HMAC signature (always checked first) and the durable
// per-event dedupe in Postgres, which turns a replayed body into a 200 DUPLICATE. Lateness is
// still judged against the hold's hard TTL using that signed time.
// The handler stays strict unless this option is given; cmd/api applies it unless
// WEBHOOK_STRICT_TIME=true.
func WithLenientWebhookTime() WebhookOption {
	return func(h *DepositWebhookHandler) { h.lenientTime = true }
}

// verify authenticates the body, then applies the time-window policy. The log line carries the
// host and the drift in seconds only: never the body, the signature or the key.
func (h *DepositWebhookHandler) verify(ctx context.Context, hostID int64, checksumKey, body []byte) (PayOSDeposit, error) {
	dep, err := verifyPayOSSigned(ctx, checksumKey, body)
	if err != nil {
		return PayOSDeposit{}, err
	}
	now := h.now()
	if !outsideTimestampWindow(dep.TransactionAt, now) {
		return dep, nil
	}
	if !h.lenientTime {
		h.observeStale(staleRejected)
		return PayOSDeposit{}, ErrTimestampExpired
	}
	h.observeStale(staleAccepted)
	h.log.WarnContext(ctx, "payos webhook stale timestamp accepted", "host_id", hostID,
		"drift_seconds", int64(now.Sub(dep.TransactionAt).Seconds()))
	return dep, nil
}

func (h *DepositWebhookHandler) observeStale(action string) {
	if o, ok := h.metrics.(StaleTimestampObserver); ok {
		o.WebhookStaleTimestamp(action)
	}
}
