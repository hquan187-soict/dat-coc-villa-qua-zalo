package payment

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
)

// EnvChannelKeyEncKey holds the base64 (standard) 32-byte AES key that wraps per-Host
// PayOS checksum keys at rest. Injected from the secret store; never committed.
const EnvChannelKeyEncKey = "PAYMENT_KEY_ENC_KEY"

const channelKeySize = 32

// channelKeyAAD binds blobs to this purpose/version: a CCCD blob or a v2 blob fails Open.
var channelKeyAAD = []byte("villasync:payos:v1")

var (
	ErrChannelKeyInvalid = errors.New("payment key encryption key must be 32 bytes")
	ErrChannelKeyMissing = errors.New("payment key encryption env var is not set")
	ErrChannelKeyDecrypt = errors.New("payment channel key ciphertext rejected")
)

// ChannelKeyCipher wraps provider checksum keys with AES-256-GCM (random 96-bit nonce,
// blob = nonce || ciphertext || tag). Safe for concurrent use.
type ChannelKeyCipher struct {
	aead cipher.AEAD
}

func NewChannelKeyCipher(key []byte) (*ChannelKeyCipher, error) {
	if len(key) != channelKeySize {
		return nil, ErrChannelKeyInvalid
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes cipher: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	return &ChannelKeyCipher{aead: aead}, nil
}

// LoadChannelKeyCipherFromEnv reads PAYMENT_KEY_ENC_KEY; errors never echo the value.
func LoadChannelKeyCipherFromEnv() (*ChannelKeyCipher, error) {
	raw := os.Getenv(EnvChannelKeyEncKey)
	if raw == "" {
		return nil, fmt.Errorf("%s: %w", EnvChannelKeyEncKey, ErrChannelKeyMissing)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: not valid base64: %w", EnvChannelKeyEncKey, ErrChannelKeyInvalid)
	}
	defer clear(key)
	return NewChannelKeyCipher(key)
}

func (c *ChannelKeyCipher) Encrypt(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, fmt.Errorf("%w: empty plaintext", ErrChannelKeyInvalid)
	}
	return c.aead.Seal(nil, nil, plain, channelKeyAAD), nil
}

// Decrypt authenticates the blob; any tampering or wrong key -> ErrChannelKeyDecrypt.
func (c *ChannelKeyCipher) Decrypt(blob []byte) ([]byte, error) {
	pt, err := c.aead.Open(nil, nil, blob, channelKeyAAD)
	if err != nil {
		return nil, ErrChannelKeyDecrypt
	}
	return pt, nil
}
