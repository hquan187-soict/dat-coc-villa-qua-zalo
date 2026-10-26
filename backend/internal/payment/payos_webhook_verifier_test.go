package payment

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var kavTxAt = time.Date(2023, 2, 4, 18, 25, 0, 0, time.FixedZone("ICT", 7*3600))

// signedBody wraps data in a PayOS envelope signed with key.
func signedBody(t *testing.T, key, data string) []byte {
	t.Helper()
	sig, err := PayOSSignature([]byte(key), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return envelope(data, sig)
}

func envelope(data, sig string) []byte {
	return []byte(`{"code":"00","desc":"success","success":true,"data":` + data + `,"signature":"` + sig + `"}`)
}

func TestVerifyPayOSWebhookValid(t *testing.T) {
	body := signedBody(t, kavChecksumKey, kavData)
	d, err := VerifyPayOSWebhook(context.Background(), []byte(kavChecksumKey), body, kavTxAt.Add(4*time.Minute))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if d.Amount != 3000 || d.OrderCode != 123 || d.Reference != "TF230204212323" ||
		d.Description != "VS7K3M9QX2 chuyen coc" || !d.TransactionAt.Equal(kavTxAt) {
		t.Fatalf("deposit = %+v", d)
	}
}

// Replay: edit signed fields but keep the old signature -> rejected before any domain use.
func TestVerifyPayOSWebhookRejectsTamper(t *testing.T) {
	cases := map[string]string{
		"amount":              strings.Replace(kavData, `"amount":3000`, `"amount":300000`, 1),
		"transactionDateTime": strings.Replace(kavData, "2023-02-04 18:25:00", "2023-02-04 18:40:00", 1),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			body := envelope(data, kavSignature)
			_, err := VerifyPayOSWebhook(context.Background(), []byte(kavChecksumKey), body, kavTxAt.Add(15*time.Minute))
			if !errors.Is(err, ErrInvalidSignature) {
				t.Fatalf("err = %v, want ErrInvalidSignature", err)
			}
		})
	}
}

func TestVerifyPayOSWebhookRejectsBadEnvelope(t *testing.T) {
	ctx, key := context.Background(), []byte(kavChecksumKey)
	for name, body := range map[string][]byte{
		"wrong key":     signedBody(t, "other-key", kavData),
		"no signature":  []byte(`{"data":` + kavData + `}`),
		"no data":       []byte(`{"signature":"` + kavSignature + `"}`),
		"bad hex":       envelope(kavData, "zz"),
		"not json":      []byte(`garbage`),
		"data is array": envelope(`[]`, kavSignature),
	} {
		if _, err := VerifyPayOSWebhook(ctx, key, body, kavTxAt); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: err = %v, want ErrInvalidSignature", name, err)
		}
	}
}

// 5' window applies to the signed transactionDateTime, both directions.
func TestVerifyPayOSWebhookTimestampWindow(t *testing.T) {
	body := signedBody(t, kavChecksumKey, kavData)
	for name, now := range map[string]time.Time{
		"6m late":   kavTxAt.Add(6 * time.Minute),
		"6m future": kavTxAt.Add(-6 * time.Minute),
	} {
		_, err := VerifyPayOSWebhook(context.Background(), []byte(kavChecksumKey), body, now)
		if !errors.Is(err, ErrTimestampExpired) {
			t.Errorf("%s: err = %v, want ErrTimestampExpired", name, err)
		}
	}
}

func TestVerifyPayOSWebhookTooLarge(t *testing.T) {
	body := make([]byte, MaxWebhookBodyBytes+1)
	_, err := VerifyPayOSWebhook(context.Background(), []byte(kavChecksumKey), body, kavTxAt)
	if !errors.Is(err, ErrWebhookTooLarge) {
		t.Fatalf("err = %v, want ErrWebhookTooLarge", err)
	}
}

func TestVerifyPayOSWebhookSignedButUnusable(t *testing.T) {
	cases := map[string]struct {
		data string
		want error
	}{
		"code not 00":  {strings.Replace(kavData, `"code":"00"`, `"code":"01"`, 1), ErrPayOSNotSuccess},
		"amount zero":  {strings.Replace(kavData, `"amount":3000`, `"amount":0`, 1), ErrInvalidPayOSData},
		"no reference": {strings.Replace(kavData, `"TF230204212323"`, `""`, 1), ErrInvalidPayOSData},
		"bad time":     {strings.Replace(kavData, "2023-02-04 18:25:00", "04/02/2023", 1), ErrInvalidPayOSData},
	}
	for name, c := range cases {
		body := signedBody(t, kavChecksumKey, c.data)
		if _, err := VerifyPayOSWebhook(context.Background(), []byte(kavChecksumKey), body, kavTxAt); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
}

func TestFindPaymentRef(t *testing.T) {
	cases := map[string]string{
		"VS7K3M9QX2 chuyen coc":   "VS7K3M9QX2",
		"MBVCB.123.VS7K3M9QX2.CT": "VS7K3M9QX2",
		"ck vs7k3m9qx2":           "VS7K3M9QX2",
		"VS7K3M9QXI":              "", // I is not Crockford base32
		"XVS7K3M9QX2":             "", // glued to another token
		"VS7K3M9QX2Z":             "",
		"no ref here":             "",
	}
	for in, want := range cases {
		got, ok := FindPaymentRef(in)
		if got != want || ok != (want != "") {
			t.Errorf("FindPaymentRef(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
