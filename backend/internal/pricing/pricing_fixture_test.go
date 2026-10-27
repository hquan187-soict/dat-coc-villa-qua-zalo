package pricing

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// pNow = 10:00 Vietnam time, Monday 2026-10-26 ("today" for night validation).
var pNow = time.Date(2026, 10, 26, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))

type pHarness struct {
	mock pgxmock.PgxPoolIface
	mux  *http.ServeMux
}

func newPHarness(t *testing.T) *pHarness {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	t.Cleanup(mock.Close)
	h := NewHandler(mock, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.now = func() time.Time { return pNow }
	mux := http.NewServeMux()
	h.Register(mux)
	return &pHarness{mock: mock, mux: mux}
}

// asHost/asCTV/hostNoRole build the auth context the (pending) middleware will set.
func asHost(ctx context.Context) context.Context {
	return tenant.WithRole(tenant.WithHostID(ctx, 1), tenant.RoleHost)
}

func asCTV(ctx context.Context) context.Context {
	return tenant.WithRole(tenant.WithHostID(ctx, 1), tenant.RoleCTV)
}

func hostNoRole(ctx context.Context) context.Context { return tenant.WithHostID(ctx, 1) }

func (p *pHarness) do(t *testing.T, auth func(context.Context) context.Context, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != nil {
		req = req.WithContext(auth(req.Context()))
	}
	rec := httptest.NewRecorder()
	p.mux.ServeHTTP(rec, req)
	resp := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return rec.Code, resp
}

// expectProperty: BEGIN -> RLS host 1 -> own-property probe for 101 (absent when found=false).
func (p *pHarness) expectProperty(found bool) {
	p.mock.ExpectBegin()
	p.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("1").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	rows := pgxmock.NewRows([]string{"one"})
	if found {
		rows.AddRow(int32(1))
	}
	p.mock.ExpectQuery(regexp.QuoteMeta(selectOwnPropertySQL)).WithArgs(int64(101)).WillReturnRows(rows)
}

func (p *pHarness) verify(t *testing.T) {
	t.Helper()
	if err := p.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("db expectations: %v", err)
	}
}
