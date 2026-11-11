package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

const (
	testChecksumKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	deadDSN         = "postgres://nobody:nopw@127.0.0.1:1/none?connect_timeout=1"
)

var (
	testEncKey     = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	webhookPathRow = regexp.MustCompile(`(?m)^webhook_path=/webhooks/payos/([A-Za-z0-9_-]{43})$`)
)

// captureBytes records a []byte argument so the test can inspect what reached the database.
type captureBytes struct{ got *[]byte }

func (c captureBytes) Match(v any) bool {
	b, ok := v.([]byte)
	if ok {
		*c.got = append([]byte(nil), b...)
	}
	return ok
}

func testCipher(t *testing.T) *payment.ChannelKeyCipher {
	t.Helper()
	c, err := payment.NewChannelKeyCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	return c
}

func TestInsertPayOSChannel_StoresHashAndWrappedKeyOnly(t *testing.T) {
	mock, err := pgxmock.NewConn()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	var hash, blob []byte
	mock.ExpectExec("INSERT INTO payos_channels").
		WithArgs(captureBytes{&hash}, int64(1), captureBytes{&blob}).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	cipher := testCipher(t)
	ch, err := newPayOSChannel(cipher, []byte(testChecksumKey))
	if err != nil {
		t.Fatalf("newPayOSChannel: %v", err)
	}
	var out bytes.Buffer
	if err := insertPayOSChannel(context.Background(), mock, 1, ch, &out); err != nil {
		t.Fatalf("insertPayOSChannel: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("exactly one INSERT expected: %v", err)
	}

	m := webhookPathRow.FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("output has no webhook_path line with a 43-char token: %q", out.String())
	}
	token := m[1]
	want := sha256.Sum256([]byte(token))
	if !bytes.Equal(hash, want[:]) {
		t.Fatal("stored hash is not SHA-256 of the printed token")
	}
	if bytes.Contains(hash, []byte(token)) || bytes.Contains(blob, []byte(token)) {
		t.Fatal("the raw token reached the database")
	}
	if bytes.Contains(blob, []byte(testChecksumKey)) {
		t.Fatal("the checksum key reached the database unencrypted")
	}
	plain, err := cipher.Decrypt(blob)
	if err != nil || string(plain) != testChecksumKey {
		t.Fatalf("stored blob does not decrypt to the checksum key (err=%v)", err)
	}
	if strings.Contains(out.String(), testChecksumKey) {
		t.Fatal("the checksum key was printed")
	}
}

// The row written here must be readable by the API's own lookup, or every webhook gets 401.
func TestNewPayOSChannel_ReadableByChannelStore(t *testing.T) {
	cipher := testCipher(t)
	ch, err := newPayOSChannel(cipher, []byte(testChecksumKey))
	if err != nil {
		t.Fatalf("newPayOSChannel: %v", err)
	}
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	defer mock.Close()
	mock.ExpectQuery("SELECT host_id, checksum_key_enc FROM payos_channels").
		WithArgs(ch.tokenHash).
		WillReturnRows(pgxmock.NewRows([]string{"host_id", "checksum_key_enc"}).AddRow(int64(1), ch.keyBlob))

	got, err := payment.NewPayOSChannelStore(mock, cipher).ResolvePayOSChannel(context.Background(), ch.token)
	if err != nil {
		t.Fatalf("ResolvePayOSChannel: %v", err)
	}
	if got.HostID != 1 || string(got.ChecksumKey) != testChecksumKey {
		t.Fatalf("resolved host %d with a different key", got.HostID)
	}
}

func TestNewPayOSChannel_TokensAreUnique(t *testing.T) {
	cipher := testCipher(t)
	a, errA := newPayOSChannel(cipher, []byte(testChecksumKey))
	b, errB := newPayOSChannel(cipher, []byte(testChecksumKey))
	if errA != nil || errB != nil {
		t.Fatalf("newPayOSChannel: %v / %v", errA, errB)
	}
	if a.token == b.token {
		t.Fatal("two channels got the same token")
	}
}

