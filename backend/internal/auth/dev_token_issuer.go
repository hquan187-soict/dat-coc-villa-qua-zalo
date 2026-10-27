package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrBadPrivateSeed = errors.New("auth: private key must be base64 of a 32-byte Ed25519 seed")
	errIssue          = errors.New("auth: refuse to issue token")
)

// IssueToken signs a K2 token. Week 4 callers: cmd/devtoken and tests only; the Zalo login
// exchange (Week 5) will reuse it. ttl must be in (0, MaxTokenLifetime].
func IssueToken(priv ed25519.PrivateKey, kid string, p Principal, now time.Time, ttl time.Duration) (string, error) {
	if !kidPattern.MatchString(kid) || !p.valid() || ttl <= 0 || ttl > MaxTokenLifetime {
		return "", errIssue
	}
	claims := tokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   p.Subject,
			Issuer:    Issuer,
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		HostID: p.HostID,
		Role:   string(p.Role),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	tok.Header["kid"] = kid
	raw, err := tok.SignedString(priv)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return raw, nil
}

// ParsePrivateSeed decodes a base64 32-byte seed (surrounding whitespace allowed, e.g. a file).
func ParsePrivateSeed(b64 string) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, ErrBadPrivateSeed
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
