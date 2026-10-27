package tenant_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/your-username/villasync-truststay/backend/internal/bankaccount"
	"github.com/your-username/villasync-truststay/backend/internal/payment"
	"github.com/your-username/villasync-truststay/backend/internal/tenant"
)

const expireVerifyCodesSQL = `UPDATE host_bank_accounts SET verify_expires_at = now() - interval '1 minute' WHERE verify_code_sha256 IS NOT NULL`

func TestBankAccounts_HostDeclaresListsAndIsIsolated(t *testing.T) {
	b := setupBankIT(t)
	if code, _ := b.call(t, ctvA1, http.MethodGet, "/api/bank-accounts", ""); code != http.StatusForbidden {
		t.Fatalf("ctv list = %d", code)
	}
	if code, _ := b.call(t, ctvA1, http.MethodPost, "/api/bank-accounts", `{"bankBin":"970436","accountNo":"1","accountName":"X"}`); code != http.StatusForbidden {
		t.Fatalf("ctv add = %d", code)
	}
	id := b.addAccount(t, hostAOwner, "0011001234567")
	if code, out := b.call(t, hostAOwner, http.MethodPost, "/api/bank-accounts", `{"bankBin":"970436","accountNo":"0011001234567","accountName":"KHAC"}`); code != http.StatusConflict || out["error"] != "already_exists" {
		t.Fatalf("duplicate = %d %v", code, out)
	}
	bad := []string{
		`{"bankBin":"97043","accountNo":"1","accountName":"A"}`,
		`{"bankBin":"970436","accountNo":"abc","accountName":"A"}`,
		`{"bankBin":"970436","accountNo":"12345678901234567890","accountName":"A"}`,
		`{"bankBin":"970436","accountNo":"1","accountName":"  "}`,
		`{"bankBin":"970436","accountNo":"1","accountName":"` + strings.Repeat("A", 101) + `"}`,
		`{"bankBin":"970436","accountNo":"1","accountName":"A","verifiedAt":"2026-01-01T00:00:00Z"}`,
	}
	for _, body := range bad {
		if code, out := b.call(t, hostAOwner, http.MethodPost, "/api/bank-accounts", body); code != http.StatusBadRequest {
			t.Fatalf("%s -> %d %v", body, code, out)
		}
	}
	_, out := b.call(t, hostAOwner, http.MethodGet, "/api/bank-accounts", "")
	list, _ := out["accounts"].([]any)
	if len(list) != 1 {
		t.Fatalf("host A accounts = %v", out)
	}
	a, _ := list[0].(map[string]any)
	if a["id"] != float64(id) || a["status"] != "pending" || a["accountNo"] != "0011001234567" || a["accountName"] != "NGUYEN VAN CHU" || a["verifiedAt"] != nil {
		t.Fatalf("account = %v", a)
	}
	if _, outB := b.call(t, hostBOwner, http.MethodGet, "/api/bank-accounts", ""); len(outB["accounts"].([]any)) != 0 {
		t.Fatalf("host B sees host A accounts: %v", outB)
	}
	if code, _ := b.call(t, hostBOwner, http.MethodPost, fmt.Sprintf("/api/bank-accounts/%d/verify-code", id), ""); code != http.StatusNotFound {
		t.Fatalf("host B verify-code on A's account = %d", code)
	}
	if strings.Contains(b.logs.String(), "0011001234567") {
		t.Fatalf("account number logged: %s", b.logs.String())
	}
}

func TestBankAccounts_CapPerHost(t *testing.T) {
	b := setupBankIT(t)
	for i := range bankaccount.MaxActiveAccounts {
		b.addAccount(t, hostAOwner, fmt.Sprintf("10%02d", i))
	}
	if code, out := b.call(t, hostAOwner, http.MethodPost, "/api/bank-accounts", `{"bankBin":"970436","accountNo":"9999","accountName":"A"}`); code != http.StatusConflict || out["error"] != "too_many_accounts" {
		t.Fatalf("11th = %d %v", code, out)
	}
}

func TestBankVerify_CodeQRAndWebhookVerifies(t *testing.T) {
	b := setupBankIT(t)
	id := b.addAccount(t, hostAOwner, "0011001234567")
	code, out := b.call(t, hostAOwner, http.MethodPost, fmt.Sprintf("/api/bank-accounts/%d/verify-code", id), "")
	vf, _ := out["code"].(string)
	qr, _ := out["qr"].(string)
	exp, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(out["expiresAt"]))
	if code != http.StatusCreated || !strings.HasPrefix(vf, "VF") || out["amount"] != float64(2000) || time.Until(exp) < 23*time.Hour {
		t.Fatalf("verify-code = %d %v", code, out)
	}
	if !strings.Contains(qr, "0011001234567") || !strings.Contains(qr, vf) || !strings.Contains(qr, "54042000") {
		t.Fatalf("qr does not pay 2000 to the declared account with the code: %q", qr)
	}
	if st := b.transfer(t, itTokenA, itKeyA, "0011001234567", "MBVCB.1.vf"+strings.ToLower(vf[2:])+".CT", "FT-VF-1", 2000); st != payment.StatusBankVerified {
		t.Fatalf("webhook status = %s", st)
	}
	if b.accountStatus(t, 1, id) != "verified" {
		t.Fatal("account not verified")
	}
	if st := b.transfer(t, itTokenA, itKeyA, "0011001234567", vf, "FT-VF-1", 2000); st != payment.StatusDuplicate {
		t.Fatalf("replay = %s", st)
	}
	if code, out := b.call(t, hostAOwner, http.MethodPost, fmt.Sprintf("/api/bank-accounts/%d/verify-code", id), ""); code != http.StatusConflict || out["error"] != "already_verified" {
		t.Fatalf("verify-code on verified = %d %v", code, out)
	}
}

