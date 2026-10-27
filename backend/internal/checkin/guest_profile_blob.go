package checkin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// GuestProfile holds the four ASM columns the CCCD QR already carries beyond name and number
// (Luật Cư trú 68/2020 Điều 30, columns 3, 4, 8 and 10). Dates keep the QR's own DDMMYYYY shape;
// the export renders them as DD/MM/YYYY. The JSON keys are short because the plaintext is capped
// at cccdvault.MaxProfileSize. This struct is never logged.
type GuestProfile struct {
	DateOfBirth      string `json:"dob"`
	Gender           string `json:"gender"`
	PermanentAddress string `json:"paddr"`
	IDIssueDate      string `json:"issued"`
}

const (
	qrDateLayout = "02012006" // DDMMYYYY, exactly as the CCCD QR prints it
	maxAddrRunes = 300
	// GenderMale/GenderFemale are the only values Vietnamese CCCD QRs carry.
	GenderMale   = "Nam"
	GenderFemale = "Nữ"
)

var (
	ErrProfileField   = errors.New("guest profile field invalid")
	ErrProfilePartial = errors.New("guest profile must carry all four fields or none")
)

// IsEmpty reports a check-in that carried no QR profile at all (manual entry, or a Mini App build
// without QR profile support). Such a booking exports those four cells blank, as it did before.
func (p GuestProfile) IsEmpty() bool {
	return p.DateOfBirth == "" && p.Gender == "" && p.PermanentAddress == "" && p.IDIssueDate == ""
}

// Validate accepts all four fields or none: a half-filled profile means the client is broken, and
// a partially blank ASM row is worse than a consistently blank one.
func (p GuestProfile) Validate() error {
	if p.IsEmpty() {
		return nil
	}
	if p.DateOfBirth == "" || p.Gender == "" || p.PermanentAddress == "" || p.IDIssueDate == "" {
		return ErrProfilePartial
	}
	if err := validQRDate(p.DateOfBirth); err != nil {
		return fmt.Errorf("%w: dob", err)
	}
	if err := validQRDate(p.IDIssueDate); err != nil {
		return fmt.Errorf("%w: issue date", err)
	}
	if p.Gender != GenderMale && p.Gender != GenderFemale {
		return fmt.Errorf("%w: gender", ErrProfileField)
	}
	return validAddress(p.PermanentAddress)
}

// Marshal serializes a validated, non-empty profile for sealing. Callers wipe the result.
func (p GuestProfile) Marshal() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if p.IsEmpty() {
		return nil, ErrProfileField
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("marshal guest profile: %w", err)
	}
	return b, nil
}

// ParseGuestProfile reads a decrypted blob back. Unknown keys are refused so a blob written by a
// future, wider schema is never half-read into an ASM row.
func ParseGuestProfile(pt []byte) (GuestProfile, error) {
	var p GuestProfile
	dec := json.NewDecoder(strings.NewReader(string(pt)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return GuestProfile{}, fmt.Errorf("decode guest profile: %w", err)
	}
	if dec.More() {
		return GuestProfile{}, fmt.Errorf("%w: trailing data", ErrProfileField)
	}
	if err := p.Validate(); err != nil {
		return GuestProfile{}, err
	}
	return p, nil
}

// FormatQRDate turns the QR's DDMMYYYY into the ASM form DD/MM/YYYY; anything unparseable becomes
// the empty string, so one bad legacy row cannot break a whole export.
func FormatQRDate(ddmmyyyy string) string {
	t, err := time.Parse(qrDateLayout, ddmmyyyy)
	if err != nil {
		return ""
	}
	return t.Format("02/01/2006")
}

func validQRDate(s string) error {
	if len(s) != len(qrDateLayout) {
		return fmt.Errorf("%w: date length", ErrProfileField)
	}
	if _, err := time.Parse(qrDateLayout, s); err != nil {
		return fmt.Errorf("%w: date not a calendar day", ErrProfileField)
	}
	return nil
}

func validAddress(s string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%w: address encoding", ErrProfileField)
	}
	if n := utf8.RuneCountInString(s); n < 1 || n > maxAddrRunes {
		return fmt.Errorf("%w: address length", ErrProfileField)
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: address control character", ErrProfileField)
		}
	}
	return nil
}
