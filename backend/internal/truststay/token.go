// Package truststay signs and checks TrustStay links (V6/Z6/Z10): a property badge and a
// per-hold payment ticket, so a guest can confirm on our domain which STK really belongs to the
// Host before paying a deposit. Tokens are never logged.
//
// Format: base64url(JSON claims) "." base64url(Ed25519 signature over the first part), ≤ 512
// bytes, no padding. The kid inside the claims selects the verification key (rotation).
package truststay

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// ErrInvalidToken covers every malformed, forged or unknown-key token alike.
var ErrInvalidToken = errors.New("truststay: invalid token")

const (
	KindBadge = "b"
	KindHold  = "h"

	tokenVersion  = 1
	maxTokenBytes = 512
)

var b64 = base64.RawURLEncoding.Strict()

// Claims field order is fixed by the struct, so signing is deterministic (a badge keeps one
// token for its lifetime).
type Claims struct {
	V          int    `json:"v"`
	Kind       string `json:"k"`
	Kid        string `json:"kid"`
	HostID     int64  `json:"hid"`
	PropertyID int64  `json:"pid"`
	BadgeID    int64  `json:"bid,omitempty"`
	HoldID     int64  `json:"hold,omitempty"`
	IssuedAt   int64  `json:"iat"`
	ExpiresAt  int64  `json:"exp,omitempty"`
}

func (c Claims) valid() bool {
	if c.V != tokenVersion || c.HostID <= 0 || c.PropertyID <= 0 || c.IssuedAt <= 0 {
		return false
	}
	switch c.Kind {
	case KindBadge:
		return c.BadgeID > 0 && c.HoldID == 0 && c.ExpiresAt == 0
	case KindHold:
		return c.HoldID > 0 && c.BadgeID == 0 && c.ExpiresAt > 0
	}
	return false
}

// Expired: hold tickets die at the hold's hard TTL; badges never expire (they are revoked).
func (c Claims) Expired(now time.Time) bool {
	return c.Kind == KindHold && now.Unix() >= c.ExpiresAt
}

// Signer holds the active key.
type Signer struct {
	kid  string
	priv ed25519.PrivateKey
}

// Verifier accepts every published kid (active + retired during rotation).
type Verifier struct {
	keys map[string]ed25519.PublicKey
}

// Sign stamps the active kid; claims that break the shape rules are refused.
func (s *Signer) Sign(c Claims) (string, error) {
	c.Kid = s.kid
	if !c.valid() {
		return "", fmt.Errorf("%w: claims shape", ErrInvalidToken)
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("marshal claims: %w", err)
	}
	head := b64.EncodeToString(payload)
	token := head + "." + b64.EncodeToString(ed25519.Sign(s.priv, []byte(head)))
	if len(token) > maxTokenBytes {
		return "", fmt.Errorf("%w: too long", ErrInvalidToken)
	}
	return token, nil
}

// Verify checks size, encoding, signature (key chosen by the claimed kid), strict JSON and
// shape. Expiry is NOT an error: the public page reports it as a status.
func (v *Verifier) Verify(token string) (Claims, error) {
	if len(token) > maxTokenBytes || strings.Count(token, ".") != 1 {
		return Claims{}, ErrInvalidToken
	}
	head, sigPart, _ := strings.Cut(token, ".")
	payload, err := b64.DecodeString(head)
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	sig, err := b64.DecodeString(sigPart)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Claims{}, ErrInvalidToken
	}
	var c Claims
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Claims{}, ErrInvalidToken
	}
	pub, ok := v.keys[c.Kid]
	if !ok || !ed25519.Verify(pub, []byte(head), sig) || !c.valid() {
		return Claims{}, ErrInvalidToken
	}
	return c, nil
}
