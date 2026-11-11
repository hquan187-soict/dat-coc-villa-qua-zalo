package tenant

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	selectBookingIDsSQL   = `SELECT id FROM bookings ORDER BY id`
	selectBookingByIDSQL  = `SELECT id FROM bookings WHERE id = $1`
	selectPropertyIDsSQL  = `SELECT id FROM properties ORDER BY id`
	currentHostSettingSQL = `SELECT COALESCE(current_setting('app.current_host_id', true), '')`
	insertForeignBookSQL  = `INSERT INTO bookings (property_id, host_id, guest_name, check_in, check_out, room_mask) VALUES (22, 2, 'Spoof', '2026-12-01', '2026-12-02', 2)`
	rlsViolationSQLState  = "42501"
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func collectIDs(ctx context.Context, q querier, sql string) ([]int64, error) {
	rows, err := q.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func idsAsHost(ctx context.Context, t *testing.T, db TxBeginner, host int64, sql string) []int64 {
	t.Helper()
	var ids []int64
	err := WithHostTx(ctx, db, host, func(ctx context.Context, tx pgx.Tx) error {
		var qErr error
		ids, qErr = collectIDs(ctx, tx, sql)
		return qErr
	})
	if err != nil {
		t.Fatalf("query as host %d: %v", host, err)
	}
	return ids
}

func testCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// Host A chỉ thấy booking/property của A; tra thẳng id booking của B -> không có dòng.
func TestRLS_HostACannotReadHostB(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 4)

	if got := idsAsHost(ctx, t, pool, hostA, selectBookingIDsSQL); !slices.Equal(got, []int64{bookingA}) {
		t.Errorf("host A bookings = %v, want [%d]", got, bookingA)
	}
	if got := idsAsHost(ctx, t, pool, hostB, selectBookingIDsSQL); !slices.Equal(got, []int64{bookingB}) {
		t.Errorf("host B bookings = %v, want [%d]", got, bookingB)
	}
	if got := idsAsHost(ctx, t, pool, hostA, selectPropertyIDsSQL); !slices.Equal(got, []int64{11}) {
		t.Errorf("host A properties = %v, want [11]", got)
	}

	err := WithHostTx(ctx, pool, hostA, func(ctx context.Context, tx pgx.Tx) error {
		var id int64
		return tx.QueryRow(ctx, selectBookingByIDSQL, bookingB).Scan(&id)
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("host A đọc booking B: muốn ErrNoRows, got %v", err)
	}
}

// Host A không được ghi booking mang host_id của B (USING đóng vai WITH CHECK).
func TestRLS_HostACannotInsertForHostB(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 2)

	err := WithHostTx(ctx, pool, hostA, func(ctx context.Context, tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, insertForeignBookSQL)
		return execErr
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != rlsViolationSQLState {
		t.Fatalf("muốn lỗi RLS %s, got %v", rlsViolationSQLState, err)
	}
	if got := idsAsHost(ctx, t, pool, hostB, selectBookingIDsSQL); !slices.Equal(got, []int64{bookingB}) {
		t.Errorf("booking B bị chèn thêm: %v", got)
	}
}

// Query không qua WithHostTx (chưa set tenant) -> fail-closed: lỗi hoặc 0 dòng, KHÔNG lộ dữ liệu.
func TestRLS_NoTenant_FailsClosed(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 2)

	if ids, err := collectIDs(ctx, pool, selectBookingIDsSQL); err == nil && len(ids) > 0 {
		t.Fatalf("chưa set tenant mà đọc được bookings %v", ids)
	}
}

// Pool 1 connection: sau tx của host A, cùng connection KHÔNG còn host_id (SET LOCAL không rò).
func TestRLS_PooledConn_NoTenantLeak(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleAppSQL, 1)

	if got := idsAsHost(ctx, t, pool, hostA, selectBookingIDsSQL); len(got) != 1 {
		t.Fatalf("warm-up host A: %v", got)
	}
	var leaked string
	if err := pool.QueryRow(ctx, currentHostSettingSQL).Scan(&leaked); err != nil {
		t.Fatalf("read setting: %v", err)
	}
	if leaked != "" {
		t.Errorf("host_id rò qua pool: %q", leaked)
	}
	if ids, err := collectIDs(ctx, pool, selectBookingIDsSQL); err == nil && len(ids) > 0 {
		t.Errorf("connection tái dùng vẫn đọc được bookings %v", ids)
	}
}

// Superuser BỎ QUA RLS kể cả FORCE -> đây là lý do api PHẢI chạy role NOSUPERUSER+NOBYPASSRLS.
// Guard hồi quy: nếu ai đó trỏ api về role superuser, cô lập tenant biến mất như test này mô tả.
func TestRLS_Superuser_BypassesRLS(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, resetRoleSQL, 2) // giữ nguyên role đăng nhập TEST_DATABASE_URL = superuser

	got := idsAsHost(ctx, t, pool, hostA, selectBookingIDsSQL)
	if !slices.Equal(got, []int64{bookingA, bookingB}) {
		t.Errorf("superuser as host A = %v, want cả hai %v (RLS bị bỏ qua)", got, []int64{bookingA, bookingB})
	}
}

// App chạy bằng role SỞ HỮU bảng vẫn bị RLS lọc (cần FORCE ROW LEVEL SECURITY).
func TestRLS_TableOwner_StillIsolated(t *testing.T) {
	env := setupRLS(t)
	ctx := testCtx(t)
	pool := env.pool(t, setRoleOwnerSQL, 2)

	if got := idsAsHost(ctx, t, pool, hostA, selectBookingIDsSQL); !slices.Equal(got, []int64{bookingA}) {
		t.Errorf("owner as host A thấy bookings %v, want [%d]", got, bookingA)
	}
	if got := idsAsHost(ctx, t, pool, hostA, selectPropertyIDsSQL); !slices.Equal(got, []int64{11}) {
		t.Errorf("owner as host A thấy properties %v, want [11]", got)
	}
}
