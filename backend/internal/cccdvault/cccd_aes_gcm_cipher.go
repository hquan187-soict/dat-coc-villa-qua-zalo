// Package cccdvault encrypts 12-digit citizen ID (CCCD) numbers at rest (Decree 330/2026):
// AES-256-GCM ciphertext for storage + HMAC-SHA256 blind index for lookup, with two
// independent keys. Errors never carry the CCCD or key material.
package cccdvault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"errors"
	"fmt"
)

const (
	KeySize   = 32 // AES-256 and HMAC key length in bytes
	NonceSize = 12 // GCM standard nonce, random per record
	TagSize   = 16 // GCM auth tag
	cccdLen   = 12
)

// aad binds ciphertexts to this purpose/version: a blob from another context fails Open.
var aad = []byte("villasync:cccd:v1")

var (
	ErrInvalidKey  = errors.New("cccd vault key must be 32 bytes")
	ErrKeyReuse    = errors.New("cccd vault encryption and hmac keys must differ")
	ErrInvalidCCCD = errors.New("cccd must be exactly 12 ascii digits")
	ErrDecrypt     = errors.New("cccd ciphertext rejected")
)

// Vault holds private copies of both keys; safe for concurrent use.
type Vault struct {
	aead   cipher.AEAD
	macKey []byte
}

// NewVault validates and copies the keys (caller may wipe its slices afterwards).
func NewVault(encKey, macKey []byte) (*Vault, error) {
	if len(encKey) != KeySize || len(macKey) != KeySize {
		return nil, ErrInvalidKey
	}
	if subtle.ConstantTimeCompare(encKey, macKey) == 1 {
		return nil, ErrKeyReuse
	}
	block, err := aes.NewCipher(encKey)
	if err != nil {
		return nil, fmt.Errorf("aes cipher: %w", err)
	}
	// Random 96-bit nonce generated per Seal and prepended: nonce || ciphertext || tag.
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	return &Vault{aead: aead, macKey: append([]byte(nil), macKey...)}, nil
}

// Encrypt returns nonce(12) || ciphertext || tag(16) for storage in id_number_enc.
func (v *Vault) Encrypt(cccd string) ([]byte, error) {
	if !validCCCDFormat(cccd) {
		return nil, ErrInvalidCCCD
	}
	pt := []byte(cccd)
	defer clear(pt)
	return v.aead.Seal(nil, nil, pt, aad), nil
}

// Decrypt authenticates and opens a stored blob; any tampering or wrong key -> ErrDecrypt.
func (v *Vault) Decrypt(blob []byte) (string, error) {
	if len(blob) < NonceSize+TagSize {
		return "", ErrDecrypt
	}
	pt, err := v.aead.Open(nil, nil, blob, aad)
	if err != nil {
		return "", ErrDecrypt
	}
	defer clear(pt)
	if !validCCCDFormat(string(pt)) {
		return "", ErrDecrypt
	}
	return string(pt), nil
}

// validCCCDFormat accepts exactly 12 ASCII digits (no spaces, no full-width digits).
// Province/gender semantics are validated at the API boundary.
func validCCCDFormat(s string) bool {
	if len(s) != cccdLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
