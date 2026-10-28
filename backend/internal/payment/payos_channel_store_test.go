package payment

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

const testToken = "tok_hostA_0123456789abcdefghijklmnopqrstuv"

func testCipher(t *testing.T) *ChannelKeyCipher {
	t.Helper()
	c, err := NewChannelKeyCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	return c
}

func TestChannelKeyCipherRoundTripAndTamper(t *testing.T) {
	c := testCipher(t)
	blob, err := c.Encrypt([]byte(kavChecksumKey))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if bytes.Contains(blob, []byte(kavChecksumKey)) {
		t.Fatal("ciphertext contains plaintext key")
	}
	got, err := c.Decrypt(blob)
	if err != nil || string(got) != kavChecksumKey {
		t.Fatalf("decrypt = %q, %v", got, err)
	}
	blob[len(blob)-1] ^= 1
	if _, err := c.Decrypt(blob); !errors.Is(err, ErrChannelKeyDecrypt) {
		t.Fatalf("tampered err = %v, want ErrChannelKeyDecrypt", err)
	}
	if _, err := NewChannelKeyCipher(make([]byte, 16)); err == nil {
		t.Fatal("16-byte key accepted")
	}
}

func TestResolvePayOSChannel(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	c := testCipher(t)
	blob, err := c.Encrypt([]byte(kavChecksumKey))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta(selectPayOSChannelSQL)).WithArgs(ChannelTokenHash(testToken)).
		WillReturnRows(pgxmock.NewRows([]string{"host_id", "checksum_key_enc"}).AddRow(int64(1), blob))

	ch, err := NewPayOSChannelStore(mock, c).ResolvePayOSChannel(context.Background(), testToken)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ch.HostID != 1 || string(ch.ChecksumKey) != kavChecksumKey {
		t.Fatalf("channel = host %d key %q", ch.HostID, ch.ChecksumKey)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolvePayOSChannelUnknown(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	store := NewPayOSChannelStore(mock, testCipher(t))
	mock.ExpectQuery(regexp.QuoteMeta(selectPayOSChannelSQL)).WithArgs(ChannelTokenHash(testToken)).
		WillReturnError(pgx.ErrNoRows)

	if _, err := store.ResolvePayOSChannel(context.Background(), testToken); !errors.Is(err, ErrUnknownChannel) {
		t.Fatalf("err = %v, want ErrUnknownChannel", err)
	}
	// Malformed tokens never reach the DB.
	for _, tok := range []string{"", "short", strings.Repeat("a", 129), testToken[:31] + "/"} {
		if _, err := store.ResolvePayOSChannel(context.Background(), tok); !errors.Is(err, ErrUnknownChannel) {
			t.Errorf("token %q: err = %v, want ErrUnknownChannel", tok, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
