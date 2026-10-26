package tenant

import (
	"context"
	"testing"
)

// Fail closed: only an explicit, known role counts. Host id alone grants no role.
func TestRoleFromContext(t *testing.T) {
	cases := map[string]struct {
		ctx  context.Context
		want Role
		ok   bool
	}{
		"missing":        {context.Background(), "", false},
		"host id only":   {WithHostID(context.Background(), 7), "", false},
		"unknown role":   {WithRole(context.Background(), Role("admin")), "", false},
		"empty role":     {WithRole(context.Background(), Role("")), "", false},
		"host":           {WithRole(context.Background(), RoleHost), RoleHost, true},
		"ctv":            {WithRole(context.Background(), RoleCTV), RoleCTV, true},
		"later wins set": {WithRole(WithRole(context.Background(), RoleHost), RoleCTV), RoleCTV, true},
	}
	for name, c := range cases {
		got, ok := RoleFromContext(c.ctx)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", name, got, ok, c.want, c.ok)
		}
	}
}
