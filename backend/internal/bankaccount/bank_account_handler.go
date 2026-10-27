package bankaccount

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	maxAccountBody    = 1 << 10
	maxAccountNameLen = 100
)

// Same rules as VietQR Tag 38 (payment.BuildVietQR) and the 004 CHECKs.
var (
	bankBINPattern   = regexp.MustCompile(`^[0-9]{6}$`)
	accountNoPattern = regexp.MustCompile(`^[0-9A-Z]{1,19}$`)
)

// QRBuilder renders a VietQR (payment.BuildTransferQR); injected to keep payment -> bankaccount
// the only dependency direction.
type QRBuilder func(bankBIN, accountNo string, amount int64, ref string) (string, error)

// Handler serves the Host's STK API (RoleHost only). Logs carry the route pattern, host and
// status: never the account number or the VF code.
type Handler struct {
	store *Store
	qr    QRBuilder
	log   *slog.Logger
}

func NewHandler(store *Store, qr QRBuilder, log *slog.Logger) *Handler {
	return &Handler{store: store, qr: qr, log: log}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bank-accounts", h.hostOnly("GET /api/bank-accounts", h.list))
	mux.HandleFunc("POST /api/bank-accounts", h.hostOnly("POST /api/bank-accounts", h.add))
	mux.HandleFunc("POST /api/bank-accounts/{id}/verify-code", h.hostOnly("POST /api/bank-accounts/{id}/verify-code", h.verifyCode))
	mux.HandleFunc("DELETE /api/bank-accounts/{id}", h.hostOnly("DELETE /api/bank-accounts/{id}", h.revoke))
}

type hostHandler func(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string)

func (h *Handler) hostOnly(route string, next hostHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		c, ok := tenant.CallerFromContext(r.Context())
		if !ok {
			h.reject(w, r, route, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !c.Is(tenant.RoleHost) {
			h.reject(w, r, route, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r, c, route)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	list, err := h.store.List(r.Context(), c.HostID)
	if err != nil {
		h.fail(w, r, route, c.HostID, err)
		return
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"accounts": list})
}

type addRequest struct {
	BankBIN     string `json:"bankBin"`
	AccountNo   string `json:"accountNo"`
	AccountName string `json:"accountName"`
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	var req addRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxAccountBody, &req); reqErr != nil {
		h.reject(w, r, route, reqErr.Status, reqErr.Code)
		return
	}
	name, ok := cleanAccountName(req.AccountName)
	if !ok || !bankBINPattern.MatchString(req.BankBIN) || !accountNoPattern.MatchString(req.AccountNo) {
		h.reject(w, r, route, http.StatusBadRequest, "invalid_body")
		return
	}
	a, err := h.store.Add(r.Context(), c.HostID, NewAccount{BankBIN: req.BankBIN, AccountNo: req.AccountNo, AccountName: name})
	switch {
	case errors.Is(err, ErrAlreadyExists):
		h.reject(w, r, route, http.StatusConflict, "already_exists")
	case errors.Is(err, ErrTooManyAccounts):
		h.reject(w, r, route, http.StatusConflict, "too_many_accounts")
	case err != nil:
		h.fail(w, r, route, c.HostID, err)
	default:
		h.log.InfoContext(r.Context(), "bank account declared", "route", route, "host_id", c.HostID, "account_id", a.ID, "status", http.StatusCreated)
		httpjson.Write(w, r, h.log, http.StatusCreated, a)
	}
}

type challengeResponse struct {
	Code      string    `json:"code"`
	Amount    int64     `json:"amount"`
	ExpiresAt time.Time `json:"expiresAt"`
	QR        string    `json:"qr"`
}

func (h *Handler) verifyCode(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	id, ok := pathID(r)
	if !ok {
		h.reject(w, r, route, http.StatusNotFound, "not_found")
		return
	}
	ch, err := h.store.IssueVerifyCode(r.Context(), c.HostID, id)
	switch {
	case errors.Is(err, ErrNotFound):
		h.reject(w, r, route, http.StatusNotFound, "not_found")
		return
	case errors.Is(err, ErrAlreadyVerified):
		h.reject(w, r, route, http.StatusConflict, "already_verified")
		return
	case err != nil:
		h.fail(w, r, route, c.HostID, err)
		return
	}
	qr, err := h.qr(ch.BankBIN, ch.AccountNo, VerifyAmount, ch.Code)
	if err != nil {
		h.fail(w, r, route, c.HostID, err)
		return
	}
	h.log.InfoContext(r.Context(), "bank verify code issued", "route", route, "host_id", c.HostID, "account_id", id, "status", http.StatusCreated)
	httpjson.Write(w, r, h.log, http.StatusCreated, challengeResponse{Code: ch.Code, Amount: VerifyAmount, ExpiresAt: ch.ExpiresAt, QR: qr})
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request, c tenant.Caller, route string) {
	id, ok := pathID(r)
	if !ok {
		h.reject(w, r, route, http.StatusNotFound, "not_found")
		return
	}
	err := h.store.Revoke(r.Context(), c.HostID, id)
	switch {
	case errors.Is(err, ErrNotFound):
		h.reject(w, r, route, http.StatusNotFound, "not_found")
	case err != nil:
		h.fail(w, r, route, c.HostID, err)
	default:
		h.log.InfoContext(r.Context(), "bank account revoked", "route", route, "host_id", c.HostID, "account_id", id, "status", http.StatusNoContent)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request, route string, status int, code string) {
	h.log.WarnContext(r.Context(), "request rejected", "route", route, "status", status, "reason", code)
	httpjson.Write(w, r, h.log, status, map[string]string{"error": code})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, route string, hostID int64, err error) {
	h.log.ErrorContext(r.Context(), "bank account request failed", "route", route, "host_id", hostID, "status", http.StatusInternalServerError, "error", err)
	httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// cleanAccountName: trimmed, 1..100 runes, valid UTF-8, no control characters.
func cleanAccountName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxAccountNameLen {
		return "", false
	}
	for _, ch := range s {
		if unicode.IsControl(ch) {
			return "", false
		}
	}
	return s, true
}
