// Package members lists who acts inside a Host's tenant (host_members, migration 008).
// Week 4: read-only; rows are seeded by ops. Token checks against it come in Week 5 (K3).
package members

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const maxMembers = 500

// RLS scopes to the tenant. Revoked CTVs stay listed (revokedAt set) so the Host sees history.
const selectCTVsSQL = `SELECT user_id, display_name, role, created_at, revoked_at FROM host_members WHERE role = 'ctv' ORDER BY created_at, user_id LIMIT $1`

type Member struct {
	UserID      string     `json:"userId"`
	DisplayName string     `json:"displayName"`
	Role        string     `json:"role"`
	CreatedAt   time.Time  `json:"createdAt"`
	RevokedAt   *time.Time `json:"revokedAt"`
}

func ListCTVs(ctx context.Context, db tenant.TxBeginner, hostID int64) ([]Member, error) {
	out := []Member{}
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectCTVsSQL, maxMembers)
		if err != nil {
			return fmt.Errorf("select ctvs: %w", err)
		}
		var m Member
		_, err = pgx.ForEachRow(rows, []any{&m.UserID, &m.DisplayName, &m.Role, &m.CreatedAt, &m.RevokedAt}, func() error {
			out = append(out, m)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list ctvs: %w", err)
	}
	return out, nil
}

// Handler serves GET /api/ctvs (RoleHost only: a CTV must not enumerate colleagues).
type Handler struct {
	db  tenant.TxBeginner
	log *slog.Logger
}

func NewHandler(db tenant.TxBeginner, log *slog.Logger) *Handler {
	return &Handler{db: db, log: log}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/ctvs", h)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	list, err := ListCTVs(r.Context(), h.db, c.HostID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "ctv list failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"ctvs": list})
}
