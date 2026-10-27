package tenant

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

const probeSQL = `SELECT 1`

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

func probe(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, probeSQL); err != nil {
		return err
	}
	return nil
}

// Thứ tự bắt buộc: Begin -> set_config(host) -> query nghiệp vụ -> Commit.
func TestWithHostTx_Order_BeginSetQueryCommit(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(SetHostSQL).WithArgs("42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(probeSQL).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectCommit()

	if err := WithHostTx(context.Background(), mock, 42, probe); err != nil {
		t.Fatalf("muốn nil, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// fn lỗi -> Rollback, KHÔNG Commit, trả nguyên lỗi gốc.
func TestWithHostTx_FnError_Rollback(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	fnErr := errors.New("business failed")
	mock.ExpectBegin()
	mock.ExpectExec(SetHostSQL).WithArgs("42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectRollback()

	err := WithHostTx(context.Background(), mock, 42, func(context.Context, pgx.Tx) error { return fnErr })
	if !errors.Is(err, fnErr) {
		t.Fatalf("phải giữ lỗi gốc, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// set_config lỗi -> fn KHÔNG được chạy (không query khi chưa có tenant) -> Rollback.
func TestWithHostTx_SetTenantError_FnNotCalled(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	dbErr := errors.New("conn reset")
	mock.ExpectBegin()
	mock.ExpectExec(SetHostSQL).WithArgs("42").WillReturnError(dbErr)
	mock.ExpectRollback()

	called := false
	err := WithHostTx(context.Background(), mock, 42, func(context.Context, pgx.Tx) error {
		called = true
		return nil
	})
	if !errors.Is(err, dbErr) {
		t.Fatalf("phải bọc lỗi set tenant, got %v", err)
	}
	if called {
		t.Error("fn không được chạy khi set tenant lỗi")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// hostID <= 0 -> từ chối trước Begin (không mở tx, không chạm DB).
func TestWithHostTx_InvalidHost_NoBegin(t *testing.T) {
	for _, id := range []int64{0, -1} {
		mock := newMockDB(t)
		err := WithHostTx(context.Background(), mock, id, probe)
		if !errors.Is(err, ErrInvalidHostID) {
			t.Errorf("host %d: muốn ErrInvalidHostID, got %v", id, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("host %d: không được gọi DB: %v", id, err)
		}
		mock.Close()
	}
}

// Commit lỗi -> Rollback dọn tx, lỗi commit được bọc.
func TestWithHostTx_CommitError_Rollback(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	commitErr := errors.New("serialization failure")
	mock.ExpectBegin()
	mock.ExpectExec(SetHostSQL).WithArgs("42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(probeSQL).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectCommit().WillReturnError(commitErr)
	mock.ExpectRollback()

	err := WithHostTx(context.Background(), mock, 42, probe)
	if !errors.Is(err, commitErr) {
		t.Fatalf("phải bọc lỗi commit, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Panic trong fn -> vẫn Rollback (không rò tx mở về pool), panic được ném tiếp.
func TestWithHostTx_Panic_RollbackAndRepanic(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(SetHostSQL).WithArgs("42").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectRollback()

	defer func() {
		if r := recover(); r == nil {
			t.Error("panic phải được ném tiếp")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("expectations: %v", err)
		}
	}()
	err := WithHostTx(context.Background(), mock, 42, func(context.Context, pgx.Tx) error { panic("boom") })
	t.Errorf("không được tới đây, err=%v", err)
}
