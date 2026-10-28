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
	web, err := loadWebLogin(getenv, c.Env, z)
	if err != nil {
		return err
	}
	c.WebLogin = web
	return loadTrustStay(getenv, c)
}

const defaultOAuthBaseURL = "https://oauth.zaloapp.com"

// webLoginConfig enables the Host admin OAuth web login (TASK 6). Needs ZaloLogin (secret +
// signing key) already on, plus ZALO_APP_ID and ADMIN_BASE_URL. Disabled when all three web
// vars are unset; prod with ZaloLogin on requires it.
type webLoginConfig struct {
	AppID        string
	OAuthBaseURL string
	AdminURL     string
}

func loadWebLogin(getenv func(string) string, env string, zalo *zaloLoginConfig) (*webLoginConfig, error) {
	appID, admin, oauthBase := getenv("ZALO_APP_ID"), getenv("ADMIN_BASE_URL"), getenv("ZALO_OAUTH_BASE_URL")
	if appID == "" && admin == "" && oauthBase == "" {
		if env == "prod" && zalo != nil {
			return nil, fmt.Errorf("%w: prod requires ZALO_APP_ID and ADMIN_BASE_URL for web login", errConfig)
		}
		return nil, nil
	}
	if zalo == nil {
		return nil, fmt.Errorf("%w: web login needs ZALO_APP_SECRET + %s too", errConfig, auth.SigningKeyEnv)
	}
	if appID == "" || admin == "" {
		return nil, fmt.Errorf("%w: ZALO_APP_ID and ADMIN_BASE_URL must be set together", errConfig)
	}
	adminURL, err := validOrigin(admin, env == "prod")
	if err != nil {
		return nil, fmt.Errorf("%w: ADMIN_BASE_URL %w", errConfig, err)
	}
	if oauthBase == "" {
		oauthBase = defaultOAuthBaseURL
	}
	u, err := url.Parse(oauthBase)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "https" && (env == "prod" || u.Scheme != "http")) {
		return nil, fmt.Errorf("%w: ZALO_OAUTH_BASE_URL must be scheme://host (https in prod)", errConfig)
	}
	return &webLoginConfig{AppID: appID, OAuthBaseURL: oauthBase, AdminURL: adminURL}, nil
}

// validOrigin: scheme://host with no path/query (admin origin for CORS + cookie Secure decision).
func validOrigin(raw string, httpsOnly bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "https" && (httpsOnly || u.Scheme != "http")) {
		return "", fmt.Errorf("must be scheme://host (https in prod)")
	}
	return u.Scheme + "://" + u.Host, nil
}
