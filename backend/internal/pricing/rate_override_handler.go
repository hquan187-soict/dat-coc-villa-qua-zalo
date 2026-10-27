package pricing

import (
	"net/http"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
)

// putOverrides upserts up to 90 dated rates in one statement; existing nights are overwritten.
func (h *Handler) putOverrides(w http.ResponseWriter, r *http.Request) {
	hostID, propertyID, ok := h.authorize(w, r)
	if !ok {
		return
	}
	var req overridesRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxOverridesBodyBytes, &req); reqErr != nil {
		h.reject(w, r, propertyID, reqErr.Status, reqErr.Code)
		return
	}
	nights, rates, verr := validateOverrides(req, h.now())
	if verr != nil {
		h.reject(w, r, propertyID, http.StatusUnprocessableEntity, verr.code)
		return
	}
	n, err := UpsertOverrides(r.Context(), h.db, hostID, propertyID, nights, rates)
	if err != nil {
		h.storeError(w, r, propertyID, err)
		return
	}
	h.log.InfoContext(r.Context(), "rate overrides upserted", "property_id", propertyID, "count", n, "status", http.StatusOK)
	h.write(w, r, http.StatusOK, map[string]int64{"upserted": n})
}

// deleteOverride removes one night; any well-formed date is accepted (past nights included).
func (h *Handler) deleteOverride(w http.ResponseWriter, r *http.Request) {
	hostID, propertyID, ok := h.authorize(w, r)
	if !ok {
		return
	}
	night := r.PathValue("night")
	if !validNightFormat(night) {
		h.reject(w, r, propertyID, http.StatusUnprocessableEntity, "invalid_night")
		return
	}
	if err := DeleteOverride(r.Context(), h.db, hostID, propertyID, night); err != nil {
		h.storeError(w, r, propertyID, err)
		return
	}
	h.log.InfoContext(r.Context(), "rate override deleted", "property_id", propertyID, "status", http.StatusNoContent)
	w.WriteHeader(http.StatusNoContent)
}
