package report

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func withCaller(ctx context.Context, hostID int64, role tenant.Role, sub string) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(ctx, hostID), role), sub)
}

func TestHandler_StayAndPropertyFilter_200(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	defer mock.Close()

	now := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	h := NewHandler(mock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return now }

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).
		WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	cols := []string{"id", "payment_ref", "property_id", "name", "check_in", "check_out", "room_mask",
		"required_amount", "received_amount", "total_amount", "status", "payment_flag", "booking_id",
		"created_by", "created_at", "soft_expires_at", "hard_expires_at"}
	bookingID := int64(88)
	createdBy := "ctv_1"
	mock.ExpectQuery(regexp.QuoteMeta(selectDepositsByStaySQL)).
		WithArgs("2026-11-22", int64(5), pgxmock.AnyArg(), pgxmock.AnyArg(), 51).
		WillReturnRows(pgxmock.NewRows(cols).AddRow(
			int64(301), "VS7K2M9QPA", int64(5), "Villa A", "2026-11-21", "2026-11-24", int64(0b0011),
			int64(600000), int64(600000), int64(2000000), "CONFIRMED", "", &bookingID, &createdBy,
			now.Add(-time.Hour), now, now.Add(3*time.Minute),
		))
	mock.ExpectCommit()

	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(http.MethodGet, "/api/reports/deposits?stay=2026-11-22&propertyId=5", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(withCaller(req.Context(), 7, tenant.RoleHost, "host_7")))

	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []depositJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].HoldID != 301 || out.Items[0].PropertyID != 5 {
		t.Fatalf("items=%+v", out.Items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("db expectations: %v", err)
	}
}

func TestHandler_BadQueryAndAuth(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	defer mock.Close()
	mux := http.NewServeMux()
	NewHandler(mock, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)

	for _, path := range []string{
		"/api/reports/deposits?stay=2026-99-99",
		"/api/reports/deposits?from=2026-11-10&to=2026-11-01",
		"/api/reports/deposits?stay=2026-11-20&propertyId=0",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(withCaller(req.Context(), 7, tenant.RoleHost, "host_7")))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: code=%d want 400", path, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/reports/deposits?stay=2026-11-20", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req.WithContext(withCaller(req.Context(), 7, tenant.RoleCTV, "ctv_1")))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("CTV code=%d want 403", rec.Code)
	}
}
