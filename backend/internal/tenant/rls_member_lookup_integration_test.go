package tenant_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	revokeMemberSQL      = `UPDATE host_members SET revoked_at = now() WHERE user_id = $1`
	countOtherMembersSQL = `SELECT count(*) FROM host_members WHERE user_id <> $1`
	countBookingsSQL     = `SELECT count(*) FROM bookings`
	renameMemberSQL      = `UPDATE host_members SET display_name = 'x' WHERE user_id = $1`
	countHostMembersSQL  = `SELECT count(*) FROM host_members`
)

// One app-role connection (NOSUPERUSER NOBYPASSRLS): user and host txns reuse the same session,
// so a GUC left behind by one scope would show up in the next.
func setupMemberLookupIT(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := tenant.SetupRLSForTest(t).AppPool(t, 1)
	seed := []struct {
		host             int64
		user, name, role string
	}{
		{1, "5550001", "Lan", "ctv"},
		{2, "5550001", "Lan B", "host"},
		{2, "7770002", "Minh", "ctv"},
		{1, "8880003", "Cu", "ctv"},
	}
	for _, s := range seed {
		mustExecAsHost(t, pool, s.host, insertMemberSQL, s.host, s.user, s.name, s.role)
	}
	mustExecAsHost(t, pool, 1, revokeMemberSQL, "8880003")
	return pool
}

func mustExecAsHost(t *testing.T, pool *pgxpool.Pool, host int64, sql string, args ...any) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatalf("exec as host %d: %v", host, err)
	}
}

func TestMemberLookup_OwnActiveRowsAcrossHosts(t *testing.T) {
	pool := setupMemberLookupIT(t)
	store := members.NewMembershipStore(pool)
	ctx := context.Background()
	got, err := store.ActiveMemberships(ctx, "5550001")
	want := []members.Membership{{HostID: 1, HostName: "Host A", Role: tenant.RoleCTV}, {HostID: 2, HostName: "Host B", Role: tenant.RoleHost}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("memberships = %+v, %v", got, err)
	}
	for _, user := range []string{"8880003", "9990000"} { // revoked, unknown
		if got, err := store.ActiveMemberships(ctx, user); err != nil || len(got) != 0 {
			t.Fatalf("%s: memberships = %+v, %v", user, got, err)
		}
	}
}

// The user scope reads only the caller's own membership rows: no other user, no tenant data,
// and no writes (host 0 owns nothing).
func TestMemberLookup_UserScopeIsNarrow(t *testing.T) {
	pool := setupMemberLookupIT(t)
	err := tenant.WithUserTx(context.Background(), pool, "5550001", func(ctx context.Context, tx pgx.Tx) error {
		var others, bookings int
		if err := tx.QueryRow(ctx, countOtherMembersSQL, "5550001").Scan(&others); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, countBookingsSQL).Scan(&bookings); err != nil {
			return err
		}
		if others != 0 || bookings != 0 {
			t.Errorf("user scope sees others=%d bookings=%d", others, bookings)
		}
		tag, err := tx.Exec(ctx, renameMemberSQL, "5550001")
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("user scope updated %d membership rows", tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("user tx: %v", err)
	}
	err = tenant.WithUserTx(context.Background(), pool, "5550001", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertMemberSQL, int64(1), "5550001", "Self", "host")
		return err
	})
	if sqlState(err) != "42501" {
		t.Fatalf("user scope insert err = %v; want 42501", err)
	}
}

// After a user txn on the same session, a host txn still works and still sees only its host.
func TestMemberLookup_HostScopeUnaffectedOnReusedSession(t *testing.T) {
	pool := setupMemberLookupIT(t)
	ctx := context.Background()
	if _, err := members.NewMembershipStore(pool).ActiveMemberships(ctx, "5550001"); err != nil {
		t.Fatalf("lookup: %v", err)
	}
	var n int
	if err := tenant.WithHostTx(ctx, pool, 2, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, countHostMembersSQL).Scan(&n)
	}); err != nil || n != 2 {
		t.Fatalf("host 2 members = %d, %v; want 2", n, err)
	}
}
