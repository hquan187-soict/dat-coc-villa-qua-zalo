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
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	itTokenA, itTokenB = "tok_it_hostA_0123456789abcdefghijklmnop", "tok_it_hostB_0123456789abcdefghijklmnop"
	itKeyA, itKeyB     = "checksum-key-host-a", "checksum-key-host-b"
	itRef, itIdem      = "VS7K3M9QX2", "idem-it-1"

	insertChannelSQL = `INSERT INTO payos_channels (token_sha256, host_id, checksum_key_enc) VALUES ($1, $2, $3)`
	insertHoldSQL    = `INSERT INTO hold_locks (property_id, host_id, room_mask, check_in, check_out, soft_expires_at, hard_expires_at, idempotency_key, guest_name, payment_ref, required_amount, total_amount)
VALUES (11, 1, 2, '2026-10-30', '2026-11-01', NOW() + interval '15 minutes', NOW() + interval '18 minutes', $1, 'Guest IT', $2, 500000, 5000000)`
	// Flat 2,000,000/room/night, 10% deposit: 1 room x 2 nights -> total 4,000,000, deposit 400,000.
	insertPricingSQL     = `INSERT INTO property_pricing (property_id, host_id, weekday_rate, weekend_rate, deposit_percent) VALUES ($1, $2, 2000000, 2000000, 10)`
	countHoldBookingsSQL = `SELECT count(*) FROM bookings WHERE property_id = 11 AND room_mask = 2`
	selectHoldStateSQL   = `SELECT status, received_amount FROM hold_locks WHERE payment_ref = $1`
)

var itNights = []string{"20261030", "20261031"}

type itEnv struct {
	pool   *pgxpool.Pool
	locker *holdlock.DualTTLLocker
	mux    *http.ServeMux
}

func setupPaymentIT(t *testing.T) *itEnv {
	t.Helper()
	env := tenant.SetupRLSForTest(t)
	ctx := context.Background()
	ownerPool := env.OwnerPool(t, 1)
	pool := env.AppPool(t, 8)
	cipher, err := payment.NewChannelKeyCipher(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	for host, ch := range map[int64][2]string{1: {itTokenA, itKeyA}, 2: {itTokenB, itKeyB}} {
		blob, err := cipher.Encrypt([]byte(ch[1]))
		if err != nil {
			t.Fatalf("encrypt: %v", err)
		}
		if _, err := ownerPool.Exec(ctx, insertChannelSQL, payment.ChannelTokenHash(ch[0]), host, blob); err != nil {
			t.Fatalf("seed channel: %v", err)
		}
	}
	if err := tenant.WithHostTx(ctx, pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insertHoldSQL, itIdem, itRef)
		return err
	}); err != nil {
		t.Fatalf("seed hold as host A: %v", err)
	}
	for host, property := range map[int64]int64{1: 11, 2: 22} {
		if err := tenant.WithHostTx(ctx, pool, host, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insertPricingSQL, property, host)
			return err
		}); err != nil {
			t.Fatalf("seed pricing host %d: %v", host, err)
		}
	}

	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	locker := holdlock.NewDualTTLLocker(client, "it")
	if err := locker.Acquire(ctx, 11, 2, itNights, itIdem); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	h := payment.NewDepositWebhookHandler(payment.NewPayOSChannelStore(pool, cipher), pool, locker,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	h.Register(mux)
	return &itEnv{pool: pool, locker: locker, mux: mux}
}

func itBody(t *testing.T, key string) []byte {
	t.Helper()
	ict := time.FixedZone("ICT", 7*3600)
	data := fmt.Sprintf(`{"orderCode":7,"amount":500000,"description":"CK %s","accountNumber":"111111","reference":"FT-IT-1","transactionDateTime":"%s","code":"00","desc":"ok"}`,
		itRef, time.Now().In(ict).Format("2006-01-02 15:04:05"))
	sig, err := payment.PayOSSignature([]byte(key), json.RawMessage(data))
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return []byte(`{"code":"00","data":` + data + `,"signature":"` + sig + `"}`)
}

func (e *itEnv) post(t *testing.T, token string, body []byte) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhooks/payos/"+token, bytes.NewReader(body)))
	var resp map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Errorf("decode response: %v", err)
	}
	return rec.Code, resp["status"]
}

func (e *itEnv) holdState(t *testing.T) (status string, received int64, bookings int64) {
	t.Helper()
	err := tenant.WithHostTx(context.Background(), e.pool, 1, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, selectHoldStateSQL, itRef).Scan(&status, &received); err != nil {
			return err
		}
		return tx.QueryRow(ctx, countHoldBookingsSQL).Scan(&bookings)
	})
	if err != nil {
		t.Fatalf("read hold as host A: %v", err)
	}
	return status, received, bookings
}

// Two identical signed webhooks race -> exactly one booking, one DUPLICATE, Redis hold released.
func TestPaymentWebhook_ConcurrentDuplicates_OneBooking(t *testing.T) {
	e := setupPaymentIT(t)
	seedBankAccount(t, e, 1, "970436", "111111", true)
	body := itBody(t, itKeyA)
	statuses := make([]string, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, status := e.post(t, itTokenA, body)
			if code != http.StatusOK {
				t.Errorf("webhook %d: code %d", i, code)
			}
			statuses[i] = status
		}()
	}
	wg.Wait()

	sort.Strings(statuses)
	if statuses[0] != payment.StatusConfirmed || statuses[1] != payment.StatusDuplicate {
		t.Fatalf("statuses = %v, want one CONFIRMED + one DUPLICATE", statuses)
	}
	status, received, bookings := e.holdState(t)
	if status != "CONFIRMED" || received != 500000 || bookings != 1 {
		t.Fatalf("hold = %s received %d bookings %d; want CONFIRMED 500000 1", status, received, bookings)
	}
	if active, err := e.locker.IsActive(context.Background(), 11, itNights[0], 2); err != nil || active {
		t.Fatalf("redis hold active=%v err=%v; want released", active, err)
	}
}

// Host B's channel (valid B signature) naming host A's ref -> RLS hides the hold, nothing written.
func TestPaymentWebhook_CrossHostRef_NoWrite(t *testing.T) {
	e := setupPaymentIT(t)
	code, status := e.post(t, itTokenB, itBody(t, itKeyB))
	if code != http.StatusOK || status != payment.StatusRefNotFound {
		t.Fatalf("got %d %q, want 200 %s", code, status, payment.StatusRefNotFound)
	}
	st, received, bookings := e.holdState(t)
	if st != "ACTIVE" || received != 0 || bookings != 0 {
		t.Fatalf("hold A = %s received %d bookings %d; want untouched", st, received, bookings)
	}
}
