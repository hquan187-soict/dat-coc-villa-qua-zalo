package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrStateNotFound: the state was never stored, already consumed (one-time), or expired (W3).
var ErrStateNotFound = errors.New("auth: oauth state not found")

// OAuthStateStore keeps the PKCE verifier keyed by a hash of the state, one-time (GETDEL), 10'.
type OAuthStateStore struct {
	rdb    redis.Cmdable
	prefix string
	ttl    time.Duration
}

func NewOAuthStateStore(rdb redis.Cmdable, env string) *OAuthStateStore {
	return &OAuthStateStore{rdb: rdb, prefix: env + ":villasync:oauth:", ttl: 10 * time.Minute}
}

func (s *OAuthStateStore) key(state string) string {
	sum := sha256.Sum256([]byte(state))
	return s.prefix + hex.EncodeToString(sum[:])
}

func (s *OAuthStateStore) Put(ctx context.Context, state, verifier string) error {
	if err := s.rdb.Set(ctx, s.key(state), verifier, s.ttl).Err(); err != nil {
		return fmt.Errorf("oauth state put: %w", err)
	}
	return nil
}

// Take returns the verifier and deletes the state atomically; a second call fails (one-time).
func (s *OAuthStateStore) Take(ctx context.Context, state string) (string, error) {
	v, err := s.rdb.GetDel(ctx, s.key(state)).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrStateNotFound
	}
	if err != nil {
		return "", fmt.Errorf("oauth state take: %w", err)
	}
	return v, nil
}
