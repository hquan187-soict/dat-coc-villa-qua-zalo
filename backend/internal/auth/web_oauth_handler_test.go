package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

const oauthCookieFull = "__Host-vs_oauth"

func TestWebStart_SetsStateCookieAndRedirects(t *testing.T) {
	f := newOAuthFixture(t)
	rec := f.start(t)
	if rec.Code != http.StatusFound {
		t.Fatalf("start = %d", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(rec.Header().Get("Location"), authorizeAt) {
		t.Fatalf("location = %q", rec.Header().Get("Location"))
	}
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("app_id") != "appid" ||
		q.Get("state") == "" || q.Get("redirect_uri") != adminURL+"/auth/zalo/web/callback" {
		t.Fatalf("authorize query = %v", q)
	}
	c := cookie(rec, oauthCookieFull)
	if c == nil || c.Value != q.Get("state") || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("oauth cookie = %+v", c)
	}
}

// callback drives a full login using the cookie + state from a prior start.
func (f *oauthFixture) callback(t *testing.T, state, code string, withCookie bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/auth/zalo/web/callback?code="+code+"&state="+state, nil)
	if withCookie {
		req.AddCookie(&http.Cookie{Name: oauthCookieFull, Value: state})
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *oauthFixture) startAndState(t *testing.T) string {
	t.Helper()
	return cookie(f.start(t), oauthCookieFull).Value
}

func TestWebCallback_HappyPathSetsRefreshCookie(t *testing.T) {
	f := newOAuthFixture(t)
	state := f.startAndState(t)
	rec := f.callback(t, state, webCode, true)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != adminURL {
		t.Fatalf("callback = %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
	rc := cookie(rec, "__Secure-vs_refresh")
	if rc == nil || rc.Value == "" || !rc.HttpOnly || !rc.Secure || rc.SameSite != http.SameSiteStrictMode || rc.Path != "/auth/" {
		t.Fatalf("refresh cookie = %+v", rc)
	}
	// oauth cookie cleared.
	if oc := cookie(rec, oauthCookieFull); oc == nil || oc.MaxAge >= 0 && oc.Value != "" {
		t.Fatalf("oauth cookie not cleared: %+v", oc)
	}
	if f.oauth.verifier == "" {
		t.Fatal("PKCE verifier not passed to code exchange")
	}
	if strings.Contains(f.logs.String(), webToken) || strings.Contains(f.logs.String(), webUser) {
		t.Fatalf("logs leak token/user: %s", f.logs.String())
	}
}

func assertAuthErrorRedirect(t *testing.T, rec *httptest.ResponseRecorder, wantCode string) {
	t.Helper()
	if rec.Code != http.StatusFound || cookie(rec, "__Secure-vs_refresh") != nil {
		t.Fatalf("code=%d refreshSet=%v; want 302 no refresh cookie", rec.Code, cookie(rec, "__Secure-vs_refresh") != nil)
	}
	want := adminURL + "/?auth_error=" + wantCode
	if got := rec.Header().Get("Location"); got != want {
		t.Fatalf("location=%q want %q", got, want)
	}
}

func TestWebCallback_Rejections(t *testing.T) {
	t.Run("state cookie mismatch", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.startAndState(t)
		assertAuthErrorRedirect(t, f.callback(t, "forged-state", webCode, true), "invalid_state")
	})
	t.Run("state expired/absent in store", func(t *testing.T) {
		f := newOAuthFixture(t)
		assertAuthErrorRedirect(t, f.callback(t, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", webCode, true), "invalid_state")
	})
	t.Run("no cookie", func(t *testing.T) {
		f := newOAuthFixture(t)
		state := f.startAndState(t)
		assertAuthErrorRedirect(t, f.callback(t, state, webCode, false), "invalid_state")
	})
	t.Run("empty code", func(t *testing.T) {
		f := newOAuthFixture(t)
		state := f.startAndState(t)
		assertAuthErrorRedirect(t, f.callback(t, state, "", true), "invalid_code")
	})
	t.Run("state reuse (one-time)", func(t *testing.T) {
		f := newOAuthFixture(t)
		state := f.startAndState(t)
		if rec := f.callback(t, state, webCode, true); rec.Code != http.StatusFound || rec.Header().Get("Location") != adminURL {
			t.Fatalf("first = %d -> %q", rec.Code, rec.Header().Get("Location"))
		}
		assertAuthErrorRedirect(t, f.callback(t, state, webCode, true), "invalid_state")
	})
	t.Run("zalo rejects code", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.oauth.err = zalo.ErrZaloTokenInvalid
		state := f.startAndState(t)
		assertAuthErrorRedirect(t, f.callback(t, state, webCode, true), "zalo_token_invalid")
	})
	t.Run("CTV (no host membership) forbidden", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.members.rows[webUser] = []members.Membership{{HostID: 7, HostName: "A", Role: tenant.RoleCTV}}
		state := f.startAndState(t)
		assertAuthErrorRedirect(t, f.callback(t, state, webCode, true), "not_host")
	})
}
