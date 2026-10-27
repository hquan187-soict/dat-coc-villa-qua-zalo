package members

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// maxMemberships bounds the choose-host list; nobody works for more Hosts than this.
const maxMemberships = 20

// RLS (user scope, migration 009) already limits rows to the caller's own; the WHERE repeats it
// so the query is correct on its own. hosts has no RLS: only the name is read.
const selectActiveMembershipsSQL = `SELECT m.host_id, h.name, m.role FROM host_members m JOIN hosts h ON h.id = m.host_id WHERE m.user_id = $1 AND m.revoked_at IS NULL ORDER BY m.host_id LIMIT $2`

// Membership is one Host the caller may act for (Zalo login, V2).
type Membership struct {
	HostID   int64       `json:"hostId"`
	HostName string      `json:"hostName"`
	Role     tenant.Role `json:"role"`
}

// MembershipStore looks memberships up by user before a host is known (tenant.WithUserTx).
type MembershipStore struct {
	db tenant.TxBeginner
}

func NewMembershipStore(db tenant.TxBeginner) *MembershipStore {
	return &MembershipStore{db: db}
}

// ActiveMemberships returns the user's non-revoked memberships, ordered by host id.
func (s *MembershipStore) ActiveMemberships(ctx context.Context, userID string) ([]Membership, error) {
	out := []Membership{}
	err := tenant.WithUserTx(ctx, s.db, userID, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectActiveMembershipsSQL, userID, maxMemberships)
		if err != nil {
			return fmt.Errorf("select memberships: %w", err)
		}
		var m Membership
		_, err = pgx.ForEachRow(rows, []any{&m.HostID, &m.HostName, &m.Role}, func() error {
			out = append(out, m)
			return nil
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("active memberships: %w", err)
	}
	return out, nil
}
