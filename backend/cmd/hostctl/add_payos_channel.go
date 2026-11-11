package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

const (
	channelTokenBytes   = 32  // -> 43 URL-safe characters
	maxChecksumKeyInput = 512 // bytes read from stdin before giving up
)

// A PayOS checksum key is a 64-character hex string; other providers' keys fit this shape too.
var checksumKeyPattern = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{32,128}$`)

// The host is checked by the same statement that inserts: no row for an unknown host id.
const insertPayOSChannelSQL = `INSERT INTO payos_channels (token_sha256, host_id, checksum_key_enc) SELECT $1::bytea, id, $3::bytea FROM hosts WHERE id = $2`

// payOSChannel is one new webhook channel. Only tokenHash and keyBlob go to the database.
type payOSChannel struct {
	token     string
	tokenHash []byte
	keyBlob   []byte
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// runAddPayOSChannel validates everything it can before connecting: flags, the checksum key on
// stdin (never a flag: flags end up in shell history and `ps`), then the wrapping key from env.
func runAddPayOSChannel(args []string, getenv func(string) string, stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("add-payos-channel", flag.ContinueOnError)
	hostID := fs.Int64("host-id", 0, "id of the Host that owns the channel")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *hostID <= 0 {
		return errors.New("-host-id must be an existing host id (a positive number)")
	}
	key, err := readChecksumKey(stdin)
	if err != nil {
		return err
	}
	defer clear(key)
	cipher, err := channelCipherFromEnv(getenv)
	if err != nil {
		return err
	}
	ch, err := newPayOSChannel(cipher, key)
	if err != nil {
		return err
	}
	return withConn(getenv, func(ctx context.Context, conn *pgx.Conn) error {
		return insertPayOSChannel(ctx, conn, *hostID, ch, stdout)
	})
}

// readChecksumKey takes the key from stdin, trimmed. Its errors never repeat what was read.
func readChecksumKey(stdin io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(stdin, maxChecksumKeyInput+1))
	if err != nil {
		return nil, fmt.Errorf("read checksum key on stdin: %w", err)
	}
	defer clear(raw)
	key := bytes.TrimSpace(raw)
	if len(raw) > maxChecksumKeyInput || !checksumKeyPattern.Match(key) {
		return nil, errors.New("checksum key on stdin must be 32-128 characters of [A-Za-z0-9+/=_-], nothing else")
	}
	return bytes.Clone(key), nil
}

// channelCipherFromEnv builds the AES-GCM wrapper from PAYMENT_KEY_ENC_KEY (base64, 32 bytes).
func channelCipherFromEnv(getenv func(string) string) (*payment.ChannelKeyCipher, error) {
	raw := getenv(payment.EnvChannelKeyEncKey)
	if raw == "" {
		return nil, fmt.Errorf("%s is required (the same value the api uses)", payment.EnvChannelKeyEncKey)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid base64", payment.EnvChannelKeyEncKey)
	}
	defer clear(key)
	cipher, err := payment.NewChannelKeyCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", payment.EnvChannelKeyEncKey, err)
	}
	return cipher, nil
}

// newPayOSChannel draws a random URL token and wraps the checksum key.
func newPayOSChannel(cipher *payment.ChannelKeyCipher, checksumKey []byte) (payOSChannel, error) {
	seed := make([]byte, channelTokenBytes)
	if _, err := rand.Read(seed); err != nil {
		return payOSChannel{}, fmt.Errorf("random token: %w", err)
	}
	blob, err := cipher.Encrypt(checksumKey)
	if err != nil {
		return payOSChannel{}, fmt.Errorf("wrap checksum key: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(seed)
	return payOSChannel{token: token, tokenHash: payment.ChannelTokenHash(token), keyBlob: blob}, nil
}

// insertPayOSChannel writes the row, then prints the webhook path once. The token cannot be
// recovered later: the database holds only its SHA-256.
func insertPayOSChannel(ctx context.Context, db execer, hostID int64, ch payOSChannel, stdout io.Writer) error {
	tag, err := db.Exec(ctx, insertPayOSChannelSQL, ch.tokenHash, hostID, ch.keyBlob)
	if err != nil {
		return fmt.Errorf("insert payos channel: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("host %d does not exist: no channel created", hostID)
	}
	_, err = fmt.Fprintf(stdout, "host_id=%d\nwebhook_path=/webhooks/payos/%s\n", hostID, ch.token)
	return err
}
