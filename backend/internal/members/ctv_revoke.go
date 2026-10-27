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

var memberIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Only CTV rows are revocable: a Host cannot revoke itself or another Host here. Revoking
// twice keeps the first revoked_at (idempotent). RLS hides other hosts' rows -> 0 rows -> 404.
const revokeCTVSQL = `UPDATE host_members SET revoked_at = COALESCE(revoked_at, now()) WHERE user_id = $1 AND role = 'ctv'`

// RevokeCTV marks a CTV revoked; found=false when the tenant has no such CTV. Live JWTs stay
// valid until expiry (≤ 15'); the next Zalo exchange is refused. Holds are untouched.
func RevokeCTV(ctx context.Context, db tenant.TxBeginner, hostID int64, userID string) (bool, error) {
	var found bool
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, revokeCTVSQL, userID)
		if err != nil {
			return fmt.Errorf("revoke ctv: %w", err)
		}
		found = tag.RowsAffected() > 0
		return nil
	})
	return found, err
}

// SessionDenier kills live JWTs on the host's Redis denylist when a CTV is revoked.
type SessionDenier interface {
	Deny(ctx context.Context, hostID int64, sub string, ttl time.Duration) error
}

// RevokeOption configures a RevokeHandler.
type RevokeOption func(*RevokeHandler)

// WithSessionDenier wires immediate Redis JWT denylisting onto DELETE /api/ctvs/{userId}.
func WithSessionDenier(d SessionDenier, ttl time.Duration) RevokeOption {
	return func(h *RevokeHandler) {
		h.denylist = d
		h.denyTTL = ttl
	}
}

// RevokeHandler serves DELETE /api/ctvs/{userId} (RoleHost): 204, 404 not_found, 400 bad id.
type RevokeHandler struct {
	db       tenant.TxBeginner
	log      *slog.Logger
	denylist SessionDenier
	denyTTL  time.Duration
}

func NewRevokeHandler(db tenant.TxBeginner, log *slog.Logger, opts ...RevokeOption) *RevokeHandler {
	h := &RevokeHandler{db: db, log: log}
	for _, o := range opts {
		o(h)
	}
	return h
}

// revokeRoute is logged instead of r.URL.Path: the path carries the CTV's Zalo id.
const revokeRoute = "DELETE /api/ctvs/{userId}"

func (h *RevokeHandler) Register(mux *http.ServeMux) {
	mux.Handle(revokeRoute, h)
}

func (h *RevokeHandler) reject(w http.ResponseWriter, r *http.Request, status int, code string) {
	h.log.WarnContext(r.Context(), "request rejected", "route", revokeRoute, "status", status, "reason", code)
	httpjson.Write(w, r, h.log, status, map[string]string{"error": code})
}

func (h *RevokeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		h.reject(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		h.reject(w, r, http.StatusForbidden, "forbidden")
		return
	}
	userID := r.PathValue("userId")
	if !memberIDPattern.MatchString(userID) {
		h.reject(w, r, http.StatusBadRequest, "invalid_user_id")
		return
	}
	found, err := RevokeCTV(r.Context(), h.db, c.HostID, userID)
	if err != nil {
		h.log.ErrorContext(r.Context(), "revoke ctv failed", "host_id", c.HostID, "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	if !found {
		h.reject(w, r, http.StatusNotFound, "not_found")
		return
	}
	if h.denylist != nil && h.denyTTL > 0 {
		if dErr := h.denylist.Deny(r.Context(), c.HostID, userID, h.denyTTL); dErr != nil {
			h.log.WarnContext(r.Context(), "ctv revoke denylist failed", "host_id", c.HostID, "error", dErr)
		}
	}
	h.log.InfoContext(r.Context(), "ctv revoked", "host_id", c.HostID, "status", http.StatusNoContent)
	w.WriteHeader(http.StatusNoContent)
}
