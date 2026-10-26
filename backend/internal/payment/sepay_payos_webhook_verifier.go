package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"time"
)

const maxTimestampDrift = 5 * time.Minute

var (
	ErrInvalidSignature  = errors.New("webhook signature verification failed")
	ErrTimestampExpired  = errors.New("webhook timestamp outside allowed window")
	ErrPartialDeposit    = errors.New("amount received less than required deposit")
	ErrDuplicateWebhook  = errors.New("duplicate webhook event already processed")
)

type WebhookPayload struct {
	EventID   string
	Timestamp int64
	Amount    int64
	OrderID   string
	Signature string
	RawBody   []byte
}

type DepositResult struct {
	Status    string
	Received  int64
	Required  int64
	Remainder int64
}

func VerifyHMACSHA256(ctx context.Context, secret []byte, payload WebhookPayload) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	now := time.Now().Unix()
	if math.Abs(float64(now-payload.Timestamp)) > maxTimestampDrift.Seconds() {
		return ErrTimestampExpired
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write(payload.RawBody)
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(payload.Signature)) {
		return ErrInvalidSignature
	}

	return nil
}

func ProcessDeposit(ctx context.Context, received, required int64) (*DepositResult, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	if received <= 0 {
		return nil, fmt.Errorf("invalid deposit amount: %d", received)
	}

	if received >= required {
		return &DepositResult{
			Status:   "DEPOSIT_CONFIRMED",
			Received: received,
			Required: required,
		}, nil
	}

	return &DepositResult{
		Status:    "PARTIAL_DEPOSIT_HOLD",
		Received:  received,
		Required:  required,
		Remainder: required - received,
	}, ErrPartialDeposit
}
