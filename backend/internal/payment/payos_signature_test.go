package payment

import (
	"encoding/json"
	"testing"
)

const (
	kavChecksumKey = "payos-test-checksum-key-0001"
	// kavData mirrors a PayOS webhook `data` object, including a null and a non-ASCII value.
	kavData = `{"orderCode":123,"amount":3000,"description":"VS7K3M9QX2 chuyen coc","accountNumber":"12345678","reference":"TF230204212323","transactionDateTime":"2023-02-04 18:25:00","currency":"VND","paymentLinkId":"124c33293c43417ab7879e14c8d9eb18","code":"00","desc":"Thành công","counterAccountBankId":null,"counterAccountName":""}`
	// Expected values computed by an independent Python implementation of the documented
	// algorithm (sort keys, key=value joined by &, null -> empty, HMAC-SHA256 hex).
	kavSignData  = `accountNumber=12345678&amount=3000&code=00&counterAccountBankId=&counterAccountName=&currency=VND&desc=Thành công&description=VS7K3M9QX2 chuyen coc&orderCode=123&paymentLinkId=124c33293c43417ab7879e14c8d9eb18&reference=TF230204212323&transactionDateTime=2023-02-04 18:25:00`
	kavSignature = "ce49ee062b7c5a8dbd33e81ec07a23f03eb5e6eb55e439d71136117b6d7fde31"
)

func TestPayOSSignDataKnownAnswer(t *testing.T) {
	got, err := PayOSSignData(json.RawMessage(kavData))
	if err != nil {
		t.Fatalf("sign data: %v", err)
	}
	if got != kavSignData {
		t.Fatalf("sign data =\n%s\nwant\n%s", got, kavSignData)
	}
}

func TestPayOSSignatureKnownAnswer(t *testing.T) {
	got, err := PayOSSignature([]byte(kavChecksumKey), json.RawMessage(kavData))
	if err != nil {
		t.Fatalf("signature: %v", err)
	}
	if got != kavSignature {
		t.Fatalf("signature = %s, want %s", got, kavSignature)
	}
}

// Large integers must keep their literal digits (no float64 "1e+15" rendering).
func TestPayOSSignDataKeepsIntegerLiterals(t *testing.T) {
	got, err := PayOSSignData(json.RawMessage(`{"orderCode":1000000000000001,"ok":true}`))
	if err != nil {
		t.Fatalf("sign data: %v", err)
	}
	if want := "ok=true&orderCode=1000000000000001"; got != want {
		t.Fatalf("sign data = %s, want %s", got, want)
	}
}

func TestPayOSSignDataRejectsNonObject(t *testing.T) {
	for _, in := range []string{`null`, `[]`, `"x"`, `{`} {
		if _, err := PayOSSignData(json.RawMessage(in)); err == nil {
			t.Errorf("PayOSSignData(%s) = nil error, want error", in)
		}
	}
}
