package members

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"time"
)

// InviteTTL: an unused code dies after 48h (V3).
const InviteTTL = 48 * time.Hour

// Codes are "VI" + 10 Crockford base32 symbols = 50 random bits (Y1): no I/L/O/U, so a CTV
// copying from a chat cannot mistype 1/I/L or 0/O.
const (
	invitePrefix   = "VI"
	inviteSymbols  = 10
	inviteBytes    = 7 // 56 bits read, the low 50 used: every symbol is exactly 5 random bits
	crockfordChars = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// NewInviteCode returns the canonical form (no separators). Pass crypto/rand.Reader.
func NewInviteCode(rnd io.Reader) (string, error) {
	var buf [inviteBytes]byte
	if _, err := io.ReadFull(rnd, buf[:]); err != nil {
		return "", fmt.Errorf("invite code entropy: %w", err)
	}
	var bits uint64
	for _, b := range buf {
		bits = bits<<8 | uint64(b)
	}
	out := make([]byte, 0, len(invitePrefix)+inviteSymbols)
	out = append(out, invitePrefix...)
	for i := inviteSymbols - 1; i >= 0; i-- {
		out = append(out, crockfordChars[(bits>>(uint(i)*5))&0x1F])
	}
	return string(out), nil
}

// FormatInviteCode groups a canonical code for reading aloud: VI-XXXXX-XXXXX.
func FormatInviteCode(canonical string) string {
	if len(canonical) != len(invitePrefix)+inviteSymbols {
		return canonical
	}
	return canonical[:2] + "-" + canonical[2:7] + "-" + canonical[7:]
}

// NormalizeInviteCode accepts what a person types: any case, ASCII spaces and '-' anywhere,
// and the Crockford look-alikes O->0, I/L->1 after the prefix. Anything else is invalid.
func NormalizeInviteCode(input string) (string, bool) {
	up := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(input))
	rest, ok := strings.CutPrefix(up, invitePrefix)
	if !ok || len(rest) != inviteSymbols {
		return "", false
	}
	out := []byte(invitePrefix)
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch c {
		case 'O':
			c = '0'
		case 'I', 'L':
			c = '1'
		}
		if !strings.ContainsRune(crockfordChars, rune(c)) {
			return "", false
		}
		out = append(out, c)
	}
	return string(out), true
}

// InviteCodeHash is what is stored and looked up (Y2); the code itself never touches the DB.
func InviteCodeHash(canonical string) []byte {
	sum := sha256.Sum256([]byte(canonical))
	return sum[:]
}
