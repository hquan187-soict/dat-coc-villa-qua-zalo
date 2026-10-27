package cccdvault

import (
	"bytes"
	"errors"
	"testing"
)

const sampleCCCDVer = "079099001234"

func TestNewVaultVersion_RejectsEmptyVersion(t *testing.T) {
	_, err := NewVaultVersion(bytes.Repeat([]byte{1}, KeySize), bytes.Repeat([]byte{2}, KeySize), "")
	if !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("want ErrInvalidVersion, got %v", err)
	}
}

func TestNewVault_DefaultsToV1(t *testing.T) {
	v, err := NewVault(bytes.Repeat([]byte{1}, KeySize), bytes.Repeat([]byte{2}, KeySize))
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	if v.Version() != DefaultVersion {
		t.Errorf("version = %q, want %q", v.Version(), DefaultVersion)
	}
}

// Same key but different version -> the AAD differs, so a v1 blob never opens under v2. This is
// what lets the rotation job detect a row's version by which vault authenticates it.
func TestVault_VersionBindsCiphertext(t *testing.T) {
	enc := bytes.Repeat([]byte{3}, KeySize)
	mac := bytes.Repeat([]byte{4}, KeySize)
	v1, _ := NewVaultVersion(enc, mac, "v1")
	v2, _ := NewVaultVersion(enc, mac, "v2")

	blob, err := v1.Encrypt(sampleCCCDVer)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if got, err := v1.Decrypt(blob); err != nil || got != sampleCCCDVer {
		t.Fatalf("v1 round-trip: got %q err %v", got, err)
	}
	if _, err := v2.Decrypt(blob); !errors.Is(err, ErrDecrypt) {
		t.Errorf("v2 opened a v1 blob (same key): want ErrDecrypt, got %v", err)
	}
}
