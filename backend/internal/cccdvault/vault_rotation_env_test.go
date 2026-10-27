package cccdvault

import (
	"bytes"
	"encoding/base64"
	"testing"
)

const sampleCCCDEnv = "038099005678"

func b64Key(b byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, KeySize))
}

func TestLoadCipherFromEnv_SingleVersion(t *testing.T) {
	t.Setenv(EnvEncKey, b64Key(1))
	t.Setenv(EnvMacKey, b64Key(2))

	c, err := LoadCipherFromEnv()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	blob, err := c.Encrypt(sampleCCCDEnv)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	got, err := c.Decrypt(blob)
	if err != nil || got != sampleCCCDEnv {
		t.Fatalf("round-trip: got %q err %v", got, err)
	}
	// A plain single-version vault was returned (not a MultiVault).
	if _, ok := c.(*Vault); !ok {
		t.Errorf("want *Vault, got %T", c)
	}
}

func TestLoadCipherFromEnv_RotationWindow(t *testing.T) {
	t.Setenv(EnvEncKey, b64Key(1))
	t.Setenv(EnvMacKey, b64Key(2))
	t.Setenv(EnvEncKeyNext, b64Key(3)) // opens the rotation window; mac reused -> enc-only

	c, err := LoadCipherFromEnv()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	mv, ok := c.(*MultiVault)
	if !ok {
		t.Fatalf("want *MultiVault, got %T", c)
	}
	if mv.PrimaryVersion() != defaultNextVersion {
		t.Errorf("primary version = %q, want %q", mv.PrimaryVersion(), defaultNextVersion)
	}

	// Still reads a row written under the current (v1) key.
	v1, _ := NewVaultVersion(bytes.Repeat([]byte{1}, KeySize), bytes.Repeat([]byte{2}, KeySize), DefaultVersion)
	oldBlob, _ := v1.Encrypt(sampleCCCDEnv)
	if got, err := c.Decrypt(oldBlob); err != nil || got != sampleCCCDEnv {
		t.Errorf("read old v1 blob: got %q err %v", got, err)
	}
	// New writes land on the next (v2) key, unreadable by the current one.
	newBlob, _ := c.Encrypt(sampleCCCDEnv)
	if _, err := v1.Decrypt(newBlob); err == nil {
		t.Error("new write wrongly readable by current key")
	}
}

func TestLoadCipherFromEnv_SameVersion_Rejected(t *testing.T) {
	t.Setenv(EnvEncKey, b64Key(1))
	t.Setenv(EnvMacKey, b64Key(2))
	t.Setenv(EnvEncKeyNext, b64Key(3))
	t.Setenv(EnvKeyVersion, "v2")
	t.Setenv(EnvKeyVersNext, "v2")

	if _, err := LoadCipherFromEnv(); err == nil {
		t.Fatal("expected error when current and next key versions are equal")
	}
}
