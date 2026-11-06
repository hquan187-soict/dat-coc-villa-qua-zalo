package truststay

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	badgeIssueRoute  = "POST /api/properties/{id}/truststay-badge"
	badgeRevokeRoute = "DELETE /api/properties/{id}/truststay-badge"
)

// BadgeHandler: POST = create-or-get the property's badge link (200, same token every time);
// DELETE = revoke (204, idempotent). RoleHost only.
type BadgeHandler struct {
	db      tenant.TxBeginner
	signer  *Signer
	baseURL string
	log     *slog.Logger
}

func NewBadgeHandler(db tenant.TxBeginner, signer *Signer, baseURL string, log *slog.Logger) *BadgeHandler {
	return &BadgeHandler{db: db, signer: signer, baseURL: baseURL, log: log}
}

func (h *BadgeHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(badgeIssueRoute, h.issue)
	mux.HandleFunc(badgeRevokeRoute, h.revoke)
}

func (h *BadgeHandler) caller(w http.ResponseWriter, r *http.Request, route string) (tenant.Caller, int64, bool) {
	w.Header().Set("Cache-Control", "no-store")
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		reject(w, r, h.log, route, http.StatusUnauthorized, "unauthorized")
		return c, 0, false
	}
	if !c.Is(tenant.RoleHost) {
		reject(w, r, h.log, route, http.StatusForbidden, "forbidden")
		return c, 0, false
	}
	id, ok := pathID(r)
	if !ok {
		reject(w, r, h.log, route, http.StatusNotFound, "not_found")
	}
	return c, id, ok
}

func (h *BadgeHandler) issue(w http.ResponseWriter, r *http.Request) {
	c, propertyID, ok := h.caller(w, r, badgeIssueRoute)
	if !ok {
		return
	}
	b, err := IssueBadge(r.Context(), h.db, c.HostID, propertyID)
	switch {
	case errors.Is(err, ErrPropertyNotFound):
		reject(w, r, h.log, badgeIssueRoute, http.StatusNotFound, "not_found")
		return
	case errors.Is(err, ErrNoVerifiedBankAccount):
		reject(w, r, h.log, badgeIssueRoute, http.StatusConflict, "no_verified_bank_account")
		return
	case err != nil:
		fail(w, r, h.log, badgeIssueRoute, err)
		return
	}
	token, err := h.signer.Sign(Claims{V: tokenVersion, Kind: KindBadge, HostID: c.HostID, PropertyID: propertyID, BadgeID: b.ID, IssuedAt: b.CreatedAt.Unix()})
	if err != nil {
		fail(w, r, h.log, badgeIssueRoute, err)
		return
	}
	h.log.InfoContext(r.Context(), "truststay badge issued", "host_id", c.HostID, "property_id", propertyID, "badge_id", b.ID)
	httpjson.Write(w, r, h.log, http.StatusOK, linkResponse{URL: publicURL(h.baseURL, token), Token: token, CreatedAt: &b.CreatedAt})
}

func (h *BadgeHandler) revoke(w http.ResponseWriter, r *http.Request) {
	c, propertyID, ok := h.caller(w, r, badgeRevokeRoute)
	if !ok {
		return
	}
	err := RevokeBadge(r.Context(), h.db, c.HostID, propertyID)
	switch {
	case errors.Is(err, ErrPropertyNotFound):
		reject(w, r, h.log, badgeRevokeRoute, http.StatusNotFound, "not_found")
	case err != nil:
		fail(w, r, h.log, badgeRevokeRoute, err)
	default:
		h.log.InfoContext(r.Context(), "truststay badge revoked", "host_id", c.HostID, "property_id", propertyID)
		w.WriteHeader(http.StatusNoContent)
	}
}
