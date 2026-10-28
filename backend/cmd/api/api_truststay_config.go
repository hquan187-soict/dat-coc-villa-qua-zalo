package main

import (
	"fmt"
	"net/url"

	"github.com/your-username/villasync-truststay/backend/internal/truststay"
)

// trustStayConfig enables badges, hold tickets and /public/truststay (Z5).
type trustStayConfig struct {
	Signer        *truststay.Signer
	Verifier      *truststay.Verifier
	PublicBaseURL string
}

// loadTrustStay: all three variables or none (dev/staging only); prod requires them. The keys
// must differ from every JWT public key. Errors name variables, never values.
func loadTrustStay(getenv func(string) string, c *apiConfig) error {
	signing, public, base := getenv(truststay.SigningKeyEnv), getenv(truststay.PublicKeysEnv), getenv(truststay.PublicBaseURLEnv)
	if signing == "" && public == "" && base == "" {
		if c.Env == "prod" {
			return fmt.Errorf("%w: prod requires %s, %s and %s", errConfig, truststay.SigningKeyEnv, truststay.PublicKeysEnv, truststay.PublicBaseURLEnv)
		}
		return nil
	}
	if signing == "" || public == "" || base == "" {
		return fmt.Errorf("%w: %s, %s and %s must be set together", errConfig, truststay.SigningKeyEnv, truststay.PublicKeysEnv, truststay.PublicBaseURLEnv)
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil ||
		(u.Scheme != "https" && (c.Env == "prod" || u.Scheme != "http")) {
		return fmt.Errorf("%w: %s must be scheme://host (https in prod)", errConfig, truststay.PublicBaseURLEnv)
	}
	signer, verifier, err := truststay.ParseKeys(signing, public, c.Keys)
	if err != nil {
		return fmt.Errorf("%w: %w", errConfig, err)
	}
	c.TrustStay = &trustStayConfig{Signer: signer, Verifier: verifier, PublicBaseURL: base}
	return nil
}
