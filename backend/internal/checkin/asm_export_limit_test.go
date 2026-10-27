package checkin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

var exportColumns = []string{"guest_name", "id_number_enc", "guest_profile_enc", "check_in", "check_out", "room_mask", "name", "address"}

func exportRows(n int) *pgxmock.Rows {
	rows := pgxmock.NewRows(exportColumns)
	for range n {
		rows.AddRow("Khách", []byte{0x01}, []byte(nil), "05/11/2026", "06/11/2026", int64(1), "Villa X", "")
	}
	return rows
}

func expectExportQuery(mock pgxmock.PgxPoolIface, n int) {
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	// The query asks for ONE row past the cap: that extra row is how "too many" is detected.
	mock.ExpectQuery(selectCheckinsSQL).WithArgs("2026-11-01", "2026-11-30", maxExportRows+1).WillReturnRows(exportRows(n))
}

// Exactly at the cap is a complete report and is returned whole.
func TestASMExportStore_AtTheCap_ReturnsEveryRow(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	expectExportQuery(mock, maxExportRows)
	mock.ExpectCommit()
	rows, err := (&ASMExportStore{DB: mock}).CheckedIn(context.Background(), 7, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("at the cap: %v", err)
	}
	if len(rows) != maxExportRows {
		t.Fatalf("rows = %d, want %d", len(rows), maxExportRows)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// One guest past the cap: refuse the whole export rather than hand back a truncated report.
func TestASMExportStore_PastTheCap_RefusesInsteadOfTruncating(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	expectExportQuery(mock, maxExportRows+1)
	mock.ExpectRollback()
	rows, err := (&ASMExportStore{DB: mock}).CheckedIn(context.Background(), 7, "2026-11-01", "2026-11-30")
	if !errors.Is(err, ErrExportTooLarge) {
		t.Fatalf("err = %v, want ErrExportTooLarge", err)
	}
	if rows != nil {
		t.Fatalf("got %d rows alongside the error: a truncated report must never leave the store", len(rows))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

func TestASMExport_TooManyRows_413WithClearCode(t *testing.T) {
	store := &fakeExportStore{err: fmt.Errorf("export checkins: %w", ErrExportTooLarge)}
	h := newExportHandlerAtNoon(fakeVault{}, store, discardLog())
	rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("code = %d, want 413", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "too_many_rows") {
		t.Errorf("body = %s, want code too_many_rows", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "spreadsheetml") {
		t.Errorf("Content-Type = %q: no workbook may be sent", ct)
	}
}
