package auth

import (
	"encoding/json"
	"net/http"

	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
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

func writeJSON(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}
