package members

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const maxListInvites = 100

// hashHexPattern = the hex SHA-256 id this API exposes (never the raw invite code: a SHA-256
// cannot be reversed to the code, so it is safe to show and to cancel by).
var hashHexPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// RLS scopes to the tenant. Pending = unused and unexpired. Only the hash is kept, so only the
// hash (not the code) can be returned.
const selectPendingInvitesSQL = `SELECT encode(code_sha256, 'hex'), created_by, created_at, expires_at
  FROM ctv_invites WHERE used_at IS NULL AND expires_at > now() ORDER BY created_at LIMIT $1`

// Cancel removes a still-pending invite by its hash; a used/expired/foreign one is untouched.
const cancelInviteSQL = `DELETE FROM ctv_invites WHERE code_sha256 = decode($1, 'hex') AND used_at IS NULL`

// PendingInvite is the Host-facing view of an open invite: identified by its hash, never its code.
type PendingInvite struct {
	ID        string    `json:"id"` // hex SHA-256 (non-reversible)
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func ListPendingInvites(ctx context.Context, db tenant.TxBeginner, hostID int64) ([]PendingInvite, error) {
	out := []PendingInvite{}
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectPendingInvitesSQL, maxListInvites)
		if err != nil {
			return fmt.Errorf("select pending invites: %w", err)
		}
		var p PendingInvite
		_, err = pgx.ForEachRow(rows, []any{&p.ID, &p.CreatedBy, &p.CreatedAt, &p.ExpiresAt}, func() error {
			out = append(out, p)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list pending invites: %w", err)
	}
	return out, nil
}

func CancelInvite(ctx context.Context, db tenant.TxBeginner, hostID int64, hashHex string) (bool, error) {
	var affected int64
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, cancelInviteSQL, hashHex)
		if err != nil {
			return fmt.Errorf("cancel invite: %w", err)
		}
		affected = tag.RowsAffected()
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("cancel invite: %w", err)
	}
	return affected > 0, nil
}

// InviteListHandler serves GET /api/invites (list pending) and DELETE /api/invites/{id} (cancel),
// RoleHost only. The raw code is never returned; cancellation is by the invite's hash.
type InviteListHandler struct {
	db  tenant.TxBeginner
	log *slog.Logger
}

func NewInviteListHandler(db tenant.TxBeginner, log *slog.Logger) *InviteListHandler {
	return &InviteListHandler{db: db, log: log}
}

func (h *InviteListHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/invites", h)
	mux.Handle("DELETE /api/invites/{id}", h)
}

func (h *InviteListHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	if r.Method == http.MethodDelete {
		h.cancel(w, r, c.HostID)
		return
	}
	list, err := ListPendingInvites(r.Context(), h.db, c.HostID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "invite list failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	httpjson.Write(w, r, h.log, http.StatusOK, map[string]any{"invites": list})
}

func (h *InviteListHandler) cancel(w http.ResponseWriter, r *http.Request, hostID int64) {
	id := r.PathValue("id")
	if !hashHexPattern.MatchString(id) {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_id")
		return
	}
	ok, err := CancelInvite(r.Context(), h.db, hostID, id)
	if err != nil {
		h.log.ErrorContext(r.Context(), "invite cancel failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusNotFound, "not_found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
