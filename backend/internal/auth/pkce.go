package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const pkceEntropyBytes = 32

func randomB64URL() (string, error) {
	b := make([]byte, pkceEntropyBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("pkce entropy: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewCodeVerifier returns a PKCE code_verifier (32 random bytes, base64url; RFC 7636 S256).
func NewCodeVerifier() (string, error) { return randomB64URL() }

// CodeChallenge = base64url(sha256(verifier)) (S256 method).
func CodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// NewOAuthState returns a 32-byte base64url CSRF state.
func NewOAuthState() (string, error) { return randomB64URL() }
