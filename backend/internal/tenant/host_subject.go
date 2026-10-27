package tenant

import "context"

type subjectKey struct{}

// WithSubject attaches the authenticated user id (JWT sub). Only auth middleware should call it.
func WithSubject(ctx context.Context, sub string) context.Context {
	return context.WithValue(ctx, subjectKey{}, sub)
}

// SubjectFromContext returns the authenticated user id; missing or empty -> ok=false (fail closed).
func SubjectFromContext(ctx context.Context) (string, bool) {
	sub, ok := ctx.Value(subjectKey{}).(string)
	if !ok || sub == "" {
		return "", false
	}
	return sub, true
}
