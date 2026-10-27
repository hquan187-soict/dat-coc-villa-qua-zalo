package auth

import (
	"log/slog"
	"net/http"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// firstHostMembership returns the caller's host membership (web admin is Host-only; a CTV has
// no host row and is refused).
func firstHostMembership(list []members.Membership) (members.Membership, bool) {
	for _, m := range list {
		if m.Role == tenant.RoleHost {
			return m, true
		}
	}
	return members.Membership{}, false
}

// writeJSON answers the web-login routes with a fixed error code. The callers already log the
// rejection itself; httpjson.Write only adds a line if the response could not be written.
func writeJSON(w http.ResponseWriter, r *http.Request, log *slog.Logger, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Write(w, r, log, status, map[string]string{"error": code})
}
