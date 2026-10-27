package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// parseNoPanic turns a parser panic into a test failure so every table row still reports.
func parseNoPanic(t *testing.T, data string) (fields []TLVField, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("ParseTLV(%q) panicked: %v", data, r)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return ParseTLV(context.Background(), data)
}

// withCRC appends the CRC hex of payload (which should already end in "6304") in the requested case.
func withCRC(payload string, upper bool) string {
	crc := fmt.Sprintf("%04X", computeCRC16([]byte(payload)))
	if !upper {
		crc = strings.ToLower(crc)
	}
	return payload + crc
}

// CRC-16/CCITT-FALSE check value (poly 0x1021, init 0xFFFF): "123456789" -> 0x29B1.
func TestComputeCRC16KnownAnswer(t *testing.T) {
	if got := computeCRC16([]byte("123456789")); got != 0x29B1 {
		t.Fatalf("crc = %04X, want 29B1", got)
	}
}

// Tag and length must each be exactly 2 ASCII digits; malformed input errors, never panics.
func TestParseTLVRejectsMalformed(t *testing.T) {
	for _, in := range []string{"00-1AB", "00+2AB", "0A01X", "00 1A", "0002", "00020"} {
		t.Run(in, func(t *testing.T) {
			_, err := parseNoPanic(t, in)
			if !errors.Is(err, ErrInvalidTLV) {
				t.Fatalf("err = %v, want ErrInvalidTLV", err)
			}
		})
	}
}

func TestParseTLVValid(t *testing.T) {
	fields, err := parseNoPanic(t, "000201010212")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(fields) != 2 || fields[0] != (TLVField{"00", "01"}) || fields[1] != (TLVField{"01", "12"}) {
		t.Fatalf("fields = %+v", fields)
	}
}

func TestVerifyCRC16AcceptsLowercaseHex(t *testing.T) {
	if err := VerifyCRC16(withCRC("0002010102126304", false)); err != nil {
		t.Fatalf("lowercase CRC rejected: %v", err)
	}
}

// Correct CRC but the 4 chars before it are not the "6304" CRC tag header -> structural error.
func TestVerifyCRC16RequiresTrailing6304(t *testing.T) {
	err := VerifyCRC16(withCRC("0002010102129999", true))
	if !errors.Is(err, ErrInvalidTLV) {
		t.Fatalf("err = %v, want ErrInvalidTLV", err)
	}
}

func TestVerifyCRC16DetectsTamper(t *testing.T) {
	good := withCRC("0002010102126304", true)
	bad := strings.Replace(good, "010212", "010211", 1)
	if err := VerifyCRC16(bad); !errors.Is(err, ErrCRCMismatch) {
		t.Fatalf("err = %v, want ErrCRCMismatch", err)
	}
}
