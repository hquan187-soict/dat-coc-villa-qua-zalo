package checkin

import (
	"errors"
	"strings"
	"testing"
)

func validProfile() GuestProfile {
	return GuestProfile{
		DateOfBirth:      "01011999",
		Gender:           GenderFemale,
		PermanentAddress: "Xã Minh Trí, Sóc Sơn, Hà Nội",
		IDIssueDate:      "01012021",
	}
}

func TestGuestProfile_MarshalParse_RoundTrip(t *testing.T) {
	pt, err := validProfile().Marshal()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got, err := ParseGuestProfile(pt)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != validProfile() {
		t.Fatalf("round trip = %+v", got)
	}
}

// A check-in with no QR profile stays legal: those four ASM cells simply export blank.
func TestGuestProfile_Empty_IsValidAndUnsealed(t *testing.T) {
	var p GuestProfile
	if !p.IsEmpty() {
		t.Fatal("zero profile must be empty")
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("empty profile must validate: %v", err)
	}
	if _, err := p.Marshal(); err == nil {
		t.Fatal("an empty profile must never be sealed")
	}
}

// All four or none: a half-filled profile means a broken client, not a partial ASM row.
func TestGuestProfile_Partial_Rejected(t *testing.T) {
	p := validProfile()
	p.Gender = ""
	if err := p.Validate(); !errors.Is(err, ErrProfilePartial) {
		t.Fatalf("err = %v, want ErrProfilePartial", err)
	}
}

func TestGuestProfile_FieldValidation(t *testing.T) {
	cases := map[string]func(*GuestProfile){
		"dob not a day":        func(p *GuestProfile) { p.DateOfBirth = "32011999" },
		"dob wrong length":     func(p *GuestProfile) { p.DateOfBirth = "0101999" },
		"dob not digits":       func(p *GuestProfile) { p.DateOfBirth = "0101199x" },
		"issue date not a day": func(p *GuestProfile) { p.IDIssueDate = "00002021" },
		"gender unknown":       func(p *GuestProfile) { p.Gender = "Khác" },
		"address missing":      func(p *GuestProfile) { p.PermanentAddress = "" },
		"address too long":     func(p *GuestProfile) { p.PermanentAddress = strings.Repeat("a", 301) },
		"address control char": func(p *GuestProfile) { p.PermanentAddress = "Hà Nội\n" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := validProfile()
			mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatalf("%+v must be rejected", p)
			}
		})
	}
}

func TestParseGuestProfile_RejectsUnknownKeyAndTrailingData(t *testing.T) {
	if _, err := ParseGuestProfile([]byte(`{"dob":"01011999","gender":"Nam","paddr":"HN","issued":"01012021","img":"x"}`)); err == nil {
		t.Fatal("unknown key must be refused")
	}
	if _, err := ParseGuestProfile([]byte(`{"dob":"01011999","gender":"Nam","paddr":"HN","issued":"01012021"} {}`)); err == nil {
		t.Fatal("trailing data must be refused")
	}
}

func TestFormatQRDate(t *testing.T) {
	if got := FormatQRDate("05031990"); got != "05/03/1990" {
		t.Fatalf("got %q, want 05/03/1990", got)
	}
	for _, bad := range []string{"", "1990-03-05", "32031990", "05031990x"} {
		if got := FormatQRDate(bad); got != "" {
			t.Fatalf("FormatQRDate(%q) = %q, want empty", bad, got)
		}
	}
}
