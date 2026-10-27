package checkin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func profileBody(t *testing.T, address string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{
		"idNumber": "001199012345", "fullName": "Nguyễn Thị A", "dateOfBirth": "01011999",
		"gender": GenderFemale, "permanentAddress": address, "issueDate": "02012021",
	})
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	return string(b)
}

// The longest address the validator accepts (300 runes), written in 3-byte Vietnamese
// letters, is 900 bytes. The old 512-byte profile cap turned that check-in into a 500.
func TestCheckin_LongestVietnameseAddress_IsStored(t *testing.T) {
	address := strings.Repeat("ễ", maxAddrRunes)
	if utf8.RuneCountInString(address) != 300 || len(address) != 900 {
		t.Fatalf("fixture: %d runes, %d bytes", utf8.RuneCountInString(address), len(address))
	}
	hs := newHarness(t)
	rec := hs.do(7, checkinURL, jsonCT, profileBody(t, address))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body.String())
	}
	blob := hs.store.calls[0].g.ProfileEnc
	if len(blob) > 1024 {
		t.Fatalf("sealed profile = %d bytes, the column CHECK (migration 014) allows 1024", len(blob))
	}
	pt, err := hs.vault.OpenProfile(blob)
	if err != nil {
		t.Fatalf("open profile: %v", err)
	}
	p, err := ParseGuestProfile(pt)
	if err != nil {
		t.Fatalf("parse profile: %v", err)
	}
	if p.PermanentAddress != address {
		t.Error("address did not survive the round trip")
	}
}

// 300 runes pass the rune check, yet JSON escapes "&" to six bytes each: the profile no longer
// fits. That is the client's input, so 422 and nothing stored — never a 500.
func TestCheckin_ProfileTooLargeOnceSerialized_422(t *testing.T) {
	hs := newHarness(t)
	rec := hs.do(7, checkinURL, jsonCT, profileBody(t, strings.Repeat("&", maxAddrRunes)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid_guest_profile") {
		t.Errorf("body = %s, want code invalid_guest_profile", rec.Body.String())
	}
	if len(hs.store.calls) != 0 {
		t.Fatal("store was called for an oversized profile")
	}
}
