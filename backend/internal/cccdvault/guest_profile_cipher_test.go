package cccdvault

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func testVault(t *testing.T, version string) *Vault {
	t.Helper()
	enc := bytes.Repeat([]byte{0x11}, KeySize)
	mac := bytes.Repeat([]byte{0x22}, KeySize)
	v, err := NewVaultVersion(enc, mac, version)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	return v
}

func TestSealProfile_RoundTrip(t *testing.T) {
	v := testVault(t, DefaultVersion)
	pt := []byte(`{"dob":"01011999","gender":"Nam","paddr":"Hà Nội","issued":"01012021"}`)
	blob, err := v.SealProfile(pt)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Contains(blob, []byte("Hà Nội")) {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := v.OpenProfile(blob)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, pt) {
		t.Fatalf("round trip = %q, want %q", got, pt)
	}
}

// The profile AAD purpose is separate from the CCCD one: neither blob may be opened as the other,
// so a profile can never be substituted into id_number_enc (or vice versa).
func TestProfileAAD_IsSeparateFromCCCD(t *testing.T) {
	v := testVault(t, DefaultVersion)
	cccdBlob, err := v.Encrypt("001099012345")
	if err != nil {
		t.Fatalf("encrypt cccd: %v", err)
	}
	if _, err := v.OpenProfile(cccdBlob); !errors.Is(err, ErrProfileDecrypt) {
		t.Fatalf("cccd blob opened as profile: err = %v", err)
	}
	profBlob, err := v.SealProfile([]byte(`{"dob":"01011999"}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := v.Decrypt(profBlob); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("profile blob opened as cccd: err = %v", err)
	}
}

// A blob from another key version must not open: this is what makes a rotation detectable.
func TestOpenProfile_WrongVersion_Rejected(t *testing.T) {
	v1, v2 := testVault(t, "v1"), testVault(t, "v2")
	blob, err := v1.SealProfile([]byte(`{"dob":"01011999"}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := v2.OpenProfile(blob); !errors.Is(err, ErrProfileDecrypt) {
		t.Fatalf("v1 blob opened under v2: err = %v", err)
	}
	m, err := NewMultiVault(v2, v1)
	if err != nil {
		t.Fatalf("multi vault: %v", err)
	}
	if _, err := m.OpenProfile(blob); err != nil {
		t.Fatalf("multi vault must read the older version: %v", err)
	}
}

func TestSealProfile_RejectsEmptyAndOversize(t *testing.T) {
	v := testVault(t, DefaultVersion)
	if _, err := v.SealProfile(nil); !errors.Is(err, ErrProfileEmpty) {
		t.Fatalf("empty: err = %v", err)
	}
	big := []byte(strings.Repeat("x", MaxProfileSize+1))
	if _, err := v.SealProfile(big); !errors.Is(err, ErrProfileTooLarge) {
		t.Fatalf("oversize: err = %v", err)
	}
}

func TestOpenProfile_ShortAndTamperedBlob(t *testing.T) {
	v := testVault(t, DefaultVersion)
	if _, err := v.OpenProfile([]byte{0x01}); !errors.Is(err, ErrProfileDecrypt) {
		t.Fatalf("short blob: err = %v", err)
	}
	blob, err := v.SealProfile([]byte(`{"dob":"01011999"}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	blob[len(blob)-1] ^= 0xff
	if _, err := v.OpenProfile(blob); !errors.Is(err, ErrProfileDecrypt) {
		t.Fatalf("tampered tag accepted: err = %v", err)
	}
}
