package tenant_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	countHoldsSQL        = `SELECT count(*) FROM hold_locks`
	countRoom2BookingSQL = `SELECT count(*) FROM bookings WHERE property_id = 11 AND room_mask = 4`
)

// holdDates: 2 nights starting 30 days from now (always in the future, Vietnam calendar).
func holdDates() (checkIn, checkOut, firstNight string) {
	d := time.Now().In(time.FixedZone("ICT", 7*3600)).AddDate(0, 0, 30)
	return d.Format("2006-01-02"), d.AddDate(0, 0, 2).Format("2006-01-02"), d.Format("20060102")
}

func createHold(t *testing.T, e *itEnv, host, property int64) (int, map[string]any) {
	t.Helper()
	in, out, _ := holdDates()
	body := fmt.Sprintf(`{"propertyId":%d,"rooms":[2],"checkIn":"%s","checkOut":"%s","guestName":"Guest New"}`, property, in, out)
	mux := http.NewServeMux()
	payment.NewHoldCreateHandler(e.pool, e.locker, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/holds", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithHostID(req.Context(), host))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	return rec.Code, resp
}

func countAs(t *testing.T, e *itEnv, host int64, sql string) int64 {
	t.Helper()
	var n int64
	err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, sql).Scan(&n)
	})
	if err != nil {
		t.Fatalf("count as host %d: %v", host, err)
	}
	return n
}

func signedDeposit(t *testing.T, key, ref, bankRef string, amount int64) []byte {
	t.Helper()
	data := fmt.Sprintf(`{"orderCode":8,"amount":%d,"description":"CK %s","accountNumber":"111111","reference":"%s","transactionDateTime":"%s","code":"00","desc":"ok"}`,
		amount, ref, bankRef, time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02 15:04:05"))
	sig, err := payment.PayOSSignature([]byte(key), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return []byte(`{"code":"00","data":` + data + `,"signature":"` + sig + `"}`)
}

// Create hold -> pay the returned ref through the signed webhook -> exactly one booking.
func TestHoldCreate_EndToEndWithWebhook(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)

	code, resp := createHold(t, e, 1, 11)
	ref, _ := resp["paymentRef"].(string)
	if code != http.StatusCreated || ref == "" || resp["amount"] != float64(400000) {
		t.Fatalf("create: %d %v", code, resp)
	}
	if qr, _ := resp["qr"].(string); qrAccountNo(t, qr) != "111111" {
		t.Fatal("qr not on host A's verified account")
	}
	_, _, night := holdDates()
	if active, err := e.locker.IsActive(context.Background(), 11, night, 4); err != nil || !active {
		t.Fatalf("redis hold active=%v err=%v; want held", active, err)
	}

	if code, status := e.post(t, itTokenA, signedDeposit(t, itKeyA, ref, "FT-NEW-1", 400000)); code != http.StatusOK || status != payment.StatusConfirmed {
		t.Fatalf("webhook: %d %q, want 200 %s", code, status, payment.StatusConfirmed)
	}
	if n := countAs(t, e, 1, countRoom2BookingSQL); n != 1 {
		t.Fatalf("bookings for room 2 = %d, want 1", n)
	}
	if active, err := e.locker.IsActive(context.Background(), 11, night, 4); err != nil || active {
		t.Fatalf("redis hold active=%v err=%v; want released", active, err)
	}
}

// Host A names host B's property 22 -> 404; nothing in Redis, nothing in hold_locks for B.
func TestHoldCreate_ForeignProperty_NoLock(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	if code, resp := createHold(t, e, 1, 22); code != http.StatusNotFound || resp["error"] != "property_not_found" {
		t.Fatalf("got %d %v, want 404 property_not_found", code, resp)
	}
	_, _, night := holdDates()
	if active, err := e.locker.IsActive(context.Background(), 22, night, 4); err != nil || active {
		t.Fatalf("redis locked host B's property: active=%v err=%v", active, err)
	}
	if n := countAs(t, e, 2, countHoldsSQL); n != 0 {
		t.Fatalf("host B holds = %d, want 0", n)
	}
}

func TestHoldCreate_SameRoomsTwice_SecondHeld(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	if code, resp := createHold(t, e, 1, 11); code != http.StatusCreated {
		t.Fatalf("first: %d %v", code, resp)
	}
	if code, resp := createHold(t, e, 1, 11); code != http.StatusConflict || resp["error"] != "room_held" {
		t.Fatalf("second: %d %v, want 409 room_held", code, resp)
	}
	if n := countAs(t, e, 1, countHoldsSQL); n != 2 { // seeded itRef hold + the first create
		t.Fatalf("host A holds = %d, want 2", n)
	}
}
