package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
)

const (
	refreshRoute = "POST /auth/session/refresh"
	logoutRoute  = "POST /auth/session/logout"
)

// WebSessionRotator rotates + revokes refresh tokens (satisfied by *WebSessionStore).
type WebSessionRotator interface {
	Rotate(ctx context.Context, token string) (WebSession, error)
	Revoke(ctx context.Context, token string) error
}

// WebSessionHandler turns the refresh cookie into a 15' JWT (refresh) and ends a session
// (logout). Both require a same-origin request (Origin ∈ the admin allowlist, W6); the refresh
// cookie is SameSite=Strict already, Origin is the second layer.
type WebSessionHandler struct {
	sessions WebSessionRotator
	issuer   *SessionIssuer
	members  MembershipFinder
	origins  []string
	secure   bool
	log      *slog.Logger
}

func NewWebSessionHandler(sessions WebSessionRotator, issuer *SessionIssuer, members MembershipFinder, origins []string, secure bool, log *slog.Logger) *WebSessionHandler {
	return &WebSessionHandler{sessions: sessions, issuer: issuer, members: members, origins: origins, secure: secure, log: log}
}

func (h *WebSessionHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(refreshRoute, h.refresh)
	mux.HandleFunc(logoutRoute, h.logout)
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
	sess, err := h.sessions.Rotate(r.Context(), c.Value)
	if err != nil {
		clearRefreshCookie(w, h.secure) // reuse or invalid -> drop the cookie
		if errors.Is(err, ErrReuseDetected) {
			h.reject(w, r, refreshRoute, http.StatusUnauthorized, "session_reuse")
			return
		}
		if errors.Is(err, ErrSessionInvalid) {
			h.reject(w, r, refreshRoute, http.StatusUnauthorized, "no_session")
			return
		}
		h.fail(w, r, refreshRoute, err)
		return
	}
	// Membership is re-checked so a revoked Host loses access within one refresh (K3).
	list, err := h.members.ActiveMemberships(r.Context(), sess.UserID)
	if err != nil {
		h.fail(w, r, refreshRoute, err)
		return
	}
	host, ok := firstHostMembership(list)
	if !ok || host.HostID != sess.HostID {
		clearRefreshCookie(w, h.secure)
		h.reject(w, r, refreshRoute, http.StatusForbidden, "not_host")
		return
	}
	s, err := h.issuer.Issue(Principal{Subject: sess.UserID, HostID: sess.HostID, Role: host.Role})
	if err != nil {
		h.fail(w, r, refreshRoute, err)
		return
	}
	setRefreshCookie(w, sess.Token, h.secure, webRefreshMaxAge)
	httpjson.Write(w, r, h.log, http.StatusOK, sessionResponse{
		Kind: resultSession, Token: s.Token, ExpiresAt: s.ExpiresAt, ServerTime: h.issuer.now(),
		HostID: sess.HostID, Role: host.Role,
	})
}

func (h *WebSessionHandler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.sameOrigin(r) {
		h.reject(w, r, logoutRoute, http.StatusForbidden, "forbidden_origin")
		return
	}
	if c, err := r.Cookie(refreshName(h.secure)); err == nil && c.Value != "" {
		if err := h.sessions.Revoke(r.Context(), c.Value); err != nil {
			h.fail(w, r, logoutRoute, err)
			return
		}
	}
	clearRefreshCookie(w, h.secure)
	w.WriteHeader(http.StatusNoContent)
}

// sameOrigin requires an Origin header in the admin allowlist (missing/foreign -> false).
func (h *WebSessionHandler) sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o != "" && slices.Contains(h.origins, o)
}

func (h *WebSessionHandler) reject(w http.ResponseWriter, r *http.Request, route string, status int, code string) {
	h.log.WarnContext(r.Context(), "web session rejected", "route", route, "status", status, "reason", code)
	writeJSON(w, status, code)
}

func (h *WebSessionHandler) fail(w http.ResponseWriter, r *http.Request, route string, err error) {
	h.log.ErrorContext(r.Context(), "web session failed", "route", route, "status", http.StatusInternalServerError, "error", err)
	writeJSON(w, http.StatusInternalServerError, "internal")
}
