package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Reason categories are the only token detail that may reach logs.
const (
	ReasonMalformed  = "malformed"
	ReasonUnknownKey = "unknown_key"
	ReasonSignature  = "signature"
	ReasonExpired    = "expired"
	ReasonClaims     = "claims"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	errUnknownKid   = errors.New("auth: unknown or missing kid")
)

// VerifyError is ErrInvalidToken plus a fixed reason category.
type VerifyError struct{ Reason string }

func (e *VerifyError) Error() string        { return "invalid token: " + e.Reason }
func (e *VerifyError) Is(target error) bool { return target == ErrInvalidToken }

// Verifier checks EdDSA tokens against a fixed KeySet. Pure CPU, no I/O.
type Verifier struct {
	keys KeySet
	now  func() time.Time
}

func NewVerifier(keys KeySet) *Verifier {
	return &Verifier{keys: keys, now: time.Now}
}

// Verify accepts only alg EdDSA (checked before the key lookup, so alg:none and
// HS256-with-public-key never reach a key) with a known kid, then checks the JWT claims.
func (v *Verifier) Verify(raw string) (Principal, error) {
	p, _, err := v.VerifyIssuedAt(raw)
	return p, err
}

// VerifyIssuedAt returns the verified Principal plus the token's iat instant for the denylist.
func (v *Verifier) VerifyIssuedAt(raw string) (Principal, time.Time, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(ClockLeeway),
		jwt.WithStrictDecoding(),
		jwt.WithTimeFunc(v.now),
	)
	var c tokenClaims
	if _, err := parser.ParseWithClaims(raw, &c, v.keyFor); err != nil {
		return Principal{}, time.Time{}, &VerifyError{Reason: reasonOf(err)}
	}
	var iat time.Time
	if c.IssuedAt != nil {
		iat = c.IssuedAt.Time
	}
	return c.principal(), iat, nil
}

func (v *Verifier) keyFor(t *jwt.Token) (any, error) {
	kid, ok := t.Header["kid"].(string)
	if !ok {
		return nil, errUnknownKid
	}
	key, ok := v.keys[kid]
	if !ok {
		return nil, errUnknownKid
	}
	return key, nil
}

func reasonOf(err error) string {
	switch {
	case errors.Is(err, errUnknownKid):
		return ReasonUnknownKey
	case errors.Is(err, jwt.ErrTokenMalformed):
		return ReasonMalformed
	case errors.Is(err, jwt.ErrTokenSignatureInvalid), errors.Is(err, jwt.ErrTokenUnverifiable):
		return ReasonSignature
	case errors.Is(err, jwt.ErrTokenExpired):
		return ReasonExpired
	default:
		return ReasonClaims
	}
}
