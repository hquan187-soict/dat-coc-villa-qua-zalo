package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrDrift means a file already recorded in schema_migrations no longer matches its stored
// checksum. The engine aborts instead of re-applying; the file content is never logged (only the
// version is), so an accidental edit to an applied migration cannot silently diverge prod.
var ErrDrift = errors.New("migration drift: an applied file changed on disk")

// advisoryLockKey is a fixed 64-bit key so every migrate run serializes on one session-level lock
// (pg_advisory_lock). Two instances racing a deploy therefore never apply the same file twice.
const advisoryLockKey int64 = 0x564D4947 // "VMIG"

const (
	createTableSQL = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT        PRIMARY KEY,
	checksum   BYTEA       NOT NULL,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`
	lockSQL    = `SELECT pg_advisory_lock($1)`
	unlockSQL  = `SELECT pg_advisory_unlock($1)`
	appliedSQL = `SELECT version, checksum FROM schema_migrations`
	insertSQL  = `INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`
)

type statusRow struct {
	version string
	applied bool
	drift   bool
}

// Up applies every migration not yet recorded, in filename order, under a session advisory lock so
// concurrent runners never race. It returns the number newly applied. If an already-applied file's
// checksum no longer matches, it returns ErrDrift and applies nothing.
func Up(ctx context.Context, pool *pgxpool.Pool, dir string) (n int, err error) {
	migs, err := readMigrations(dir)
	if err != nil {
		return 0, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, lockSQL, advisoryLockKey); err != nil {
		return 0, fmt.Errorf("advisory lock: %w", err)
	}
	defer func() { err = errors.Join(err, unlock(conn)) }()

	if _, err := conn.Exec(ctx, createTableSQL); err != nil {
		return 0, fmt.Errorf("ensure schema_migrations: %w", err)
	}
	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return 0, err
	}
	// Drift check over every recorded file BEFORE applying anything, so a tampered file aborts the
	// whole run rather than being skipped.
	for _, m := range migs {
		if prev, ok := applied[m.version]; ok && !bytes.Equal(prev, m.checksum) {
			return 0, fmt.Errorf("%w: %s", ErrDrift, m.version)
		}
	}
	count := 0
	for _, m := range migs {
		if _, ok := applied[m.version]; ok {
			continue
		}
		if err := applyOne(ctx, conn, m); err != nil {
			return count, fmt.Errorf("apply %s: %w", m.version, err)
		}
		count++
	}
	return count, nil
}

// Status reports, for each file, whether it is applied and whether its checksum drifted.
func Status(ctx context.Context, pool *pgxpool.Pool, dir string) ([]statusRow, error) {
	migs, err := readMigrations(dir)
	if err != nil {
		return nil, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, createTableSQL); err != nil {
		return nil, fmt.Errorf("ensure schema_migrations: %w", err)
	}
	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}
	out := make([]statusRow, 0, len(migs))
	for _, m := range migs {
		prev, ok := applied[m.version]
		out = append(out, statusRow{
			version: m.version,
			applied: ok,
			drift:   ok && !bytes.Equal(prev, m.checksum),
		})
	}
	return out, nil
}

// applyOne runs one migration and records it. Files that carry their own BEGIN/COMMIT run verbatim
// then get a separate record row (never nest transactions); files that do not are wrapped so
// the migration and its record row commit atomically.
func applyOne(ctx context.Context, conn *pgxpool.Conn, m migration) (err error) {
	if m.selfTxn {
		if _, err := conn.Exec(ctx, m.sql); err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, insertSQL, m.version, m.checksum); err != nil {
			return err
		}
		return nil
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
		}
	}()
	if _, err = tx.Exec(ctx, m.sql); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, insertSQL, m.version, m.checksum); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

func loadApplied(ctx context.Context, conn *pgxpool.Conn) (map[string][]byte, error) {
	rows, err := conn.Query(ctx, appliedSQL)
	if err != nil {
		return nil, fmt.Errorf("load applied: %w", err)
	}
	defer rows.Close()
	out := make(map[string][]byte)
	for rows.Next() {
		var version string
		var checksum []byte
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, fmt.Errorf("scan applied: %w", err)
		}
		out[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied: %w", err)
	}
	return out, nil
}

// unlock releases the session advisory lock. If the release fails the conn is closed so the pool
// discards it: the backend session (and its lock) then ends instead of returning still-locked.
// A clean close fully recovers, so only the case where the lock may really still be held is an error.
func unlock(conn *pgxpool.Conn) error {
	_, err := conn.Exec(context.Background(), unlockSQL, advisoryLockKey)
	if err == nil {
		return nil
	}
	if cErr := conn.Conn().Close(context.Background()); cErr != nil {
		return errors.Join(fmt.Errorf("advisory unlock: %w", err), fmt.Errorf("close locked conn: %w", cErr))
	}
	return nil
}
