package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	refreshRoute = "POST /auth/session/refresh"
	logoutRoute  = "POST /auth/session/logout"
)

// WebSessionRotator rotates + revokes refresh tokens (satisfied by *WebSessionStore).
type WebSessionRotator interface {
	RotateChecked(ctx context.Context, token string, check func(ctx context.Context, hostID int64, userID string) error) (WebSession, error)
	RevokeSession(ctx context.Context, token string) (int64, string, error)
}

// WebSessionHandler turns the refresh cookie into a 15' JWT (refresh) and ends a session (logout).
type WebSessionHandler struct {
	sessions WebSessionRotator
	issuer   *SessionIssuer
	members  MembershipFinder
	denylist DenySetter
	origins  []string
	secure   bool
	log      *slog.Logger
}

func NewWebSessionHandler(sessions WebSessionRotator, issuer *SessionIssuer, members MembershipFinder, denylist DenySetter, origins []string, secure bool, log *slog.Logger) *WebSessionHandler {
	return &WebSessionHandler{sessions: sessions, issuer: issuer, members: members, denylist: denylist, origins: origins, secure: secure, log: log}
}

func (h *WebSessionHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(refreshRoute, h.refresh)
	mux.HandleFunc(logoutRoute, h.logout)
}

func (h *WebSessionHandler) checkHostMember(ctx context.Context, hostID int64, userID string) error {
	list, err := h.members.ActiveMemberships(ctx, userID)
	if err != nil {
		return err
	}
	ok := slices.ContainsFunc(list, func(m members.Membership) bool {
		return m.HostID == hostID && m.Role == tenant.RoleHost
	})
	if !ok {
		return ErrNotHostSession
	}
	return nil
}

func (h *WebSessionHandler) refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.sameOrigin(r) {
		h.reject(w, r, refreshRoute, http.StatusForbidden, "forbidden_origin")
		return
	}
	c, err := r.Cookie(refreshName(h.secure))
	if err != nil || c.Value == "" {
		h.reject(w, r, refreshRoute, http.StatusUnauthorized, "no_session")
		return
	}
	sess, err := h.sessions.RotateChecked(r.Context(), c.Value, h.checkHostMember)
	if err != nil {
		if errors.Is(err, ErrReuseDetected) {
			clearRefreshCookie(w, h.secure)
			h.reject(w, r, refreshRoute, http.StatusUnauthorized, "session_reuse")
			return
		}
		if errors.Is(err, ErrSessionInvalid) {
			clearRefreshCookie(w, h.secure)
			h.reject(w, r, refreshRoute, http.StatusUnauthorized, "no_session")
			return
		}
		if errors.Is(err, ErrNotHostSession) {
			clearRefreshCookie(w, h.secure)
			h.reject(w, r, refreshRoute, http.StatusForbidden, "not_host")
			return
		}
		h.fail(w, r, refreshRoute, err)
		return
	}
	s, err := h.issuer.Issue(Principal{Subject: sess.UserID, HostID: sess.HostID, Role: tenant.RoleHost})
	if err != nil {
		h.fail(w, r, refreshRoute, err)
		return
	}
	setRefreshCookie(w, sess.Token, h.secure, webRefreshMaxAge)
	httpjson.Write(w, r, h.log, http.StatusOK, sessionResponse{
		Kind: resultSession, Token: s.Token, ExpiresAt: s.ExpiresAt, ServerTime: h.issuer.now(),
		HostID: sess.HostID, Role: tenant.RoleHost,
	})
}

func (h *WebSessionHandler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.sameOrigin(r) {
		h.reject(w, r, logoutRoute, http.StatusForbidden, "forbidden_origin")
		return
	}
	if c, err := r.Cookie(refreshName(h.secure)); err == nil && c.Value != "" {
		hostID, userID, err := h.sessions.RevokeSession(r.Context(), c.Value)
		if err != nil {
			h.fail(w, r, logoutRoute, err)
			return
		}
		h.denyJWT(r, hostID, userID)
	}
	clearRefreshCookie(w, h.secure)
	w.WriteHeader(http.StatusNoContent)
}

func (h *WebSessionHandler) denyJWT(r *http.Request, hostID int64, userID string) {
	if h.denylist == nil || userID == "" || hostID <= 0 {
		return
	}
	if err := h.denylist.Deny(r.Context(), hostID, userID, MaxTokenLifetime); err != nil {
		h.log.WarnContext(r.Context(), "logout denylist failed", "route", logoutRoute, "error", err)
	}
}

func (h *WebSessionHandler) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && slices.Contains(h.origins, o)
}

func (h *WebSessionHandler) reject(w http.ResponseWriter, r *http.Request, route string, status int, code string) {
	h.log.WarnContext(r.Context(), "web session rejected", "route", route, "status", status, "reason", code)
	writeJSON(w, r, h.log, status, code)
}

func (h *WebSessionHandler) fail(w http.ResponseWriter, r *http.Request, route string, err error) {
	h.log.ErrorContext(r.Context(), "web session failed", "route", route, "status", http.StatusInternalServerError, "error", err)
	writeJSON(w, r, h.log, http.StatusInternalServerError, "internal")
}
