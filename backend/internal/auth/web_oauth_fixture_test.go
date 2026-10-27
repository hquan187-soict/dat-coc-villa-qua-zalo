package auth

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	webCode     = "zalo-oauth-code-xyz"
	webToken    = "zalo-web-access-token"
	webUser     = "7770001"
	adminURL    = "https://admin.villasync.vn"
	authorizeAt = "https://oauth.zaloapp.com/v4/permission"
)

// fakeOAuth maps (code) -> access token, recording the verifier it was called with.
type fakeOAuth struct {
	token    string
	err      error
	verifier string
}

func (f *fakeOAuth) ExchangeCode(_ context.Context, code, verifier string) (string, error) {
	f.verifier = verifier
	if f.err != nil {
		return "", f.err
	}
	if code != webCode {
		return "", context.Canceled
	}
	return f.token, nil
}

// fakeSessions records created sessions and returns a fixed token.
type fakeSessions struct {
	created []WebSession
	err     error
}

func (f *fakeSessions) Create(_ context.Context, hostID int64, userID string) (WebSession, error) {
	if f.err != nil {
		return WebSession{}, f.err
	}
	s := WebSession{Token: "refresh-tok-1", HostID: hostID, UserID: userID}
	f.created = append(f.created, s)
	return s, nil
}

type oauthFixture struct {
	h       *WebOAuthHandler
	oauth   *fakeOAuth
	zalo    *fakeZalo
	members *fakeMembers
	states  *OAuthStateStore
	mux     *http.ServeMux
	logs    *bytes.Buffer
	secure  bool
}

func newOAuthFixture(t *testing.T) *oauthFixture {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	f := &oauthFixture{
		oauth:   &fakeOAuth{token: webToken},
		zalo:    &fakeZalo{users: map[string]string{webToken: webUser}},
		members: &fakeMembers{rows: map[string][]members.Membership{webUser: {{HostID: 7, HostName: "Villa A", Role: tenant.RoleHost}}}},
		states:  NewOAuthStateStore(redis.NewClient(&redis.Options{Addr: mr.Addr()}), "test"),
		mux:     http.NewServeMux(),
		logs:    &bytes.Buffer{},
		secure:  true,
	}
	f.h = NewWebOAuthHandler(WebOAuthDeps{
		OAuth: f.oauth, Identity: f.zalo, Members: f.members, Sessions: &fakeSessions{}, States: f.states,
		AppID: "appid", AuthorizeURL: authorizeAt, RedirectURI: adminURL + "/auth/zalo/web/callback",
		AdminURL: adminURL, Secure: f.secure, Log: slog.New(slog.NewJSONHandler(f.logs, nil)),
	})
	f.h.Register(f.mux)
	return f
}

// start performs GET /auth/zalo/web/start and returns the recorder.
func (f *oauthFixture) start(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/auth/zalo/web/start", nil))
	return rec
}

func cookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
