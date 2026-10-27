package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
)

const sampleCCCD = "001099012345"

// fixed, distinct 32-byte keys (enc must differ from mac, and each key from the next).
func key(b byte) []byte { return bytes.Repeat([]byte{b}, cccdvault.KeySize) }

func vault(t *testing.T, enc, mac byte, ver string) *cccdvault.Vault {
	t.Helper()
	v, err := cccdvault.NewVaultVersion(key(enc), key(mac), ver)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	return v
}

func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	m, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	return m
}

// decryptsTo matches a []byte arg that opens to want under v (verifies the re-encrypted blob).
type decryptsTo struct {
	v    *cccdvault.Vault
	want string
}

func (d decryptsTo) Match(a any) bool {
	b, ok := a.([]byte)
	if !ok {
		return false
	}
	got, err := d.v.Decrypt(b)
	return err == nil && got == d.want
}

// hmacOf matches a []byte arg equal to v.BlindIndex(cccd).
type hmacOf struct {
	v    *cccdvault.Vault
	cccd string
}

func (h hmacOf) Match(a any) bool {
	b, ok := a.([]byte)
	if !ok {
		return false
	}
	want, err := h.v.BlindIndex(h.cccd)
	return err == nil && bytes.Equal(b, want)
}

var batchCols = []string{"id", "id_number_enc", "guest_profile_enc", "id_number_hmac"}

func expectEmptyTail(m pgxmock.PgxPoolIface, cursor int64) {
	m.ExpectQuery(selectBatchSQL).WithArgs(cursor, 2).
		WillReturnRows(pgxmock.NewRows(batchCols))
}

func TestRotator_ReencryptsV1ToV2(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur := vault(t, 1, 9, "v1")
	next := vault(t, 2, 9, "v2") // same mac -> enc-only rotation
	blob, err := cur.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).AddRow(int64(111), blob, nil, nil))
	m.ExpectExec(updateEncSQL).WithArgs(decryptsTo{next, sampleCCCD}, []byte(nil), int64(111), blob, []byte(nil)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	expectEmptyTail(m, 111)

	res, err := (&Rotator{db: m, cur: cur, next: next, batch: 2}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Rotated != 1 || res.Skipped != 0 || res.Scanned != 1 {
		t.Errorf("res = %+v, want 1 rotated", res)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestRotator_SkipsAlreadyRotated(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur := vault(t, 1, 9, "v1")
	next := vault(t, 2, 9, "v2")
	blob, err := next.Encrypt(sampleCCCD) // already on the next version
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).AddRow(int64(222), blob, nil, nil))
	expectEmptyTail(m, 222) // no ExpectExec: a skipped row is never updated

	res, err := (&Rotator{db: m, cur: cur, next: next, batch: 2}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Skipped != 1 || res.Rotated != 0 {
		t.Errorf("res = %+v, want 1 skipped", res)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestRotator_ReHMAC_UpdatesIndex(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur := vault(t, 1, 9, "v1")
	next := vault(t, 2, 8, "v2") // different mac -> recompute id_number_hmac
	blob, err := cur.Encrypt(sampleCCCD)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).AddRow(int64(333), blob, nil, nil))
	m.ExpectExec(updateEncHMACSQL).
		WithArgs(decryptsTo{next, sampleCCCD}, []byte(nil), hmacOf{next, sampleCCCD}, int64(333), blob, []byte(nil)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	expectEmptyTail(m, 333)

	res, err := (&Rotator{db: m, cur: cur, next: next, batch: 2, reHMAC: true}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Rotated != 1 {
		t.Errorf("res = %+v, want 1 rotated", res)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestRotator_ReHMAC_AlreadyNextBlobUpdatesStaleHMAC(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur := vault(t, 1, 9, "v1")
	next := vault(t, 2, 8, "v2")
	blob, err := next.Encrypt(sampleCCCD) // already encrypted under next enc key
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	staleHMAC, err := cur.BlindIndex(sampleCCCD)
	if err != nil {
		t.Fatalf("blind index: %v", err)
	}
	freshHMAC, err := next.BlindIndex(sampleCCCD)
	if err != nil {
		t.Fatalf("blind index next: %v", err)
	}

	// Row 501 has stale HMAC -> updated; row 502 already has next HMAC -> skipped.
	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).
			AddRow(int64(501), blob, nil, staleHMAC).
			AddRow(int64(502), blob, nil, freshHMAC))
	m.ExpectExec(updateEncHMACSQL).
		WithArgs(blob, []byte(nil), hmacOf{next, sampleCCCD}, int64(501), blob, []byte(nil)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	expectEmptyTail(m, 502)

	res, err := (&Rotator{db: m, cur: cur, next: next, batch: 2, reHMAC: true}).Run(context.Background())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Rotated != 1 || res.Skipped != 1 || res.Scanned != 2 {
		t.Errorf("res = %+v, want 1 rotated and 1 skipped", res)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestRotator_UnknownKey_Errors(t *testing.T) {
	m := newMock(t)
	defer m.Close()
	cur := vault(t, 1, 9, "v1")
	next := vault(t, 2, 9, "v2")
	alien := vault(t, 7, 6, "v1")
	blob, err := alien.Encrypt(sampleCCCD) // neither cur nor next can open it
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}

	m.ExpectQuery(selectBatchSQL).WithArgs(int64(0), 2).
		WillReturnRows(pgxmock.NewRows(batchCols).AddRow(int64(444), blob, nil, nil))

	if _, err := (&Rotator{db: m, cur: cur, next: next, batch: 2}).Run(context.Background()); err == nil {
		t.Fatal("want error on undecryptable row, got nil")
	}
}
