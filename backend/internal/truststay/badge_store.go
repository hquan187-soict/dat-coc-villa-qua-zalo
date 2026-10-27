package truststay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

var (
	ErrPropertyNotFound      = errors.New("truststay: property not found")
	ErrNoVerifiedBankAccount = errors.New("truststay: no verified bank account")
)

// RLS scopes every statement to the caller's Host.
const (
	probePropertySQL      = `SELECT 1 FROM properties WHERE id = $1`
	countVerifiedBanksSQL = `SELECT count(*) FROM host_bank_accounts WHERE verified_at IS NOT NULL AND revoked_at IS NULL`
	insertBadgeSQL        = `INSERT INTO truststay_badges (host_id, property_id) VALUES ($1, $2) ON CONFLICT (property_id) WHERE revoked_at IS NULL DO NOTHING RETURNING id, created_at`
	selectActiveBadgeSQL  = `SELECT id, created_at FROM truststay_badges WHERE property_id = $1 AND revoked_at IS NULL`
	revokeBadgeSQL        = `UPDATE truststay_badges SET revoked_at = now() WHERE property_id = $1 AND revoked_at IS NULL`
)

// Badge is the active badge of one property (Z10).
type Badge struct {
	ID        int64
	CreatedAt time.Time
}

func probeProperty(ctx context.Context, tx pgx.Tx, propertyID int64) error {
	var one int
	err := tx.QueryRow(ctx, probePropertySQL, propertyID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPropertyNotFound
	}
	if err != nil {
		return fmt.Errorf("probe property: %w", err)
	}
	return nil
}

// IssueBadge returns the property's active badge, creating it if needed. A badge needs at least
// one verified, non-revoked STK: it would vouch for nothing otherwise.
func IssueBadge(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64) (Badge, error) {
	var b Badge
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if err := probeProperty(ctx, tx, propertyID); err != nil {
			return err
		}
		var verified int
		if err := tx.QueryRow(ctx, countVerifiedBanksSQL).Scan(&verified); err != nil {
			return fmt.Errorf("count verified banks: %w", err)
		}
		if verified == 0 {
			return ErrNoVerifiedBankAccount
		}
		err := tx.QueryRow(ctx, insertBadgeSQL, hostID, propertyID).Scan(&b.ID, &b.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) { // already active: hand back the same badge
			err = tx.QueryRow(ctx, selectActiveBadgeSQL, propertyID).Scan(&b.ID, &b.CreatedAt)
		}
		if err != nil {
			return fmt.Errorf("upsert badge: %w", err)
		}
		return nil
	})
	if err != nil {
		return Badge{}, fmt.Errorf("issue badge: %w", err)
	}
	return b, nil
}

// RevokeBadge is idempotent; ErrPropertyNotFound outside the Host's tenant.
func RevokeBadge(ctx context.Context, db tenant.TxBeginner, hostID, propertyID int64) error {
	err := tenant.WithHostTx(ctx, db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if err := probeProperty(ctx, tx, propertyID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, revokeBadgeSQL, propertyID); err != nil {
			return fmt.Errorf("revoke badge: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke badge: %w", err)
	}
	return nil
}
