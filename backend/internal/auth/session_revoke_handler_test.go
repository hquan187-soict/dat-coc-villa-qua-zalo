package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// hostCtx builds the context Require would set for a caller.
func hostCtx(hostID int64, sub string, role tenant.Role) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(context.Background(), hostID), role), sub)
}

func serveRevoke(t *testing.T, h *SessionRevokeHandler, ctx context.Context, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/revoke", strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// expectMemberLookup models WithHostTx: BEGIN -> set_config -> SELECT -> COMMIT. A pg.ErrNoRows
// lookup is "not a member" (fn returns nil), so the tx still commits.
func expectMemberLookup(mock pgxmock.PgxPoolIface, host, userID string, rows *pgxmock.Rows, lookupErr error) {
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs(host).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	q := mock.ExpectQuery(regexp.QuoteMeta(isMemberSQL)).WithArgs(userID)
	if lookupErr != nil {
		q.WillReturnError(lookupErr)
	} else {
		q.WillReturnRows(rows)
	}
	mock.ExpectCommit()
}

// A host revoking one of its members denylists the sub for the full 15' window, 204.
func TestSessionRevoke_Member_DeniesAndNoContent(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	defer mock.Close()
	deny := newDenyFake()
	h := NewSessionRevokeHandler(mock, deny, testLog())
	expectMemberLookup(mock, "7", "7770001", pgxmock.NewRows([]string{"?column?"}).AddRow(1), nil)

	rec := serveRevoke(t, h, hostCtx(7, "host_1", tenant.RoleHost), `{"userId":"7770001"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("code=%d want 204", rec.Code)
	}
	if ttl, ok := deny.ttl(7, "7770001"); !ok || ttl != MaxTokenLifetime {
		t.Fatalf("deny ttl=%v ok=%v want %v", ttl, ok, MaxTokenLifetime)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet: %v", err)
	}
}

// A userId that is not a member of the caller's host -> 404, nothing denylisted (no cross-tenant kill).
func TestSessionRevoke_NonMember_NotFound(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	defer mock.Close()
	deny := newDenyFake()
	h := NewSessionRevokeHandler(mock, deny, testLog())
	expectMemberLookup(mock, "7", "9990001", nil, pgx.ErrNoRows)

	rec := serveRevoke(t, h, hostCtx(7, "host_1", tenant.RoleHost), `{"userId":"9990001"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code=%d want 404", rec.Code)
	}
	if _, ok := deny.ttl(7, "9990001"); ok {
		t.Fatal("non-member must not be denylisted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet: %v", err)
	}
}

// A CTV cannot revoke sessions: 403 before any DB work.
func TestSessionRevoke_NonHost_Forbidden(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	defer mock.Close()
	h := NewSessionRevokeHandler(mock, newDenyFake(), testLog())
	rec := serveRevoke(t, h, hostCtx(7, "ctv_1", tenant.RoleCTV), `{"userId":"7770001"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code=%d want 403", rec.Code)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet: %v", err)
	}
}

// Missing caller context (no host/subject) -> 401.
func TestSessionRevoke_NoCaller_Unauthorized(t *testing.T) {
	mock, _ := pgxmock.NewPool()
	defer mock.Close()
	h := NewSessionRevokeHandler(mock, newDenyFake(), testLog())
	rec := serveRevoke(t, h, context.Background(), `{"userId":"7770001"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d want 401", rec.Code)
	}
}

// A malformed userId is rejected 400 before any DB work.
func TestSessionRevoke_BadUserID_BadRequest(t *testing.T) {
	mock, _ := pgxmock.NewPool()
	defer mock.Close()
	h := NewSessionRevokeHandler(mock, newDenyFake(), testLog())
	for _, body := range []string{`{"userId":"bad id!"}`, `{"userId":""}`, `not json`} {
		rec := serveRevoke(t, h, hostCtx(7, "host_1", tenant.RoleHost), body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body=%q code=%d want 400", body, rec.Code)
		}
	}
}

// A denylist write failure after a confirmed member -> 500 (the revoke did not take effect).
func TestSessionRevoke_DenyError_Internal(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("mock: %v", err)
	}
	defer mock.Close()
	deny := newDenyFake()
	deny.setErr = errBoom
	h := NewSessionRevokeHandler(mock, deny, testLog())
	expectMemberLookup(mock, "7", "7770001", pgxmock.NewRows([]string{"?column?"}).AddRow(1), nil)

	rec := serveRevoke(t, h, hostCtx(7, "host_1", tenant.RoleHost), `{"userId":"7770001"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d want 500", rec.Code)
	}
}
