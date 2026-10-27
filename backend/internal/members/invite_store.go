package members

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

var (
	ErrTooManyInvites = errors.New("members: too many open invites")
	// ErrInviteInvalid covers unknown, expired and used codes alike (no oracle).
	ErrInviteInvalid = errors.New("members: invite invalid, expired or used")
	ErrAlreadyMember = errors.New("members: already an active member")
	errCodeCollision = errors.New("members: invite code collision")
)

// MaxOpenInvites caps unused, unexpired codes per Host (Y5).
const (
	MaxOpenInvites   = 20
	maxCodeAttempts  = 3
	inviteTTLSeconds = int64(InviteTTL / time.Second)
)

const (
	// Serializes creates of one host so two concurrent requests cannot both pass the cap.
	lockHostInvitesSQL = `SELECT pg_advisory_xact_lock(hashtextextended('villasync:ctv_invites:' || $1::bigint, 0))`
	countOpenSQL       = `SELECT count(*) FROM ctv_invites WHERE used_at IS NULL AND expires_at > now()`
	insertInviteSQL    = `INSERT INTO ctv_invites (code_sha256, host_id, created_by, expires_at) VALUES ($1, $2, $3, now() + make_interval(secs => $4)) ON CONFLICT (code_sha256) DO NOTHING RETURNING expires_at`
	// RLS (redeem scope) exposes only the row whose hash the txn set; the WHERE repeats it.
	consumeInviteSQL = `UPDATE ctv_invites SET used_at = now(), used_by = $2 WHERE code_sha256 = $1 AND used_at IS NULL AND expires_at > now() RETURNING host_id`
	// New CTV, or a revoked CTV reactivated (Y4). An active row (CTV or Host) returns nothing.
	upsertCTVSQL = `INSERT INTO host_members (host_id, user_id, display_name, role) VALUES ($1, $2, $3, 'ctv')
ON CONFLICT (host_id, user_id) DO UPDATE SET revoked_at = NULL, display_name = EXCLUDED.display_name
WHERE host_members.role = 'ctv' AND host_members.revoked_at IS NOT NULL RETURNING host_id`
	selectHostNameSQL = `SELECT name FROM hosts WHERE id = $1`
)

// Invite is shown to the Host once; only its hash is kept.
type Invite struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// InviteStore creates and redeems CTV invite codes (TASK 2/6).
type InviteStore struct {
	db  tenant.TxBeginner
	rnd io.Reader
}

// NewInviteStore: pass crypto/rand.Reader in production.
func NewInviteStore(db tenant.TxBeginner, rnd io.Reader) *InviteStore {
	return &InviteStore{db: db, rnd: rnd}
}

// CreateInvite issues one code for hostID, returned in display form (VI-XXXXX-XXXXX).
func (s *InviteStore) CreateInvite(ctx context.Context, hostID int64, createdBy string) (Invite, error) {
	var inv Invite
	err := tenant.WithHostTx(ctx, s.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockHostInvitesSQL, hostID); err != nil {
			return fmt.Errorf("lock invites: %w", err)
		}
		var open int
		if err := tx.QueryRow(ctx, countOpenSQL).Scan(&open); err != nil {
			return fmt.Errorf("count open invites: %w", err)
		}
		if open >= MaxOpenInvites {
			return ErrTooManyInvites
		}
		for range maxCodeAttempts {
			code, err := NewInviteCode(s.rnd)
			if err != nil {
				return err
			}
			err = tx.QueryRow(ctx, insertInviteSQL, InviteCodeHash(code), hostID, createdBy, inviteTTLSeconds).Scan(&inv.ExpiresAt)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("insert invite: %w", err)
			}
			inv.Code = FormatInviteCode(code)
			return nil
		}
		return errCodeCollision
	})
	if err != nil {
		return Invite{}, fmt.Errorf("create invite: %w", err)
	}
	return inv, nil
}

// RedeemInvite consumes a canonical code for a proven Zalo user and makes them a CTV of the
// code's host, all in one txn (tenant.WithRedeemTx).
func (s *InviteStore) RedeemInvite(ctx context.Context, userID, code, displayName string) (Membership, error) {
	hash := InviteCodeHash(code)
	m := Membership{Role: tenant.RoleCTV}
	err := tenant.WithRedeemTx(ctx, s.db, userID, hash, func(ctx context.Context, tx pgx.Tx, enterHost tenant.EnterHostFunc) error {
		if err := tx.QueryRow(ctx, consumeInviteSQL, hash, userID).Scan(&m.HostID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInviteInvalid
			}
			return fmt.Errorf("consume invite: %w", err)
		}
		if err := enterHost(ctx, m.HostID); err != nil {
			return err
		}
		var hostID int64
		if err := tx.QueryRow(ctx, upsertCTVSQL, m.HostID, userID, displayName).Scan(&hostID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAlreadyMember // rollback keeps the invite usable
			}
			return fmt.Errorf("upsert ctv: %w", err)
		}
		if err := tx.QueryRow(ctx, selectHostNameSQL, m.HostID).Scan(&m.HostName); err != nil {
			return fmt.Errorf("host name: %w", err)
		}
		return nil
	})
	if err != nil {
		return Membership{}, fmt.Errorf("redeem invite: %w", err)
	}
	return m, nil
}
