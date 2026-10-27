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
	ErrProfileMismatch = errors.New("guest profile does not match cccd")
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

// ValidateProfileMatchesCCCD cross-checks the CCCD's 4th digit (century + gender) and 5th-6th
// digits (2-digit birth year) against a non-empty GuestProfile's DDMMYYYY dob and gender.
func ValidateProfileMatchesCCCD(idNumber string, p GuestProfile) error {
	if p.IsEmpty() {
		return nil
	}
	if err := ValidateCCCD(idNumber); err != nil {
		return err
	}
	if len(p.DateOfBirth) != len(qrDateLayout) {
		return ErrProfileMismatch
	}
	century := "19"
	if idNumber[3] == '2' || idNumber[3] == '3' {
		century = "20"
	}
	if p.DateOfBirth[4:8] != century+idNumber[4:6] {
		return ErrProfileMismatch
	}
	wantGender := GenderMale
	if idNumber[3] == '1' || idNumber[3] == '3' {
		wantGender = GenderFemale
	}
	if p.Gender != wantGender {
		return ErrProfileMismatch
	}
	return nil
}
