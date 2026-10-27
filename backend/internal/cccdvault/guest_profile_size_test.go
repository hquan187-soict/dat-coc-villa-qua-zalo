package cccdvault

import (
	"bytes"
	"errors"
	"testing"
)

// maxProfileBlobCheck is the upper bound of the octet_length CHECK on bookings.guest_profile_enc
// in infra/migrations/014_guest_profile_asm.sql. Written out here on purpose: if the cap is ever
// raised without a new migration, this test fails instead of an INSERT failing in production.
const maxProfileBlobCheck = 1024

func TestSealProfile_LargestPlaintextStillFitsTheColumnCheck(t *testing.T) {
	v := testVault(t, DefaultVersion)
	pt := bytes.Repeat([]byte("x"), MaxProfileSize)
	blob, err := v.SealProfile(pt)
	if err != nil {
		t.Fatalf("seal at the cap: %v", err)
	}
	if len(blob) > maxProfileBlobCheck {
		t.Fatalf("sealed blob = %d bytes, the column CHECK allows at most %d", len(blob), maxProfileBlobCheck)
	}
	got, err := v.OpenProfile(blob)
	if err != nil {
		t.Fatalf("open at the cap: %v", err)
	}
	if !bytes.Equal(got, pt) {
		t.Fatal("round trip at the cap changed the plaintext")
	}
}

// A 300-rune address in 3-byte runes is 900 bytes; with the JSON around it the profile is ~965.
func TestMaxProfileSize_HoldsA300RuneVietnameseAddress(t *testing.T) {
	const worstRealisticProfile = 900 + 65
	if MaxProfileSize < worstRealisticProfile {
		t.Fatalf("MaxProfileSize = %d, need >= %d", MaxProfileSize, worstRealisticProfile)
	}
	v := testVault(t, DefaultVersion)
	if _, err := v.SealProfile(bytes.Repeat([]byte("x"), MaxProfileSize+1)); !errors.Is(err, ErrProfileTooLarge) {
		t.Fatalf("one byte over the cap: err = %v, want ErrProfileTooLarge", err)
	}
}
