package guest

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var sampleHMAC = bytes.Repeat([]byte{0xAB}, HMACSize)

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

func lookupAsHost(ctx context.Context, db tenant.TxBeginner, host int64, idHMAC []byte) ([]int64, error) {
	var ids []int64
	err := tenant.WithHostTx(ctx, db, host, func(ctx context.Context, tx pgx.Tx) error {
		var qErr error
		ids, qErr = FindBookingIDsByIDHMAC(ctx, tx, idHMAC)
		return qErr
	})
	return ids, err
}

// Tra khách cũ = WHERE id_number_hmac = $1 trong tx đã set tenant; không giải mã hàng loạt.
func TestFindBookingIDsByIDHMAC_Found(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectBookingIDsByHMACSQL).WithArgs(sampleHMAC).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(111)).AddRow(int64(333)))
	mock.ExpectCommit()

	ids, err := lookupAsHost(context.Background(), mock, 7, sampleHMAC)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if !slices.Equal(ids, []int64{111, 333}) {
		t.Errorf("ids = %v, want [111 333]", ids)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestFindBookingIDsByIDHMAC_NotFound_EmptyNoError(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectBookingIDsByHMACSQL).WithArgs(sampleHMAC).
		WillReturnRows(pgxmock.NewRows([]string{"id"}))
	mock.ExpectCommit()

	ids, err := lookupAsHost(context.Background(), mock, 7, sampleHMAC)
	if err != nil || len(ids) != 0 {
		t.Fatalf("muốn rỗng + nil, got %v, %v", ids, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Lỗi DB -> bọc %w, giữ lỗi gốc, tx rollback.
func TestFindBookingIDsByIDHMAC_DBError_Wrapped(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	dbErr := errors.New("canceling statement due to statement timeout")
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectBookingIDsByHMACSQL).WithArgs(sampleHMAC).WillReturnError(dbErr)
	mock.ExpectRollback()

	if _, err := lookupAsHost(context.Background(), mock, 7, sampleHMAC); !errors.Is(err, dbErr) {
		t.Fatalf("phải bọc lỗi gốc, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// HMAC sai độ dài (nil -> WHERE ... = NULL) bị chặn TRƯỚC khi chạm DB.
func TestFindBookingIDsByIDHMAC_InvalidHMAC_NoQuery(t *testing.T) {
	for _, bad := range [][]byte{nil, {}, sampleHMAC[:HMACSize-1], append(bytes.Clone(sampleHMAC), 0)} {
		if _, err := FindBookingIDsByIDHMAC(context.Background(), nil, bad); !errors.Is(err, ErrInvalidIDHMAC) {
			t.Errorf("len %d: muốn ErrInvalidIDHMAC, got %v", len(bad), err)
		}
	}
}
