package tenant

import "context"

type hostIDKey struct{}

// WithHostID attaches the authenticated host to ctx. Only auth middleware should call it.
func WithHostID(ctx context.Context, hostID int64) context.Context {
	return context.WithValue(ctx, hostIDKey{}, hostID)
}

// HostIDFromContext returns the authenticated host; missing or non-positive -> ok=false (fail closed).
func HostIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(hostIDKey{}).(int64)
	if !ok || id <= 0 {
		return 0, false
	}
	return id, true
}
