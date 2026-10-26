package payment

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// maxTimestampDrift bounds |now - signed provider timestamp| (replay window).
const maxTimestampDrift = 5 * time.Minute

var (
	ErrInvalidSignature = errors.New("webhook signature verification failed")
	ErrTimestampExpired = errors.New("webhook timestamp outside allowed window")
	ErrPartialDeposit   = errors.New("amount received less than required deposit")
	ErrDuplicateWebhook = errors.New("duplicate webhook event already processed")
)

type DepositResult struct {
	Status    string
	Received  int64
	Required  int64
	Remainder int64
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
