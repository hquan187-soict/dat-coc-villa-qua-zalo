package main

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"
)

// The guarded UPDATE matched no row (a check-in rewrote the booking after the batch was
// read). That is counted, not fatal, and nothing is reported as rotated.
func TestRotator_RowChangedSinceRead_CountsConflict(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur, next := vault(t, 1, 9, "v1"), vault(t, 2, 9, "v2")
	blob, err := cur.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).AddRow(int64(111), blob, nil, nil))
	m.ExpectExec(updateEncSQL).WithArgs(decryptsTo{next, sampleCCCD}, []byte(nil), int64(111), blob, []byte(nil)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	expectEmptyTail(m, 111)

	res, err := (&Rotator{db: m, cur: cur, next: next, batch: 2}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Conflicted != 1 || res.Rotated != 0 || res.Skipped != 0 || res.Scanned != 1 {
		t.Errorf("res = %+v, want exactly 1 conflicted", res)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

const (
	createTempBookingsSQL = `CREATE TEMP TABLE bookings (id BIGINT PRIMARY KEY, id_number_enc BYTEA,
  guest_profile_enc BYTEA, id_number_hmac BYTEA)`
	seedBookingSQL      = `INSERT INTO bookings (id, id_number_enc, guest_profile_enc) VALUES ($1, $2, $3)`
	overwriteBookingSQL = `UPDATE bookings SET id_number_enc = $1 WHERE id = $2`
	readBookingSQL      = `SELECT id_number_enc, guest_profile_enc FROM bookings WHERE id = $1`
)

// checkinBeforeWrite models the api: just before the rotator's first UPDATE lands, a check-in
// stores a different guest on that booking.
type checkinBeforeWrite struct {
	*pgx.Conn
	newBlob []byte
	done    bool
}

func (c *checkinBeforeWrite) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if !c.done {
		c.done = true
		if _, err := c.Conn.Exec(ctx, overwriteBookingSQL, c.newBlob, int64(1)); err != nil {
			return pgconn.CommandTag{}, err
		}
	}
	return c.Conn.Exec(ctx, sql, args...)
}

func realConn(t *testing.T) (*pgx.Conn, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("needs a real Postgres: set TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	// A TEMP table shadows any real `bookings` for this session only and vanishes with it.
	if _, err := conn.Exec(ctx, createTempBookingsSQL); err != nil {
		t.Fatalf("temp table: %v", err)
	}
	return conn, ctx
}

// Real Postgres: the guard is evaluated by the database, including the NULL-profile comparison.
func TestRotator_RealPG_ConcurrentCheckinIsNotOverwritten(t *testing.T) {
	conn, ctx := realConn(t)
	cur, next := vault(t, 1, 9, "v1"), vault(t, 2, 9, "v2")
	oldGuest, err := cur.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt old: %v", err)
	}
	const newCCCD = "001099054321"
	newGuest, err := cur.Encrypt(newCCCD)
	if err != nil {
		t.Fatalf("encrypt new: %v", err)
	}
	if _, err := conn.Exec(ctx, seedBookingSQL, int64(1), oldGuest, []byte(nil)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	racing := &checkinBeforeWrite{Conn: conn, newBlob: newGuest}
	res, err := (&Rotator{db: racing, cur: cur, next: next, batch: 10}).Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Conflicted != 1 || res.Rotated != 0 {
		t.Fatalf("res = %+v, want 1 conflicted and 0 rotated", res)
	}
	var stored, profile []byte
	if err := conn.QueryRow(ctx, readBookingSQL, int64(1)).Scan(&stored, &profile); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !bytes.Equal(stored, newGuest) {
		t.Fatal("the rotator overwrote the guest a concurrent check-in had just stored")
	}

	// The second run sees the new guest and rotates it: nothing is left on the old key.
	res, err = (&Rotator{db: conn, cur: cur, next: next, batch: 10}).Run(ctx)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if res.Rotated != 1 || res.Conflicted != 0 {
		t.Fatalf("second run res = %+v, want 1 rotated", res)
	}
	if err := conn.QueryRow(ctx, readBookingSQL, int64(1)).Scan(&stored, &profile); err != nil {
		t.Fatalf("read back 2: %v", err)
	}
	if got, err := next.Decrypt(stored); err != nil || got != newCCCD {
		t.Fatalf("after the second run the booking must hold the NEW guest under the next key (err %v)", err)
	}
	if profile != nil {
		t.Errorf("a NULL profile must stay NULL, got %d bytes", len(profile))
	}
}

// Real Postgres, no race: a row with a NULL profile and one with a sealed profile both rotate.
func TestRotator_RealPG_RotatesWithAndWithoutProfile(t *testing.T) {
	conn, ctx := realConn(t)
	cur, next := vault(t, 1, 9, "v1"), vault(t, 2, 9, "v2")
	blob, err := cur.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	sealed, err := cur.SealProfile([]byte(`{"dob":"01011999"}`))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := conn.Exec(ctx, seedBookingSQL, int64(1), blob, []byte(nil)); err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	if _, err := conn.Exec(ctx, seedBookingSQL, int64(2), blob, sealed); err != nil {
		t.Fatalf("seed 2: %v", err)
	}
	res, err := (&Rotator{db: conn, cur: cur, next: next, batch: 10}).Run(ctx)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Rotated != 2 || res.Conflicted != 0 {
		t.Fatalf("res = %+v, want 2 rotated", res)
	}
	var stored, profile []byte
	if err := conn.QueryRow(ctx, readBookingSQL, int64(2)).Scan(&stored, &profile); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if _, err := next.OpenProfile(profile); err != nil {
		t.Fatalf("profile is not readable under the next key: %v", err)
	}
	// Idempotent: a second run touches nothing.
	res, err = (&Rotator{db: conn, cur: cur, next: next, batch: 10}).Run(ctx)
	if err != nil || res.Skipped != 2 || res.Rotated != 0 {
		t.Fatalf("second run res = %+v err = %v, want 2 skipped", res, err)
	}
}
