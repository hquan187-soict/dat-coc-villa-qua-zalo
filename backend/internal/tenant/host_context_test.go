package tenant

import (
	"context"
	"testing"
)

// Auth middleware (sau này) gắn host vào ctx; handler đọc lại. Thiếu / <= 0 -> ok=false (fail-closed).
func TestHostIDFromContext(t *testing.T) {
	cases := []struct {
		name   string
		ctx    context.Context
		want   int64
		wantOK bool
	}{
		{"có host", WithHostID(context.Background(), 7), 7, true},
		{"không có host", context.Background(), 0, false},
		{"host 0", WithHostID(context.Background(), 0), 0, false},
		{"host âm", WithHostID(context.Background(), -3), 0, false},
	}
	for _, c := range cases {
		got, ok := HostIDFromContext(c.ctx)
		if got != c.want || ok != c.wantOK {
			t.Errorf("%s: got (%d, %v), want (%d, %v)", c.name, got, ok, c.want, c.wantOK)
		}
	}
}
