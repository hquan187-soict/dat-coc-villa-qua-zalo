package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const webhookPathPrefix = "/webhooks/payos/"

// checkEnv allows the simulator only where APP_ENV says dev or staging. An unset value is
// refused too: compose defaults APP_ENV to prod, so "not set" must never mean "safe".
func checkEnv(getenv func(string) string) error {
	switch getenv("APP_ENV") {
	case "dev", "staging":
		return nil
	default:
		return fmt.Errorf("%w: APP_ENV must be dev or staging for the simulator to run", errRefused)
	}
}

// checkTarget accepts exactly three hosts: 127.0.0.1 and localhost on any port (the api published
// on loopback), and api:8080 (the api inside the compose network). Everything else is refused
// before any network activity, including look-alike names and other private addresses.
func checkTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: -url is not a URL", errRefused)
	}
	if u.Scheme != "http" || u.User != nil || u.Opaque != "" {
		return nil, fmt.Errorf("%w: -url must be plain http:// with no user part", errRefused)
	}
	host, port := u.Hostname(), u.Port()
	local := host == "127.0.0.1" || host == "localhost"
	compose := host == "api" && port == "8080"
	if !local && !compose {
		return nil, fmt.Errorf("%w: -url host must be 127.0.0.1, localhost or api:8080", errRefused)
	}
	if !strings.HasPrefix(u.Path, webhookPathPrefix) || len(u.Path) == len(webhookPathPrefix) {
		return nil, fmt.Errorf("%w: -url path must be %s<channel token>", errRefused, webhookPathPrefix)
	}
	return u, nil
}

// dialAllowed is the second line behind checkTarget: whatever the name resolved to, the socket
// may only reach this machine or a private (compose network) address.
func dialAllowed(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: dial address is not an IP", errRefused)
	}
	ip := ap.Addr().Unmap()
	if !ip.Is4() || (!ip.IsLoopback() && !ip.IsPrivate()) {
		return fmt.Errorf("%w: resolved address is neither loopback nor private IPv4", errRefused)
	}
	return nil
}

// guardedDialer refuses, at connect time, any address dialAllowed rejects.
func guardedDialer() *net.Dialer {
	return &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error { return dialAllowed(address) },
	}
}

// parseAt reads -at: empty = now, a Go duration = relative to now, else Vietnam local time.
func parseAt(raw string, now time.Time) (time.Time, error) {
	if raw == "" {
		return now, nil
	}
	if d, err := time.ParseDuration(raw); err == nil {
		return now.Add(d), nil
	}
	t, err := time.ParseInLocation(payOSTimeLayout, raw, vietnamTime)
	if err != nil {
		return time.Time{}, errors.New(`-at must be a duration like "-20m" or "2006-01-02 15:04:05" (Vietnam time)`)
	}
	return t, nil
}
