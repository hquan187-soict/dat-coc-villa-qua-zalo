package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
	"github.com/your-username/villasync-truststay/backend/internal/zalo"
)

const (
	maxExchangeBody   = 4 << 10
	maxZaloTokenBytes = 2048
)

// accessTokenPattern: printable ASCII without spaces (Zalo tokens are opaque strings); the
// length cap is checked separately (RE2 repeat counts stop at 1000).
var accessTokenPattern = regexp.MustCompile(`^[\x21-\x7e]+$`)

// Log-only result enum; the Zalo token, Zalo id and issued JWT never reach logs (K5).
const (
	resultSession    = "session"
	resultChooseHost = "choose_host"
	resultNotMember  = "not_member"
	resultInvalid    = "zalo_token_invalid"
	resultZaloDown   = "zalo_unavailable"
	resultInternal   = "internal"
)

// ZaloIdentity proves a Mini App access token (zalo.GraphClient).
type ZaloIdentity interface {
	Me(ctx context.Context, accessToken string) (string, error)
}

// MembershipFinder lists a user's active memberships (members.MembershipStore).
type MembershipFinder interface {
	ActiveMemberships(ctx context.Context, userID string) ([]members.Membership, error)
}

// ZaloExchangeHandler serves POST /auth/zalo/exchange (V1/V2, X2): Zalo access token -> JWT 15'.
// Membership is checked here, at every exchange, so a revocation bites within one token
// lifetime (K3). Answers carry Cache-Control: no-store.
type ZaloExchangeHandler struct {
	zalo    ZaloIdentity
	members MembershipFinder
	issuer  *SessionIssuer
	log     *slog.Logger
}

func NewZaloExchangeHandler(z ZaloIdentity, m MembershipFinder, issuer *SessionIssuer, log *slog.Logger) *ZaloExchangeHandler {
	return &ZaloExchangeHandler{zalo: z, members: m, issuer: issuer, log: log}
}

func (h *ZaloExchangeHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /auth/zalo/exchange", h)
}

type exchangeRequest struct {
	AccessToken string `json:"accessToken"`
	HostID      *int64 `json:"hostId"`
}

type sessionResponse struct {
	Kind       string      `json:"kind"`
	Token      string      `json:"token"`
	ExpiresAt  time.Time   `json:"expiresAt"`
	ServerTime time.Time   `json:"serverTime"`
	HostID     int64       `json:"hostId"`
	Role       tenant.Role `json:"role"`
}

type chooseHostResponse struct {
	Kind  string               `json:"kind"`
	Hosts []members.Membership `json:"hosts"`
}

func (h *ZaloExchangeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req exchangeRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxExchangeBody, &req); reqErr != nil {
		httpjson.Error(w, r, h.log, reqErr.Status, reqErr.Code)
		return
	}
	if len(req.AccessToken) > maxZaloTokenBytes || !accessTokenPattern.MatchString(req.AccessToken) || (req.HostID != nil && *req.HostID <= 0) {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_body")
		return
	}
	userID, err := h.zalo.Me(r.Context(), req.AccessToken)
	if err != nil {
		if errors.Is(err, zalo.ErrZaloTokenInvalid) {
			h.reject(w, r, http.StatusUnauthorized, resultInvalid, nil)
			return
		}
		h.reject(w, r, http.StatusServiceUnavailable, resultZaloDown, err)
		return
	}
	list, err := h.members.ActiveMemberships(r.Context(), userID)
	if err != nil {
		h.reject(w, r, http.StatusInternalServerError, resultInternal, err)
		return
	}
	list = knownRoles(list)
	chosen, ok := pickMembership(list, req.HostID)
	if !ok {
		if req.HostID == nil && len(list) > 1 {
			h.log.InfoContext(r.Context(), "zalo exchange", "result", resultChooseHost, "hosts", len(list))
			httpjson.Write(w, r, h.log, http.StatusOK, chooseHostResponse{Kind: resultChooseHost, Hosts: list})
			return
		}
		h.reject(w, r, http.StatusForbidden, resultNotMember, nil)
		return
	}
	s, err := h.issuer.Issue(Principal{Subject: userID, HostID: chosen.HostID, Role: chosen.Role})
	if err != nil {
		h.reject(w, r, http.StatusInternalServerError, resultInternal, err)
		return
	}
	h.log.InfoContext(r.Context(), "zalo exchange", "result", resultSession, "host_id", chosen.HostID, "role", string(chosen.Role))
	httpjson.Write(w, r, h.log, http.StatusOK, sessionResponse{
		Kind: resultSession, Token: s.Token, ExpiresAt: s.ExpiresAt, ServerTime: h.issuer.now(),
		HostID: chosen.HostID, Role: chosen.Role,
	})
}

// reject answers with the result code; cause (never request content) is logged for 5xx only.
func (h *ZaloExchangeHandler) reject(w http.ResponseWriter, r *http.Request, status int, result string, cause error) {
	if cause != nil {
		h.log.ErrorContext(r.Context(), "zalo exchange failed", "status", status, "result", result, "error", cause)
	}
	httpjson.Error(w, r, h.log, status, result)
}

// knownRoles drops rows whose role this API cannot represent (fail closed).
func knownRoles(list []members.Membership) []members.Membership {
	out := make([]members.Membership, 0, len(list))
	for _, m := range list {
		if m.Role == tenant.RoleHost || m.Role == tenant.RoleCTV {
			out = append(out, m)
		}
	}
	return out
}

// pickMembership: explicit hostId must be one of the user's hosts; without it, only a single
// membership is unambiguous.
func pickMembership(list []members.Membership, hostID *int64) (members.Membership, bool) {
	if hostID == nil {
		if len(list) == 1 {
			return list[0], true
		}
		return members.Membership{}, false
	}
	for _, m := range list {
		if m.HostID == *hostID {
			return m, true
		}
	}
	return members.Membership{}, false
}
