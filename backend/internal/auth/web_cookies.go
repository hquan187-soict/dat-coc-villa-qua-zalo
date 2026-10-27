package auth

import "net/http"

// Cookie names. Over https each cookie carries a prefix the browser enforces (RFC 6265bis); dev
// (http loopback) drops it, because both prefixes require Secure. Both cookies are HttpOnly.
//   - __Host-   needs Secure + no Domain + Path=/ : the OAuth state cookie, which has Path=/.
//   - __Secure- needs Secure only                 : the refresh cookie, which is scoped to /auth/.
//
// A __Host- cookie with any other Path is silently DROPPED by the browser: the refresh cookie was
// named __Host-vs_refresh with Path=/auth/ until the first real https login showed that every
// session vanished right after the callback (login loop, 2026-11-12).
const (
	oauthCookieName      = "vs_oauth"
	refreshCookieName    = "vs_refresh"
	hostPrefix           = "__Host-"
	securePrefix         = "__Secure-"
	refreshCookiePath    = "/auth/"
	oauthCookieMaxAgeSec = 600
)

func oauthCookie(secure bool) string {
	if secure {
		return hostPrefix + oauthCookieName
	}
	return oauthCookieName
}

func refreshName(secure bool) string {
	if secure {
		return securePrefix + refreshCookieName
	}
	return refreshCookieName
}

// setOAuthCookie carries the CSRF state during the redirect dance (SameSite=Lax so it survives
// the return navigation from Zalo).
func setOAuthCookie(w http.ResponseWriter, state string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookie(secure), Value: state, Path: "/", HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteLaxMode, MaxAge: oauthCookieMaxAgeSec,
	})
}

func clearOAuthCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: oauthCookie(secure), Value: "", Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

// setRefreshCookie scopes the refresh token to /auth/ with SameSite=Strict.
func setRefreshCookie(w http.ResponseWriter, token string, secure bool, maxAgeSec int) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshName(secure), Value: token, Path: refreshCookiePath, HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAgeSec,
	})
}

func clearRefreshCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: refreshName(secure), Value: "", Path: refreshCookiePath, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}
