package tenant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

// Begin -> set host 0 + user -> query -> Commit; host 0 matches no tenant row.
func TestWithUserTx_Order_BeginSetQueryCommit(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(SetUserSQL).WithArgs("5550001").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(probeSQL).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectCommit()
	if err := WithUserTx(context.Background(), mock, "5550001", probe); err != nil {
		t.Fatalf("WithUserTx: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWithUserTx_FnError_Rollback(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	boom := errors.New("boom")
	mock.ExpectBegin()
	mock.ExpectExec(SetUserSQL).WithArgs("u1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectRollback()
	err := WithUserTx(context.Background(), mock, "u1", func(context.Context, pgx.Tx) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWithUserTx_InvalidUser_NoBegin(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	for _, id := range []string{"", "a b", strings.Repeat("9", 65), "x'; --"} {
		if err := WithUserTx(context.Background(), mock, id, probe); !errors.Is(err, ErrInvalidUserID) {
			t.Errorf("%q: err = %v", id, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
