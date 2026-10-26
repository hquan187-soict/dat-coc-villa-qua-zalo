package checkin

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

var sampleIdentity = GuestIdentity{
	FullName:     "Nguyen Van A",
	IDNumberEnc:  []byte{0x01, 0x02},
	IDNumberHMAC: []byte{0x03, 0x04},
}

// Ghi qua tenant.WithHostTx: Begin -> set host -> UPDATE (RLS lọc) -> Commit.
func TestPGStore_Save_Success(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(updateGuestIdentitySQL).
		WithArgs("Nguyen Van A", []byte{0x01, 0x02}, []byte{0x03, 0x04}, int64(555)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	if err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Booking không tồn tại HOẶC thuộc host khác (RLS ẩn) -> 0 dòng -> ErrBookingNotFound + Rollback.
func TestPGStore_Save_NotFoundOrOtherHost(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(updateGuestIdentitySQL).
		WithArgs("Nguyen Van A", []byte{0x01, 0x02}, []byte{0x03, 0x04}, int64(555)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	mock.ExpectRollback()

	err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity)
	if !errors.Is(err, ErrBookingNotFound) {
		t.Fatalf("muốn ErrBookingNotFound, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestPGStore_Save_DBError_Wrapped(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()

	dbErr := errors.New("connection reset by peer")
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(updateGuestIdentitySQL).
		WithArgs("Nguyen Van A", []byte{0x01, 0x02}, []byte{0x03, 0x04}, int64(555)).
		WillReturnError(dbErr)
	mock.ExpectRollback()

	err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity)
	if !errors.Is(err, dbErr) {
		t.Fatalf("phải bọc lỗi gốc, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}
