package members

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"regexp"
	"testing"
	"testing/iotest"
)

var canonicalInvite = regexp.MustCompile(`^VI[0-9A-HJKMNP-TV-Z]{10}$`)

func TestNewInviteCode_FiftyBitsCrockford(t *testing.T) {
	// 7 bytes in, the low 50 bits used: all-ones -> every symbol is 'Z' (31).
	code, err := NewInviteCode(bytes.NewReader(bytes.Repeat([]byte{0xFF}, 7)))
	if err != nil || code != "VIZZZZZZZZZZ" {
		t.Fatalf("code = %q, %v", code, err)
	}
	code, err = NewInviteCode(bytes.NewReader([]byte{0xFC, 0, 0, 0, 0, 0, 0x21}))
	if err != nil || code != "VI0000000011" {
		t.Fatalf("high bits must be dropped, low bits kept: %q, %v", code, err)
	}
	seen := map[string]bool{}
	for range 200 {
		c, err := NewInviteCode(rand.Reader)
		if err != nil || !canonicalInvite.MatchString(c) || seen[c] {
			t.Fatalf("random code %q err=%v dup=%v", c, err, seen[c])
		}
		seen[c] = true
	}
}

func TestNewInviteCode_EntropyFailure(t *testing.T) {
	boom := errors.New("no entropy")
	if _, err := NewInviteCode(iotest.ErrReader(boom)); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestFormatInviteCode_GroupsForReading(t *testing.T) {
	if got := FormatInviteCode("VIABCDE12345"); got != "VI-ABCDE-12345" {
		t.Fatalf("format = %q", got)
	}
}

func TestNormalizeInviteCode(t *testing.T) {
	ok := map[string]string{
		"VI-ABCDE-12345":     "VIABCDE12345",
		" vi abcde 12345 ":   "VIABCDE12345",
		"viabcde12345":       "VIABCDE12345",
		"VI-OOIIL-12345":     "VI00111" + "12345", // O->0, I/L->1 after the VI prefix
		"VI–ABCDE–12345":     "",                  // en dash is not a separator
		"VS-ABCDE-12345":     "",
		"VI-ABCDE-1234":      "",
		"VI-ABCDE-123456":    "",
		"VI-ABCDU-12345":     "",
		"":                   "",
		"VI-ABCDE-12345\x00": "",
	}
	for in, want := range ok {
		got, valid := NormalizeInviteCode(in)
		if got != want || valid != (want != "") {
			t.Errorf("%q -> %q,%v; want %q", in, got, valid, want)
		}
	}
}

func TestInviteCodeHash_IsSHA256OfCanonical(t *testing.T) {
	sum := sha256.Sum256([]byte("VIABCDE12345"))
	if !bytes.Equal(InviteCodeHash("VIABCDE12345"), sum[:]) {
		t.Fatal("hash mismatch")
	}
}
