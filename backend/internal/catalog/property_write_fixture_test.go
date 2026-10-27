package catalog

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

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

type cHarness struct {
	mock pgxmock.PgxPoolIface
	mux  *http.ServeMux
}

func newCHarness(t *testing.T) *cHarness {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	t.Cleanup(mock.Close)
	mux := http.NewServeMux()
	NewHandler(mock, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	return &cHarness{mock: mock, mux: mux}
}

// CallerFromContext needs host id, subject AND role: the middleware sets all three from the JWT.
func cAsHost(ctx context.Context) context.Context {
	return tenant.WithRole(tenant.WithSubject(tenant.WithHostID(ctx, 7), "host_7"), tenant.RoleHost)
}

func cAsCTV(ctx context.Context) context.Context {
	return tenant.WithRole(tenant.WithSubject(tenant.WithHostID(ctx, 7), "ctv_9"), tenant.RoleCTV)
}

func (c *cHarness) do(t *testing.T, auth func(context.Context) context.Context, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if auth != nil {
		req = req.WithContext(auth(req.Context()))
	}
	rec := httptest.NewRecorder()
	c.mux.ServeHTTP(rec, req)
	resp := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return rec.Code, resp
}

// beginAsHost: BEGIN -> SET the RLS host. Every write must do both before touching a table.
func (c *cHarness) beginAsHost() {
	c.mock.ExpectBegin()
	c.mock.ExpectExec(regexp.QuoteMeta(tenant.SetHostSQL)).WithArgs("7").
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
}

func (c *cHarness) verify(t *testing.T) {
	t.Helper()
	if err := c.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("db expectations: %v", err)
	}
}
