package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/your-username/villasync-truststay/backend/internal/auth"
	"github.com/your-username/villasync-truststay/backend/internal/ratelimit"
)

const (
	defaultGraphBaseURL = "https://graph.zalo.me"
	minZaloSecretLen    = 16
)

// zaloLoginConfig enables POST /auth/zalo/exchange (X3). ZALO_APP_ID is read with the web
// OAuth flow (TASK 6/6); the Mini App exchange needs only the secret for appsecret_proof.
type zaloLoginConfig struct {
	AppSecret    []byte
	GraphBaseURL string
	Issuer       *auth.SessionIssuer
}

// loadZaloLogin: both ZALO_APP_SECRET and AUTH_JWT_SIGNING_KEY unset -> disabled (dev/staging
// keep cmd/devtoken); exactly one set -> refuse to start; prod requires both. Errors name the
// variable, never its value.
func loadZaloLogin(getenv func(string) string, env string, keys auth.KeySet) (*zaloLoginConfig, error) {
	secret, signing := getenv("ZALO_APP_SECRET"), getenv(auth.SigningKeyEnv)
	if secret == "" && signing == "" {
		if env == "prod" {
			return nil, fmt.Errorf("%w: prod requires ZALO_APP_SECRET and %s", errConfig, auth.SigningKeyEnv)
		}
		return nil, nil
	}
	if secret == "" || signing == "" {
		return nil, fmt.Errorf("%w: ZALO_APP_SECRET and %s must be set together", errConfig, auth.SigningKeyEnv)
	}
	if len(secret) < minZaloSecretLen || strings.ContainsAny(secret, " \t\r\n") {
		return nil, fmt.Errorf("%w: ZALO_APP_SECRET malformed", errConfig)
	}
	issuer, err := auth.ParseSigningKey(signing, keys)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errConfig, auth.SigningKeyEnv, err)
	}
	base := getenv("ZALO_GRAPH_BASE_URL")
	if base == "" {
		base = defaultGraphBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "https" && (env == "prod" || u.Scheme != "http")) {
		return nil, fmt.Errorf("%w: ZALO_GRAPH_BASE_URL must be scheme://host (https in prod)", errConfig)
	}
	return &zaloLoginConfig{AppSecret: []byte(secret), GraphBaseURL: base, Issuer: issuer}, nil
}

func loadAuthConfig(getenv func(string) string, c *apiConfig) error {
	z, err := loadZaloLogin(getenv, c.Env, c.Keys)
	if err != nil {
		return err
	}
	proxies, err := ratelimit.ParseTrustedProxies(getenv("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return fmt.Errorf("%w: TRUSTED_PROXY_CIDRS: %w", errConfig, err)
	}
	c.ZaloLogin, c.TrustedProxies = z, proxies
	return loadTrustStay(getenv, c)
}
