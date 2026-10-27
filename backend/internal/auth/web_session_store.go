// Web session store: a rotating refresh token for the Host admin. Only SHA-256 is
// stored; a rotated/revoked token presented again is treated as theft and revokes the whole
// rotation chain. No RLS (the token is looked up before any host is known).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var (
	ErrSessionInvalid = errors.New("auth: web session invalid or expired")
	ErrReuseDetected  = errors.New("auth: refresh token reuse detected")
	ErrNotHostSession = errors.New("auth: session user is no longer an active host")
)

// WebSessionTTL: a refresh chain lives 7 days from first login.
const WebSessionTTL = 7 * 24 * time.Hour

const (
	insertWebSessionSQL = `INSERT INTO web_sessions (host_id, user_id, token_sha256, chain_id, expires_at) VALUES ($1, $2, $3, $4, $5)`
	selectWebSessionSQL = `SELECT host_id, user_id, chain_id, expires_at, rotated_at IS NOT NULL, revoked_at IS NOT NULL FROM web_sessions WHERE token_sha256 = $1 FOR UPDATE`
	markRotatedSQL      = `UPDATE web_sessions SET rotated_at = now() WHERE token_sha256 = $1`
	revokeChainSQL      = `UPDATE web_sessions SET revoked_at = now() WHERE chain_id = $1 AND revoked_at IS NULL`
)

// WebSession is one rotation of a Host web login.
type WebSession struct {
	Token  string // plaintext, returned once
	HostID int64
	UserID string
}

// WebSessionStore reads/writes web_sessions (no RLS); it opens its own plain txn.
type WebSessionStore struct {
	db tenant.TxBeginner
}

func NewWebSessionStore(db tenant.TxBeginner) *WebSessionStore {
	return &WebSessionStore{db: db}
}

func newToken() (string, [32]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", [32]byte{}, fmt.Errorf("web session entropy: %w", err)
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	return tok, sha256.Sum256([]byte(tok)), nil
}

func (s *WebSessionStore) Create(ctx context.Context, hostID int64, userID string) (WebSession, error) {
	chain := make([]byte, 16)
	if _, err := rand.Read(chain); err != nil {
		return WebSession{}, fmt.Errorf("chain entropy: %w", err)
	}
	tok, hash, err := newToken()
	if err != nil {
		return WebSession{}, err
	}
	err = withPlainTx(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertWebSessionSQL, hostID, userID, hash[:], chain, time.Now().Add(WebSessionTTL))
		return err
	})
	if err != nil {
		return WebSession{}, fmt.Errorf("create web session: %w", err)
	}
	return WebSession{Token: tok, HostID: hostID, UserID: userID}, nil
}

// Rotate consumes token and issues a fresh one in the same chain.
func (s *WebSessionStore) Rotate(ctx context.Context, token string) (WebSession, error) {
	return s.RotateChecked(ctx, token, nil)
}

// RotateChecked runs check BEFORE marking the token rotated: a transient check error rolls back
// without burning the token; ErrNotHostSession revokes the chain and commits.
func (s *WebSessionStore) RotateChecked(ctx context.Context, token string, check func(ctx context.Context, hostID int64, userID string) error) (WebSession, error) {
	hash := sha256.Sum256([]byte(token))
	var next WebSession
	var sentinel error
	err := withPlainTx(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		var hostID int64
		var userID string
		var chain []byte
		var expires time.Time
		var rotated, revoked bool
		err := tx.QueryRow(ctx, selectWebSessionSQL, hash[:]).Scan(&hostID, &userID, &chain, &expires, &rotated, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSessionInvalid
		}
		if err != nil {
			return fmt.Errorf("select web session: %w", err)
		}
		if rotated {
			if _, err := tx.Exec(ctx, revokeChainSQL, chain); err != nil {
				return fmt.Errorf("revoke chain: %w", err)
			}
			sentinel = ErrReuseDetected
			return nil
		}
		if revoked || !time.Now().Before(expires) {
			return ErrSessionInvalid
		}
		if check != nil {
			if cErr := check(ctx, hostID, userID); cErr != nil {
				if errors.Is(cErr, ErrNotHostSession) {
					if _, err := tx.Exec(ctx, revokeChainSQL, chain); err != nil {
						return fmt.Errorf("revoke non-host chain: %w", err)
					}
					sentinel = ErrNotHostSession
					return nil
				}
				return cErr
			}
		}
		if _, err := tx.Exec(ctx, markRotatedSQL, hash[:]); err != nil {
			return fmt.Errorf("mark rotated: %w", err)
		}
		tok, newHash, err := newToken()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, insertWebSessionSQL, hostID, userID, newHash[:], chain, expires); err != nil {
			return fmt.Errorf("insert rotated: %w", err)
		}
		next = WebSession{Token: tok, HostID: hostID, UserID: userID}
		return nil
	})
	if err != nil {
		return WebSession{}, err
	}
	if sentinel != nil {
		return WebSession{}, sentinel
	}
	return next, nil
}

// RevokeSession revokes the full rotation chain and returns (hostID, userID) only when the
// presented token was still active (unrotated and unrevoked), preventing stale-token DoS.
func (s *WebSessionStore) RevokeSession(ctx context.Context, token string) (int64, string, error) {
	hash := sha256.Sum256([]byte(token))
	var outHost int64
	var outUser string
	err := withPlainTx(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		var hostID int64
		var userID string
		var chain []byte
		var expires time.Time
		var rotated, revoked bool
		err := tx.QueryRow(ctx, selectWebSessionSQL, hash[:]).Scan(&hostID, &userID, &chain, &expires, &rotated, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, revokeChainSQL, chain); err != nil {
			return err
		}
		if !rotated && !revoked {
			outHost, outUser = hostID, userID
		}
		return nil
	})
	return outHost, outUser, err
}

// Revoke preserves the single-return helper used by integration tests.
func (s *WebSessionStore) Revoke(ctx context.Context, token string) (string, error) {
	_, userID, err := s.RevokeSession(ctx, token)
	return userID, err
}
