package cccdvault

import "errors"

const (
	// aadProfilePrefix is a purpose SEPARATE from aadPrefix: the same keys protect both the CCCD
	// and the ASM profile blob, but a ciphertext written for one purpose fails Open under the
	// other, so a profile blob can never be swapped into id_number_enc (or vice versa).
	aadProfilePrefix = "villasync:guestprofile:"

	// maxProfileBlobSize is the upper bound of the octet_length CHECK on bookings.guest_profile_enc
	// (migration 014). A sealed blob is nonce + plaintext + tag, so the plaintext cap derives from it.
	maxProfileBlobSize = 1024

	// MaxProfileSize caps the plaintext (4 short QR fields as JSON) so a crafted row cannot make
	// the export allocate without bound. 996 bytes: the largest plaintext whose sealed blob still
	// passes that CHECK, and enough for a 300-rune Vietnamese address (3 bytes per rune = 900
	// bytes, plus ~65 bytes of JSON and the other three fields). The former 512 refused such an
	// address with a 500.
	MaxProfileSize = maxProfileBlobSize - NonceSize - TagSize
)

var (
	ErrProfileTooLarge = errors.New("guest profile plaintext exceeds maximum size")
	ErrProfileEmpty    = errors.New("guest profile plaintext must not be empty")
	ErrProfileDecrypt  = errors.New("guest profile ciphertext rejected")
)

// SealProfile encrypts the ASM profile JSON for storage in bookings.guest_profile_enc. The caller
// owns pt and may wipe it afterwards; nothing is logged.
func (v *Vault) SealProfile(pt []byte) ([]byte, error) {
	if len(pt) == 0 {
		return nil, ErrProfileEmpty
	}
	if len(pt) > MaxProfileSize {
		return nil, ErrProfileTooLarge
	}
	return v.aead.Seal(nil, nil, pt, v.aadProfile), nil
}

// OpenProfile authenticates and opens a stored profile blob. Any tampering, wrong key or wrong
// purpose -> ErrProfileDecrypt. The caller wipes the returned plaintext.
func (v *Vault) OpenProfile(blob []byte) ([]byte, error) {
	if len(blob) < NonceSize+TagSize {
		return nil, ErrProfileDecrypt
	}
	pt, err := v.aead.Open(nil, nil, blob, v.aadProfile)
	if err != nil {
		return nil, ErrProfileDecrypt
	}
	if len(pt) > MaxProfileSize {
		clear(pt)
		return nil, ErrProfileDecrypt
	}
	return pt, nil
}
