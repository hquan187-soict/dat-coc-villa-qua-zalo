package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// DenyChecker is the read side used by Require (satisfied by *Denylist).
type DenyChecker interface {
	IsDenied(ctx context.Context, hostID int64, sub string, issuedAt time.Time) (bool, error)
}

// DenySetter is the write side used by the revoke handler, CTV revoke and web logout.
type DenySetter interface {
	Deny(ctx context.Context, hostID int64, sub string, ttl time.Duration) error
}

// Denylist is a host-scoped Redis kill-switch for leaked or ejected subjects. Storing
// the revocation Unix timestamp instead of a boolean ensures a brand-new JWT issued AFTER logout
// or re-login is accepted immediately, while any older JWT (iat <= revokedAt) is refused.
type Denylist struct {
	client *redis.Client
	env    string
	now    func() time.Time
}

func NewDenylist(client *redis.Client, env string) *Denylist {
	return &Denylist{client: client, env: env, now: time.Now}
}

// keyFor namespaces per <env>:villasync:denylist:host:<hostID>:sub:<sub> so Host A revoking a
// shared CTV can never lock that user out of Host B.
func (d *Denylist) keyFor(hostID int64, sub string) string {
	return fmt.Sprintf("%s:villasync:denylist:host:%d:sub:%s", d.env, hostID, sub)
}

// Deny records the current Unix timestamp under (hostID, sub) for ttl (<= MaxTokenLifetime).
func (d *Denylist) Deny(ctx context.Context, hostID int64, sub string, ttl time.Duration) error {
	val := strconv.FormatInt(d.now().Unix(), 10)
	if err := d.client.Set(ctx, d.keyFor(hostID, sub), val, ttl).Err(); err != nil {
		return fmt.Errorf("denylist set: %w", err)
	}
	return nil
}

// IsDenied reports whether a token for (hostID, sub) issued at issuedAt was revoked. A Redis error
// is returned so Require owns the fail-open policy.
func (d *Denylist) IsDenied(ctx context.Context, hostID int64, sub string, issuedAt time.Time) (bool, error) {
	raw, err := d.client.Get(ctx, d.keyFor(hostID, sub)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("denylist get: %w", err)
	}
	revokedAt, parseErr := strconv.ParseInt(raw, 10, 64)
	if parseErr != nil || issuedAt.IsZero() {
		return true, nil
	}
	return issuedAt.Unix() <= revokedAt, nil
}
