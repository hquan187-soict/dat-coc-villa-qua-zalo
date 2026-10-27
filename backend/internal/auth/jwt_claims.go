package auth

import (
	"errors"
	"regexp"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// K2: fixed issuer/audience, ≤ 15' lifetime, 30s clock leeway.
const (
	Issuer           = "villasync"
	Audience         = "villasync-api"
	MaxTokenLifetime = 15 * time.Minute
	ClockLeeway      = 30 * time.Second
)

// subjectPattern matches host_members.user_id (Zalo ids are digits; dev ids may use _ and -).
var subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var errClaims = errors.New("auth: invalid claims")

// Principal is the authenticated caller; HostID scopes RLS, Role gates endpoints.
type Principal struct {
	Subject string
	HostID  int64
	Role    tenant.Role
}

func (p Principal) valid() bool {
	return subjectPattern.MatchString(p.Subject) && p.HostID > 0 &&
		(p.Role == tenant.RoleHost || p.Role == tenant.RoleCTV)
}

// tokenClaims decodes hid straight into int64: a string or fractional hid fails to decode
// (no float64 round trip, so ids above 2^53 stay exact).
type tokenClaims struct {
	jwt.RegisteredClaims
	HostID int64  `json:"hid"`
	Role   string `json:"role"`
}

// Validate runs after the library's exp/iat/iss/aud checks (jwt.ClaimsValidator).
func (c tokenClaims) Validate() error {
	if !c.principal().valid() {
		return errClaims
	}
	if c.IssuedAt == nil || c.ExpiresAt == nil {
		return errClaims
	}
	if life := c.ExpiresAt.Sub(c.IssuedAt.Time); life <= 0 || life > MaxTokenLifetime {
		return errClaims
	}
	return nil
}

func (c tokenClaims) principal() Principal {
	return Principal{Subject: c.Subject, HostID: c.HostID, Role: tenant.Role(c.Role)}
}
