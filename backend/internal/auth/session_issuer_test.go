package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func newSigningSpec(t *testing.T, kid string) (spec string, pub ed25519.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return kid + ":" + base64.StdEncoding.EncodeToString(priv.Seed()), pub
}

func TestParseSigningKey_RequiresMatchingPublishedKey(t *testing.T) {
	spec, pub := newSigningSpec(t, "s1")
	_, otherPub := newSigningSpec(t, "x")
	seed := strings.SplitN(spec, ":", 2)[1]
	cases := []struct {
		name string
		spec string
		keys KeySet
		ok   bool
	}{
		{"match", spec, KeySet{"s1": pub}, true},
		{"kid not published", spec, KeySet{"other": pub}, false},
		{"published key differs", spec, KeySet{"s1": otherPub}, false},
		{"no kid", seed, KeySet{"s1": pub}, false},
		{"bad kid", "bad kid:" + seed, KeySet{"bad kid": pub}, false},
		{"short seed", "s1:" + base64.StdEncoding.EncodeToString([]byte("short")), KeySet{"s1": pub}, false},
		{"empty", "", KeySet{"s1": pub}, false},
	}
	for _, c := range cases {
		iss, err := ParseSigningKey(c.spec, c.keys)
		if (err == nil) != c.ok || (c.ok && iss == nil) {
			t.Errorf("%s: issuer=%v err=%v", c.name, iss != nil, err)
		}
		if err != nil && strings.Contains(err.Error(), seed) {
			t.Errorf("%s: error leaks the seed", c.name)
		}
	}
}

func TestSessionIssuer_TokenVerifiesWith15MinuteLifetime(t *testing.T) {
	spec, pub := newSigningSpec(t, "s1")
	keys := KeySet{"s1": pub}
	iss, err := ParseSigningKey(spec, keys)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	now := time.Now().Truncate(time.Second)
	iss.now = func() time.Time { return now }
	p := Principal{Subject: "1234567890", HostID: 7, Role: tenant.RoleCTV}
	s, err := iss.Issue(p)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !s.IssuedAt.Equal(now) || s.ExpiresAt.Sub(s.IssuedAt) != MaxTokenLifetime {
		t.Fatalf("session times = %v..%v", s.IssuedAt, s.ExpiresAt)
	}
	got, err := NewVerifier(keys).Verify(s.Token)
	if err != nil || got != p {
		t.Fatalf("verify = %+v, %v", got, err)
	}
}

func TestSessionIssuer_RefusesInvalidPrincipal(t *testing.T) {
	spec, pub := newSigningSpec(t, "s1")
	iss, err := ParseSigningKey(spec, KeySet{"s1": pub})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := iss.Issue(Principal{Subject: "1", HostID: 0, Role: tenant.RoleCTV}); err == nil {
		t.Fatal("issued a token for host 0")
	}
}
