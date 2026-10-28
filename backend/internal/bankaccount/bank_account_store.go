package bankaccount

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
	ErrNotFound        = errors.New("bankaccount: not found")
	ErrAlreadyExists   = errors.New("bankaccount: active account already exists")
	ErrAlreadyVerified = errors.New("bankaccount: already verified")
	ErrTooManyAccounts = errors.New("bankaccount: too many accounts")
)

// MaxActiveAccounts caps non-revoked STKs per Host.
const MaxActiveAccounts = 10

const verifyTTLSeconds = int64(VerifyTTL / time.Second)

// All statements run under tenant.WithHostTx: RLS scopes them to the caller's Host.
const (
	accountColumns  = `id, bank_bin, account_no, account_name, CASE WHEN revoked_at IS NOT NULL THEN 'revoked' WHEN verified_at IS NOT NULL THEN 'verified' ELSE 'pending' END, verified_at, verify_expires_at, created_at`
	listAccountsSQL = `SELECT ` + accountColumns + ` FROM host_bank_accounts ORDER BY (revoked_at IS NOT NULL), created_at DESC, id DESC LIMIT 50`
	lockAccountsSQL = `SELECT pg_advisory_xact_lock(hashtextextended('villasync:host_bank_accounts:' || $1::bigint, 0))`
	countActiveSQL  = `SELECT count(*) FROM host_bank_accounts WHERE revoked_at IS NULL`
	// New STK, or a revoked one declared again: back to unverified (Z3). Active -> no row.
	upsertAccountSQL = `INSERT INTO host_bank_accounts (host_id, bank_bin, account_no, account_name) VALUES ($1, $2, $3, $4)
ON CONFLICT (host_id, bank_bin, account_no) DO UPDATE SET account_name = EXCLUDED.account_name, revoked_at = NULL, verified_at = NULL, verify_code_sha256 = NULL, verify_expires_at = NULL
WHERE host_bank_accounts.revoked_at IS NOT NULL RETURNING ` + accountColumns
	selectStateSQL = `SELECT verified_at IS NOT NULL FROM host_bank_accounts WHERE id = $1 AND revoked_at IS NULL FOR UPDATE`
	// One live code per account: a new code overwrites the previous hash (Z4).
	setVerifyCodeSQL = `UPDATE host_bank_accounts SET verify_code_sha256 = $2, verify_expires_at = now() + make_interval(secs => $3) WHERE id = $1 RETURNING bank_bin, account_no, verify_expires_at`
	revokeAccountSQL = `UPDATE host_bank_accounts SET revoked_at = COALESCE(revoked_at, now()), verify_code_sha256 = NULL, verify_expires_at = NULL WHERE id = $1`
)

// Account is the Host's view of one STK.
type Account struct {
	ID              int64      `json:"id"`
	BankBIN         string     `json:"bankBin"`
	AccountNo       string     `json:"accountNo"`
	AccountName     string     `json:"accountName"`
	Status          string     `json:"status"` // pending | verified | revoked
	VerifiedAt      *time.Time `json:"verifiedAt"`
	VerifyExpiresAt *time.Time `json:"verifyExpiresAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type NewAccount struct {
	BankBIN     string
	AccountNo   string
	AccountName string
}

// VerifyChallenge is shown once to the Host: transfer VerifyAmount with Code to the account.
type VerifyChallenge struct {
	Code      string
	BankBIN   string
	AccountNo string
	ExpiresAt time.Time
}

type Store struct {
	db  tenant.TxBeginner
	rnd io.Reader
}

// NewStore: pass crypto/rand.Reader in production.
func NewStore(db tenant.TxBeginner, rnd io.Reader) *Store { return &Store{db: db, rnd: rnd} }

func scanAccount(row pgx.Row) (Account, error) {
	var a Account
	err := row.Scan(&a.ID, &a.BankBIN, &a.AccountNo, &a.AccountName, &a.Status, &a.VerifiedAt, &a.VerifyExpiresAt, &a.CreatedAt)
	return a, err
}

func (s *Store) List(ctx context.Context, hostID int64) ([]Account, error) {
	out := []Account{}
	err := tenant.WithHostTx(ctx, s.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, listAccountsSQL)
		if err != nil {
			return fmt.Errorf("select accounts: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAccount(rows)
			if err != nil {
				return fmt.Errorf("scan account: %w", err)
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	return out, nil
}

func (s *Store) Add(ctx context.Context, hostID int64, n NewAccount) (Account, error) {
	var a Account
	err := tenant.WithHostTx(ctx, s.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, lockAccountsSQL, hostID); err != nil {
			return fmt.Errorf("lock accounts: %w", err)
		}
		var active int
		if err := tx.QueryRow(ctx, countActiveSQL).Scan(&active); err != nil {
			return fmt.Errorf("count accounts: %w", err)
		}
		if active >= MaxActiveAccounts {
			return ErrTooManyAccounts
		}
		var err error
		a, err = scanAccount(tx.QueryRow(ctx, upsertAccountSQL, hostID, n.BankBIN, n.AccountNo, n.AccountName))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAlreadyExists
		}
		return err
	})
	if err != nil {
		return Account{}, fmt.Errorf("add account: %w", err)
	}
	return a, nil
}

func (s *Store) IssueVerifyCode(ctx context.Context, hostID, accountID int64) (VerifyChallenge, error) {
	var c VerifyChallenge
	err := tenant.WithHostTx(ctx, s.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		var verified bool
		err := tx.QueryRow(ctx, selectStateSQL, accountID).Scan(&verified)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("select account: %w", err)
		case verified:
			return ErrAlreadyVerified
		}
		code, err := NewVerifyCode(s.rnd)
		if err != nil {
			return err
		}
		c.Code = code
		return tx.QueryRow(ctx, setVerifyCodeSQL, accountID, VerifyCodeHash(code), verifyTTLSeconds).Scan(&c.BankBIN, &c.AccountNo, &c.ExpiresAt)
	})
	if err != nil {
		return VerifyChallenge{}, fmt.Errorf("issue verify code: %w", err)
	}
	return c, nil
}

// Revoke is idempotent; ErrNotFound when the Host has no such account.
func (s *Store) Revoke(ctx context.Context, hostID, accountID int64) error {
	err := tenant.WithHostTx(ctx, s.db, hostID, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, revokeAccountSQL, accountID)
		if err != nil {
			return fmt.Errorf("revoke account: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("revoke: %w", err)
	}
	return nil
}
