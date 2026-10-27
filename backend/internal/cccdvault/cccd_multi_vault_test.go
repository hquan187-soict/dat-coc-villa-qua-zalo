package cccdvault

import (
	"bytes"
	"errors"
	"testing"
)

func mkVault(t *testing.T, enc, mac byte, ver string) *Vault {
	t.Helper()
	v, err := NewVaultVersion(bytes.Repeat([]byte{enc}, KeySize), bytes.Repeat([]byte{mac}, KeySize), ver)
	if err != nil {
		t.Fatalf("new vault %s: %v", ver, err)
	}
	return v
}

func TestNewMultiVault_RejectsEmpty(t *testing.T) {
	if _, err := NewMultiVault(); !errors.Is(err, ErrNoVault) {
		t.Fatalf("empty: want ErrNoVault, got %v", err)
	}
	if _, err := NewMultiVault(nil); !errors.Is(err, ErrNoVault) {
		t.Fatalf("nil primary: want ErrNoVault, got %v", err)
	}
}

// During rotation the API must read both old (v1) and new (v2) ciphertexts.
func TestMultiVault_DecryptsBothVersions(t *testing.T) {
	v1 := mkVault(t, 1, 9, "v1")
	v2 := mkVault(t, 2, 9, "v2")
	mv, err := NewMultiVault(v2, v1) // newest first
	if err != nil {
		t.Fatalf("multi: %v", err)
	}

	oldBlob, _ := v1.Encrypt(sampleCCCDMV)
	newBlob, _ := v2.Encrypt(sampleCCCDMV)
	for name, blob := range map[string][]byte{"old": oldBlob, "new": newBlob} {
		got, derr := mv.Decrypt(blob)
		if derr != nil || got != sampleCCCDMV {
			t.Errorf("%s blob: got %q err %v", name, got, derr)
		}
	}
}

// New writes always land on the primary (newest) version.
func TestMultiVault_EncryptUsesPrimary(t *testing.T) {
	v1 := mkVault(t, 1, 9, "v1")
	v2 := mkVault(t, 2, 9, "v2")
	mv, _ := NewMultiVault(v2, v1)
	if mv.PrimaryVersion() != "v2" {
		t.Fatalf("primary version = %q, want v2", mv.PrimaryVersion())
	}
	blob, err := mv.Encrypt(sampleCCCDMV)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if _, err := v2.Decrypt(blob); err != nil {
		t.Errorf("primary write not readable by v2: %v", err)
	}
	if _, err := v1.Decrypt(blob); err == nil {
		t.Error("primary write wrongly readable by v1")
	}
}

// A blob from no known version is rejected without leaking which key failed.
func TestMultiVault_UnknownVersionRejected(t *testing.T) {
	mv, _ := NewMultiVault(mkVault(t, 2, 9, "v2"))
	alien := mkVault(t, 7, 6, "v1")
	blob, _ := alien.Encrypt(sampleCCCDMV)
	if _, err := mv.Decrypt(blob); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
}

const sampleCCCDMV = "012345678901"
