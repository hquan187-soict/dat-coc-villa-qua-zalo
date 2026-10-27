package tenant_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/booking"
	"github.com/your-username/villasync-truststay/backend/internal/catalog"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/payment"
	"github.com/your-username/villasync-truststay/backend/internal/report"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

// caller is who a Week 4 request runs as (what the auth middleware would put on ctx).
type caller struct {
	host int64
	role tenant.Role
	sub  string
}

var (
	hostAOwner = caller{1, tenant.RoleHost, "host_a"}
	hostBOwner = caller{2, tenant.RoleHost, "host_b"}
	ctvA1      = caller{1, tenant.RoleCTV, "ctv_a1"}
	ctvA2      = caller{1, tenant.RoleCTV, "ctv_a2"}
)

// w4Env = payment fixture (hosts 1/2, properties 11/22, pricing, seeded hold itRef on
// property 11 room 1 for 2026-10-30..11-01) + every Week 4 read handler on one mux.
type w4Env struct {
	*itEnv
	api *http.ServeMux
}

func setupWeek4IT(t *testing.T) *w4Env {
	t.Helper()
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	seedBankAccount(t, e, 2, "970436", "222222", true)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	api := http.NewServeMux()
	payment.NewHoldCreateHandler(e.pool, e.locker, log).Register(api)
	payment.NewHoldStatusHandler(e.pool, log).Register(api)
	payment.NewHoldPaymentQRHandler(e.pool, log).Register(api)
	catalog.NewHandler(e.pool, e.locker, log).Register(api)
	members.NewHandler(e.pool, log).Register(api)
	report.NewHandler(e.pool, log).Register(api)
	return &w4Env{itEnv: e, api: api}
}

func (e *w4Env) call(t *testing.T, c caller, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithSubject(tenant.WithRole(tenant.WithHostID(req.Context(), c.host), c.role), c.sub))
	rec := httptest.NewRecorder()
	e.api.ServeHTTP(rec, req)
	resp := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s %s: decode: %v (%q)", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, resp
}

// execAs runs one statement as host (RLS on), e.g. to seed rows the API cannot create yet.
func (e *w4Env) execAs(t *testing.T, host int64, sql string, args ...any) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatalf("exec as host %d: %v", host, err)
	}
}

const selectHoldIDByRefSQL = `SELECT id FROM hold_locks WHERE payment_ref = $1`

func (e *w4Env) holdID(t *testing.T, host int64, ref string) int64 {
	t.Helper()
	var id int64
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectHoldIDByRefSQL, ref).Scan(&id)
	}); err != nil {
		t.Fatalf("hold id for ref as host %d: %v", host, err)
	}
	return id
}

// book commits a CONFIRMED booking through the real layer-2 lock.
func (e *w4Env) book(t *testing.T, host, property int64, mask uint64, in, out string) error {
	t.Helper()
	_, err := booking.CommitBooking(context.Background(), e.pool, booking.CommitParams{
		HostID: host, PropertyID: property, RoomMask: mask, GuestName: "Guest W4",
		CheckIn: in, CheckOut: out, DepositAmount: 100000,
	})
	return err
}

// vnDay returns the Vietnam calendar day offset days from today as YYYY-MM-DD.
func vnDay(offset int) string {
	return time.Now().In(time.FixedZone("ICT", 7*3600)).AddDate(0, 0, offset).Format("2006-01-02")
}

func rooms(v any) []float64 {
	arr, _ := v.([]any)
	out := make([]float64, 0, len(arr))
	for _, x := range arr {
		f, _ := x.(float64)
		out = append(out, f)
	}
	return out
}
