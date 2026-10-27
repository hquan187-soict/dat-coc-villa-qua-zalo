package auth

import (
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const maxZaloTokenBytes = 2048

// accessTokenPattern: printable ASCII without spaces (Zalo tokens are opaque strings); the
// length cap is checked separately (RE2 repeat counts stop at 1000).
var accessTokenPattern = regexp.MustCompile(`^[\x21-\x7e]+$`)

func validZaloToken(s string) bool {
	return len(s) <= maxZaloTokenBytes && accessTokenPattern.MatchString(s)
}

// sessionResponse is the success body of /auth/zalo/exchange and /auth/zalo/join (X2, Y7).
type sessionResponse struct {
	Kind       string      `json:"kind"`
	Token      string      `json:"token"`
	ExpiresAt  time.Time   `json:"expiresAt"`
	ServerTime time.Time   `json:"serverTime"`
	HostID     int64       `json:"hostId"`
	Role       tenant.Role `json:"role"`
}

// writeSession signs a 15' JWT for userID in membership m and answers 200 {kind:"session"}.
// Logs carry the result, host and role only (never the Zalo id or the token).
func writeSession(w http.ResponseWriter, r *http.Request, issuer *SessionIssuer, log *slog.Logger, userID string, m members.Membership) {
	s, err := issuer.Issue(Principal{Subject: userID, HostID: m.HostID, Role: m.Role})
	if err != nil {
		rejectAuth(w, r, log, "zalo session", http.StatusInternalServerError, resultInternal, err)
		return
	}
	log.InfoContext(r.Context(), "zalo session", "result", resultSession, "host_id", m.HostID, "role", string(m.Role))
	httpjson.Write(w, r, log, http.StatusOK, sessionResponse{
		Kind: resultSession, Token: s.Token, ExpiresAt: s.ExpiresAt, ServerTime: issuer.now(),
		HostID: m.HostID, Role: m.Role,
	})
}

// rejectAuth answers with a fixed result code; cause (never request content) is logged for
// server-side failures only.
func rejectAuth(w http.ResponseWriter, r *http.Request, log *slog.Logger, op string, status int, result string, cause error) {
	if cause != nil {
		log.ErrorContext(r.Context(), op+" failed", "status", status, "result", result, "error", cause)
	}
	httpjson.Error(w, r, log, status, result)
}
