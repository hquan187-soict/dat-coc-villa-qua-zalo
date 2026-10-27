package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var revokeSubjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const (
	sessionRevokeRoute = "POST /api/sessions/revoke"
	maxRevokeBody      = 1 << 10
	// denyTTL covers any JWT still alive: tokens live ≤ MaxTokenLifetime, so 15' from now is a safe
	// upper bound for the kill-switch window.
	denyTTL = MaxTokenLifetime
	// isMemberSQL runs under the caller's RLS scope, so it only ever sees this host's members;
	// revoked rows count (we still want to kill a revoked CTV's live JWT).
	isMemberSQL = `SELECT 1 FROM host_members WHERE user_id = $1 LIMIT 1`
)

// SessionRevokeHandler serves POST /api/sessions/revoke (RoleHost): denylist a member's sub so its
// live JWT stops working within ≤ 15'. The target must belong to the caller's host (RLS); a
// stranger -> 404, never a cross-tenant signal.
type SessionRevokeHandler struct {
	db       tenant.TxBeginner
	denylist DenySetter
	log      *slog.Logger
}

func NewSessionRevokeHandler(db tenant.TxBeginner, denylist DenySetter, log *slog.Logger) *SessionRevokeHandler {
	return &SessionRevokeHandler{db: db, denylist: denylist, log: log}
}

func (h *SessionRevokeHandler) Register(mux *http.ServeMux) {
	mux.Handle(sessionRevokeRoute, h)
}

type revokeRequest struct {
	UserID string `json:"userId"`
}

func (h *SessionRevokeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		h.reject(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		h.reject(w, r, http.StatusForbidden, "forbidden")
		return
	}
	var req revokeRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxRevokeBody, &req); reqErr != nil {
		h.reject(w, r, reqErr.Status, reqErr.Code)
		return
	}
	if !revokeSubjectPattern.MatchString(req.UserID) {
		h.reject(w, r, http.StatusBadRequest, "invalid_user_id")
		return
	}
	member, err := h.isMember(r.Context(), c.HostID, req.UserID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !member {
		h.reject(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err := h.denylist.Deny(r.Context(), c.HostID, req.UserID, denyTTL); err != nil {
		h.fail(w, r, err)
		return
	}
	h.log.InfoContext(r.Context(), "session revoked", "host_id", c.HostID, "status", http.StatusNoContent)
	w.WriteHeader(http.StatusNoContent)
}

// isMember reports whether userID belongs to hostID, scoped by RLS so other tenants are invisible.
func (h *SessionRevokeHandler) isMember(ctx context.Context, hostID int64, userID string) (bool, error) {
	var found bool
	err := tenant.WithHostTx(ctx, h.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var one int
		switch err := tx.QueryRow(ctx, isMemberSQL, userID).Scan(&one); {
		case err == nil:
			found = true
		case errors.Is(err, pgx.ErrNoRows):
			found = false
		default:
			return fmt.Errorf("is member: %w", err)
		}
		return nil
	})
	return found, err
}

// reject/fail never log req.UserID: it is a Zalo id (PII). Only the route and host id are logged.
func (h *SessionRevokeHandler) reject(w http.ResponseWriter, r *http.Request, status int, code string) {
	h.log.WarnContext(r.Context(), "request rejected", "route", sessionRevokeRoute, "status", status, "reason", code)
	httpjson.Write(w, r, h.log, status, map[string]string{"error": code})
}

func (h *SessionRevokeHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "session revoke failed", "route", sessionRevokeRoute, "status", http.StatusInternalServerError, "error", err)
	httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
}