func TestBankVerify_RejectsWrongAccountAmountExpiryAndHost(t *testing.T) {
	b := setupBankIT(t)
	id := b.addAccount(t, hostAOwner, "0011001234567")
	vf := b.verifyCode(t, hostAOwner, id)
	rejects := []struct {
		name, token, key, acct string
		amount                 int64
	}{
		{"other receiving account", itTokenA, itKeyA, "0099999999", 2000},
		{"amount below 2000", itTokenA, itKeyA, "0011001234567", 1999},
		{"host B channel", itTokenB, itKeyB, "0011001234567", 2000},
	}
	for i, r := range rejects {
		if st := b.transfer(t, r.token, r.key, r.acct, vf, fmt.Sprintf("FT-R-%d", i), r.amount); st != payment.StatusVerifyRejected {
			t.Fatalf("%s: status = %s", r.name, st)
		}
	}
	if err := tenant.WithHostTx(context.Background(), b.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, expireVerifyCodesSQL)
		return err
	}); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if st := b.transfer(t, itTokenA, itKeyA, "0011001234567", vf, "FT-R-exp", 2000); st != payment.StatusVerifyRejected {
		t.Fatalf("expired: status = %s", st)
	}
	if b.accountStatus(t, 1, id) != "pending" {
		t.Fatal("rejected transfers verified the account")
	}
}

// A new code replaces the previous one: the old code no longer verifies.
func TestBankVerify_NewCodeReplacesOld(t *testing.T) {
	b := setupBankIT(t)
	id := b.addAccount(t, hostAOwner, "0011001234567")
	old := b.verifyCode(t, hostAOwner, id)
	fresh := b.verifyCode(t, hostAOwner, id)
	if st := b.transfer(t, itTokenA, itKeyA, "0011001234567", old, "FT-OLD", 2000); st != payment.StatusVerifyRejected {
		t.Fatalf("old code: %s", st)
	}
	if st := b.transfer(t, itTokenA, itKeyA, "0011001234567", fresh, "FT-NEW", 2000); st != payment.StatusBankVerified {
		t.Fatalf("fresh code: %s", st)
	}
}

// Revoked STK leaves the payment QR (Z3); re-declaring it reactivates it unverified.
func TestBankAccounts_RevokeRemovesFromQRAndRedeclareNeedsVerify(t *testing.T) {
	b := setupBankIT(t)
	id := seedBankAccount(t, b.itEnv, 1, "970436", "0011001234567", true)
	if code, out := requestQR(t, b.itEnv, `{}`); code != http.StatusOK {
		t.Fatalf("qr before revoke = %d %v", code, out)
	}
	if code, _ := b.call(t, hostBOwner, http.MethodDelete, fmt.Sprintf("/api/bank-accounts/%d", id), ""); code != http.StatusNotFound {
		t.Fatalf("host B revoke = %d", code)
	}
	for range 2 {
		if code, _ := b.call(t, hostAOwner, http.MethodDelete, fmt.Sprintf("/api/bank-accounts/%d", id), ""); code != http.StatusNoContent {
			t.Fatalf("revoke = %d", code)
		}
	}
	if code, out := requestQR(t, b.itEnv, `{}`); code != http.StatusConflict || out["error"] != "no_verified_bank_account" {
		t.Fatalf("qr after revoke = %d %v", code, out)
	}
	if code, _ := b.call(t, hostAOwner, http.MethodPost, fmt.Sprintf("/api/bank-accounts/%d/verify-code", id), ""); code != http.StatusNotFound {
		t.Fatalf("verify-code on revoked = %d", code)
	}
	again := b.addAccount(t, hostAOwner, "0011001234567")
	if again != id || b.accountStatus(t, 1, id) != "pending" {
		t.Fatalf("redeclare id=%d status=%s", again, b.accountStatus(t, 1, id))
	}
	if code, _ := b.call(t, hostAOwner, http.MethodDelete, "/api/bank-accounts/999999", ""); code != http.StatusNotFound {
		t.Fatalf("revoke unknown = %d", code)
	}
}
