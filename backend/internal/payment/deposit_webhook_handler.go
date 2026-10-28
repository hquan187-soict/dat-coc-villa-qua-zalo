package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// One URL per Host channel: the token picks the Host + checksum key BEFORE the body is trusted.
const payOSWebhookRoute = "POST /webhooks/payos/{channel}"

const webhookProcessTimeout = 10 * time.Second

// ChannelResolver is satisfied by *PayOSChannelStore.
type ChannelResolver interface {
	ResolvePayOSChannel(ctx context.Context, token string) (PayOSChannel, error)
}

// HoldReleaser is satisfied by *holdlock.DualTTLLocker.
type HoldReleaser interface {
	Release(ctx context.Context, propertyID int64, roomMask uint64, nights []string, idempotencyKey string) error
}

// DepositWebhookHandler: resolve channel -> verify signature + signed time -> one host txn
// (dedupe + hold + booking) -> release Redis hold. Logs carry host/event/hold/booking ids
// and status only: never the body, signature, token or checksum key.
type DepositWebhookHandler struct {
	channels ChannelResolver
	db       tenant.TxBeginner
	holds    HoldReleaser
	log      *slog.Logger
	now      func() time.Time
	metrics  WebhookObserver
	// lenientTime: accept an authentic webhook outside the 5' window (webhook_time_policy.go).
	lenientTime bool
}

// WebhookObserver records webhook verification + deposit outcomes (satisfied by *metrics.Metrics).
type WebhookObserver interface {
	WebhookVerify(result string, d time.Duration)
	DepositOutcome(status string)
	BookingCommit(d time.Duration)
}

// WebhookOption configures a DepositWebhookHandler.
type WebhookOption func(*DepositWebhookHandler)

// WithWebhookMetrics wires webhook + deposit metrics.
func WithWebhookMetrics(m WebhookObserver) WebhookOption {
	return func(h *DepositWebhookHandler) { h.metrics = m }
}

func NewDepositWebhookHandler(channels ChannelResolver, db tenant.TxBeginner, holds HoldReleaser, log *slog.Logger, opts ...WebhookOption) *DepositWebhookHandler {
	h := &DepositWebhookHandler{channels: channels, db: db, holds: holds, log: log, now: time.Now}
	for _, o := range opts {
		o(h)
	}
	return h
}

func (h *DepositWebhookHandler) observeVerify(result string, d time.Duration) {
	if h.metrics != nil {
		h.metrics.WebhookVerify(result, d)
	}
}

func (h *DepositWebhookHandler) Register(mux *http.ServeMux) {
	mux.Handle(payOSWebhookRoute, h)
}

func (h *DepositWebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), webhookProcessTimeout)
	defer cancel()

	ch, err := h.channels.ResolvePayOSChannel(ctx, r.PathValue("channel"))
	if err != nil {
		if errors.Is(err, ErrUnknownChannel) {
			h.observeVerify("rejected", 0)
			h.reject(w, r, 0, http.StatusUnauthorized, "unauthorized")
			return
		}
		h.fail(w, r, 0, "", err)
		return
	}
	defer clear(ch.ChecksumKey)

	body, err := io.ReadAll(io.LimitReader(r.Body, MaxWebhookBodyBytes+1))
	if err != nil {
		h.reject(w, r, ch.HostID, http.StatusBadRequest, "invalid_body")
		return
	}
	verifyStart := h.now()
	dep, err := h.verify(ctx, ch.HostID, ch.ChecksumKey, body)
	if err != nil {
		h.observeVerify("rejected", h.now().Sub(verifyStart))
		h.rejectVerify(w, r, ch.HostID, err)
		return
	}
	h.observeVerify("ok", h.now().Sub(verifyStart))

	commitStart := h.now()
	out, err := ProcessPayOSDeposit(ctx, h.db, ch.HostID, dep, body)
	if err != nil {
		h.fail(w, r, ch.HostID, out.EventID, err)
		return
	}
	if h.metrics != nil {
		h.metrics.DepositOutcome(out.Status)
		if out.Status == StatusConfirmed {
			h.metrics.BookingCommit(h.now().Sub(commitStart))
		}
	}
	if out.Release != nil {
		rl := out.Release
		// Postgres already committed = source of truth; a stale Redis hold expires at hard TTL.
		if err := h.holds.Release(ctx, rl.PropertyID, rl.RoomMask, rl.Nights, rl.IdempotencyKey); err != nil {
			h.log.WarnContext(ctx, "payos hold release failed", "host_id", ch.HostID,
				"event_id", out.EventID, "booking_id", out.BookingID, "error", err)
		}
	}
	h.log.InfoContext(ctx, "payos webhook processed", "host_id", ch.HostID, "event_id", out.EventID,
		"hold_id", out.HoldID, "booking_id", out.BookingID, "status", out.Status, "flag", out.Flag)
	h.write(w, r, http.StatusOK, "status", out.Status)
}

func (h *DepositWebhookHandler) rejectVerify(w http.ResponseWriter, r *http.Request, hostID int64, err error) {
	switch {
	case errors.Is(err, ErrWebhookTooLarge):
		h.reject(w, r, hostID, http.StatusRequestEntityTooLarge, "payload_too_large")
	case errors.Is(err, ErrInvalidSignature), errors.Is(err, ErrTimestampExpired):
		h.reject(w, r, hostID, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrPayOSNotSuccess):
		h.log.InfoContext(r.Context(), "payos webhook ignored", "host_id", hostID, "status", "NOT_SUCCESS")
		h.write(w, r, http.StatusOK, "status", "IGNORED")
	case errors.Is(err, ErrInvalidPayOSData):
		h.reject(w, r, hostID, http.StatusBadRequest, "invalid_data")
	default:
		h.fail(w, r, hostID, "", err)
	}
}

// reject answers a client error with a fixed code; nothing from the request is echoed.
func (h *DepositWebhookHandler) reject(w http.ResponseWriter, r *http.Request, hostID int64, status int, code string) {
	h.log.WarnContext(r.Context(), "payos webhook rejected", "host_id", hostID, "status", status, "reason", code)
	h.write(w, r, status, "error", code)
}

// fail answers 500 so the provider retries; err comes from DB/crypto layers, never the body.
func (h *DepositWebhookHandler) fail(w http.ResponseWriter, r *http.Request, hostID int64, eventID string, err error) {
	h.log.ErrorContext(r.Context(), "payos webhook failed", "host_id", hostID, "event_id", eventID,
		"status", http.StatusInternalServerError, "error", err)
	h.write(w, r, http.StatusInternalServerError, "error", "internal")
}

func (h *DepositWebhookHandler) write(w http.ResponseWriter, r *http.Request, status int, key, val string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{key: val}); err != nil {
		h.log.WarnContext(r.Context(), "payos write response failed", "status", status, "error", err)
	}
}
