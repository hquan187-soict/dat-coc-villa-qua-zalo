package auth

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// MeHandler serves GET /api/me so UIs pick screens by the server's view of the caller (W2b),
// never by decoding the JWT client-side.
type MeHandler struct{ log *slog.Logger }

func NewMeHandler(log *slog.Logger) *MeHandler { return &MeHandler{log: log} }

func (h *MeHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/me", h)
}

type meResponse struct {
	Sub    string `json:"sub"`
	HostID int64  `json:"hostId"`
	Role   string `json:"role"`
}

func (h *MeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sub, okSub := tenant.SubjectFromContext(ctx)
	host, okHost := tenant.HostIDFromContext(ctx)
	role, okRole := tenant.RoleFromContext(ctx)
	if !okSub || !okHost || !okRole {
		h.write(w, r, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	h.write(w, r, http.StatusOK, meResponse{Sub: sub, HostID: host, Role: string(role)})
}

func (h *MeHandler) write(w http.ResponseWriter, r *http.Request, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		h.log.WarnContext(r.Context(), "me write response failed", "status", status, "error", err)
	}
}
