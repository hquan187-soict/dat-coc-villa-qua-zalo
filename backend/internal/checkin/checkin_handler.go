package checkin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const checkinRoute = "POST /api/bookings/{id}/checkin"

// Encrypter is satisfied by *cccdvault.Vault.
type Encrypter interface {
	Encrypt(cccd string) ([]byte, error)
	BlindIndex(cccd string) ([]byte, error)
}

// Handler serves POST /api/bookings/{id}/checkin with body {idNumber, fullName}.
// Logs carry booking_id + status + reason only: never the body, CCCD or name.
type Handler struct {
	vault Encrypter
	store Store
	log   *slog.Logger
}

func NewHandler(vault Encrypter, store Store, log *slog.Logger) *Handler {
	return &Handler{vault: vault, store: store, log: log}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle(checkinRoute, h)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		h.reject(w, r, 0, http.StatusUnauthorized, "unauthorized")
		return
	}
	// Both Host and the CTVs acting in the tenant greet guests at the door (V8); a missing or
	// unknown role is refused before the booking is even parsed.
	if !c.Is(tenant.RoleHost) && !c.Is(tenant.RoleCTV) {
		h.reject(w, r, 0, http.StatusForbidden, "forbidden")
		return
	}
	bookingID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || bookingID <= 0 {
		h.reject(w, r, 0, http.StatusBadRequest, "invalid_booking_id")
		return
	}
	req, reqErr := decodeCheckinRequest(w, r)
	if reqErr != nil {
		h.reject(w, r, bookingID, reqErr.status, reqErr.code)
		return
	}
	if ValidateCCCD(req.IDNumber) != nil {
		h.reject(w, r, bookingID, http.StatusUnprocessableEntity, "invalid_cccd")
		return
	}
	if ValidateFullName(req.FullName) != nil {
		h.reject(w, r, bookingID, http.StatusUnprocessableEntity, "invalid_full_name")
		return
	}

	enc, encErr := h.vault.Encrypt(req.IDNumber)
	idx, idxErr := h.vault.BlindIndex(req.IDNumber)
	if err := errors.Join(encErr, idxErr); err != nil {
		h.fail(w, r, bookingID, err)
		return
	}
	g := GuestIdentity{
		FullName:       strings.TrimSpace(req.FullName),
		IDNumberEnc:    enc,
		IDNumberHMAC:   idx,
		CheckedInBy:    c.Subject,
		AllowOverwrite: c.Is(tenant.RoleHost), // only a Host may correct an existing check-in (C3)
	}
	if err := h.store.SaveGuestIdentity(r.Context(), c.HostID, bookingID, g); err != nil {
		switch {
		case errors.Is(err, ErrBookingNotFound):
			h.reject(w, r, bookingID, http.StatusNotFound, "booking_not_found")
		case errors.Is(err, ErrAlreadyCheckedIn):
			h.reject(w, r, bookingID, http.StatusConflict, "already_checked_in")
		case errors.Is(err, ErrCheckinNotAllowed):
			h.reject(w, r, bookingID, http.StatusConflict, "checkin_not_allowed")
		default:
			h.fail(w, r, bookingID, err)
		}
		return
	}
	h.log.InfoContext(r.Context(), "checkin stored", "booking_id", bookingID, "status", http.StatusNoContent)
	w.WriteHeader(http.StatusNoContent)
}

// reject answers a client error with a fixed code; nothing from the request is echoed.
func (h *Handler) reject(w http.ResponseWriter, r *http.Request, bookingID int64, status int, code string) {
	h.log.WarnContext(r.Context(), "checkin rejected", "booking_id", bookingID, "status", status, "reason", code)
	h.writeError(w, r, status, code)
}

// fail answers 500. err comes from crypto/DB layers whose messages never contain CCCD values.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, bookingID int64, err error) {
	h.log.ErrorContext(r.Context(), "checkin failed", "booking_id", bookingID,
		"status", http.StatusInternalServerError, "error", err)
	h.writeError(w, r, http.StatusInternalServerError, "internal")
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": code}); err != nil {
		h.log.WarnContext(r.Context(), "checkin write response failed", "status", status, "error", err)
	}
}
