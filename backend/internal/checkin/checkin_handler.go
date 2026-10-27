package checkin

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const checkinRoute = "POST /api/bookings/{id}/checkin"

// Encrypter is satisfied by *cccdvault.Vault and *cccdvault.MultiVault. SealProfile uses a
// separate AAD purpose, so a profile blob can never be opened as a CCCD.
type Encrypter interface {
	Encrypt(cccd string) ([]byte, error)
	BlindIndex(cccd string) ([]byte, error)
	SealProfile(pt []byte) ([]byte, error)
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
	// Both Host and the CTVs acting in the tenant greet guests at the door; a missing or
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

	profile := req.profile()
	if profile.Validate() != nil {
		h.reject(w, r, bookingID, http.StatusUnprocessableEntity, "invalid_guest_profile")
		return
	}
	if !profile.IsEmpty() && ValidateProfileMatchesCCCD(req.IDNumber, profile) != nil {
		h.reject(w, r, bookingID, http.StatusUnprocessableEntity, "invalid_profile")
		return
	}

	enc, encErr := h.vault.Encrypt(req.IDNumber)
	idx, idxErr := h.vault.BlindIndex(req.IDNumber)
	if err := errors.Join(encErr, idxErr); err != nil {
		h.fail(w, r, bookingID, err)
		return
	}
	profileEnc, profErr := h.sealProfile(profile)
	if errors.Is(profErr, cccdvault.ErrProfileTooLarge) {
		// Within the rune limit but too many bytes once serialized (4-byte runes, JSON-escaped
		// characters): the client's input, not a server fault.
		h.reject(w, r, bookingID, http.StatusUnprocessableEntity, "invalid_guest_profile")
		return
	}
	if profErr != nil {
		h.fail(w, r, bookingID, profErr)
		return
	}
	g := GuestIdentity{
		FullName:       strings.TrimSpace(req.FullName),
		IDNumberEnc:    enc,
		IDNumberHMAC:   idx,
		ProfileEnc:     profileEnc,
		CheckedInBy:    c.Subject,
		AllowOverwrite: c.Is(tenant.RoleHost), // only a Host may correct an existing check-in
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

// sealProfile returns nil for a check-in that carried no QR profile: that column stays NULL and
// the ASM row keeps those four cells blank. The plaintext is wiped before returning either way.
func (h *Handler) sealProfile(p GuestProfile) ([]byte, error) {
	if p.IsEmpty() {
		return nil, nil
	}
	pt, err := p.Marshal()
	if err != nil {
		return nil, fmt.Errorf("marshal guest profile: %w", err)
	}
	defer clear(pt)
	blob, err := h.vault.SealProfile(pt)
	if err != nil {
		return nil, fmt.Errorf("seal guest profile: %w", err)
	}
	return blob, nil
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
