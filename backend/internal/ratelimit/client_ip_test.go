package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	got, err := ParseTrustedProxies(" 10.0.0.0/8, 172.17.0.1/32 ,")
	if err != nil || len(got) != 2 {
		t.Fatalf("parse = %v, %v", got, err)
	}
	if empty, err := ParseTrustedProxies(""); err != nil || len(empty) != 0 {
		t.Fatalf("empty = %v, %v", empty, err)
	}
	for _, bad := range []string{"10.0.0.1", "nope/8", "10.0.0.0/33"} {
		if _, err := ParseTrustedProxies(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestClientIP_UsesCFHeaderOnlyFromTrustedProxy(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.0/8")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	c := NewClientIP(trusted)
	cases := []struct {
		name, remote, cf, want string
	}{
		{"trusted proxy with header", "10.1.2.3:4000", "203.0.113.9", "203.0.113.9"},
		{"trusted proxy with ipv6 header", "10.1.2.3:4000", "2001:db8::1", "2001:db8::1"},
		{"trusted proxy, garbage header", "10.1.2.3:4000", "evil, 1.2.3.4", "10.1.2.3"},
		{"trusted proxy, no header", "10.1.2.3:4000", "", "10.1.2.3"},
		{"untrusted peer spoofing header", "198.51.100.4:5000", "203.0.113.9", "198.51.100.4"},
		{"ipv6 peer", "[2001:db8::2]:443", "", "2001:db8::2"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil)
		req.RemoteAddr = tc.remote
		if tc.cf != "" {
			req.Header.Set("CF-Connecting-IP", tc.cf)
		}
		if got := c.Of(req); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}
