package tenant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Seeded as superuser between 006 and 007: host A's booking on host B's property 22.
const insertCrossHostBookingSQL = `INSERT INTO bookings (property_id, host_id, guest_name, check_in, check_out, room_mask) VALUES (22, 1, 'Legacy cross-host', '2026-12-01', '2026-12-02', 4)`

func migrationFiles(t *testing.T, pattern string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "infra", "migrations", pattern))
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations %s: %v", pattern, err)
	}
	sort.Strings(files)
	sqls := make([]string, 0, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		sqls = append(sqls, string(b))
	}
	return sqls
}

// 007 must validate EXISTING rows as the (non-superuser) owner despite FORCE RLS, and abort as a
// whole on a cross-host row: FKs not added, FORCE RLS still on.
func TestMigration007_RejectsExistingCrossHostRows(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("cần Postgres thật: đặt TEST_DATABASE_URL (superuser, cluster test riêng)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer closeConn(t, admin)
	execAll(ctx, t, admin, dropDBSQL, dropAppRoleSQL, dropOwnerRoleSQL, createOwnerSQL, createAppSQL, createDBSQL)
	t.Cleanup(func() { dropFixture(t, dsn) })

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	cfg.Database = rlsTestDB
	db, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer closeConn(t, db)

	execAll(ctx, t, db, setRoleOwnerSQL)
	execAll(ctx, t, db, migrationFiles(t, "00[1-6]_*.sql")...)
	execAll(ctx, t, db, resetRoleSQL, seedSQL, insertCrossHostBookingSQL, setRoleOwnerSQL)

	_, err = db.Exec(ctx, migrationFiles(t, "007_*.sql")[0])
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("migration 007 err = %v, want SQLSTATE 23503 (cross-host row detected)", err)
	}
	// The failed migration leaves the session in an aborted txn: roll it back, then inspect.
	execAll(ctx, t, db, "ROLLBACK", resetRoleSQL)
	var composite int64
	var forced bool
	if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_constraint WHERE conname = 'bookings_property_host_fkey'`).Scan(&composite); err != nil {
		t.Fatalf("inspect constraints: %v", err)
	}
	if err := db.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE oid = 'bookings'::regclass`).Scan(&forced); err != nil {
		t.Fatalf("inspect force rls: %v", err)
	}
	if composite != 0 || !forced {
		t.Fatalf("after failed 007: composite FK present=%d, FORCE RLS=%v; want 0, true", composite, forced)
	}
}
