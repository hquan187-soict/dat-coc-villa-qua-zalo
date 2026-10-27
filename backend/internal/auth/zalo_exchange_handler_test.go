package auth

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

func TestExchange_SingleMembershipIssuesVerifiableSession(t *testing.T) {
	f := newExchangeFixture(t)
	f.members.rows[exZaloUser] = []members.Membership{{HostID: 7, HostName: "Villa Sương", Role: tenant.RoleCTV}}
	rec, out := f.post(t, exchangeBody(exZaloToken, 0))
	if rec.Code != http.StatusOK || out["kind"] != "session" || out["hostId"] != float64(7) || out["role"] != "ctv" {
		t.Fatalf("exchange = %d %v", rec.Code, out)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	tok, _ := out["token"].(string)
	p, err := NewVerifier(f.keys).Verify(tok)
	if err != nil || p != (Principal{Subject: exZaloUser, HostID: 7, Role: tenant.RoleCTV}) {
		t.Fatalf("issued token verify = %+v, %v", p, err)
	}
	exp, now := timeField(t, out, "expiresAt"), timeField(t, out, "serverTime")
	if life := exp.Sub(now); life <= MaxTokenLifetime-2e9 || life > MaxTokenLifetime {
		t.Fatalf("expiresAt - serverTime = %v", life)
	}
	f.assertNoSecretsLogged(t, tok)
}

func TestExchange_MultipleHostsNeedsChoice(t *testing.T) {
	f := newExchangeFixture(t)
	f.members.rows[exZaloUser] = []members.Membership{
		{HostID: 7, HostName: "Villa A", Role: tenant.RoleCTV},
		{HostID: 9, HostName: "Villa B", Role: tenant.RoleHost},
	}
	rec, out := f.post(t, exchangeBody(exZaloToken, 0))
	hosts, _ := out["hosts"].([]any)
	if rec.Code != http.StatusOK || out["kind"] != "choose_host" || len(hosts) != 2 || out["token"] != nil {
		t.Fatalf("choose = %d %v", rec.Code, out)
	}
	h1, _ := hosts[1].(map[string]any)
	if h1["hostId"] != float64(9) || h1["hostName"] != "Villa B" || h1["role"] != "host" || len(h1) != 3 {
		t.Fatalf("host entry = %v", h1)
	}
	rec, out = f.post(t, exchangeBody(exZaloToken, 9))
	if rec.Code != http.StatusOK || out["kind"] != "session" || out["role"] != "host" || out["hostId"] != float64(9) {
		t.Fatalf("chosen = %d %v", rec.Code, out)
	}
	f.assertNoSecretsLogged(t, out["token"].(string))
}

func TestExchange_Rejections(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(f *exchangeFixture)
		body   string
		status int
		code   string
	}{
		{"no membership", nil, exchangeBody(exZaloToken, 0), http.StatusForbidden, "not_member"},
		{"host not among memberships", func(f *exchangeFixture) {
			f.members.rows[exZaloUser] = []members.Membership{{HostID: 7, HostName: "A", Role: tenant.RoleCTV}}
		}, exchangeBody(exZaloToken, 8), http.StatusForbidden, "not_member"},
		{"zalo rejects token", nil, exchangeBody("wrong-token", 0), http.StatusUnauthorized, "zalo_token_invalid"},
		{"zalo down", func(f *exchangeFixture) { f.zalo.err = zalo.ErrZaloUnavailable }, exchangeBody(exZaloToken, 0), http.StatusServiceUnavailable, "zalo_unavailable"},
		{"zalo unknown error", func(f *exchangeFixture) { f.zalo.err = errors.New("boom") }, exchangeBody(exZaloToken, 0), http.StatusServiceUnavailable, "zalo_unavailable"},
		{"membership store down", func(f *exchangeFixture) { f.members.err = errors.New("db down") }, exchangeBody(exZaloToken, 0), http.StatusInternalServerError, "internal"},
		{"unknown field", nil, `{"accessToken":"` + exZaloToken + `","role":"host"}`, http.StatusBadRequest, "invalid_body"},
		{"empty token", nil, `{"accessToken":""}`, http.StatusBadRequest, "invalid_body"},
		{"token with space", nil, `{"accessToken":"a b"}`, http.StatusBadRequest, "invalid_body"},
		{"token too long", nil, `{"accessToken":"` + strings.Repeat("a", 2049) + `"}`, http.StatusBadRequest, "invalid_body"},
		{"zero host id", nil, `{"accessToken":"` + exZaloToken + `","hostId":0}`, http.StatusBadRequest, "invalid_body"},
		{"string host id", nil, `{"accessToken":"` + exZaloToken + `","hostId":"7"}`, http.StatusBadRequest, "invalid_body"},
		{"body too large", nil, `{"accessToken":"` + strings.Repeat("a", 5000) + `"}`, http.StatusRequestEntityTooLarge, "payload_too_large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newExchangeFixture(t)
			if c.setup != nil {
				c.setup(f)
			}
			rec, out := f.post(t, c.body)
			if rec.Code != c.status || out["error"] != c.code || out["token"] != nil {
				t.Fatalf("got %d %v; want %d %s", rec.Code, out, c.status, c.code)
			}
			f.assertNoSecretsLogged(t)
		})
	}
}

// Invalid bodies never cost a Graph round trip.
func TestExchange_BadBodyDoesNotCallZalo(t *testing.T) {
	f := newExchangeFixture(t)
	f.post(t, `{"accessToken":""}`)
	if f.zalo.calls != 0 {
		t.Fatalf("zalo called %d times for an invalid body", f.zalo.calls)
	}
}

func TestExchange_RevokedRoleOrUnknownRoleRefused(t *testing.T) {
	f := newExchangeFixture(t)
	f.members.rows[exZaloUser] = []members.Membership{{HostID: 7, HostName: "A", Role: tenant.Role("owner")}}
	rec, out := f.post(t, exchangeBody(exZaloToken, 0))
	if rec.Code != http.StatusForbidden || out["error"] != "not_member" {
		t.Fatalf("unknown role = %d %v", rec.Code, out)
	}
}
