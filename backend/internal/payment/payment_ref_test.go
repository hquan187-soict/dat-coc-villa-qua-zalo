package payment

import (
	"crypto/rand"
	"errors"
	"regexp"
	"testing"
)

var paymentRefFormat = regexp.MustCompile(`^VS[0-9A-HJKMNP-TV-Z]{8}$`)

func TestNewPaymentRefFormatAndUniqueness(t *testing.T) {
	seen := make(map[string]struct{}, 10000)
	for range 10000 {
		ref, err := NewPaymentRef(rand.Reader)
		if err != nil {
			t.Fatalf("new ref: %v", err)
		}
		if !paymentRefFormat.MatchString(ref) {
			t.Fatalf("ref %q does not match VS + 8 Crockford base32", ref)
		}
		if got, ok := FindPaymentRef("CK " + ref); !ok || got != ref {
			t.Fatalf("FindPaymentRef cannot read back %q", ref)
		}
		if _, dup := seen[ref]; dup {
			t.Fatalf("duplicate ref %q within 10k draws", ref)
		}
		seen[ref] = struct{}{}
	}
}

// 5 random bytes = 40 bits = exactly 8 symbols of 5 bits: every symbol reachable, no modulo bias.
func TestNewPaymentRefUsesAll32Symbols(t *testing.T) {
	ref, err := NewPaymentRef(constReader(0xFF))
	if err != nil || ref != "VSZZZZZZZZ" {
		t.Fatalf("all-ones = %q, %v; want VSZZZZZZZZ", ref, err)
	}
	ref, err = NewPaymentRef(constReader(0x00))
	if err != nil || ref != "VS00000000" {
		t.Fatalf("all-zeros = %q, %v; want VS00000000", ref, err)
	}
}

func TestNewPaymentRefReaderError(t *testing.T) {
	if _, err := NewPaymentRef(errReader{}); err == nil {
		t.Fatal("reader error swallowed")
	}
}

type constReader byte

func (c constReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(c)
	}
	return len(p), nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("entropy unavailable") }
