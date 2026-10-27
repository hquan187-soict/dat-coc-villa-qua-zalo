package cccdvault

import (
	"crypto/hmac"
	"crypto/sha256"
)

// IndexSize = HMAC-SHA256 output length stored in id_number_hmac.
const IndexSize = sha256.Size

// BlindIndex = HMAC-SHA256(macKey, cccd): deterministic, so a returning guest is found
// with WHERE id_number_hmac = $1 without decrypting rows. Uses the mac key only.
func (v *Vault) BlindIndex(cccd string) ([]byte, error) {
	if !validCCCDFormat(cccd) {
		return nil, ErrInvalidCCCD
	}
	h := hmac.New(sha256.New, v.macKey)
	h.Write([]byte(cccd)) // hash.Hash.Write never returns an error
	return h.Sum(nil), nil
}
