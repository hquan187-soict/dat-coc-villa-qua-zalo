package payment

import (
	"fmt"
	"io"
)

// crockfordBase32 drops I, L, O, U: no 1/I/L or 0/O confusion when a guest types the ref.
const crockfordBase32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const (
	paymentRefPrefix  = "VS"
	paymentRefSymbols = 8
	paymentRefBytes   = paymentRefSymbols * 5 / 8 // 40 bits -> 8 x 5-bit symbols
)

// NewPaymentRef returns "VS" + 8 Crockford base32 symbols for VietQR Tag 62.08.
// Pass crypto/rand.Reader in production. Each symbol is exactly 5 random bits (no modulo bias).
func NewPaymentRef(rnd io.Reader) (string, error) {
	var buf [paymentRefBytes]byte
	if _, err := io.ReadFull(rnd, buf[:]); err != nil {
		return "", fmt.Errorf("payment ref entropy: %w", err)
	}
	var bits uint64
	for _, b := range buf {
		bits = bits<<8 | uint64(b)
	}
	out := make([]byte, 0, len(paymentRefPrefix)+paymentRefSymbols)
	out = append(out, paymentRefPrefix...)
	for i := paymentRefSymbols - 1; i >= 0; i-- {
		out = append(out, crockfordBase32[(bits>>(uint(i)*5))&0x1F])
	}
	return string(out), nil
}
