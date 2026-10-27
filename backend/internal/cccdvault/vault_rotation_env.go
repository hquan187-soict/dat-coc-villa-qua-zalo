package cccdvault

import (
	"fmt"
	"os"
)

// CCCDCipher is the full vault surface the API wires: check-in needs Encrypt + BlindIndex +
// SealProfile, ASM export needs Decrypt + OpenProfile. Both *Vault and *MultiVault satisfy it, so
// the API can switch to a multi-version reader during a key rotation without changing any
// handler. The profile pair uses its own AAD purpose (guest_profile_cipher.go).
type CCCDCipher interface {
	Encrypt(cccd string) ([]byte, error)
	Decrypt(blob []byte) (string, error)
	BlindIndex(cccd string) ([]byte, error)
	SealProfile(pt []byte) ([]byte, error)
	OpenProfile(blob []byte) ([]byte, error)
}

// Env vars that open a rotation window. When EnvEncKeyNext is set, the API encrypts new rows under
// the next key/version and still decrypts rows written under the current one (zero downtime).
const (
	EnvEncKeyNext  = "CCCD_ENC_KEY_NEXT"
	EnvMacKeyNext  = "CCCD_HMAC_KEY_NEXT"
	EnvKeyVersion  = "CCCD_KEY_VERSION"      // current version; default DefaultVersion
	EnvKeyVersNext = "CCCD_KEY_VERSION_NEXT" // next version; default "v2"
)

const defaultNextVersion = "v2"

// LoadCipherFromEnv returns a single-version vault normally, or a MultiVault during a rotation
// window (EnvEncKeyNext present). The next key is the primary (new writes land on it); the current
// key stays readable. Decoded key bytes are wiped once the vaults own their copies.
func LoadCipherFromEnv() (CCCDCipher, error) {
	curVer := envOr(EnvKeyVersion, DefaultVersion)
	current, err := loadVaultVersion(EnvEncKey, EnvMacKey, curVer)
	if err != nil {
		return nil, err
	}
	if os.Getenv(EnvEncKeyNext) == "" {
		return current, nil
	}

	nextVer := envOr(EnvKeyVersNext, defaultNextVersion)
	if curVer == nextVer {
		return nil, fmt.Errorf("%s and %s must differ (%q)", EnvKeyVersion, EnvKeyVersNext, curVer)
	}
	macNextEnv := EnvMacKey
	if os.Getenv(EnvMacKeyNext) != "" {
		macNextEnv = EnvMacKeyNext
	}
	next, err := loadVaultVersion(EnvEncKeyNext, macNextEnv, nextVer)
	if err != nil {
		return nil, err
	}
	return NewMultiVault(next, current) // newest first: writes on next, reads fall back to current
}

func loadVaultVersion(encEnv, macEnv, version string) (*Vault, error) {
	enc, err := decodeKeyEnv(encEnv)
	if err != nil {
		return nil, err
	}
	defer clear(enc)
	mac, err := decodeKeyEnv(macEnv)
	if err != nil {
		return nil, err
	}
	defer clear(mac)
	v, err := NewVaultVersion(enc, mac, version)
	if err != nil {
		return nil, fmt.Errorf("%s/%s: %w", encEnv, macEnv, err)
	}
	return v, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
