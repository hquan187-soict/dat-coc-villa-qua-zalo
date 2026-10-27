package truststay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const (
	StatusValid   = "valid"
	StatusRevoked = "revoked"
	StatusExpired = "expired"
	maxPublicBank = 5
)

// All reads run in the token's Host scope (RLS); the token is already signature-checked.
const (
	selectPropertyHostSQL = `SELECT p.name, h.name FROM properties p JOIN hosts h ON h.id = p.host_id WHERE p.id = $1`
	selectBadgeRevokedSQL = `SELECT revoked_at IS NOT NULL FROM truststay_badges WHERE id = $1 AND property_id = $2`
	selectHoldPublicSQL   = `SELECT payment_ref, required_amount - received_amount, soft_expires_at, status FROM hold_locks WHERE id = $1 AND property_id = $2`
	selectPublicBanksSQL  = `SELECT bank_bin, account_no, account_name, verified_at FROM host_bank_accounts WHERE verified_at IS NOT NULL AND revoked_at IS NULL ORDER BY verified_at DESC, id DESC LIMIT $1`
)

// Report is the public answer (Z6): no host id, creator or guest data, ever. Banks and hold
// details are filled only when the link is valid.
type Report struct {
	Status       string       `json:"status"`
	Kind         string       `json:"kind"`
	PropertyName string       `json:"propertyName"`
	HostName     string       `json:"hostName"`
	Banks        []PublicBank `json:"banks"`
	Hold         *PublicHold  `json:"hold"`
	CheckedAt    time.Time    `json:"checkedAt"`
}

type PublicBank struct {
	BIN          string    `json:"bin"`
	BankName     string    `json:"bankName"`
	BankFullName string    `json:"bankFullName"`
	AccountNo    string    `json:"accountNo"`
	AccountName  string    `json:"accountName"`
	VerifiedAt   time.Time `json:"verifiedAt"`
}

type PublicHold struct {
	PaymentRef string    `json:"paymentRef"`
	Amount     int64     `json:"amount"`
	PayBefore  time.Time `json:"payBefore"`
}

// LoadReport resolves a verified token; a property, badge or hold that does not exist in the
// token's tenant yields ErrInvalidToken (same 404 as a forged token).
func LoadReport(ctx context.Context, db tenant.TxBeginner, c Claims, now time.Time) (Report, error) {
	rep := Report{Status: StatusValid, Kind: "badge", Banks: []PublicBank{}, CheckedAt: now}
	err := tenant.WithHostTx(ctx, db, c.HostID, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, selectPropertyHostSQL, c.PropertyID).Scan(&rep.PropertyName, &rep.HostName); err != nil {
			return notFoundOr(err, "property")
		}
		hold, err := subjectStatus(ctx, tx, c, now, &rep)
		if err != nil || rep.Status != StatusValid {
			return err
		}
		if err := loadBanks(ctx, tx, &rep); err != nil {
			return err
		}
		if len(rep.Banks) == 0 { // Z3: no verified STK left -> nothing to vouch for
			rep.Status = StatusRevoked
			return nil
		}
		rep.Hold = hold
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	return rep, nil
}

// subjectStatus checks the badge or the hold behind the token and sets rep.Status.
func subjectStatus(ctx context.Context, tx pgx.Tx, c Claims, now time.Time, rep *Report) (*PublicHold, error) {
	if c.Kind == KindBadge {
		var revoked bool
		if err := tx.QueryRow(ctx, selectBadgeRevokedSQL, c.BadgeID, c.PropertyID).Scan(&revoked); err != nil {
			return nil, notFoundOr(err, "badge")
		}
		if revoked {
			rep.Status = StatusRevoked
		}
		return nil, nil
	}
	rep.Kind = "hold"
	var h PublicHold
	var status string
	if err := tx.QueryRow(ctx, selectHoldPublicSQL, c.HoldID, c.PropertyID).Scan(&h.PaymentRef, &h.Amount, &h.PayBefore, &status); err != nil {
		return nil, notFoundOr(err, "hold")
	}
	if c.Expired(now) || status != "ACTIVE" || !now.Before(h.PayBefore) || h.Amount <= 0 {
		rep.Status = StatusExpired
		return nil, nil
	}
	return &h, nil
}

func loadBanks(ctx context.Context, tx pgx.Tx, rep *Report) error {
	rows, err := tx.Query(ctx, selectPublicBanksSQL, maxPublicBank)
	if err != nil {
		return fmt.Errorf("select banks: %w", err)
	}
	var b PublicBank
	_, err = pgx.ForEachRow(rows, []any{&b.BIN, &b.AccountNo, &b.AccountName, &b.VerifiedAt}, func() error {
		name := BankNameOf(b.BIN)
		b.BankName, b.BankFullName = name.Short, name.Full
		rep.Banks = append(rep.Banks, b)
		return nil
	})
	return err
}

func notFoundOr(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	return fmt.Errorf("select %s: %w", what, err)
}
