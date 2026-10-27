package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// Issued token round-trips through the real verifier.
func TestIssueToken_RoundTrip(t *testing.T) {
	f := newFixture(t)
	p := Principal{Subject: "ctv_1", HostID: 42, Role: tenant.RoleCTV}
	raw, err := IssueToken(f.priv, fixtureKid, p, fixtureNow, 10*time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if got, err := f.v.Verify(raw); err != nil || got != p {
		t.Fatalf("Verify = %+v, %v; want %+v", got, err, p)
	}
}

func TestIssueToken_RejectsBadInput(t *testing.T) {
	f := newFixture(t)
	ok := Principal{Subject: "ctv_1", HostID: 42, Role: tenant.RoleCTV}
	cases := map[string]struct {
		p   Principal
		kid string
		ttl time.Duration
	}{
		"ttl > 15m":  {ok, fixtureKid, MaxTokenLifetime + time.Second},
		"ttl zero":   {ok, fixtureKid, 0},
		"bad kid":    {ok, "k/1", time.Minute},
		"hid zero":   {Principal{Subject: "a", HostID: 0, Role: tenant.RoleHost}, fixtureKid, time.Minute},
		"role admin": {Principal{Subject: "a", HostID: 1, Role: tenant.Role("admin")}, fixtureKid, time.Minute},
		"bad sub":    {Principal{Subject: "a b", HostID: 1, Role: tenant.RoleHost}, fixtureKid, time.Minute},
	}
	for name, c := range cases {
		if _, err := IssueToken(f.priv, c.kid, c.p, fixtureNow, c.ttl); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestParsePrivateSeed(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	got, err := ParsePrivateSeed(" " + seed + "\n")
	if err != nil || !got.Equal(priv) {
		t.Fatalf("ParsePrivateSeed: %v", err)
	}
	if _, err := ParsePrivateSeed(base64.StdEncoding.EncodeToString(priv.Seed()[:31])); !errors.Is(err, ErrBadPrivateSeed) {
		t.Fatalf("short seed err = %v", err)
	}
}
