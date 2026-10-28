// Web session store (TASK 6/W5): a rotating refresh token for the Host admin. Only SHA-256 is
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

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

var (
	ErrSessionInvalid = errors.New("auth: web session invalid or expired")
	ErrReuseDetected  = errors.New("auth: refresh token reuse detected")
)

// WebSessionTTL: a refresh chain lives 7 days from first login (W5).
const WebSessionTTL = 7 * 24 * time.Hour

const (
	insertWebSessionSQL = `INSERT INTO web_sessions (host_id, user_id, token_sha256, chain_id, expires_at) VALUES ($1, $2, $3, $4, $5)`
	// FOR UPDATE on the row so two concurrent rotations of one token serialize. rotated and
	// revoked are reported separately: a rotated token presented again is theft (reuse), a
	// merely revoked one (chain revoked, or logged out) is just invalid.
	selectWebSessionSQL = `SELECT host_id, user_id, chain_id, expires_at, rotated_at IS NOT NULL, revoked_at IS NOT NULL FROM web_sessions WHERE token_sha256 = $1 FOR UPDATE`
	markRotatedSQL      = `UPDATE web_sessions SET rotated_at = now() WHERE token_sha256 = $1`
	revokeChainSQL      = `UPDATE web_sessions SET revoked_at = now() WHERE chain_id = $1 AND revoked_at IS NULL`
	revokeOneSQL        = `UPDATE web_sessions SET revoked_at = now() WHERE token_sha256 = $1 AND revoked_at IS NULL`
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
	return s.insert(ctx, hostID, userID, chain, time.Now().Add(WebSessionTTL))
}

func (s *WebSessionStore) insert(ctx context.Context, hostID int64, userID string, chain []byte, expires time.Time) (WebSession, error) {
	tok, hash, err := newToken()
	if err != nil {
		return WebSession{}, err
	}
	err = withPlainTx(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertWebSessionSQL, hostID, userID, hash[:], chain, expires)
		return err
	})
	if err != nil {
		return WebSession{}, fmt.Errorf("create web session: %w", err)
	}
	return WebSession{Token: tok, HostID: hostID, UserID: userID}, nil
}

// Rotate consumes token and issues a fresh one in the same chain. A spent token -> ErrReuseDetected
// (and the chain is revoked); an unknown/expired token -> ErrSessionInvalid.
func (s *WebSessionStore) Rotate(ctx context.Context, token string) (WebSession, error) {
	hash := sha256.Sum256([]byte(token))
	var next WebSession
	reuse := false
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
		if rotated { // an already-rotated token coming back = theft: revoke the whole chain.
			// The revoke must COMMIT, so return nil and raise the sentinel after the txn.
			if _, err := tx.Exec(ctx, revokeChainSQL, chain); err != nil {
				return fmt.Errorf("revoke chain: %w", err)
			}
			reuse = true
			return nil
		}
		if revoked || !time.Now().Before(expires) {
			return ErrSessionInvalid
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
	if reuse {
		return WebSession{}, ErrReuseDetected
	}
	return next, nil
}

func (s *WebSessionStore) Revoke(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	return withPlainTx(ctx, s.db, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, revokeOneSQL, hash[:])
		return err
	})
}

// withPlainTx runs fn in a transaction without RLS set_config (web_sessions has no RLS).
func withPlainTx(ctx context.Context, db tenant.TxBeginner, fn func(ctx context.Context, tx pgx.Tx) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin web session txn: %w", err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
		}
	}()
	if err = fn(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit web session txn: %w", err)
	}
	committed = true
	return nil
}
