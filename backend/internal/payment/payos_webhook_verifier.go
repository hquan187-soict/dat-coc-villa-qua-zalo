package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// MaxWebhookBodyBytes caps a provider body; a PayOS deposit notification is well under 2 KB.
const MaxWebhookBodyBytes = 64 << 10

// payOSTimeLayout: data.transactionDateTime, Vietnam local time (UTC+7, no DST).
const payOSTimeLayout = "2006-01-02 15:04:05"

var vietnamTime = time.FixedZone("ICT", 7*3600)

var (
	ErrWebhookTooLarge  = errors.New("webhook body too large")
	ErrPayOSNotSuccess  = errors.New("payos webhook reports a non-success transaction")
	ErrInvalidPayOSData = errors.New("payos webhook data is signed but unusable")
)

// paymentRefInText finds "VS" + 8 Crockford base32 (no I/L/O/U) as a standalone token.
var paymentRefInText = regexp.MustCompile(`\bVS[0-9A-HJKMNP-TV-Z]{8}\b`)

// PayOSDeposit holds domain fields, read only after the signature is verified.
type PayOSDeposit struct {
	OrderCode     int64
	Amount        int64
	Description   string
	Reference     string // bank transaction reference -> dedupe key
	TransactionAt time.Time
	AccountNumber string // receiving account (signed); STK verification only
}

type payOSEnvelope struct {
	Data      json.RawMessage `json:"data"`
	Signature string          `json:"signature"`
}

type payOSData struct {
	OrderCode           int64  `json:"orderCode"`
	Amount              int64  `json:"amount"`
	Description         string `json:"description"`
	Reference           string `json:"reference"`
	TransactionDateTime string `json:"transactionDateTime"`
	Code                string `json:"code"`
	AccountNumber       string `json:"accountNumber"`
}

// VerifyPayOSWebhook: size cap -> envelope only -> HMAC over `data` (hmac.Equal) -> domain fields
// -> 5' window on the SIGNED transactionDateTime (PayOS sends no separate timestamp).
func VerifyPayOSWebhook(ctx context.Context, checksumKey, rawBody []byte, now time.Time) (PayOSDeposit, error) {
	dep, err := verifyPayOSSigned(ctx, checksumKey, rawBody)
	if err != nil {
		return PayOSDeposit{}, err
	}
	if outsideTimestampWindow(dep.TransactionAt, now) {
		return PayOSDeposit{}, ErrTimestampExpired
	}
	return dep, nil
}

// outsideTimestampWindow reports a signed transaction time more than maxTimestampDrift away from
// now, in either direction.
func outsideTimestampWindow(txAt, now time.Time) bool {
	drift := now.Sub(txAt)
	return drift > maxTimestampDrift || drift < -maxTimestampDrift
}

// verifyPayOSSigned is every check of VerifyPayOSWebhook EXCEPT the time window, so the handler
// can decide what a stale-but-authentic webhook means (webhook_time_policy.go). The signature is
// always verified before any field of `data` is trusted.
func verifyPayOSSigned(ctx context.Context, checksumKey, rawBody []byte) (PayOSDeposit, error) {
	if err := ctx.Err(); err != nil {
		return PayOSDeposit{}, err
	}
	if len(rawBody) > MaxWebhookBodyBytes {
		return PayOSDeposit{}, ErrWebhookTooLarge
	}
	var env payOSEnvelope
	if err := json.Unmarshal(rawBody, &env); err != nil || len(env.Data) == 0 || env.Signature == "" {
		return PayOSDeposit{}, ErrInvalidSignature
	}
	if err := verifyPayOSSignature(checksumKey, env.Data, env.Signature); err != nil {
		return PayOSDeposit{}, err
	}

	var d payOSData
	if err := json.Unmarshal(env.Data, &d); err != nil {
		return PayOSDeposit{}, fmt.Errorf("%w: decode data", ErrInvalidPayOSData)
	}
	if d.Code != "00" {
		return PayOSDeposit{}, ErrPayOSNotSuccess
	}
	txAt, err := time.ParseInLocation(payOSTimeLayout, d.TransactionDateTime, vietnamTime)
	if err != nil {
		return PayOSDeposit{}, fmt.Errorf("%w: transactionDateTime", ErrInvalidPayOSData)
	}
	if d.Amount <= 0 || d.Reference == "" {
		return PayOSDeposit{}, fmt.Errorf("%w: amount/reference", ErrInvalidPayOSData)
	}
	return PayOSDeposit{
		OrderCode:     d.OrderCode,
		Amount:        d.Amount,
		Description:   d.Description,
		Reference:     d.Reference,
		TransactionAt: txAt,
		AccountNumber: d.AccountNumber,
	}, nil
}

// FindPaymentRef extracts the hold reference from free-text transfer content (banks may
// lowercase or wrap it with dots). Returns the canonical uppercase ref.
func FindPaymentRef(description string) (string, bool) {
	ref := paymentRefInText.FindString(strings.ToUpper(description))
	return ref, ref != ""
}
