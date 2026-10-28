package auth

import "net/http"

// Cookie names: the __Host- prefix requires Secure + no Domain + Path=/ (RFC 6265bis); it only
// works over https, so dev (http loopback) drops the prefix (W4). Both are HttpOnly.
const (
	oauthCookieName      = "vs_oauth"
	refreshCookieName    = "vs_refresh"
	hostPrefix           = "__Host-"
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
		return hostPrefix + refreshCookieName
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

// setRefreshCookie scopes the refresh token to /auth/ with SameSite=Strict (W4).
func setRefreshCookie(w http.ResponseWriter, token string, secure bool, maxAgeSec int) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshName(secure), Value: token, Path: refreshCookiePath, HttpOnly: true, Secure: secure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAgeSec,
	})
}

func clearRefreshCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{Name: refreshName(secure), Value: "", Path: refreshCookiePath, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}
