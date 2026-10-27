package cccdvault

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
)

// Env vars holding base64 (standard) 32-byte keys. Injected from KMS/secret store; never committed.
const (
	EnvEncKey = "CCCD_ENC_KEY"
	EnvMacKey = "CCCD_HMAC_KEY"
)

var ErrMissingKey = errors.New("cccd vault key env var is not set")

// LoadVaultFromEnv builds a Vault from CCCD_ENC_KEY + CCCD_HMAC_KEY.
// Errors name the variable only, never its value; decoded key bytes are wiped after use.
func LoadVaultFromEnv() (*Vault, error) {
	enc, err := decodeKeyEnv(EnvEncKey)
	if err != nil {
		return nil, err
	}
	defer clear(enc)
	mac, err := decodeKeyEnv(EnvMacKey)
	if err != nil {
		return nil, err
	}
	defer clear(mac)
	v, err := NewVault(enc, mac)
	if err != nil {
		return nil, fmt.Errorf("%s/%s: %w", EnvEncKey, EnvMacKey, err)
	}
	return v, nil
}

func decodeKeyEnv(name string) ([]byte, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return nil, fmt.Errorf("%s: %w", name, ErrMissingKey)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		// base64.CorruptInputError only carries an offset, but drop it anyway: no value echo.
		return nil, fmt.Errorf("%s: not valid base64: %w", name, ErrInvalidKey)
	}
	if len(key) != KeySize {
		clear(key)
		return nil, fmt.Errorf("%s: %w", name, ErrInvalidKey)
	}
	return key, nil
}
