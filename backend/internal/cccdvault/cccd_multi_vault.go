package cccdvault

import "errors"

// MultiVault decrypts a CCCD blob written under any of several key/AAD versions, so the API keeps
// reading both the old and the new ciphertexts while a key rotation runs — zero downtime.
// Encrypt + BlindIndex always use the primary (newest) vault, so new writes land on the new version.
type MultiVault struct {
	primary *Vault   // newest version: used for all writes
	all     []*Vault // newest first; Decrypt tries each in order
}

// ErrNoVault guards construction with an empty vault set.
var ErrNoVault = errors.New("cccd multi-vault needs at least one vault")

// NewMultiVault orders vaults newest-first. The first vault is the primary (writes + first decrypt
// attempt); the rest are accepted for decryption only during rotation.
func NewMultiVault(newestFirst ...*Vault) (*MultiVault, error) {
	if len(newestFirst) == 0 || newestFirst[0] == nil {
		return nil, ErrNoVault
	}
	return &MultiVault{primary: newestFirst[0], all: newestFirst}, nil
}

// Encrypt writes under the newest version.
func (m *MultiVault) Encrypt(cccd string) ([]byte, error) { return m.primary.Encrypt(cccd) }

// BlindIndex uses the newest version's mac key (lookups must match how new rows are indexed).
func (m *MultiVault) BlindIndex(cccd string) ([]byte, error) { return m.primary.BlindIndex(cccd) }

// SealProfile writes the ASM profile blob under the newest version.
func (m *MultiVault) SealProfile(pt []byte) ([]byte, error) { return m.primary.SealProfile(pt) }

// OpenProfile tries each version newest-first, like Decrypt, so an export keeps working while a
// rotation is in flight.
func (m *MultiVault) OpenProfile(blob []byte) ([]byte, error) {
	for _, v := range m.all {
		if v == nil {
			continue
		}
		if pt, err := v.OpenProfile(blob); err == nil {
			return pt, nil
		}
	}
	return nil, ErrProfileDecrypt
}

// Decrypt tries each version newest-first; any version that authenticates wins. Only when every
// version rejects the blob does it return ErrDecrypt — never the CCCD or which key failed.
func (m *MultiVault) Decrypt(blob []byte) (string, error) {
	for _, v := range m.all {
		if v == nil {
			continue
		}
		if pt, err := v.Decrypt(blob); err == nil {
			return pt, nil
		}
	}
	return "", ErrDecrypt
}

// PrimaryVersion reports the AAD version new writes use.
func (m *MultiVault) PrimaryVersion() string { return m.primary.version }
