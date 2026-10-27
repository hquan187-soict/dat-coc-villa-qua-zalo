package ratelimit

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

const (
	// cfClientIPHeader is set by Cloudflare (Tunnel) to the visitor IP.
	cfClientIPHeader = "CF-Connecting-IP"
	// xffHeader carries proxy hops when running behind Tailscale Funnel or reverse proxies.
	xffHeader = "X-Forwarded-For"
)

// ClientIP resolves the rate-limit identity of a request: only when the TCP peer is inside
// TRUSTED_PROXY_CIDRS does it inspect CF-Connecting-IP and then the rightmost untrusted hop in
// X-Forwarded-For; otherwise it uses the TCP peer itself (spoofing-resistant).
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
		if xff, ok := c.xffClient(r.Header.Values(xffHeader)); ok {
			return xff.String()
		}
	}
	return addr.String()
}

// xffClient walks X-Forwarded-For right-to-left and returns the first valid IP outside c.trusted.
// If every hop is trusted, it returns the leftmost valid IP; any malformed hop aborts fallback.
func (c *ClientIP) xffClient(vals []string) (netip.Addr, bool) {
	var leftmost netip.Addr
	var haveValid bool
	for hi := len(vals) - 1; hi >= 0; hi-- {
		parts := strings.Split(vals[hi], ",")
		for pi := len(parts) - 1; pi >= 0; pi-- {
			raw := strings.TrimSpace(parts[pi])
			if raw == "" {
				continue
			}
			ip, err := netip.ParseAddr(raw)
			if err != nil {
				return netip.Addr{}, false
			}
			ip = ip.Unmap()
			leftmost, haveValid = ip, true
			if !c.isTrusted(ip) {
				return ip, true
			}
		}
	}
	return leftmost, haveValid
}

func (c *ClientIP) isTrusted(a netip.Addr) bool {
	for _, p := range c.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
