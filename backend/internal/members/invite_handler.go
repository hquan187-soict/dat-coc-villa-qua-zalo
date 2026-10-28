package members

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// InviteHandler serves POST /api/ctv-invites (RoleHost): 201 {code, expiresAt}. The code is in
// this response only (no-store) and never logged; 409 too_many_invites past the cap (Y5).
type InviteHandler struct {
	store *InviteStore
	log   *slog.Logger
}

func NewInviteHandler(store *InviteStore, log *slog.Logger) *InviteHandler {
	return &InviteHandler{store: store, log: log}
}

func (h *InviteHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/ctv-invites", h)
}

func (h *InviteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	inv, err := h.store.CreateInvite(r.Context(), c.HostID, c.Subject)
	if errors.Is(err, ErrTooManyInvites) {
		httpjson.Error(w, r, h.log, http.StatusConflict, "too_many_invites")
		return
	}
	if err != nil {
		h.log.ErrorContext(r.Context(), "create invite failed", "host_id", c.HostID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	h.log.InfoContext(r.Context(), "invite created", "host_id", c.HostID, "status", http.StatusCreated)
	httpjson.Write(w, r, h.log, http.StatusCreated, inv)
}
