package pricing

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

// Handler serves the Host-only pricing admin API. CTVs share the Host's tenant for holds, so
// RoleHost is required on every route (missing role -> 403, fail closed).
// Logs carry property_id + status only.
type Handler struct {
	db  tenant.TxBeginner
	log *slog.Logger
	now func() time.Time
}

func NewHandler(db tenant.TxBeginner, log *slog.Logger) *Handler {
	return &Handler{db: db, log: log, now: time.Now}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/properties/{id}/pricing", h.getPricing)
	mux.HandleFunc("PUT /api/properties/{id}/pricing", h.putPricing)
	mux.HandleFunc("PUT /api/properties/{id}/rate-overrides", h.putOverrides)
	mux.HandleFunc("DELETE /api/properties/{id}/rate-overrides/{night}", h.deleteOverride)
}

// authorize: host id (401) -> RoleHost (403) -> numeric property id (400).
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request) (hostID, propertyID int64, ok bool) {
	hostID, ok = tenant.HostIDFromContext(r.Context())
	if !ok {
		h.reject(w, r, 0, http.StatusUnauthorized, "unauthorized")
		return 0, 0, false
	}
	if role, ok := tenant.RoleFromContext(r.Context()); !ok || role != tenant.RoleHost {
		h.reject(w, r, 0, http.StatusForbidden, "forbidden")
		return 0, 0, false
	}
	propertyID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || propertyID <= 0 {
		h.reject(w, r, 0, http.StatusBadRequest, "invalid_property_id")
		return 0, 0, false
	}
	return hostID, propertyID, true
}

func (h *Handler) putPricing(w http.ResponseWriter, r *http.Request) {
	hostID, propertyID, ok := h.authorize(w, r)
	if !ok {
		return
	}
	var req pricingRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxPricingBodyBytes, &req); reqErr != nil {
		h.reject(w, r, propertyID, reqErr.Status, reqErr.Code)
		return
	}
	if verr := validatePricing(req); verr != nil {
		h.reject(w, r, propertyID, http.StatusUnprocessableEntity, verr.code)
		return
	}
	p, err := SetPricing(r.Context(), h.db, hostID, propertyID, req)
	if err != nil {
		h.storeError(w, r, propertyID, err)
		return
	}
	h.log.InfoContext(r.Context(), "pricing set", "property_id", propertyID, "status", http.StatusOK)
	h.write(w, r, http.StatusOK, p)
}

func (h *Handler) getPricing(w http.ResponseWriter, r *http.Request) {
	hostID, propertyID, ok := h.authorize(w, r)
	if !ok {
		return
	}
	today := h.now().In(vietnamTime).Format(nightLayout)
	p, overrides, err := GetPricing(r.Context(), h.db, hostID, propertyID, today)
	if err != nil {
		h.storeError(w, r, propertyID, err)
		return
	}
	h.write(w, r, http.StatusOK, struct {
		Pricing   *Pricing   `json:"pricing"`
		Overrides []Override `json:"overrides"`
	}{p, overrides})
}

// storeError maps store failures: foreign/missing property 404, missing override 404, else 500.
func (h *Handler) storeError(w http.ResponseWriter, r *http.Request, propertyID int64, err error) {
	switch {
	case errors.Is(err, ErrPropertyNotFound):
		h.reject(w, r, propertyID, http.StatusNotFound, "property_not_found")
	case errors.Is(err, ErrOverrideNotFound):
		h.reject(w, r, propertyID, http.StatusNotFound, "override_not_found")
	default:
		h.log.ErrorContext(r.Context(), "pricing failed", "property_id", propertyID,
			"status", http.StatusInternalServerError, "error", err)
		h.write(w, r, http.StatusInternalServerError, map[string]string{"error": "internal"})
	}
}

// reject answers a client error with a fixed code; nothing from the request is echoed.
func (h *Handler) reject(w http.ResponseWriter, r *http.Request, propertyID int64, status int, code string) {
	h.log.WarnContext(r.Context(), "pricing rejected", "property_id", propertyID, "status", status, "reason", code)
	h.write(w, r, status, map[string]string{"error": code})
}

func (h *Handler) write(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.log.WarnContext(r.Context(), "pricing write response failed", "status", status, "error", err)
	}
}
