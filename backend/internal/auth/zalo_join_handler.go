package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/zalo"
)

const (
	maxJoinBody        = 4 << 10
	maxDisplayNameRune = 80 // = host_members.display_name CHECK
	resultInviteBad    = "invite_invalid"
	resultAlreadyIn    = "already_member"
)

// InviteRedeemer consumes an invite for a proven user (members.InviteStore).
type InviteRedeemer interface {
	RedeemInvite(ctx context.Context, userID, code, displayName string) (members.Membership, error)
}

// ZaloJoinHandler serves POST /auth/zalo/join {accessToken, code, displayName} (V3, Y7):
// the Zalo user proven by Graph redeems a one-time code and gets a session straight away.
// Unknown, expired and used codes are one answer (400 invite_invalid); the code and the
// display name never reach logs.
type ZaloJoinHandler struct {
	zalo    ZaloIdentity
	invites InviteRedeemer
	issuer  *SessionIssuer
	log     *slog.Logger
}

func NewZaloJoinHandler(z ZaloIdentity, inv InviteRedeemer, issuer *SessionIssuer, log *slog.Logger) *ZaloJoinHandler {
	return &ZaloJoinHandler{zalo: z, invites: inv, issuer: issuer, log: log}
}

func (h *ZaloJoinHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /auth/zalo/join", h)
}

type joinRequest struct {
	AccessToken string `json:"accessToken"`
	Code        string `json:"code"`
	DisplayName string `json:"displayName"`
}

func (h *ZaloJoinHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req joinRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxJoinBody, &req); reqErr != nil {
		httpjson.Error(w, r, h.log, reqErr.Status, reqErr.Code)
		return
	}
	name, nameOK := cleanDisplayName(req.DisplayName)
	if !validZaloToken(req.AccessToken) || !nameOK {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, "invalid_body")
		return
	}
	code, ok := members.NormalizeInviteCode(req.Code)
	if !ok { // malformed: same answer as a wrong code, without spending a Graph call
		httpjson.Error(w, r, h.log, http.StatusBadRequest, resultInviteBad)
		return
	}
	userID, err := h.zalo.Me(r.Context(), req.AccessToken)
	if err != nil {
		if errors.Is(err, zalo.ErrZaloTokenInvalid) {
			rejectAuth(w, r, h.log, "zalo join", http.StatusUnauthorized, resultInvalid, nil)
			return
		}
		rejectAuth(w, r, h.log, "zalo join", http.StatusServiceUnavailable, resultZaloDown, err)
		return
	}
	m, err := h.invites.RedeemInvite(r.Context(), userID, code, name)
	switch {
	case errors.Is(err, members.ErrInviteInvalid):
		rejectAuth(w, r, h.log, "zalo join", http.StatusBadRequest, resultInviteBad, nil)
	case errors.Is(err, members.ErrAlreadyMember):
		rejectAuth(w, r, h.log, "zalo join", http.StatusConflict, resultAlreadyIn, nil)
	case err != nil:
		rejectAuth(w, r, h.log, "zalo join", http.StatusInternalServerError, resultInternal, err)
	default:
		writeSession(w, r, h.issuer, h.log, userID, m)
	}
}

// cleanDisplayName trims and requires 1..80 runes of valid UTF-8 without control characters.
func cleanDisplayName(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxDisplayNameRune {
		return "", false
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			return "", false
		}
	}
	return s, true
}
