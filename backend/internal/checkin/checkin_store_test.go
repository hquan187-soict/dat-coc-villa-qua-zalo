package checkin

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

// sampleIdentity now carries the acting user; a Host may overwrite.
var sampleIdentity = GuestIdentity{
	FullName:       "Nguyen Van A",
	IDNumberEnc:    []byte{0x01, 0x02},
	IDNumberHMAC:   []byte{0x03, 0x04},
	CheckedInBy:    "host_1",
	AllowOverwrite: true,
}

// expectWindowProbe matches the SELECT ... FOR UPDATE that reads the check-in window + state.
func expectWindowProbe(mock pgxmock.PgxPoolIface, inWindow, already bool) {
	mock.ExpectQuery(selectBookingForCheckinSQL).WithArgs(int64(555)).
		WillReturnRows(pgxmock.NewRows([]string{"in_window", "already"}).AddRow(inWindow, already))
}

func expectUpdate(mock pgxmock.PgxPoolIface) *pgxmock.ExpectedExec {
	return mock.ExpectExec(updateGuestIdentitySQL).
		WithArgs("Nguyen Van A", []byte{0x01, 0x02}, []byte{0x03, 0x04}, []byte(nil), "host_1", int64(555))
}

// Ghi qua tenant.WithHostTx: Begin -> set host -> SELECT FOR UPDATE -> UPDATE -> Commit.
func TestPGStore_Save_Success(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectWindowProbe(mock, true, false)
	expectUpdate(mock).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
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
	mock.ExpectQuery(selectBookingForCheckinSQL).WithArgs(int64(555)).WillReturnError(pgx.ErrNoRows)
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
	expectWindowProbe(mock, true, false)
	expectUpdate(mock).WillReturnError(dbErr)
	mock.ExpectRollback()
	err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity)
	if !errors.Is(err, dbErr) {
		t.Fatalf("phải bọc lỗi gốc, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Ngoài cửa sổ check-in -> ErrCheckinNotAllowed, không UPDATE.
func TestPGStore_Save_OutsideWindow(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectWindowProbe(mock, false, false)
	mock.ExpectRollback()
	err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity)
	if !errors.Is(err, ErrCheckinNotAllowed) {
		t.Fatalf("muốn ErrCheckinNotAllowed, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Đã check-in, CTV (AllowOverwrite=false) -> ErrAlreadyCheckedIn, không UPDATE.
func TestPGStore_Save_AlreadyCheckedIn_CTV(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	id := sampleIdentity
	id.AllowOverwrite = false
	id.CheckedInBy = "ctv_1"
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectWindowProbe(mock, true, true)
	mock.ExpectRollback()
	err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, id)
	if !errors.Is(err, ErrAlreadyCheckedIn) {
		t.Fatalf("muốn ErrAlreadyCheckedIn, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Đã check-in, Host (AllowOverwrite=true) -> ghi đè, UPDATE với checked_in_by host.
func TestPGStore_Save_Overwrite_Host(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	expectWindowProbe(mock, true, true)
	expectUpdate(mock).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	if err := (&PGStore{DB: mock}).SaveGuestIdentity(context.Background(), 7, 555, sampleIdentity); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}
