package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

const (
	defaultListenAddr  = ":8080"
	defaultMetricsAddr = "127.0.0.1:9091"
)

var errConfig = errors.New("api config")

// apiConfig is read once at start. Connection strings carry passwords: errors name the
// variable, never its value.
type apiConfig struct {
	ListenAddr     string
	MetricsAddr    string
	DatabaseURL    string
	RedisURL       string
	Env            string // Redis key prefix <env>:villasync:...
	Keys           auth.KeySet
	AllowedOrigins []string
	ZaloLogin      *zaloLoginConfig // nil = Mini App login disabled (dev/staging only)
	WebLogin       *webLoginConfig  // nil = Host OAuth web login disabled
	TrustedProxies []netip.Prefix
	TrustStay      *trustStayConfig // nil = TrustStay routes disabled (dev/staging only)
	// WebhookStrictTime: reject a PayOS webhook whose signed time is outside the 5' window.
	// Default false until the PayOS sandbox settles what transactionDateTime means.
	WebhookStrictTime bool
}

func loadConfig(getenv func(string) string) (apiConfig, error) {
	c := apiConfig{
		ListenAddr:  getenv("LISTEN_ADDR"),
		DatabaseURL: getenv("DATABASE_URL"),
		RedisURL:    getenv("REDIS_URL"),
		Env:         getenv("APP_ENV"),
	}
	if c.ListenAddr == "" {
		c.ListenAddr = defaultListenAddr
	}
	if _, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		return apiConfig{}, fmt.Errorf("%w: LISTEN_ADDR must be host:port", errConfig)
	}
	// METRICS_ADDR: unset -> internal default; "off" disables the metrics listener.
	switch raw := getenv("METRICS_ADDR"); raw {
	case "":
		c.MetricsAddr = defaultMetricsAddr
	case "off":
		c.MetricsAddr = ""
	default:
		c.MetricsAddr = raw
	}
	if c.MetricsAddr != "" {
		if _, _, err := net.SplitHostPort(c.MetricsAddr); err != nil {
			return apiConfig{}, fmt.Errorf("%w: METRICS_ADDR must be host:port", errConfig)
		}
	}
	if c.DatabaseURL == "" || c.RedisURL == "" {
		return apiConfig{}, fmt.Errorf("%w: DATABASE_URL and REDIS_URL are required", errConfig)
	}
	if c.Env != "dev" && c.Env != "staging" && c.Env != "prod" {
		return apiConfig{}, fmt.Errorf("%w: APP_ENV must be dev|staging|prod", errConfig)
	}
	keys, err := auth.ParseKeySet(getenv(auth.PublicKeysEnv))
	if err != nil {
		return apiConfig{}, fmt.Errorf("%w: %s: %w", errConfig, auth.PublicKeysEnv, err)
	}
	c.Keys = keys
	origins, err := parseOrigins(getenv("CORS_ALLOWED_ORIGINS"), c.Env == "prod")
	if err != nil {
		return apiConfig{}, err
	}
	c.AllowedOrigins = origins
	// WEBHOOK_STRICT_TIME: unset or "false" -> stale webhooks are processed with a warning;
	// "true" -> they are refused (401). Anything else is a typo and must not pass silently.
	switch raw := getenv("WEBHOOK_STRICT_TIME"); raw {
	case "", "false":
		c.WebhookStrictTime = false
	case "true":
		c.WebhookStrictTime = true
	default:
		return apiConfig{}, fmt.Errorf("%w: WEBHOOK_STRICT_TIME must be true or false", errConfig)
	}
	if err := loadAuthConfig(getenv, &c); err != nil {
		return apiConfig{}, err
	}
	return c, nil
}

// parseOrigins: exact "scheme://host[:port]" entries, no wildcard or path; prod -> https only.
func parseOrigins(spec string, httpsOnly bool) ([]string, error) {
	var out []string
	for i, raw := range strings.Split(spec, ",") {
		o := strings.TrimSpace(raw)
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		bad := err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
			(u.Scheme != "https" && (httpsOnly || u.Scheme != "http"))
		if bad {
			return nil, fmt.Errorf("%w: CORS_ALLOWED_ORIGINS entry %d", errConfig, i)
		}
		out = append(out, o)
	}
	return out, nil
}
