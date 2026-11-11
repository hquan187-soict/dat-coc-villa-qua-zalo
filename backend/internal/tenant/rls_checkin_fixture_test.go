package tenant_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/checkin"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// checkinIT = payment fixture (hosts 1/2, properties 11/22) + real checkin + arrivals handlers.
type checkinIT struct {
	*itEnv
	api   *http.ServeMux
	vault *cccdvault.Vault
	logs  *bytes.Buffer
}

const insertConfirmedBookingSQL = `INSERT INTO bookings (id, property_id, host_id, guest_name, check_in, check_out, room_mask, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'CONFIRMED')`

func setupCheckinIT(t *testing.T) *checkinIT {
	t.Helper()
	e := setupPaymentIT(t)
	enc, mac := make([]byte, cccdvault.KeySize), make([]byte, cccdvault.KeySize)
	if _, err := rand.Read(enc); err != nil {
		t.Fatalf("rand: %v", err)
	}
	if _, err := rand.Read(mac); err != nil {
		t.Fatalf("rand: %v", err)
	}
	vault, err := cccdvault.NewVault(enc, mac)
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	api := http.NewServeMux()
	checkin.NewHandler(vault, &checkin.PGStore{DB: e.pool}, log).Register(api)
	checkin.NewArrivalsHandler(&checkin.ArrivalStore{DB: e.pool}, log).Register(api)
	return &checkinIT{itEnv: e, api: api, vault: vault, logs: logs}
}

func (e *checkinIT) seedBooking(t *testing.T, host, id, property int64, guest string, checkInOffset, checkOutOffset int) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertConfirmedBookingSQL, id, property, host, guest, vnDay(checkInOffset), vnDay(checkOutOffset), 1)
		return err
	}); err != nil {
		t.Fatalf("seed booking %d: %v", id, err)
	}
}

func (e *checkinIT) call(t *testing.T, c caller, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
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

func (e *checkinIT) checkinState(t *testing.T, host, id int64) (checkedIn bool, by string) {
	t.Helper()
	if err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT checked_in_at IS NOT NULL, COALESCE(checked_in_by, '') FROM bookings WHERE id = $1`, id).Scan(&checkedIn, &by)
	}); err != nil {
		t.Fatalf("checkin state %d: %v", id, err)
	}
	return checkedIn, by
}
