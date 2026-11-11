package tenant_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// inviteIT = RLS fixture (hosts 1/2) + invite/revoke/list handlers on one mux, app role pool.
type inviteIT struct {
	pool  *pgxpool.Pool
	store *members.InviteStore
	api   *http.ServeMux
	logs  *bytes.Buffer
}

func setupInviteIT(t *testing.T) *inviteIT {
	t.Helper()
	pool := tenant.SetupRLSForTest(t).AppPool(t, 8)
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	e := &inviteIT{pool: pool, store: members.NewInviteStore(pool, rand.Reader), api: http.NewServeMux(), logs: logs}
	members.NewInviteHandler(e.store, log).Register(e.api)
	members.NewRevokeHandler(pool, log).Register(e.api)
	members.NewHandler(pool, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(e.api)
	return e
}

func (e *inviteIT) call(t *testing.T, c caller, method, path string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req = req.WithContext(tenant.WithSubject(tenant.WithRole(tenant.WithHostID(req.Context(), c.host), c.role), c.sub))
	rec := httptest.NewRecorder()
	e.api.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// newCode creates an invite as Host A's owner through the API and returns the shown code.
func (e *inviteIT) newCode(t *testing.T, c caller) string {
	t.Helper()
	code, out := e.call(t, c, http.MethodPost, "/api/ctv-invites")
	s, _ := out["code"].(string)
	if code != http.StatusCreated || s == "" {
		t.Fatalf("create invite = %d %v", code, out)
	}
	return s
}

func (e *inviteIT) exec(t *testing.T, host int64, sql string, args ...any) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatalf("exec as host %d: %v", host, err)
	}
}

func (e *inviteIT) countAs(t *testing.T, host int64, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, sql, args...).Scan(&n)
	}); err != nil {
		t.Fatalf("count as host %d: %v", host, err)
	}
	return n
}
