package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
	"github.com/your-username/villasync-truststay/backend/internal/zalo"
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
	rc := cookie(rec, "__Host-vs_refresh")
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

func TestWebCallback_Rejections(t *testing.T) {
	t.Run("state cookie mismatch", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.startAndState(t)
		if rec := f.callback(t, "forged-state", webCode, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("mismatch = %d", rec.Code)
		}
	})
	t.Run("state expired/absent in store", func(t *testing.T) {
		f := newOAuthFixture(t)
		// A cookie whose state was never stored.
		if rec := f.callback(t, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", webCode, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("expired = %d", rec.Code)
		}
	})
	t.Run("no cookie", func(t *testing.T) {
		f := newOAuthFixture(t)
		state := f.startAndState(t)
		if rec := f.callback(t, state, webCode, false); rec.Code != http.StatusBadRequest {
			t.Fatalf("no cookie = %d", rec.Code)
		}
	})
	t.Run("state reuse (one-time)", func(t *testing.T) {
		f := newOAuthFixture(t)
		state := f.startAndState(t)
		if rec := f.callback(t, state, webCode, true); rec.Code != http.StatusFound {
			t.Fatalf("first = %d", rec.Code)
		}
		if rec := f.callback(t, state, webCode, true); rec.Code != http.StatusBadRequest {
			t.Fatalf("state reuse = %d", rec.Code)
		}
	})
	t.Run("zalo rejects code", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.oauth.err = zalo.ErrZaloTokenInvalid
		state := f.startAndState(t)
		if rec := f.callback(t, state, webCode, true); rec.Code != http.StatusUnauthorized {
			t.Fatalf("bad code = %d", rec.Code)
		}
	})
	t.Run("CTV (no host membership) forbidden", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.members.rows[webUser] = []members.Membership{{HostID: 7, HostName: "A", Role: tenant.RoleCTV}}
		state := f.startAndState(t)
		rec := f.callback(t, state, webCode, true)
		if rec.Code != http.StatusForbidden || cookie(rec, "__Host-vs_refresh") != nil {
			t.Fatalf("ctv web login = %d, refresh cookie set=%v", rec.Code, cookie(rec, "__Host-vs_refresh") != nil)
		}
	})
}
