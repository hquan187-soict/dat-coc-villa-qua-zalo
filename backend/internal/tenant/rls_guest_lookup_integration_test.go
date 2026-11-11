package tenant

import (
	"context"
	"crypto/rand"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/guest"
)

const (
	guestCCCD = "001099012345" // tổng hợp, không phải người thật

	insertGuestBookingSQL = `INSERT INTO bookings (property_id, host_id, guest_name, id_number_enc, id_number_hmac, check_in, check_out, room_mask)
VALUES (22, 2, 'Guest B2', $1, $2, '2026-12-01', '2026-12-02', 2) RETURNING id`
	selectEncByIDSQL   = `SELECT id_number_enc FROM bookings WHERE id = $1`
	hmacIndexExistsSQL = `SELECT count(*) FROM pg_indexes WHERE tablename = 'bookings' AND indexname = 'idx_bookings_host_id_number_hmac'`
)

func testVault(t *testing.T) *cccdvault.Vault {
	t.Helper()
	enc, mac := make([]byte, cccdvault.KeySize), make([]byte, cccdvault.KeySize)
	if _, err := rand.Read(enc); err != nil {
		t.Fatalf("rand: %v", err)
	}
	if _, err := rand.Read(mac); err != nil {
		t.Fatalf("rand: %v", err)
	}
	v, err := cccdvault.NewVault(enc, mac)
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}
	return v
}

func lookupGuest(ctx context.Context, t *testing.T, db TxBeginner, host int64, idHMAC []byte) []int64 {
	t.Helper()
	var ids []int64
	err := WithHostTx(ctx, db, host, func(ctx context.Context, tx pgx.Tx) error {
		var qErr error
		ids, qErr = guest.FindBookingIDsByIDHMAC(ctx, tx, idHMAC)
		return qErr
	})
	if err != nil {
		t.Fatalf("lookup as host %d: %v", host, err)
	}
	return ids
}

// Blind index tra khách cũ chỉ trong tenant: host A có HMAC của khách B vẫn không thấy gì.
// Ciphertext lưu BYTEA đọc lại giải mã đúng (round-trip qua Postgres thật).
func TestRLS_GuestHMACLookup_ScopedToHost(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 2)
	vault := testVault(t)

	idx, errIdx := vault.BlindIndex(guestCCCD)
	blob, errEnc := vault.Encrypt(guestCCCD)
	if errIdx != nil || errEnc != nil {
		t.Fatalf("vault: %v / %v", errIdx, errEnc)
	}

	var newID int64
	if err := WithHostTx(ctx, pool, hostB, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, insertGuestBookingSQL, blob, idx).Scan(&newID)
	}); err != nil {
		t.Fatalf("host B lưu khách: %v", err)
	}

	if got := lookupGuest(ctx, t, pool, hostA, idx); len(got) != 0 {
		t.Errorf("host A tra được khách của host B: %v", got)
	}
	if got := lookupGuest(ctx, t, pool, hostB, idx); !slices.Equal(got, []int64{newID}) {
		t.Errorf("host B lookup = %v, want [%d]", got, newID)
	}

	var stored []byte
	if err := WithHostTx(ctx, pool, hostB, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectEncByIDSQL, newID).Scan(&stored)
	}); err != nil {
		t.Fatalf("đọc id_number_enc: %v", err)
	}
	if got, err := vault.Decrypt(stored); err != nil || got != guestCCCD {
		t.Errorf("giải mã từ DB lỗi: err %v", err)
	}

	var n int
	if err := pool.QueryRow(ctx, hmacIndexExistsSQL).Scan(&n); err != nil {
		t.Fatalf("check index: %v", err)
	}
	if n != 1 {
		t.Error("thiếu index idx_bookings_host_id_number_hmac (migration 003)")
	}
}
