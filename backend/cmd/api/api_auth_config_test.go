package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

const testZaloSecret = "zalo-app-secret-0123456789"

// zaloEnv = baseEnv + a signing key whose public half is published in AUTH_JWT_PUBLIC_KEYS.
func zaloEnv(t *testing.T) (map[string]string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	env := baseEnv()
	env["AUTH_JWT_PUBLIC_KEYS"] += ",s1:" + base64.StdEncoding.EncodeToString(pub)
	env["AUTH_JWT_SIGNING_KEY"] = "s1:" + seed
	env["ZALO_APP_SECRET"] = testZaloSecret
	return env, seed
}

func TestLoadConfig_ZaloLoginDisabledInDevWhenUnset(t *testing.T) {
	c, err := loadConfig(envOf(baseEnv()))
	if err != nil || c.ZaloLogin != nil {
		t.Fatalf("zalo login = %+v, %v", c.ZaloLogin, err)
	}
}

func TestLoadConfig_ZaloLoginEnabled(t *testing.T) {
	env, _ := zaloEnv(t)
	env["TRUSTED_PROXY_CIDRS"] = "172.16.0.0/12"
	c, err := loadConfig(envOf(env))
	if err != nil || c.ZaloLogin == nil {
		t.Fatalf("loadConfig: %+v, %v", c.ZaloLogin, err)
	}
	z := c.ZaloLogin
	if string(z.AppSecret) != testZaloSecret || z.GraphBaseURL != "https://graph.zalo.me" || z.Issuer == nil || len(c.TrustedProxies) != 1 {
		t.Fatalf("zalo config = %+v proxies=%v", z, c.TrustedProxies)
	}
}

func TestLoadConfig_ZaloLoginRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"secret without key":      {"AUTH_JWT_SIGNING_KEY": ""},
		"key without secret":      {"ZALO_APP_SECRET": ""},
		"short secret":            {"ZALO_APP_SECRET": "short"},
		"secret with space":       {"ZALO_APP_SECRET": "zalo app secret 0123456789"},
		"signing kid unpublished": {"AUTH_JWT_PUBLIC_KEYS": "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32))},
		"graph http in prod":      {"APP_ENV": "prod", "CORS_ALLOWED_ORIGINS": "https://h5.zdn.vn", "ZALO_GRAPH_BASE_URL": "http://graph.zalo.me"},
		"graph with path":         {"ZALO_GRAPH_BASE_URL": "https://graph.zalo.me/v2.0"},
		"bad proxy cidr":          {"TRUSTED_PROXY_CIDRS": "10.0.0.1"},
	}
	for name, over := range cases {
		env, seed := zaloEnv(t)
		for k, v := range over {
			env[k] = v
		}
		_, err := loadConfig(envOf(env))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), seed) || strings.Contains(err.Error(), testZaloSecret) {
			t.Errorf("%s: error leaks secret material: %v", name, err)
		}
	}
}

func TestLoadConfig_ProdRequiresZaloLogin(t *testing.T) {
	env := baseEnv()
	env["APP_ENV"] = "prod"
	env["CORS_ALLOWED_ORIGINS"] = "https://h5.zdn.vn"
	if _, err := loadConfig(envOf(env)); err == nil {
		t.Fatal("prod without zalo login accepted")
	}
	z, _ := trustEnv(t) // prod also requires TrustStay (Z5); trustEnv = zaloEnv + TrustStay keys
	z["APP_ENV"] = "prod"
	z["CORS_ALLOWED_ORIGINS"] = "https://h5.zdn.vn"
	if c, err := loadConfig(envOf(z)); err != nil || c.ZaloLogin == nil {
		t.Fatalf("prod with zalo login: %v", err)
	}
}
