package tenant

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fixture RLS thật: DB tạm + 2 role KHÔNG superuser (superuser luôn bypass RLS -> test vô nghĩa).
// TEST_DATABASE_URL phải là superuser của cluster test riêng (cần CREATE DATABASE/ROLE, SET ROLE).
// Mọi SQL là hằng số; không ghép chuỗi.
const (
	rlsTestDB          = "villasync_rls_test"
	hostA, hostB       = int64(1), int64(2)
	bookingA, bookingB = int64(111), int64(222)

	dropDBSQL        = `DROP DATABASE IF EXISTS villasync_rls_test WITH (FORCE)`
	dropAppRoleSQL   = `DROP ROLE IF EXISTS villasync_rls_app`
	dropOwnerRoleSQL = `DROP ROLE IF EXISTS villasync_rls_owner`
	createOwnerSQL   = `CREATE ROLE villasync_rls_owner NOLOGIN NOSUPERUSER NOBYPASSRLS`
	createAppSQL     = `CREATE ROLE villasync_rls_app NOLOGIN NOSUPERUSER NOBYPASSRLS`
	createDBSQL      = `CREATE DATABASE villasync_rls_test OWNER villasync_rls_owner`

	setRoleOwnerSQL = `SET ROLE villasync_rls_owner`
	setRoleAppSQL   = `SET ROLE villasync_rls_app`
	resetRoleSQL    = `RESET ROLE`

	grantAppSQL = `GRANT SELECT ON TABLE hosts, payos_channels TO villasync_rls_app;
GRANT SELECT, INSERT, UPDATE ON TABLE properties, bookings, hold_locks, host_bank_accounts, property_pricing, host_members, truststay_badges, web_sessions, webhook_events TO villasync_rls_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE ctv_invites, property_rate_overrides TO villasync_rls_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO villasync_rls_app`

	// Seed chạy bằng superuser (bypass RLS) để có dữ liệu của CẢ 2 host.
	seedSQL = `INSERT INTO hosts (id, name, email) VALUES (1, 'Host A', 'a@test.local'), (2, 'Host B', 'b@test.local');
INSERT INTO properties (id, host_id, name, room_count, allowed_mask) VALUES (11, 1, 'Villa A', 4, 15), (22, 2, 'Villa B', 4, 15);
INSERT INTO bookings (id, property_id, host_id, guest_name, check_in, check_out, room_mask)
VALUES (111, 11, 1, 'Guest A', '2026-11-01', '2026-11-02', 1), (222, 22, 2, 'Guest B', '2026-11-01', '2026-11-02', 1)`
)

type rlsEnv struct {
	dbCfg *pgxpool.Config
}

func setupRLS(t *testing.T) *rlsEnv {
	t.Helper()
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

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	cfg.ConnConfig.Database = rlsTestDB

	db, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer closeConn(t, db)
	// Bảng do owner tạo -> kiểm được cả trường hợp app chạy bằng role owner.
	execAll(ctx, t, db, setRoleOwnerSQL)
	execAll(ctx, t, db, readMigrations(t)...)
	execAll(ctx, t, db, resetRoleSQL, grantAppSQL, seedSQL)
	return &rlsEnv{dbCfg: cfg}
}

// pool trả pool chạy dưới role chỉ định (SET ROLE mỗi connection mới).
func (e *rlsEnv) pool(t *testing.T, setRoleSQL string, maxConns int32) *pgxpool.Pool {
	t.Helper()
	cfg := e.dbCfg.Copy()
	cfg.MaxConns = maxConns
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, setRoleSQL)
		return err
	}
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

func readMigrations(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "infra", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("không tìm thấy migrations: %v", err)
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

// execAll chạy SQL không tham số (simple protocol -> cho phép nhiều câu/lần).
func execAll(ctx context.Context, t *testing.T, c *pgx.Conn, sqls ...string) {
	t.Helper()
	for _, s := range sqls {
		if _, err := c.Exec(ctx, s); err != nil {
			t.Fatalf("exec fixture sql: %v", err)
		}
	}
}

func dropFixture(t *testing.T, dsn string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Errorf("cleanup connect: %v", err)
		return
	}
	defer closeConn(t, admin)
	execAll(ctx, t, admin, dropDBSQL, dropAppRoleSQL, dropOwnerRoleSQL)
}

func closeConn(t *testing.T, c *pgx.Conn) {
	if err := c.Close(context.Background()); err != nil {
		t.Errorf("close conn: %v", err)
	}
}
