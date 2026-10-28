package payment

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const holdCreateRoute = "POST /api/holds"

// HoldCreateHandler serves POST /api/holds. Host comes from tenant ctx (CTV auth mapping is
// pending). Logs carry property/hold ids + status only: never guest name, account or QR.
type HoldCreateHandler struct {
	db      tenant.TxBeginner
	locker  HoldLocker
	log     *slog.Logger
	now     func() time.Time
	rnd     io.Reader
	metrics HoldConflictObserver
}

// HoldConflictObserver counts hold-lock conflicts (satisfied by *metrics.Metrics).
type HoldConflictObserver interface {
	HoldLockConflict()
}

// HoldCreateOption configures a HoldCreateHandler.
type HoldCreateOption func(*HoldCreateHandler)

// WithHoldConflictMetrics wires hold-lock conflict counting.
func WithHoldConflictMetrics(m HoldConflictObserver) HoldCreateOption {
	return func(h *HoldCreateHandler) { h.metrics = m }
}

func NewHoldCreateHandler(db tenant.TxBeginner, locker HoldLocker, log *slog.Logger, opts ...HoldCreateOption) *HoldCreateHandler {
	h := &HoldCreateHandler{db: db, locker: locker, log: log, now: time.Now, rnd: rand.Reader}
	for _, o := range opts {
		o(h)
	}
	return h
}

func (h *HoldCreateHandler) Register(mux *http.ServeMux) {
	mux.Handle(holdCreateRoute, h)
}

func (h *HoldCreateHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hostID, ok := tenant.HostIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, 0, http.StatusUnauthorized, "unauthorized")
		return
	}
	if role, hasRole := tenant.RoleFromContext(r.Context()); hasRole && role != tenant.RoleHost && role != tenant.RoleCTV {
		h.reject(w, r, 0, http.StatusForbidden, "forbidden")
		return
	}
	clientKey := r.Header.Get(IdempotencyKeyHeader)
	if clientKey != "" && !validClientKey(clientKey) {
		h.reject(w, r, 0, http.StatusBadRequest, "invalid_idempotency_key")
		return
	}
	var req createHoldRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxCreateHoldBody, &req); reqErr != nil {
		h.reject(w, r, 0, reqErr.Status, reqErr.Code)
		return
	}
	now := h.now()
	p, perr := parseCreateHoldRequest(req, now)
	if perr != nil {
		h.reject(w, r, req.PropertyID, http.StatusUnprocessableEntity, perr.code)
		return
	}
	p.CreatedBy, _ = tenant.SubjectFromContext(r.Context()) // absent -> "" -> stored NULL

	hold, replayed, err := CreateHold(r.Context(), h.db, h.locker, h.rnd, hostID, p, clientKey, now)
	switch {
	case errors.Is(err, ErrIdempotencyKeyReused):
		h.reject(w, r, p.PropertyID, http.StatusUnprocessableEntity, "idempotency_key_reused")
		return
	case errors.Is(err, ErrHoldNotPayable):
		h.reject(w, r, p.PropertyID, http.StatusConflict, "hold_not_payable")
		return
	case errors.Is(err, ErrPropertyNotFound):
		h.reject(w, r, p.PropertyID, http.StatusNotFound, "property_not_found")
		return
	case errors.Is(err, ErrRoomsNotAvailable):
		h.reject(w, r, p.PropertyID, http.StatusConflict, "rooms_unavailable")
		return
	case errors.Is(err, holdlock.ErrRoomConflict):
		if h.metrics != nil {
			h.metrics.HoldLockConflict()
		}
		h.reject(w, r, p.PropertyID, http.StatusConflict, "room_held")
		return
	case errors.Is(err, ErrPricingNotConfigured):
		h.reject(w, r, p.PropertyID, http.StatusConflict, "pricing_not_configured")
		return
	case errors.Is(err, ErrNoVerifiedBankAccount):
		h.reject(w, r, p.PropertyID, http.StatusConflict, "no_verified_bank_account")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "hold create failed", "property_id", p.PropertyID,
			"status", http.StatusInternalServerError, "error", err)
		h.write(w, r, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	h.log.InfoContext(r.Context(), "hold created", "property_id", p.PropertyID, "hold_id", hold.HoldID,
		"status", http.StatusCreated, "replayed", replayed)
	if replayed {
		w.Header().Set(idempotentReplayedHeader, "true")
	}
	h.write(w, r, http.StatusCreated, newHoldPaymentQRResponse(hold, now))
}

// reject answers a client error with a fixed code; nothing from the request is echoed.
func (h *HoldCreateHandler) reject(w http.ResponseWriter, r *http.Request, propertyID int64, status int, code string) {
	h.log.WarnContext(r.Context(), "hold create rejected", "property_id", propertyID, "status", status, "reason", code)
	h.write(w, r, status, map[string]string{"error": code})
}

func (h *HoldCreateHandler) write(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.log.WarnContext(r.Context(), "hold create write response failed", "status", status, "error", err)
	}
}
