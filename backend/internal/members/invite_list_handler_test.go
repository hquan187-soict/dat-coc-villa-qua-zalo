package members

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func inviteLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func hostContext(hostID int64, role tenant.Role) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(context.Background(), hostID), role), "host_1")
}

func newInviteMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	m, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	return m
}

func serveInvite(h *InviteListHandler, ctx context.Context, method, target string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	h.Register(mux)
	req := httptest.NewRequest(method, target, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const fakeHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestInviteList_Pending(t *testing.T) {
	mock := newInviteMock(t)
	defer mock.Close()
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(selectPendingInvitesSQL).WithArgs(maxListInvites).
		WillReturnRows(pgxmock.NewRows([]string{"encode", "created_by", "created_at", "expires_at"}).
			AddRow(fakeHash, "host_1", now, now.Add(48*time.Hour)))
	mock.ExpectCommit()

	rec := serveInvite(NewInviteListHandler(mock, inviteLog()), hostContext(7, tenant.RoleHost), http.MethodGet, "/api/invites")
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d want 200", rec.Code)
	}
	var body struct {
		Invites []PendingInvite `json:"invites"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Invites) != 1 || body.Invites[0].ID != fakeHash || body.Invites[0].CreatedBy != "host_1" {
		t.Fatalf("unexpected invites: %+v", body.Invites)
	}
	// The raw code must never leak: only the hash id is present.
	if strings.Contains(rec.Body.String(), `"code"`) {
		t.Fatalf("raw code leaked: %s", rec.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet: %v", err)
	}
}

func TestInviteList_NonHost_Forbidden(t *testing.T) {
	mock := newInviteMock(t)
	defer mock.Close()
	rec := serveInvite(NewInviteListHandler(mock, inviteLog()), hostContext(7, tenant.RoleCTV), http.MethodGet, "/api/invites")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code=%d want 403", rec.Code)
	}
}

func TestInviteCancel_Success(t *testing.T) {
	mock := newInviteMock(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(cancelInviteSQL).WithArgs(fakeHash).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectCommit()

	rec := serveInvite(NewInviteListHandler(mock, inviteLog()), hostContext(7, tenant.RoleHost), http.MethodDelete, "/api/invites/"+fakeHash)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("code=%d want 204", rec.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet: %v", err)
	}
}

func TestInviteCancel_NotFound(t *testing.T) {
	mock := newInviteMock(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(tenant.SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(cancelInviteSQL).WithArgs(fakeHash).WillReturnResult(pgxmock.NewResult("DELETE", 0))
	mock.ExpectCommit()

	rec := serveInvite(NewInviteListHandler(mock, inviteLog()), hostContext(7, tenant.RoleHost), http.MethodDelete, "/api/invites/"+fakeHash)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code=%d want 404", rec.Code)
	}
}

func TestInviteCancel_BadID(t *testing.T) {
	mock := newInviteMock(t)
	defer mock.Close()
	rec := serveInvite(NewInviteListHandler(mock, inviteLog()), hostContext(7, tenant.RoleHost), http.MethodDelete, "/api/invites/not-a-hash")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code=%d want 400", rec.Code)
	}
}
