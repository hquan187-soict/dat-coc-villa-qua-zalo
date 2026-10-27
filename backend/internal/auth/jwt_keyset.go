// Package auth verifies the API's bearer tokens: EdDSA (Ed25519) JWTs whose public keys come
// from env, mapped onto tenant host/role/subject. It never logs a token or key.
package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// PublicKeysEnv holds "kid:base64(32-byte Ed25519 public key),..." (K4).
const PublicKeysEnv = "AUTH_JWT_PUBLIC_KEYS"

var (
	ErrNoKeys    = errors.New("auth: no public keys configured")
	kidPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	errKeyFormat = errors.New("auth: malformed public key entry")
)

// KeySet maps a JWT header kid to its verification key; an unknown kid is never guessed.
type KeySet map[string]ed25519.PublicKey

// ParseKeySet parses PublicKeysEnv. Errors name the entry position, never key material.
func ParseKeySet(spec string) (KeySet, error) {
	keys := KeySet{}
	if strings.Trim(spec, " ,") == "" {
		return nil, ErrNoKeys
	}
	for i, entry := range strings.Split(spec, ",") {
		kid, b64, ok := strings.Cut(strings.TrimSpace(entry), ":")
		if !ok || !kidPattern.MatchString(kid) {
			return nil, fmt.Errorf("%w: entry %d: kid", errKeyFormat, i)
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("%w: entry %d: key must be base64 of %d bytes", errKeyFormat, i, ed25519.PublicKeySize)
		}
		if _, dup := keys[kid]; dup {
			return nil, fmt.Errorf("%w: entry %d: duplicate kid", errKeyFormat, i)
		}
		keys[kid] = ed25519.PublicKey(raw)
	}
	return keys, nil
}

// LoadKeySetFromEnv reads PublicKeysEnv; missing -> ErrNoKeys (the API refuses to start).
func LoadKeySetFromEnv() (KeySet, error) {
	return ParseKeySet(os.Getenv(PublicKeysEnv))
}

// EncodePublicKey renders a key the way PublicKeysEnv expects it.
func EncodePublicKey(pub ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(pub)
}
