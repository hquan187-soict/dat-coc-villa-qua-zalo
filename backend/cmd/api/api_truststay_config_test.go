package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/your-username/villasync-truststay/backend/internal/auth"
)

// trustEnv = zaloEnv (prod-capable) + a TrustStay key distinct from the JWT keys.
func trustEnv(t *testing.T) (map[string]string, string) {
	t.Helper()
	env, _ := zaloEnv(t)
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	env["TRUSTSTAY_SIGNING_KEY"] = "ts1:" + seed
	env["TRUSTSTAY_PUBLIC_KEYS"] = "ts1:" + auth.EncodePublicKey(pub)
	env["TRUSTSTAY_PUBLIC_BASE_URL"] = "https://verify.villasync.vn"
	// Prod also requires the Host web login (TASK 6): a prod-complete env carries it.
	env["ZALO_APP_ID"] = "2882exampleappid"
	env["ADMIN_BASE_URL"] = "https://admin.villasync.vn"
	return env, seed
}

func TestLoadConfig_TrustStayDisabledInDevWhenUnset(t *testing.T) {
	c, err := loadConfig(envOf(baseEnv()))
	if err != nil || c.TrustStay != nil {
		t.Fatalf("truststay = %+v, %v", c.TrustStay, err)
	}
}

func TestLoadConfig_TrustStayEnabled(t *testing.T) {
	env, _ := trustEnv(t)
	c, err := loadConfig(envOf(env))
	if err != nil || c.TrustStay == nil || c.TrustStay.Signer == nil || c.TrustStay.Verifier == nil || c.TrustStay.PublicBaseURL != "https://verify.villasync.vn" {
		t.Fatalf("truststay = %+v, %v", c.TrustStay, err)
	}
}

func TestLoadConfig_TrustStayRejects(t *testing.T) {
	jwtEnv, _ := zaloEnv(t)
	jwtSigning := jwtEnv["AUTH_JWT_SIGNING_KEY"]
	cases := map[string]map[string]string{
		"partial (no base url)":   {"TRUSTSTAY_PUBLIC_BASE_URL": ""},
		"partial (no keys)":       {"TRUSTSTAY_SIGNING_KEY": "", "TRUSTSTAY_PUBLIC_KEYS": ""},
		"base url http in prod":   {"APP_ENV": "prod", "CORS_ALLOWED_ORIGINS": "https://h5.zdn.vn", "TRUSTSTAY_PUBLIC_BASE_URL": "http://verify.villasync.vn"},
		"base url with path":      {"TRUSTSTAY_PUBLIC_BASE_URL": "https://verify.villasync.vn/v"},
		"signing kid unpublished": {"TRUSTSTAY_PUBLIC_KEYS": "ts9:" + base64.StdEncoding.EncodeToString(make([]byte, 32))},
	}
	for name, over := range cases {
		env, seed := trustEnv(t)
		for k, v := range over {
			env[k] = v
		}
		_, err := loadConfig(envOf(env))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), seed) {
			t.Errorf("%s: error leaks seed", name)
		}
	}
	// Reusing the JWT signing key for TrustStay is refused.
	env, _ := trustEnv(t)
	env["AUTH_JWT_SIGNING_KEY"], env["AUTH_JWT_PUBLIC_KEYS"] = jwtSigning, jwtEnv["AUTH_JWT_PUBLIC_KEYS"]
	kid, seed, _ := strings.Cut(jwtSigning, ":")
	env["TRUSTSTAY_SIGNING_KEY"] = "ts1:" + seed
	pubOfJWT := strings.Split(env["AUTH_JWT_PUBLIC_KEYS"], ",")[1]
	_, pubB64, _ := strings.Cut(pubOfJWT, ":")
	env["TRUSTSTAY_PUBLIC_KEYS"] = "ts1:" + pubB64
	if _, err := loadConfig(envOf(env)); err == nil {
		t.Errorf("TrustStay reusing JWT key %s accepted", kid)
	}
}

func TestLoadConfig_ProdRequiresTrustStay(t *testing.T) {
	env, _ := zaloEnv(t)
	env["APP_ENV"], env["CORS_ALLOWED_ORIGINS"] = "prod", "https://h5.zdn.vn"
	if _, err := loadConfig(envOf(env)); err == nil {
		t.Fatal("prod without TrustStay accepted")
	}
	tenv, _ := trustEnv(t)
	tenv["APP_ENV"], tenv["CORS_ALLOWED_ORIGINS"] = "prod", "https://h5.zdn.vn"
	if c, err := loadConfig(envOf(tenv)); err != nil || c.TrustStay == nil {
		t.Fatalf("prod with TrustStay: %v", err)
	}
}
