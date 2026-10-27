package tenant

import (
	"context"
	"testing"
)

func TestCallerFromContext(t *testing.T) {
	full := WithSubject(WithRole(WithHostID(context.Background(), 3), RoleCTV), "u1")
	if c, ok := CallerFromContext(full); !ok || c != (Caller{HostID: 3, Role: RoleCTV, Subject: "u1"}) {
		t.Fatalf("full = %+v, %v", c, ok)
	}
	cases := map[string]context.Context{
		"no host":    WithSubject(WithRole(context.Background(), RoleHost), "u1"),
		"no subject": WithRole(WithHostID(context.Background(), 3), RoleHost),
	}
	for name, ctx := range cases {
		if _, ok := CallerFromContext(ctx); ok {
			t.Errorf("%s: want ok=false", name)
		}
	}
	// Missing role is not an auth failure (401) but an authorization one (403): ok + empty role.
	c, ok := CallerFromContext(WithSubject(WithHostID(context.Background(), 3), "u1"))
	if !ok || c.Role != "" || c.Is(RoleHost) || c.Is(RoleCTV) {
		t.Fatalf("no role = %+v, %v", c, ok)
	}
}
