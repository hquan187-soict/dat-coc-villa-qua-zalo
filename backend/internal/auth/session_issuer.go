package auth

import (
	"crypto/ed25519"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SigningKeyEnv holds "kid:base64(32-byte Ed25519 seed)": the API's own token signing key
// (Week 5, V1). Its public half must be published under the same kid in PublicKeysEnv, so every
// issued token is verifiable by this API and by key rotation peers.
const SigningKeyEnv = "AUTH_JWT_SIGNING_KEY"

var errSigningKey = errors.New("auth: invalid signing key")

// SessionIssuer signs K2 tokens with the maximum lifetime (15'). No refresh token: the Mini App
// exchanges a fresh Zalo access token before expiry.
type SessionIssuer struct {
	priv ed25519.PrivateKey
	kid  string
	now  func() time.Time
}

// ParseSigningKey validates spec against the published keys. Errors never carry key material.
func ParseSigningKey(spec string, keys KeySet) (*SessionIssuer, error) {
	kid, seed, ok := strings.Cut(strings.TrimSpace(spec), ":")
	if !ok || !kidPattern.MatchString(kid) {
		return nil, fmt.Errorf("%w: expected kid:seed", errSigningKey)
	}
	priv, err := ParsePrivateSeed(seed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSigningKey, err)
	}
	published, ok := keys[kid]
	pub, isEd := priv.Public().(ed25519.PublicKey)
	if !ok || !isEd || subtle.ConstantTimeCompare(published, pub) != 1 {
		return nil, fmt.Errorf("%w: kid %q is not published with the matching public key", errSigningKey, kid)
	}
	return &SessionIssuer{priv: priv, kid: kid, now: time.Now}, nil
}

// Session is one issued token plus the instants the client needs for re-exchange timing.
type Session struct {
	Token     string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

func (s *SessionIssuer) Issue(p Principal) (Session, error) {
	now := s.now().Truncate(time.Second) // JWT NumericDate has whole seconds
	raw, err := IssueToken(s.priv, s.kid, p, now, MaxTokenLifetime)
	if err != nil {
		return Session{}, err
	}
	return Session{Token: raw, IssuedAt: now, ExpiresAt: now.Add(MaxTokenLifetime)}, nil
}
