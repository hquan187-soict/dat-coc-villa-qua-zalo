// Package bankaccount manages a Host's payout accounts (STK) and their TrustStay verification
// (V5/Z4): the Host transfers ≥ 2,000đ to the declared account with a one-time "VF"+8 code in
// the content; the signed PayOS webhook of that Host's channel proves control of the account.
// Account numbers are never logged.
package bankaccount

import (
	"crypto/sha256"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	VerifyTTL    = 24 * time.Hour
	VerifyAmount = int64(2000) // VND, minimum transfer that verifies
	verifyPrefix = "VF"
	verifyChars  = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // Crockford: no I/L/O/U
	verifySymbol = 8
	verifyBytes  = verifySymbol * 5 / 8 // 40 bits -> 8 x 5-bit symbols
)

// verifyCodeInText finds the code as a standalone token (banks wrap content with dots).
var verifyCodeInText = regexp.MustCompile(`\bVF[0-9A-HJKMNP-TV-Z]{8}\b`)

// NewVerifyCode returns "VF" + 8 Crockford symbols. Pass crypto/rand.Reader.
func NewVerifyCode(rnd io.Reader) (string, error) {
	var buf [verifyBytes]byte
	if _, err := io.ReadFull(rnd, buf[:]); err != nil {
		return "", fmt.Errorf("verify code entropy: %w", err)
	}
	var bits uint64
	for _, b := range buf {
		bits = bits<<8 | uint64(b)
	}
	out := make([]byte, 0, len(verifyPrefix)+verifySymbol)
	out = append(out, verifyPrefix...)
	for i := verifySymbol - 1; i >= 0; i-- {
		out = append(out, verifyChars[(bits>>(uint(i)*5))&0x1F])
	}
	return string(out), nil
}

// FindVerifyCode extracts the canonical (uppercase) code from transfer content.
func FindVerifyCode(description string) (string, bool) {
	code := verifyCodeInText.FindString(strings.ToUpper(description))
	return code, code != ""
}

// VerifyCodeHash is what is stored and matched; the code itself never touches the DB.
func VerifyCodeHash(code string) []byte {
	sum := sha256.Sum256([]byte(code))
	return sum[:]
}
