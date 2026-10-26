package payment

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
)

func newMockDB(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock new pool: %v", err)
	}
	return mock
}

// Webhook mới -> INSERT 1 dòng -> nil, không dedupe.
func TestRecordWebhookEvent_New_Inserts(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()

	mock.ExpectExec("INSERT INTO webhook_events").
		WithArgs("sepay", "evt-1", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	if err := RecordWebhookEvent(ctx, mock, "sepay", "evt-1", []byte(`{"a":1}`)); err != nil {
		t.Fatalf("webhook mới phải nil, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expectations: %v", err)
	}
}

// Webhook trùng -> ON CONFLICT DO NOTHING -> 0 dòng -> ErrDuplicateWebhook.
func TestRecordWebhookEvent_Duplicate_ReturnsErr(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()

	mock.ExpectExec("INSERT INTO webhook_events").
		WithArgs("sepay", "evt-1", pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 0))

	err := RecordWebhookEvent(ctx, mock, "sepay", "evt-1", []byte(`{"a":1}`))
	if !errors.Is(err, ErrDuplicateWebhook) {
		t.Fatalf("trùng phải ErrDuplicateWebhook, got %v", err)
	}
}

// Lỗi DB -> bọc lại, KHÔNG nuốt.
func TestRecordWebhookEvent_DBError_Wrapped(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	ctx := context.Background()

	dbErr := errors.New("connection refused")
	mock.ExpectExec("INSERT INTO webhook_events").
		WithArgs("payos", "evt-2", pgxmock.AnyArg()).
		WillReturnError(dbErr)

	err := RecordWebhookEvent(ctx, mock, "payos", "evt-2", []byte(`x`))
	if err == nil || errors.Is(err, ErrDuplicateWebhook) {
		t.Fatalf("lỗi DB phải trả lỗi thật, got %v", err)
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("lỗi phải bọc lỗi gốc, got %v", err)
	}
}

// Hash cùng payload = ổn định; khác payload = khác hash.
func TestPayloadHash_Deterministic(t *testing.T) {
	a := PayloadHash([]byte(`{"amount":500000}`))
	b := PayloadHash([]byte(`{"amount":500000}`))
	c := PayloadHash([]byte(`{"amount":600000}`))
	if a != b {
		t.Error("cùng payload phải cùng hash")
	}
	if a == c {
		t.Error("payload khác phải khác hash")
	}
	if len(a) != 64 {
		t.Errorf("SHA-256 hex = 64 ký tự, got %d", len(a))
	}
}
