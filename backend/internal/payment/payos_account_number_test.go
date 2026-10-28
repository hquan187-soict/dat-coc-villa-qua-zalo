package payment

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// The receiving account (accountNumber, inside the signed data) is exposed for STK
// verification. The PayOS API has yet to confirm this is the Host's real account number.
func TestVerifyPayOSWebhook_ExposesSignedAccountNumber(t *testing.T) {
	ict := time.FixedZone("ICT", 7*3600)
	now := time.Now()
	data := `{"orderCode":1,"amount":2000,"description":"VFABCD1234","accountNumber":"0011001234567","reference":"FT-ACC-1","transactionDateTime":"` +
		now.In(ict).Format("2006-01-02 15:04:05") + `","code":"00","desc":"ok"}`
	sig, err := PayOSSignature([]byte("k"), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	d, err := VerifyPayOSWebhook(context.Background(), []byte("k"), []byte(`{"data":`+data+`,"signature":"`+sig+`"}`), now)
	if err != nil || d.AccountNumber != "0011001234567" {
		t.Fatalf("deposit = %+v, %v", d, err)
	}
}