func TestInsertPayOSChannel_UnknownHost(t *testing.T) {
	mock, err := pgxmock.NewConn()
	if err != nil {
		t.Fatalf("pgxmock: %v", err)
	}
	mock.ExpectExec("INSERT INTO payos_channels").
		WithArgs(pgxmock.AnyArg(), int64(42), pgxmock.AnyArg()).
		WillReturnResult(pgxmock.NewResult("INSERT", 0))
	ch, err := newPayOSChannel(testCipher(t), []byte(testChecksumKey))
	if err != nil {
		t.Fatalf("newPayOSChannel: %v", err)
	}
	var out bytes.Buffer
	err = insertPayOSChannel(context.Background(), mock, 42, ch, &out)
	if err == nil || !strings.Contains(err.Error(), "host 42 does not exist") {
		t.Fatalf("err = %v, want it to say host 42 does not exist", err)
	}
	if out.Len() != 0 {
		t.Fatalf("a webhook path was printed for a channel that was not created: %q", out.String())
	}
}

// Every case must be refused BEFORE a connection is attempted (the DSN points nowhere), and no
// error may echo the secret that was typed.
func TestAddPayOSChannel_RefusesBadInputBeforeConnecting(t *testing.T) {
	const badKey = "short-secret-value"
	cases := []struct {
		name    string
		args    []string
		stdin   string
		encKey  string
		wantMsg string
	}{
		{"no host id", []string{"add-payos-channel"}, testChecksumKey, testEncKey, "-host-id"},
		{"zero host id", []string{"add-payos-channel", "-host-id", "0"}, testChecksumKey, testEncKey, "-host-id"},
		{"negative host id", []string{"add-payos-channel", "-host-id", "-3"}, testChecksumKey, testEncKey, "-host-id"},
		{"key as argument", []string{"add-payos-channel", "-host-id", "1", "-checksum-key", testChecksumKey}, "", testEncKey, "flag provided but not defined"},
		{"empty stdin", []string{"add-payos-channel", "-host-id", "1"}, "", testEncKey, "checksum key on stdin"},
		{"blank stdin", []string{"add-payos-channel", "-host-id", "1"}, " \n\t\n", testEncKey, "checksum key on stdin"},
		{"key too short", []string{"add-payos-channel", "-host-id", "1"}, badKey, testEncKey, "checksum key on stdin"},
		{"key with a space", []string{"add-payos-channel", "-host-id", "1"}, testChecksumKey[:40] + " " + testChecksumKey[40:], testEncKey, "checksum key on stdin"},
		{"key too long", []string{"add-payos-channel", "-host-id", "1"}, strings.Repeat("a", 600), testEncKey, "checksum key on stdin"},
		{"enc key missing", []string{"add-payos-channel", "-host-id", "1"}, testChecksumKey, "", "PAYMENT_KEY_ENC_KEY"},
		{"enc key not base64", []string{"add-payos-channel", "-host-id", "1"}, testChecksumKey, "!!not-base64!!", "PAYMENT_KEY_ENC_KEY"},
		{"enc key wrong size", []string{"add-payos-channel", "-host-id", "1"}, testChecksumKey, base64.StdEncoding.EncodeToString([]byte("too short")), "PAYMENT_KEY_ENC_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string {
				switch key {
				case "DATABASE_URL":
					return deadDSN
				case payment.EnvChannelKeyEncKey:
					return tc.encKey
				}
				return ""
			}
			var out bytes.Buffer
			err := dispatch(tc.args, getenv, strings.NewReader(tc.stdin), &out)
			if err == nil || !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantMsg)
			}
			if strings.HasPrefix(err.Error(), "connect: ") {
				t.Fatalf("a connection was attempted before validation finished: %v", err)
			}
			for _, secret := range []string{tc.stdin, tc.encKey} {
				if s := strings.TrimSpace(secret); s != "" && strings.Contains(err.Error(), s) {
					t.Fatalf("error echoes a secret: %q", err)
				}
			}
			if out.Len() != 0 {
				t.Fatalf("output on a refused run: %q", out.String())
			}
		})
	}
}

// Valid input reaches the connect step (and fails there, since the DSN points nowhere).
func TestAddPayOSChannel_ValidInputReachesConnect(t *testing.T) {
	getenv := func(key string) string {
		if key == "DATABASE_URL" {
			return deadDSN
		}
		return testEncKey
	}
	var out bytes.Buffer
	err := dispatch([]string{"add-payos-channel", "-host-id", "1"}, getenv, strings.NewReader(testChecksumKey+"\n"), &out)
	if err == nil || !strings.HasPrefix(err.Error(), "connect: ") {
		t.Fatalf("err = %v, want a connect error", err)
	}
}
