package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"testing"
)

var b64url = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func TestPKCE_VerifierAndChallenge(t *testing.T) {
	v, err := NewCodeVerifier()
	if err != nil || len(v) < 43 || !b64url.MatchString(v) || v[len(v)-1] == '=' {
		t.Fatalf("verifier = %q, %v", v, err)
	}
	sum := sha256.Sum256([]byte(v))
	want := base64.RawURLEncoding.EncodeToString(sum[:])
	if got := CodeChallenge(v); got != want || !b64url.MatchString(got) {
		t.Fatalf("challenge = %q, want %q", got, want)
	}
	// Distinct verifiers each call.
	v2, _ := NewCodeVerifier()
	if v2 == v {
		t.Fatal("verifier not random")
	}
}

func TestPKCE_State(t *testing.T) {
	s, err := NewOAuthState()
	if err != nil || len(s) < 43 || !b64url.MatchString(s) {
		t.Fatalf("state = %q, %v", s, err)
	}
	s2, _ := NewOAuthState()
	if s2 == s {
		t.Fatal("state not random")
	}
}
