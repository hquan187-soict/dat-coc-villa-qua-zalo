package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func baseEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":         "postgres://app:s3cretpw@db:5432/villasync",
		"REDIS_URL":            "redis://:r3dispw@redis:6379/0",
		"APP_ENV":              "dev",
		"AUTH_JWT_PUBLIC_KEYS": "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"CORS_ALLOWED_ORIGINS": "https://h5.zdn.vn, http://localhost:3000",
	}
}

func TestLoadConfig_Defaults(t *testing.T) {
	c, err := loadConfig(envOf(baseEnv()))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if c.ListenAddr != ":8080" || c.Env != "dev" || len(c.Keys) != 1 ||
		len(c.AllowedOrigins) != 2 || c.AllowedOrigins[1] != "http://localhost:3000" {
		t.Fatalf("config = %+v", c)
	}
}

func TestLoadConfig_Rejects(t *testing.T) {
	cases := map[string]map[string]string{
		"no database":      {"DATABASE_URL": ""},
		"no redis":         {"REDIS_URL": ""},
		"bad env":          {"APP_ENV": "prod:x"},
		"no keys":          {"AUTH_JWT_PUBLIC_KEYS": ""},
		"origin with path": {"CORS_ALLOWED_ORIGINS": "https://h5.zdn.vn/app"},
		"origin wildcard":  {"CORS_ALLOWED_ORIGINS": "*"},
		"origin http prod": {"APP_ENV": "prod", "CORS_ALLOWED_ORIGINS": "http://h5.zdn.vn"},
		"bad listen":       {"LISTEN_ADDR": "8080"},
	}
	for name, over := range cases {
		env := baseEnv()
		for k, v := range over {
			env[k] = v
		}
		if _, err := loadConfig(envOf(env)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

// Config errors never echo connection strings (they carry passwords).
func TestLoadConfig_ErrorsDoNotEchoSecrets(t *testing.T) {
	env := baseEnv()
	env["AUTH_JWT_PUBLIC_KEYS"] = ""
	_, err := loadConfig(envOf(env))
	if err == nil || strings.Contains(err.Error(), "s3cretpw") || strings.Contains(err.Error(), "r3dispw") {
		t.Fatalf("err = %v", err)
	}
}
