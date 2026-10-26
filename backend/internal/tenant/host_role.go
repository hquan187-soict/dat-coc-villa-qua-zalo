package tenant

import "context"

// Role separates what a Host may do (pricing, payouts) from what a CTV acting inside the Host's
// tenant may do (holds). Both carry the same host_id for RLS; the role gates the endpoint.
type Role string

const (
	RoleHost Role = "host"
	RoleCTV  Role = "ctv"
)

type roleKey struct{}

// WithRole attaches the authenticated caller's role. Only auth middleware should call it.
func WithRole(ctx context.Context, r Role) context.Context {
	return context.WithValue(ctx, roleKey{}, r)
}

// RoleFromContext returns a known role; missing or unknown -> ok=false (fail closed: a host id
// alone never implies RoleHost).
func RoleFromContext(ctx context.Context) (Role, bool) {
	r, ok := ctx.Value(roleKey{}).(Role)
	if !ok || (r != RoleHost && r != RoleCTV) {
		return "", false
	}
	return r, true
}
