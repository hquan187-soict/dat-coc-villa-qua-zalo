package payment

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func cancelCtx(hostID int64, role tenant.Role, sub string) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(context.Background(), hostID), role), sub)
}

func TestHoldCancelHandler_Flows(t *testing.T) {
	cols := []string{"property_id", "room_mask", "check_in", "check_out", "status", "received_amount", "idempotency_key", "created_by"}

	t.Run("CTV cancels own unpaid hold -> 204 and Redis lock released", func(t *testing.T) {
		mr := miniredis.RunT(t)
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		locker := holdlock.NewDualTTLLocker(rdb, "test")
		if err := locker.Acquire(context.Background(), 11, 0b10, []string{"20261110"}, "idem-c1"); err != nil {
			t.Fatalf("acquire: %v", err)
		}
		mock := newMockDB(t)
		defer mock.Close()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
		mock.ExpectQuery(regexp.QuoteMeta(selectHoldForCancelSQL)).WithArgs(int64(55)).
			WillReturnRows(pgxmock.NewRows(cols).AddRow(int64(11), int64(0b10), "2026-11-10", "2026-11-11", "ACTIVE", int64(0), "idem-c1", "ctv_1"))
		mock.ExpectExec(regexp.QuoteMeta(cancelHoldSQL)).WithArgs(int64(55)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectCommit()

		mux := http.NewServeMux()
		NewHoldCancelHandler(mock, locker, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
		req := httptest.NewRequest(http.MethodDelete, "/api/holds/55", nil).WithContext(cancelCtx(1, tenant.RoleCTV, "ctv_1"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("code=%d want 204 (%s)", rec.Code, rec.Body.String())
		}
		if active, err := locker.IsActive(context.Background(), 11, "20261110", 0b10); err != nil || active {
			t.Fatalf("redis active=%v err=%v; want false", active, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet: %v", err)
		}
	})

	t.Run("CTV cannot cancel another CTV's hold -> 404", func(t *testing.T) {
		mock := newMockDB(t)
		defer mock.Close()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
		mock.ExpectQuery(regexp.QuoteMeta(selectHoldForCancelSQL)).WithArgs(int64(55)).
			WillReturnRows(pgxmock.NewRows(cols).AddRow(int64(11), int64(0b10), "2026-11-10", "2026-11-11", "ACTIVE", int64(0), "idem-c1", "ctv_other"))
		mock.ExpectRollback()

		mux := http.NewServeMux()
		NewHoldCancelHandler(mock, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
		req := httptest.NewRequest(http.MethodDelete, "/api/holds/55", nil).WithContext(cancelCtx(1, tenant.RoleCTV, "ctv_1"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("code=%d want 404", rec.Code)
		}
	})

	t.Run("partially paid hold -> 409 hold_not_cancellable", func(t *testing.T) {
		mock := newMockDB(t)
		defer mock.Close()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
		mock.ExpectQuery(regexp.QuoteMeta(selectHoldForCancelSQL)).WithArgs(int64(55)).
			WillReturnRows(pgxmock.NewRows(cols).AddRow(int64(11), int64(0b10), "2026-11-10", "2026-11-11", "ACTIVE", int64(200000), "idem-c1", "ctv_1"))
		mock.ExpectRollback()

		mux := http.NewServeMux()
		NewHoldCancelHandler(mock, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
		req := httptest.NewRequest(http.MethodDelete, "/api/holds/55", nil).WithContext(cancelCtx(1, tenant.RoleHost, "host_1"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("code=%d want 409", rec.Code)
		}
	})

	t.Run("missing hold -> 404", func(t *testing.T) {
		mock := newMockDB(t)
		defer mock.Close()
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
		mock.ExpectQuery(regexp.QuoteMeta(selectHoldForCancelSQL)).WithArgs(int64(99)).WillReturnError(pgx.ErrNoRows)
		mock.ExpectRollback()

		mux := http.NewServeMux()
		NewHoldCancelHandler(mock, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
		req := httptest.NewRequest(http.MethodDelete, "/api/holds/99", nil).WithContext(cancelCtx(1, tenant.RoleHost, "host_1"))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("code=%d want 404", rec.Code)
		}
	})
}
