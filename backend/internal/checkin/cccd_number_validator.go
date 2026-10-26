// Package checkin accepts the client-decoded CCCD {idNumber, fullName} (never an image),
// validates it, encrypts it with cccdvault and stores it on the host's booking under RLS.
package checkin

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	cccdLen         = 12
	provinceMin     = 1  // 001
	provinceMax     = 96 // 096
	maxFullNameRune = 100
)

// Fixed messages: never interpolate CCCD digits or names (no PII in errors/logs).
var (
	ErrInvalidCCCD     = errors.New("invalid cccd number")
	ErrInvalidFullName = errors.New("invalid full name")
)

// ValidateCCCD: 12 ASCII digits; index 0..2 province 001-096; index 3 gender/century
// 0,2 = male, 1,3 = female (20th/21st century).
func ValidateCCCD(s string) error {
	if len(s) != cccdLen {
		return ErrInvalidCCCD
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return ErrInvalidCCCD
		}
	}
	province := int(s[0]-'0')*100 + int(s[1]-'0')*10 + int(s[2]-'0')
	if province < provinceMin || province > provinceMax {
		return ErrInvalidCCCD
	}
	if s[3] > '3' {
		return ErrInvalidCCCD
	}
	return nil
}

// ValidateFullName: valid UTF-8, non-blank after trim, <= 100 runes, no control characters.
func ValidateFullName(s string) error {
	if !utf8.ValidString(s) {
		return ErrInvalidFullName
	}
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxFullNameRune {
		return ErrInvalidFullName
	}
	if strings.ContainsFunc(trimmed, unicode.IsControl) {
		return ErrInvalidFullName
	}
	return nil
}
