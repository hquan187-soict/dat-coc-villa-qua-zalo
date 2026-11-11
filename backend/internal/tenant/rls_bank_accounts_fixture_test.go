package tenant_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/bankaccount"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

// bankIT = payment fixture (PayOS channels A/B, webhook route) + bank account API on one mux.
type bankIT struct {
	*itEnv
	logs *bytes.Buffer
}

func setupBankIT(t *testing.T) *bankIT {
	t.Helper()
	e := setupPaymentIT(t)
	logs := &bytes.Buffer{}
	bankaccount.NewHandler(bankaccount.NewStore(e.pool, rand.Reader), payment.BuildTransferQR, slog.New(slog.NewJSONHandler(logs, nil))).Register(e.mux)
	return &bankIT{itEnv: e, logs: logs}
}

func (b *bankIT) call(t *testing.T, c caller, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithSubject(tenant.WithRole(tenant.WithHostID(req.Context(), c.host), c.role), c.sub))
	rec := httptest.NewRecorder()
	b.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: decode %q: %v", method, path, rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

// addAccount declares an STK as host owner c and returns its id.
func (b *bankIT) addAccount(t *testing.T, c caller, acct string) int64 {
	t.Helper()
	code, out := b.call(t, c, http.MethodPost, "/api/bank-accounts", `{"bankBin":"970436","accountNo":"`+acct+`","accountName":"NGUYEN VAN CHU"}`)
	id, _ := out["id"].(float64)
	if code != http.StatusCreated || id <= 0 {
		t.Fatalf("add account = %d %v", code, out)
	}
	return int64(id)
}

func (b *bankIT) verifyCode(t *testing.T, c caller, id int64) string {
	t.Helper()
	code, out := b.call(t, c, http.MethodPost, fmt.Sprintf("/api/bank-accounts/%d/verify-code", id), "")
	s, _ := out["code"].(string)
	if code != http.StatusCreated || s == "" {
		t.Fatalf("verify code = %d %v", code, out)
	}
	return s
}

// transfer posts a signed PayOS webhook on channel token/key: amount to acct with description.
func (b *bankIT) transfer(t *testing.T, token, key, acct, description, reference string, amount int64) string {
	t.Helper()
	ict := time.FixedZone("ICT", 7*3600)
	data := fmt.Sprintf(`{"orderCode":9,"amount":%d,"description":"%s","accountNumber":"%s","reference":"%s","transactionDateTime":"%s","code":"00","desc":"ok"}`,
		amount, description, acct, reference, time.Now().In(ict).Format("2006-01-02 15:04:05"))
	sig, err := payment.PayOSSignature([]byte(key), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	code, status := b.post(t, token, []byte(`{"code":"00","data":`+data+`,"signature":"`+sig+`"}`))
	if code != http.StatusOK {
		t.Fatalf("webhook = %d %s", code, status)
	}
	return status
}

func (b *bankIT) accountStatus(t *testing.T, host, id int64) string {
	t.Helper()
	var status string
	if err := tenant.WithHostTx(context.Background(), b.pool, host, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT CASE WHEN revoked_at IS NOT NULL THEN 'revoked' WHEN verified_at IS NOT NULL THEN 'verified' ELSE 'pending' END FROM host_bank_accounts WHERE id = $1`, id).Scan(&status)
	}); err != nil {
		t.Fatalf("account status: %v", err)
	}
	return status
}
