package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/your-username/villasync-truststay/backend/internal/zalo"
)

const (
	webStartRoute    = "GET /auth/zalo/web/start"
	webCallbackRoute = "GET /auth/zalo/web/callback"
	webRefreshMaxAge = int(WebSessionTTL / 1e9)
)

// ZaloCodeExchanger swaps an OAuth code (+ PKCE verifier) for a Zalo access token.
type ZaloCodeExchanger interface {
	ExchangeCode(ctx context.Context, code, verifier string) (string, error)
}

// WebSessionCreator mints a new rotating refresh token (satisfied by *WebSessionStore).
type WebSessionCreator interface {
	Create(ctx context.Context, hostID int64, userID string) (WebSession, error)
}

// StateKeeper stores + consumes the PKCE verifier by state (satisfied by *OAuthStateStore).
type StateKeeper interface {
	Put(ctx context.Context, state, verifier string) error
	Take(ctx context.Context, state string) (string, error)
}

// WebOAuthDeps are the collaborators for the Host web OAuth flow (V4a).
type WebOAuthDeps struct {
	OAuth        ZaloCodeExchanger
	Identity     ZaloIdentity
	Members      MembershipFinder
	Sessions     WebSessionCreator
	States       StateKeeper
	AppID        string
	AuthorizeURL string
	RedirectURI  string
	AdminURL     string
	Secure       bool
	Log          *slog.Logger
}

type WebOAuthHandler struct{ d WebOAuthDeps }

func NewWebOAuthHandler(d WebOAuthDeps) *WebOAuthHandler { return &WebOAuthHandler{d: d} }

func (h *WebOAuthHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc(webStartRoute, h.start)
	mux.HandleFunc(webCallbackRoute, h.callback)
}

// start: new state + PKCE verifier (verifier in Redis, state in a Lax cookie), then redirect to
// Zalo's consent screen with the S256 challenge.
func (h *WebOAuthHandler) start(w http.ResponseWriter, r *http.Request) {
	state, err := NewOAuthState()
	verifier, vErr := NewCodeVerifier()
	if err := errors.Join(err, vErr); err != nil {
		h.fail(w, r, webStartRoute, err)
		return
	}
	if err := h.d.States.Put(r.Context(), state, verifier); err != nil {
		h.fail(w, r, webStartRoute, err)
		return
	}
	setOAuthCookie(w, state, h.d.Secure)
	q := url.Values{
		"app_id":                {h.d.AppID},
		"redirect_uri":          {h.d.RedirectURI},
		"state":                 {state},
		"code_challenge":        {CodeChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
	http.Redirect(w, r, h.d.AuthorizeURL+"?"+q.Encode(), http.StatusFound)
}

// callback: the state must match both the cookie and a stored (one-time) verifier; the code is
// exchanged server-side, the user proven via Graph, and a host membership required.
func (h *WebOAuthHandler) callback(w http.ResponseWriter, r *http.Request) {
	clearOAuthCookie(w, h.d.Secure)
	state := r.URL.Query().Get("state")
	c, err := r.Cookie(oauthCookie(h.d.Secure))
	if err != nil || state == "" || c.Value != state {
		h.reject(w, r, webCallbackRoute, http.StatusBadRequest, "invalid_state")
		return
	}
	verifier, err := h.d.States.Take(r.Context(), state)
	if err != nil {
		h.reject(w, r, webCallbackRoute, http.StatusBadRequest, "invalid_state")
		return
	}
	accessToken, err := h.d.OAuth.ExchangeCode(r.Context(), r.URL.Query().Get("code"), verifier)
	if err != nil {
		h.rejectZalo(w, r, err)
		return
	}
	userID, err := h.d.Identity.Me(r.Context(), accessToken)
	if err != nil {
		h.rejectZalo(w, r, err)
		return
	}
	list, err := h.d.Members.ActiveMemberships(r.Context(), userID)
	if err != nil {
		h.fail(w, r, webCallbackRoute, err)
		return
	}
	host, ok := firstHostMembership(list)
	if !ok {
		h.reject(w, r, webCallbackRoute, http.StatusForbidden, "not_host")
		return
	}
	sess, err := h.d.Sessions.Create(r.Context(), host.HostID, userID)
	if err != nil {
		h.fail(w, r, webCallbackRoute, err)
		return
	}
	setRefreshCookie(w, sess.Token, h.d.Secure, webRefreshMaxAge)
	h.d.Log.InfoContext(r.Context(), "host web login", "host_id", host.HostID, "status", http.StatusFound)
	http.Redirect(w, r, h.d.AdminURL, http.StatusFound)
}

func (h *WebOAuthHandler) rejectZalo(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, zalo.ErrZaloUnavailable) {
		h.reject(w, r, webCallbackRoute, http.StatusServiceUnavailable, "zalo_unavailable")
		return
	}
	h.reject(w, r, webCallbackRoute, http.StatusUnauthorized, "zalo_token_invalid")
}

func (h *WebOAuthHandler) reject(w http.ResponseWriter, r *http.Request, route string, status int, code string) {
	h.d.Log.WarnContext(r.Context(), "web oauth rejected", "route", route, "status", status, "reason", code)
	writeJSON(w, status, code)
}

func (h *WebOAuthHandler) fail(w http.ResponseWriter, r *http.Request, route string, err error) {
	h.d.Log.ErrorContext(r.Context(), "web oauth failed", "route", route, "status", http.StatusInternalServerError, "error", err)
	writeJSON(w, http.StatusInternalServerError, "internal")
}
