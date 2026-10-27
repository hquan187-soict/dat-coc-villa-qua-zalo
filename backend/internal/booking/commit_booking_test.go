package booking

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

func sampleParams() CommitParams {
	return CommitParams{
		HostID:        7,
		PropertyID:    101,
		RoomMask:      0b0011,
		GuestName:     "Nguyen Van A",
		CheckIn:       "2026-10-30",
		CheckOut:      "2026-11-01",
		DepositAmount: 500000,
	}
}

// Happy path: FOR UPDATE serialize -> overlapping bookings for the nights -> INSERT CONFIRMED -> COMMIT.
func TestCommitBooking_Success(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()
	p := sampleParams()

	mock.ExpectBegin()
	mock.ExpectExec(setHostSQL).WithArgs("7").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectForUpdateSQL).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"allowed_mask"}).AddRow(int64(0b1111_1111)))
	mock.ExpectQuery(SelectBookedOverlapSQL).WithArgs(int64(101), "2026-10-30", "2026-11-01").
		WillReturnRows(pgxmock.NewRows([]string{"booked"}).AddRow(int64(0b0000_0000)))
	mock.ExpectQuery(insertBookingSQL).
		WithArgs(int64(101), int64(7), "Nguyen Van A", []byte(nil), []byte(nil),
			"2026-10-30", "2026-11-01", int64(0b0011), int64(500000)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(555)))
	mock.ExpectCommit()

	id, err := CommitBooking(ctx, mock, p)
	if err != nil {
		t.Fatalf("commit phải thành công, got %v", err)
	}
	if id != 555 {
		t.Errorf("booking id = %d, want 555", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Phòng đã bị chiếm trong các đêm yêu cầu -> ErrRoomUnavailable -> ROLLBACK, không INSERT.
func TestCommitBooking_RoomTaken_Rollback(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()
	p := sampleParams()

	mock.ExpectBegin()
	mock.ExpectExec(setHostSQL).WithArgs("7").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectForUpdateSQL).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"allowed_mask"}).AddRow(int64(0b1111_1111)))
	mock.ExpectQuery(SelectBookedOverlapSQL).WithArgs(int64(101), "2026-10-30", "2026-11-01").
		WillReturnRows(pgxmock.NewRows([]string{"booked"}).AddRow(int64(0b0000_0001))) // bit 0 đã chiếm, request có bit 0
	mock.ExpectRollback()

	_, err := CommitBooking(ctx, mock, p)
	if !errors.Is(err, ErrRoomUnavailable) {
		t.Fatalf("muốn ErrRoomUnavailable, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Lỗi khi SELECT FOR UPDATE -> ROLLBACK + bọc lỗi gốc, không nuốt.
func TestCommitBooking_SelectError_Rollback(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()
	p := sampleParams()

	dbErr := errors.New("deadlock detected")
	mock.ExpectBegin()
	mock.ExpectExec(setHostSQL).WithArgs("7").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectForUpdateSQL).WithArgs(int64(101)).WillReturnError(dbErr)
	mock.ExpectRollback()

	_, err := CommitBooking(ctx, mock, p)
	if err == nil || errors.Is(err, ErrRoomUnavailable) {
		t.Fatalf("lỗi DB phải trả lỗi thật, got %v", err)
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("phải bọc lỗi gốc, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}
