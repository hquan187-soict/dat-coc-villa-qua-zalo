package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func TestVerify_ValidToken(t *testing.T) {
	f := newFixture(t)
	got, err := f.v.Verify(f.good(t, validClaims()))
	want := Principal{Subject: "zalo_123", HostID: 7, Role: tenant.RoleHost}
	if err != nil || got != want {
		t.Fatalf("Verify = %+v, %v; want %+v", got, err, want)
	}
}

// Expired by 20s is still inside the 30s leeway.
func TestVerify_LeewayAccepts(t *testing.T) {
	f := newFixture(t)
	c := validClaims()
	c["iat"] = fixtureNow.Add(-MaxTokenLifetime - 20*time.Second).Unix()
	c["exp"] = fixtureNow.Add(-20 * time.Second).Unix()
	if _, err := f.v.Verify(f.good(t, c)); err != nil {
		t.Fatalf("Verify within leeway: %v", err)
	}
}

func TestVerify_RejectsForgedOrInvalid(t *testing.T) {
	f := newFixture(t)
	_, otherPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	with := func(k string, v any) jwt.MapClaims {
		c := validClaims()
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
		return c
	}
	cases := map[string]string{
		"alg none":            sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, fixtureKid, validClaims()),
		"HS256 with pubkey":   sign(t, jwt.SigningMethodHS256, []byte(f.pub), fixtureKid, validClaims()),
		"unknown kid":         sign(t, jwt.SigningMethodEdDSA, f.priv, "k9", validClaims()),
		"missing kid":         sign(t, jwt.SigningMethodEdDSA, f.priv, "", validClaims()),
		"other key same kid":  sign(t, jwt.SigningMethodEdDSA, otherPriv, fixtureKid, validClaims()),
		"expired past leeway": f.good(t, with("exp", fixtureNow.Add(-31*time.Second).Unix())),
		"missing exp":         f.good(t, with("exp", nil)),
		"missing iat":         f.good(t, with("iat", nil)),
		"iat in future":       f.good(t, with("iat", fixtureNow.Add(2*time.Minute).Unix())),
		"lifetime > 15m":      f.good(t, with("exp", fixtureNow.Add(MaxTokenLifetime+time.Second).Unix())),
		"exp before iat":      f.good(t, jwt.MapClaims{"sub": "zalo_123", "hid": 7, "role": "host", "iss": Issuer, "aud": Audience, "iat": fixtureNow.Add(20 * time.Second).Unix(), "exp": fixtureNow.Add(10 * time.Second).Unix()}),
		"wrong aud":           f.good(t, with("aud", "other-api")),
		"missing aud":         f.good(t, with("aud", nil)),
		"wrong iss":           f.good(t, with("iss", "evil")),
		"hid zero":            f.good(t, with("hid", 0)),
		"hid negative":        f.good(t, with("hid", -3)),
		"hid string":          f.good(t, with("hid", "7")),
		"hid fraction":        f.good(t, with("hid", 7.5)),
		"missing hid":         f.good(t, with("hid", nil)),
		"role admin":          f.good(t, with("role", "admin")),
		"missing role":        f.good(t, with("role", nil)),
		"missing sub":         f.good(t, with("sub", nil)),
		"sub bad chars":       f.good(t, with("sub", "a b")),
		"garbage":             "not.a.jwt",
		"empty":               "",
	}
	for name, raw := range cases {
		if p, err := f.v.Verify(raw); !errors.Is(err, ErrInvalidToken) || p != (Principal{}) {
			t.Errorf("%s: Verify = %+v, %v; want ErrInvalidToken + zero principal", name, p, err)
		}
	}
}

// The reason is a fixed category usable in logs; it never carries token content.
func TestVerify_ReasonCategory(t *testing.T) {
	f := newFixture(t)
	c := validClaims()
	c["exp"] = fixtureNow.Add(-time.Hour).Unix()
	c["iat"] = fixtureNow.Add(-time.Hour - time.Minute).Unix()
	cases := map[string]struct {
		raw  string
		want string
	}{
		"kid":       {sign(t, jwt.SigningMethodEdDSA, f.priv, "k9", validClaims()), ReasonUnknownKey},
		"alg":       {sign(t, jwt.SigningMethodHS256, []byte(f.pub), fixtureKid, validClaims()), ReasonSignature},
		"expired":   {f.good(t, c), ReasonExpired},
		"malformed": {"abc", ReasonMalformed},
		"claims":    {f.good(t, jwt.MapClaims{"sub": "x", "hid": 7, "role": "boss", "iss": Issuer, "aud": Audience, "iat": fixtureNow.Unix(), "exp": fixtureNow.Add(time.Minute).Unix()}), ReasonClaims},
	}
	for name, tc := range cases {
		_, err := f.v.Verify(tc.raw)
		var ve *VerifyError
		if !errors.As(err, &ve) || ve.Reason != tc.want {
			t.Errorf("%s: err = %v; want reason %q", name, err, tc.want)
		}
	}
}
