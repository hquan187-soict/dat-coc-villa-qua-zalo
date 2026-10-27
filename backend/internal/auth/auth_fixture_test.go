package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const fixtureKid = "k1"

// fixtureNow is fixed so expiry cases do not depend on the wall clock.
var fixtureNow = time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)

type fixture struct {
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
	v    *Verifier
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keys, err := ParseKeySet(fixtureKid + ":" + base64.StdEncoding.EncodeToString(pub))
	if err != nil {
		t.Fatalf("parse key set: %v", err)
	}
	v := NewVerifier(keys)
	v.now = func() time.Time { return fixtureNow }
	return fixture{priv: priv, pub: pub, v: v}
}

// validClaims = a 15' host token issued at fixtureNow.
func validClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"sub": "zalo_123", "hid": 7, "role": "host", "iss": Issuer, "aud": Audience,
		"iat": fixtureNow.Unix(), "exp": fixtureNow.Add(MaxTokenLifetime).Unix(),
	}
}

// sign builds a token with any method/key/claims so tests can forge bad tokens.
func sign(t *testing.T, method jwt.SigningMethod, key any, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(method, claims)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return s
}

func (f fixture) good(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	return sign(t, jwt.SigningMethodEdDSA, f.priv, fixtureKid, claims)
}
