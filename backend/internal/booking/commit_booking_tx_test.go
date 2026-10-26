package booking

import (
	"context"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

// CommitBookingTx runs inside a caller-owned txn: no BEGIN/set_config/COMMIT of its own,
// so a webhook can dedupe + update the hold + insert the booking atomically.
func TestCommitBookingTx_UsesCallerTxn(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()
	p := sampleParams()

	mock.ExpectBegin()
	mock.ExpectQuery(selectForUpdateSQL).WithArgs(int64(101)).
		WillReturnRows(pgxmock.NewRows([]string{"allowed_mask", "occupied_mask"}).
			AddRow(int64(0b1111), int64(0b0100)))
	mock.ExpectExec(updateOccupiedSQL).WithArgs(int64(0b0111), int64(101)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectQuery(insertBookingSQL).
		WithArgs(int64(101), int64(7), "Nguyen Van A", []byte(nil), []byte(nil),
			"2026-10-30", "2026-11-01", int64(0b0011), int64(500000)).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(556)))

	tx, err := mock.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	id, err := CommitBookingTx(ctx, tx, p)
	if err != nil || id != 556 {
		t.Fatalf("CommitBookingTx = %d, %v; want 556, nil", id, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}
