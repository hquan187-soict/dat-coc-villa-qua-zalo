package truststay

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"
	"strings"

	"github.com/your-username/villasync-truststay/backend/internal/auth"
)

// Z5: TrustStay keys are separate from the JWT keys (a leaked one must not forge the other).
const (
	SigningKeyEnv    = "TRUSTSTAY_SIGNING_KEY"     // "kid:base64(32-byte Ed25519 seed)"
	PublicKeysEnv    = "TRUSTSTAY_PUBLIC_KEYS"     // "kid:base64(pub),..." active + retired
	PublicBaseURLEnv = "TRUSTSTAY_PUBLIC_BASE_URL" // origin of the public /v/{token} page
)

var errKeys = errors.New("truststay: invalid keys")

// ParseKeys builds the signer (active key) and verifier (all published keys). The signing
// kid must be published with the matching public key, and no TrustStay key may equal a key
// in forbidden (the JWT public keys). Errors never carry key material.
func ParseKeys(signingSpec, publicSpec string, forbidden auth.KeySet) (*Signer, *Verifier, error) {
	keys, err := auth.ParseKeySet(publicSpec)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %w", errKeys, PublicKeysEnv, err)
	}
	kid, seed, ok := strings.Cut(strings.TrimSpace(signingSpec), ":")
	if !ok || kid == "" {
		return nil, nil, fmt.Errorf("%w: %s must be kid:seed", errKeys, SigningKeyEnv)
	}
	priv, err := auth.ParsePrivateSeed(seed)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %w", errKeys, SigningKeyEnv, err)
	}
	pub, isEd := priv.Public().(ed25519.PublicKey)
	if published, ok := keys[kid]; !ok || !isEd || !bytes.Equal(published, pub) {
		return nil, nil, fmt.Errorf("%w: kid %q not published with the matching public key", errKeys, kid)
	}
	for tkid, tpub := range keys {
		for _, jpub := range forbidden {
			if bytes.Equal(tpub, jpub) {
				return nil, nil, fmt.Errorf("%w: kid %q reuses a JWT key", errKeys, tkid)
			}
		}
	}
	return &Signer{kid: kid, priv: priv}, &Verifier{keys: keys}, nil
}
