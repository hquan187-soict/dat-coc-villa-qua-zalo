package payment

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const holdPaymentQRRoute = "POST /api/holds/{id}/payment-qr"

const maxQRRequestBytes = 1 << 10

// holdPaymentQRRequest is the ONLY accepted shape. Any account number/BIN field -> 400:
// the QR target is always a verified Host account, never CTV input.
type holdPaymentQRRequest struct {
	BankAccountID int64 `json:"bankAccountId"`
}

type holdPaymentQRResponse struct {
	HoldID        int64     `json:"holdId"`
	PaymentRef    string    `json:"paymentRef"`
	Amount        int64     `json:"amount"`
	TotalAmount   int64     `json:"totalAmount,omitempty"`
	QR            string    `json:"qr"`
	SoftExpiresAt time.Time `json:"softExpiresAt"`
	HardExpiresAt time.Time `json:"hardExpiresAt"`
	// ServerTime = the instant the expiries were computed from (ms precision; the Date header
	// is whole seconds), so the UI countdown starts on server time.
	ServerTime time.Time `json:"serverTime"`
}

func newHoldPaymentQRResponse(q HoldPaymentQR, now time.Time) holdPaymentQRResponse {
	return holdPaymentQRResponse{HoldID: q.HoldID, PaymentRef: q.PaymentRef, Amount: q.Amount, TotalAmount: q.TotalAmount,
		QR: q.QR, SoftExpiresAt: q.SoftExpiresAt, HardExpiresAt: q.HardExpiresAt, ServerTime: now}
}

// HoldPaymentQRHandler serves the deposit/remainder VietQR for a hold. Logs carry hold_id +
// status only: never the account number, QR payload or body.
type HoldPaymentQRHandler struct {
	db  tenant.TxBeginner
	log *slog.Logger
	now func() time.Time
}

func NewHoldPaymentQRHandler(db tenant.TxBeginner, log *slog.Logger) *HoldPaymentQRHandler {
	return &HoldPaymentQRHandler{db: db, log: log, now: time.Now}
}

func (h *HoldPaymentQRHandler) Register(mux *http.ServeMux) {
	mux.Handle(holdPaymentQRRoute, h)
}

func (h *HoldPaymentQRHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hostID, ok := tenant.HostIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, 0, http.StatusUnauthorized, "unauthorized")
		return
	}
	holdID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || holdID <= 0 {
		h.reject(w, r, 0, http.StatusBadRequest, "invalid_hold_id")
		return
	}
	var req holdPaymentQRRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxQRRequestBytes, &req); reqErr != nil {
		h.reject(w, r, holdID, reqErr.Status, reqErr.Code)
		return
	}
	if req.BankAccountID < 0 {
		h.reject(w, r, holdID, http.StatusBadRequest, "invalid_bank_account_id")
		return
	}

	// A CTV only pays out its own holds; Host (and pre-role callers) see every hold of the tenant.
	var owner string
	if role, hasRole := tenant.RoleFromContext(r.Context()); hasRole {
		if role != tenant.RoleHost && role != tenant.RoleCTV {
			h.reject(w, r, holdID, http.StatusForbidden, "forbidden")
			return
		}
		if role == tenant.RoleCTV {
			sub, okSub := tenant.SubjectFromContext(r.Context())
			if !okSub {
				h.reject(w, r, holdID, http.StatusUnauthorized, "unauthorized")
				return
			}
			owner = sub
		}
	}
	now := h.now()
	qr, err := BuildHoldPaymentQR(r.Context(), h.db, hostID, holdID, req.BankAccountID, owner, now)
	switch {
	case errors.Is(err, ErrHoldNotFound):
		h.reject(w, r, holdID, http.StatusNotFound, "hold_not_found")
		return
	case errors.Is(err, ErrHoldNotPayable):
		h.reject(w, r, holdID, http.StatusConflict, "hold_not_payable")
		return
	case errors.Is(err, ErrNoVerifiedBankAccount):
		h.reject(w, r, holdID, http.StatusConflict, "no_verified_bank_account")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "payment qr failed", "hold_id", holdID,
			"status", http.StatusInternalServerError, "error", err)
		h.write(w, r, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	h.log.InfoContext(r.Context(), "payment qr issued", "hold_id", holdID, "status", http.StatusOK)
	h.write(w, r, http.StatusOK, newHoldPaymentQRResponse(qr, now))
}

// reject answers a client error with a fixed code; nothing from the request is echoed.
func (h *HoldPaymentQRHandler) reject(w http.ResponseWriter, r *http.Request, holdID int64, status int, code string) {
	h.log.WarnContext(r.Context(), "payment qr rejected", "hold_id", holdID, "status", status, "reason", code)
	h.write(w, r, status, map[string]string{"error": code})
}

func (h *HoldPaymentQRHandler) write(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.log.WarnContext(r.Context(), "payment qr write response failed", "status", status, "error", err)
	}
}
