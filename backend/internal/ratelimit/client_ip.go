package ratelimit

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// cfClientIPHeader is set by Cloudflare (Tunnel) to the visitor IP.
const cfClientIPHeader = "CF-Connecting-IP"

// ClientIP resolves the rate-limit identity of a request: the CF header only when the TCP
// peer is a trusted proxy (TRUSTED_PROXY_CIDRS), otherwise the peer itself (no spoofing).
type ClientIP struct {
	trusted []netip.Prefix
}

// ParseTrustedProxies parses "cidr,cidr"; empty -> none trusted. Bare IPs are refused
// (write /32 or /128) so a typo cannot widen trust.
func ParseTrustedProxies(spec string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for i, raw := range strings.Split(spec, ",") {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy entry %d: not a CIDR", i)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func NewClientIP(trusted []netip.Prefix) *ClientIP { return &ClientIP{trusted: trusted} }

// Of returns the client IP as text; an unparsable RemoteAddr is returned verbatim (one bucket).
func (c *ClientIP) Of(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	addr := peer.Addr().Unmap()
	if c.isTrusted(addr) {
		if fwd, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(cfClientIPHeader))); err == nil {
			return fwd.Unmap().String()
		}
	}
	return addr.String()
}

func (c *ClientIP) isTrusted(a netip.Addr) bool {
	for _, p := range c.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
