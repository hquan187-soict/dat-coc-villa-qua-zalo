package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Browsers enforce cookie-name prefixes (RFC 6265bis) and silently drop a cookie that breaks the
// rule: no error anywhere, the session just never exists. This walks every cookie the package
// sets, in secure and dev mode, and applies the browser's own check.
func TestCookiePrefixRulesHoldForEveryCookieWeSet(t *testing.T) {
	for _, secure := range []bool{true, false} {
		rec := httptest.NewRecorder()
		setOAuthCookie(rec, "state", secure)
		clearOAuthCookie(rec, secure)
		setRefreshCookie(rec, "token", secure, 3600)
		clearRefreshCookie(rec, secure)
		cookies := rec.Result().Cookies()
		if len(cookies) != 4 {
			t.Fatalf("secure=%v: expected 4 Set-Cookie headers, got %d", secure, len(cookies))
		}
		for _, c := range cookies {
			assertBrowserAcceptsPrefix(t, secure, c)
		}
	}
}

func assertBrowserAcceptsPrefix(t *testing.T, secure bool, c *http.Cookie) {
	t.Helper()
	switch {
	case strings.HasPrefix(c.Name, "__Host-"):
		if !c.Secure || c.Domain != "" || c.Path != "/" {
			t.Errorf("%s would be dropped: __Host- needs Secure, no Domain and Path=/ (Secure=%v Domain=%q Path=%q)", c.Name, c.Secure, c.Domain, c.Path)
		}
	case strings.HasPrefix(c.Name, "__Secure-"):
		if !c.Secure {
			t.Errorf("%s would be dropped: __Secure- needs Secure", c.Name)
		}
	default:
		if secure {
			t.Errorf("%s has no prefix over https", c.Name)
		}
	}
	if !secure && (strings.HasPrefix(c.Name, "__Host-") || strings.HasPrefix(c.Name, "__Secure-")) {
		t.Errorf("%s uses a prefix on plain http, where the browser rejects it", c.Name)
	}
	if !c.HttpOnly {
		t.Errorf("%s must be HttpOnly", c.Name)
	}
}

// The refresh cookie stays scoped to /auth/: it must not travel with /api/* requests.
func TestRefreshCookieKeepsItsPathScope(t *testing.T) {
	rec := httptest.NewRecorder()
	setRefreshCookie(rec, "token", true, 3600)
	c := rec.Result().Cookies()[0]
	if c.Name != "__Secure-vs_refresh" || c.Path != "/auth/" || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("refresh cookie = %s Path=%q SameSite=%v", c.Name, c.Path, c.SameSite)
	}
}
