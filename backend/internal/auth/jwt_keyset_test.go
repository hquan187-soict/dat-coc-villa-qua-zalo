package auth

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseKeySet(t *testing.T) {
	pub := base64.StdEncoding.EncodeToString(make([]byte, 32))
	short := base64.StdEncoding.EncodeToString(make([]byte, 31))
	cases := map[string]struct {
		spec  string
		kids  int
		valid bool
	}{
		"one key":          {"k1:" + pub, 1, true},
		"two keys spaced":  {" k1:" + pub + " , k2:" + pub + " ", 2, true},
		"empty":            {"", 0, false},
		"only commas":      {",,", 0, false},
		"no colon":         {"k1" + pub, 0, false},
		"empty kid":        {":" + pub, 0, false},
		"bad kid chars":    {"k/1:" + pub, 0, false},
		"kid too long":     {strings.Repeat("k", 33) + ":" + pub, 0, false},
		"not base64":       {"k1:!!!", 0, false},
		"wrong key length": {"k1:" + short, 0, false},
		"duplicate kid":    {"k1:" + pub + ",k1:" + pub, 0, false},
		"empty entry":      {"k1:" + pub + ",", 0, false},
	}
	for name, c := range cases {
		ks, err := ParseKeySet(c.spec)
		if (err == nil) != c.valid || len(ks) != c.kids {
			t.Errorf("%s: got %d keys, err=%v; want %d keys, valid=%v", name, len(ks), err, c.kids, c.valid)
		}
	}
}

// Errors name the entry position only, never the key material.
func TestParseKeySet_ErrorDoesNotEchoKey(t *testing.T) {
	secretish := base64.StdEncoding.EncodeToString([]byte("0123456789abcdefghijklmnopqrstu"))
	_, err := ParseKeySet("k1:" + secretish)
	if err == nil || strings.Contains(err.Error(), secretish) {
		t.Fatalf("err = %v; want error without key material", err)
	}
}
