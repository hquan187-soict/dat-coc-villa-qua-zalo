package truststay

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

var badgeClaims = Claims{V: 1, Kind: KindBadge, HostID: 1, PropertyID: 11, BadgeID: 3, IssuedAt: 1793000000}

func TestToken_RoundTripDeterministicAndShort(t *testing.T) {
	s, v := newSignerVerifier(t)
	tok, err := s.Sign(badgeClaims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	again, err := s.Sign(badgeClaims)
	if err != nil || again != tok || len(tok) > 512 || strings.ContainsAny(tok, "+/=") {
		t.Fatalf("token %q (len %d) again equal=%v err=%v", tok, len(tok), again == tok, err)
	}
	got, err := v.Verify(tok)
	want := badgeClaims
	want.Kid = "ts1"
	if err != nil || got != want {
		t.Fatalf("verify = %+v, %v", got, err)
	}
	hold := Claims{V: 1, Kind: KindHold, HostID: 1, PropertyID: 11, HoldID: 9, IssuedAt: 1793000000, ExpiresAt: 1793001080}
	htok, err := s.Sign(hold)
	if err != nil {
		t.Fatalf("sign hold: %v", err)
	}
	if got, err := v.Verify(htok); err != nil || got.HoldID != 9 || got.ExpiresAt != 1793001080 {
		t.Fatalf("hold verify = %+v, %v", got, err)
	}
}

// Flipping any single character anywhere in the token must break it.
func TestToken_AnySingleCharTamperRejected(t *testing.T) {
	s, v := newSignerVerifier(t)
	tok, err := s.Sign(badgeClaims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	for i := range len(tok) {
		b := []byte(tok)
		if b[i] == 'A' {
			b[i] = 'B'
		} else {
			b[i] = 'A'
		}
		if _, err := v.Verify(string(b)); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("tamper at %d accepted", i)
		}
	}
}

func TestToken_RejectsMalformedAndForeign(t *testing.T) {
	s, v := newSignerVerifier(t)
	other, _ := newSignerVerifier(t)
	tok, err := s.Sign(badgeClaims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	foreign, err := other.Sign(badgeClaims) // same kid "ts1", different key
	if err != nil {
		t.Fatalf("sign foreign: %v", err)
	}
	payload, sig, _ := strings.Cut(tok, ".")
	enc := base64.RawURLEncoding.EncodeToString
	cases := map[string]string{
		"empty":            "",
		"no dot":           payload,
		"two dots":         tok + ".x",
		"padded":           payload + "=." + sig,
		"too long":         tok + strings.Repeat("A", 600),
		"foreign key":      foreign,
		"unknown kid":      enc([]byte(`{"v":1,"k":"b","kid":"zz","hid":1,"pid":11,"bid":3,"iat":1}`)) + "." + sig,
		"extra field":      enc([]byte(`{"v":1,"k":"b","kid":"ts1","hid":1,"pid":11,"bid":3,"iat":1,"x":1}`)) + "." + sig,
		"std base64 chars": strings.ReplaceAll(strings.ReplaceAll(tok, "-", "+"), "_", "/") + "+",
	}
	for name, c := range cases {
		if _, err := v.Verify(c); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s accepted", name)
		}
	}
}

// Shape rules are enforced at sign AND verify time: a badge has bid and no hold/exp, a hold
// ticket has hold + exp and no bid.
func TestToken_KindShapeRules(t *testing.T) {
	s, _ := newSignerVerifier(t)
	bad := []Claims{
		{V: 2, Kind: KindBadge, HostID: 1, PropertyID: 11, BadgeID: 3, IssuedAt: 1},
		{V: 1, Kind: "x", HostID: 1, PropertyID: 11, BadgeID: 3, IssuedAt: 1},
		{V: 1, Kind: KindBadge, HostID: 0, PropertyID: 11, BadgeID: 3, IssuedAt: 1},
		{V: 1, Kind: KindBadge, HostID: 1, PropertyID: 11, IssuedAt: 1},
		{V: 1, Kind: KindBadge, HostID: 1, PropertyID: 11, BadgeID: 3, HoldID: 9, IssuedAt: 1},
		{V: 1, Kind: KindHold, HostID: 1, PropertyID: 11, HoldID: 9, IssuedAt: 1},
		{V: 1, Kind: KindHold, HostID: 1, PropertyID: 11, HoldID: 9, BadgeID: 3, IssuedAt: 1, ExpiresAt: 2},
	}
	for i, c := range bad {
		if _, err := s.Sign(c); err == nil {
			t.Errorf("case %d signed: %+v", i, c)
		}
	}
}

func TestClaims_Expired(t *testing.T) {
	now := time.Unix(1793001000, 0)
	if (Claims{Kind: KindBadge}).Expired(now) {
		t.Error("badge never expires")
	}
	if !(Claims{Kind: KindHold, ExpiresAt: 1793001000}).Expired(now) || (Claims{Kind: KindHold, ExpiresAt: 1793001001}).Expired(now) {
		t.Error("hold expiry boundary wrong")
	}
}
