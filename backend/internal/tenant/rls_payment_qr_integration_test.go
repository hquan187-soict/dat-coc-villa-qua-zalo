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
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	insertBankAccountSQL = `INSERT INTO host_bank_accounts (host_id, bank_bin, account_no, account_name, verified_at)
VALUES ($1, $2, $3, 'IT', CASE WHEN $4 THEN NOW() - interval '1 day' END) RETURNING id`
	selectHoldIDFlagSQL = `SELECT id, COALESCE(payment_flag, '') FROM hold_locks WHERE payment_ref = $1`
)

// depositBody signs a PayOS deposit for itRef with a distinct bank reference per transfer.
func depositBody(t *testing.T, key, bankRef string, amount int64) []byte {
	t.Helper()
	data := fmt.Sprintf(`{"orderCode":7,"amount":%d,"description":"CK %s","accountNumber":"111111","reference":"%s","transactionDateTime":"%s","code":"00","desc":"ok"}`,
		amount, itRef, bankRef, time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02 15:04:05"))
	sig, err := payment.PayOSSignature([]byte(key), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return []byte(`{"code":"00","data":` + data + `,"signature":"` + sig + `"}`)
}

func seedBankAccount(t *testing.T, e *itEnv, host int64, bin, acct string, verified bool) int64 {
	t.Helper()
	var id int64
	err := tenant.WithHostTx(context.Background(), e.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, insertBankAccountSQL, host, bin, acct, verified).Scan(&id)
	})
	if err != nil {
		t.Fatalf("seed bank account host %d: %v", host, err)
	}
	return id
}

// requestQR calls POST /api/holds/{id}/payment-qr as host A with the given JSON body.
func requestQR(t *testing.T, e *itEnv, body string) (int, map[string]any) {
	t.Helper()
	var holdID int64
	var flag string
	readHoldA(t, e, &holdID, &flag)
	mux := http.NewServeMux()
	payment.NewHoldPaymentQRHandler(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil))).Register(mux)
	req := httptest.NewRequest(http.MethodPost, "/api/holds/"+strconv.FormatInt(holdID, 10)+"/payment-qr", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithHostID(req.Context(), 1))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode qr response: %v", err)
	}
	return rec.Code, resp
}

func readHoldA(t *testing.T, e *itEnv, holdID *int64, flag *string) {
	t.Helper()
	err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, selectHoldIDFlagSQL, itRef).Scan(holdID, flag)
	})
	if err != nil {
		t.Fatalf("read hold A: %v", err)
	}
}

func qrAccountNo(t *testing.T, qr string) string {
	t.Helper()
	fields, err := payment.ParseTLV(context.Background(), qr)
	if err != nil {
		t.Fatalf("parse qr: %v", err)
	}
	acct, err := payment.ExtractNestedTag(context.Background(), fields, "38", "01", "01")
	if err != nil {
		t.Fatalf("tag 38.01.01: %v", err)
	}
	return acct
}

// 300k -> PARTIAL + remainder QR 200k on the verified account; +200k -> confirmed, 1 booking.
func TestPaymentQR_PartialTwiceThenConfirm(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)

	if code, status := e.post(t, itTokenA, depositBody(t, itKeyA, "FT-P1", 300000)); code != http.StatusOK || status != payment.StatusPartial {
		t.Fatalf("first deposit: %d %q, want 200 %s", code, status, payment.StatusPartial)
	}
	code, resp := requestQR(t, e, `{}`)
	if code != http.StatusOK || resp["amount"] != float64(200000) {
		t.Fatalf("remainder qr: %d %v", code, resp)
	}
	if code, status := e.post(t, itTokenA, depositBody(t, itKeyA, "FT-P2", 200000)); code != http.StatusOK || status != payment.StatusConfirmed {
		t.Fatalf("second deposit: %d %q, want 200 %s", code, status, payment.StatusConfirmed)
	}
	status, received, bookings := e.holdState(t)
	if status != "CONFIRMED" || received != 500000 || bookings != 1 {
		t.Fatalf("hold = %s received %d bookings %d; want CONFIRMED 500000 1", status, received, bookings)
	}
	if code, resp := requestQR(t, e, `{}`); code != http.StatusConflict {
		t.Fatalf("qr after confirm: %d %v, want 409", code, resp)
	}
}

func TestPaymentQR_Overpaid_ConfirmsWithFlag(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	if code, status := e.post(t, itTokenA, depositBody(t, itKeyA, "FT-O1", 600000)); code != http.StatusOK || status != payment.StatusConfirmed {
		t.Fatalf("deposit: %d %q, want 200 %s", code, status, payment.StatusConfirmed)
	}
	var holdID int64
	var flag string
	readHoldA(t, e, &holdID, &flag)
	if _, received, bookings := e.holdState(t); flag != payment.FlagOverpaid || received != 600000 || bookings != 1 {
		t.Fatalf("flag %q received %d bookings %d; want OVERPAID 600000 1", flag, received, bookings)
	}
}

// QR only ever uses host A's VERIFIED account: unverified A and host B accounts are refused.
func TestPaymentQR_OnlyVerifiedOwnAccount(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	unverified := seedBankAccount(t, e, 1, "970436", "222222", false)
	foreign := seedBankAccount(t, e, 2, "970415", "333333", true)

	code, resp := requestQR(t, e, `{}`)
	if qr, _ := resp["qr"].(string); code != http.StatusOK || qrAccountNo(t, qr) != "111111" || resp["amount"] != float64(500000) {
		t.Fatalf("default qr: %d %v", code, resp)
	}
	for name, id := range map[string]int64{"unverified": unverified, "host B": foreign} {
		code, resp := requestQR(t, e, fmt.Sprintf(`{"bankAccountId":%d}`, id))
		if code != http.StatusConflict || resp["error"] != "no_verified_bank_account" {
			t.Errorf("%s account: %d %v, want 409 no_verified_bank_account", name, code, resp)
		}
	}
}

const expireSoftTTLSQL = `UPDATE hold_locks SET soft_expires_at = NOW() - interval '1 second' WHERE payment_ref = $1`

// Countdown over (soft TTL) but hard TTL still running -> no new QR for this hold.
func TestPaymentQR_AfterSoftTTL_Refused(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, expireSoftTTLSQL, itRef)
		return err
	})
	if err != nil {
		t.Fatalf("expire soft ttl: %v", err)
	}
	if code, resp := requestQR(t, e, `{}`); code != http.StatusConflict || resp["error"] != "hold_not_payable" {
		t.Fatalf("qr after soft ttl: %d %v, want 409 hold_not_payable", code, resp)
	}
}
