package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
	"github.com/your-username/villasync-truststay/backend/internal/zalo"
)

const maxExchangeBody = 4 << 10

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
	metrics ExchangeObserver
}

// ExchangeObserver counts exchanges by result (satisfied by *metrics.Metrics).
type ExchangeObserver interface {
	ZaloExchange(result string)
}

// ExchangeOption configures a ZaloExchangeHandler.
type ExchangeOption func(*ZaloExchangeHandler)

// WithExchangeMetrics wires exchange-result counting.
func WithExchangeMetrics(m ExchangeObserver) ExchangeOption {
	return func(h *ZaloExchangeHandler) { h.metrics = m }
}

func NewZaloExchangeHandler(z ZaloIdentity, m MembershipFinder, issuer *SessionIssuer, log *slog.Logger, opts ...ExchangeOption) *ZaloExchangeHandler {
	h := &ZaloExchangeHandler{zalo: z, members: m, issuer: issuer, log: log}
	for _, o := range opts {
		o(h)
	}
	return h
}

func (h *ZaloExchangeHandler) count(result string) {
	if h.metrics != nil {
		h.metrics.ZaloExchange(result)
	}
}

func (h *ZaloExchangeHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /auth/zalo/exchange", h)
}

type exchangeRequest struct {
	AccessToken string `json:"accessToken"`
	HostID      *int64 `json:"hostId"`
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
	if !validZaloToken(req.AccessToken) || (req.HostID != nil && *req.HostID <= 0) {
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
			h.count(resultChooseHost)
			httpjson.Write(w, r, h.log, http.StatusOK, chooseHostResponse{Kind: resultChooseHost, Hosts: list})
			return
		}
		h.reject(w, r, http.StatusForbidden, resultNotMember, nil)
		return
	}
	h.count(resultSession)
	writeSession(w, r, h.issuer, h.log, userID, chosen)
}

func (h *ZaloExchangeHandler) reject(w http.ResponseWriter, r *http.Request, status int, result string, cause error) {
	h.count(result)
	rejectAuth(w, r, h.log, "zalo exchange", status, result, cause)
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
