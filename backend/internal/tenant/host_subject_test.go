package tenant

import (
	"context"
	"testing"
)

// Fail closed: empty or missing subject -> ok=false.
func TestSubjectFromContext(t *testing.T) {
	cases := map[string]struct {
		ctx  context.Context
		want string
		ok   bool
	}{
		"missing": {context.Background(), "", false},
		"empty":   {WithSubject(context.Background(), ""), "", false},
		"set":     {WithSubject(context.Background(), "zalo_1"), "zalo_1", true},
	}
	for name, c := range cases {
		got, ok := SubjectFromContext(c.ctx)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", name, got, ok, c.want, c.ok)
		}
	}
}
