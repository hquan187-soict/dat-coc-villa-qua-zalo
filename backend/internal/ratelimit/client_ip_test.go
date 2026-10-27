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

func TestClientIP_UsesForwardedHeadersOnlyFromTrustedProxy(t *testing.T) {
	trusted, err := ParseTrustedProxies("10.0.0.0/8, 172.16.0.0/12")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	c := NewClientIP(trusted)
	cases := []struct {
		name, remote, cf string
		xff              []string
		want             string
	}{
		{"trusted proxy with CF header", "10.1.2.3:4000", "203.0.113.9", nil, "203.0.113.9"},
		{"CF header beats XFF", "10.1.2.3:4000", "203.0.113.9", []string{"198.51.100.7"}, "203.0.113.9"},
		{"trusted proxy with ipv6 CF header", "10.1.2.3:4000", "2001:db8::1", nil, "2001:db8::1"},
		{"trusted proxy, garbage CF falls back to peer", "10.1.2.3:4000", "evil, 1.2.3.4", nil, "10.1.2.3"},
		{"trusted proxy, single XFF", "10.1.2.3:4000", "", []string{"203.0.113.42"}, "203.0.113.42"},
		{"trusted proxy, XFF ignores spoofed left hop", "10.1.2.3:4000", "", []string{"1.2.3.4, 203.0.113.42, 172.16.0.9"}, "203.0.113.42"},
		{"trusted proxy, multi-header XFF rightmost untrusted", "10.1.2.3:4000", "", []string{"1.2.3.4", "203.0.113.55, 10.9.9.9"}, "203.0.113.55"},
		{"trusted proxy, XFF all trusted returns leftmost", "10.1.2.3:4000", "", []string{"10.0.0.4, 172.16.0.2"}, "10.0.0.4"},
		{"trusted proxy, malformed rightmost XFF falls back to peer", "10.1.2.3:4000", "", []string{"203.0.113.9, bogus"}, "10.1.2.3"},
		{"trusted proxy, no headers", "10.1.2.3:4000", "", nil, "10.1.2.3"},
		{"untrusted peer spoofing CF + XFF", "198.51.100.4:5000", "203.0.113.9", []string{"203.0.113.8"}, "198.51.100.4"},
		{"ipv6 peer", "[2001:db8::2]:443", "", nil, "2001:db8::2"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", nil)
		req.RemoteAddr = tc.remote
		if tc.cf != "" {
			req.Header.Set("CF-Connecting-IP", tc.cf)
		}
		for _, v := range tc.xff {
			req.Header.Add("X-Forwarded-For", v)
		}
		if got := c.Of(req); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}
