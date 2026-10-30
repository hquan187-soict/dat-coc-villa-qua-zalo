// Integration tests for the migration engine against a REAL Postgres (like the tenant RLS tests).
// Set TEST_DATABASE_URL to a superuser DSN on a throwaway cluster (needs CREATE/DROP DATABASE).
// Without it the tests skip. Every SQL string here is a constant; no string building.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	migrateTestDB   = "villasync_migrate_test"
	dropMigrateSQL  = `DROP DATABASE IF EXISTS villasync_migrate_test WITH (FORCE)`
	createMigrateDB = `CREATE DATABASE villasync_migrate_test`
	countRowsSQL    = `SELECT count(*) FROM schema_migrations`
	corruptOneSQL   = `UPDATE schema_migrations SET checksum = $1
		WHERE version = (SELECT version FROM schema_migrations ORDER BY version LIMIT 1)`
)

// setupMigrateDB drops+creates an empty throwaway DB and returns a pool to it.
func setupMigrateDB(t *testing.T) *pgxpool.Pool {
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
	if _, err := admin.Exec(ctx, dropMigrateSQL); err != nil {
		t.Fatalf("drop db: %v", err)
	}
	if _, err := admin.Exec(ctx, createMigrateDB); err != nil {
		t.Fatalf("create db: %v", err)
	}
	t.Cleanup(func() { dropMigrateDB(t, dsn) })

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	cfg.ConnConfig.Database = migrateTestDB
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func migrationsDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "infra", "migrations")
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations at %s: %v", dir, err)
	}
	return dir
}

func fileCount(t *testing.T, dir string) int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	return len(files)
}

func dropMigrateDB(t *testing.T, dsn string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Errorf("cleanup connect: %v", err)
		return
	}
	defer closeConn(t, admin)
	if _, err := admin.Exec(ctx, dropMigrateSQL); err != nil {
		t.Errorf("cleanup drop: %v", err)
	}
}

func closeConn(t *testing.T, c *pgx.Conn) {
	if err := c.Close(context.Background()); err != nil {
		t.Errorf("close conn: %v", err)
	}
}

// up #1 applies every file and records a row each; up #2 is a no-op (idempotent).
func TestUp_AppliesAllThenNoop(t *testing.T) {
	pool := setupMigrateDB(t)
	dir := migrationsDir(t)
	want := fileCount(t, dir)
	ctx := context.Background()

	n, err := Up(ctx, pool, dir)
	if err != nil {
		t.Fatalf("up #1: %v", err)
	}
	if n != want {
		t.Fatalf("up #1 applied %d, want %d", n, want)
	}
	var rows int
	if err := pool.QueryRow(ctx, countRowsSQL).Scan(&rows); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if rows != want {
		t.Fatalf("schema_migrations has %d rows, want %d", rows, want)
	}

	n2, err := Up(ctx, pool, dir)
	if err != nil {
		t.Fatalf("up #2: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("up #2 applied %d, want 0 (idempotent)", n2)
	}
}

// A changed checksum on an already-applied file aborts the next up without applying anything.
func TestUp_DetectsDrift(t *testing.T) {
	pool := setupMigrateDB(t)
	dir := migrationsDir(t)
	ctx := context.Background()
	if _, err := Up(ctx, pool, dir); err != nil {
		t.Fatalf("up: %v", err)
	}

	tampered := sha256.Sum256([]byte("tampered"))
	ct, err := pool.Exec(ctx, corruptOneSQL, tampered[:])
	if err != nil {
		t.Fatalf("corrupt checksum: %v", err)
	}
	if ct.RowsAffected() != 1 {
		t.Fatalf("corrupt affected %d rows, want 1", ct.RowsAffected())
	}

	n, err := Up(ctx, pool, dir)
	if !errors.Is(err, ErrDrift) {
		t.Fatalf("want ErrDrift, got err=%v (applied %d)", err, n)
	}
	if n != 0 {
		t.Fatalf("drift run applied %d, want 0", n)
	}
}

// Two concurrent up runs: the advisory lock serializes them, so exactly one applies the files.
func TestUp_ConcurrentAdvisoryLock(t *testing.T) {
	pool := setupMigrateDB(t)
	dir := migrationsDir(t)
	want := fileCount(t, dir)
	ctx := context.Background()

	var wg sync.WaitGroup
	res := make([]int, 2)
	errs := make([]error, 2)
	for i := range res {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res[idx], errs[idx] = Up(ctx, pool, dir)
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		if e != nil {
			t.Fatalf("goroutine %d: %v", i, e)
		}
	}
	if total := res[0] + res[1]; total != want {
		t.Fatalf("total applied %d across both runs, want %d (exactly-once)", total, want)
	}
	if res[0] != 0 && res[1] != 0 {
		t.Fatalf("both runs applied (%d,%d); advisory lock did not serialize", res[0], res[1])
	}
}
