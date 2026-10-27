package tenant

import "context"

// Caller is the authenticated principal as handlers see it.
type Caller struct {
	HostID  int64
	Role    Role
	Subject string
}

// Is reports whether the caller holds exactly role r (an unknown/missing role matches none).
func (c Caller) Is(r Role) bool { return c.Role != "" && c.Role == r }

// CallerFromContext: ok=false when host or subject is missing (-> 401). A missing or unknown
// role still returns ok=true with Role "" so handlers answer 403, never a partial grant.
func CallerFromContext(ctx context.Context) (Caller, bool) {
	host, okHost := HostIDFromContext(ctx)
	sub, okSub := SubjectFromContext(ctx)
	if !okHost || !okSub {
		return Caller{}, false
	}
	role, _ := RoleFromContext(ctx) // unknown -> "" -> Is() false for every role
	return Caller{HostID: host, Role: role, Subject: sub}, true
}
