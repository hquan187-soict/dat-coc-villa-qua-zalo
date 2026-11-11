package tenant

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Same shape as catalog's insertPropertySQL / updatePropertySQL: the host_id is a bound value, so
// only RLS (WITH CHECK on insert, USING on update) stands between a caller and another tenant.
const (
	insertPropertyAsSQL = `INSERT INTO properties (host_id, name, room_count, allowed_mask, address)
VALUES ($1, $2, $3, $4, NULLIF($5, '')) RETURNING id`
	renamePropertySQL     = `UPDATE properties SET name = $1 WHERE id = $2`
	selectPropertyNameSQL = `SELECT name FROM properties WHERE id = $1`
	propertyOfHostA       = int64(11)
)

func insertPropertyAs(ctx context.Context, db TxBeginner, scope, rowHost int64, name string) (int64, error) {
	var id int64
	err := WithHostTx(ctx, db, scope, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, insertPropertyAsSQL, rowHost, name, 2, int64(3), "").Scan(&id)
	})
	return id, err
}

// Host B, scoped to its own tenant, tries to plant a property under Host A's host_id.
// Run under the app role AND under the table owner: FORCE RLS must hold for both.
func TestRLS_Properties_CrossTenantInsertBlocked(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	for name, setRole := range map[string]string{"app role": setRoleAppSQL, "owner role": setRoleOwnerSQL} {
		t.Run(name, func(t *testing.T) {
			pool := env.pool(t, setRole, 2)

			_, err := insertPropertyAs(ctx, pool, hostB, hostA, "Planted by B")
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != rlsViolationSQLState {
				t.Fatalf("B insert with host_id of A: err = %v, want SQLSTATE %s", err, rlsViolationSQLState)
			}
			if got := idsAsHost(ctx, t, pool, hostA, selectPropertyIDsSQL); !slices.Equal(got, []int64{propertyOfHostA}) {
				t.Fatalf("host A properties = %v, want only [%d]: a foreign row was planted", got, propertyOfHostA)
			}
		})
	}
}

// Control: the same role CAN insert for its own tenant, so the refusal above is RLS and not a
// missing GRANT. The new row is invisible to the other tenant.
func TestRLS_Properties_OwnTenantInsertAllowed(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 2)

	id, err := insertPropertyAs(ctx, pool, hostB, hostB, "Villa B2")
	if err != nil {
		t.Fatalf("B insert for itself: %v", err)
	}
	if got := idsAsHost(ctx, t, pool, hostB, selectPropertyIDsSQL); !slices.Contains(got, id) {
		t.Errorf("host B does not see its new property %d: %v", id, got)
	}
	if got := idsAsHost(ctx, t, pool, hostA, selectPropertyIDsSQL); slices.Contains(got, id) {
		t.Errorf("host A sees host B's new property %d", id)
	}
}

// Host B renaming Host A's property touches 0 rows (USING hides it) and leaves the name intact.
func TestRLS_Properties_CrossTenantUpdateTouchesNothing(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 2)

	var affected int64
	err := WithHostTx(ctx, pool, hostB, func(ctx context.Context, tx pgx.Tx) error {
		tag, execErr := tx.Exec(ctx, renamePropertySQL, "Renamed by B", propertyOfHostA)
		affected = tag.RowsAffected()
		return execErr
	})
	if err != nil {
		t.Fatalf("cross-tenant update: %v", err)
	}
	if affected != 0 {
		t.Fatalf("host B updated %d row(s) of host A", affected)
	}
	var name string
	err = WithHostTx(ctx, pool, hostA, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectPropertyNameSQL, propertyOfHostA).Scan(&name)
	})
	if err != nil {
		t.Fatalf("read back as host A: %v", err)
	}
	if name != "Villa A" {
		t.Errorf("host A property name = %q, want %q", name, "Villa A")
	}
}
