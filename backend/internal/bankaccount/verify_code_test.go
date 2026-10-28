package bankaccount

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"regexp"
	"testing"
	"testing/iotest"
)

var verifyCodeShape = regexp.MustCompile(`^VF[0-9A-HJKMNP-TV-Z]{8}$`)

func TestNewVerifyCode_FortyBitsCrockford(t *testing.T) {
	code, err := NewVerifyCode(bytes.NewReader(bytes.Repeat([]byte{0xFF}, 5)))
	if err != nil || code != "VFZZZZZZZZ" {
		t.Fatalf("code = %q, %v", code, err)
	}
	seen := map[string]bool{}
	for range 200 {
		c, err := NewVerifyCode(rand.Reader)
		if err != nil || !verifyCodeShape.MatchString(c) || seen[c] {
			t.Fatalf("code %q err=%v dup=%v", c, err, seen[c])
		}
		seen[c] = true
	}
	boom := errors.New("no entropy")
	if _, err := NewVerifyCode(iotest.ErrReader(boom)); !errors.Is(err, boom) {
		t.Fatalf("entropy err = %v", err)
	}
}

func TestFindVerifyCode_InFreeText(t *testing.T) {
	cases := map[string]string{
		"VFABCD1234":               "VFABCD1234",
		"CT tu 0123 vfabcd1234 ok": "VFABCD1234",
		"MBVCB.123.VFABCD1234.CT":  "VFABCD1234",
		"XVFABCD1234":              "",
		"VFABCD12345":              "",
		"VFABCU1234":               "",
		"VS7K3M9QX2 coc":           "",
		"":                         "",
	}
	for in, want := range cases {
		got, ok := FindVerifyCode(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q -> %q,%v; want %q", in, got, ok, want)
		}
	}
}

func TestVerifyCodeHash_IsSHA256(t *testing.T) {
	sum := sha256.Sum256([]byte("VFABCD1234"))
	if !bytes.Equal(VerifyCodeHash("VFABCD1234"), sum[:]) {
		t.Fatal("hash mismatch")
	}
}
