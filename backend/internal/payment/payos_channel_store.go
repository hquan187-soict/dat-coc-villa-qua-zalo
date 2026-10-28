package payment

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5"
)

var ErrUnknownChannel = errors.New("unknown or revoked payment channel")

// channelTokenPattern: unguessable URL-safe token (>= 32 chars) issued per Host channel.
var channelTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)

// Pre-tenant lookup: the webhook URL token selects the Host before any RLS scope exists.
// payos_channels has no RLS; it stores only SHA-256(token) and the AES-GCM-wrapped key.
const selectPayOSChannelSQL = `SELECT host_id, checksum_key_enc FROM payos_channels WHERE token_sha256 = $1 AND revoked_at IS NULL`

// RowQuerier is the subset of pgxpool.Pool needed for single-row reads (mockable).
type RowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PayOSChannel is one Host's PayOS integration: whose RLS scope to use + key to verify with.
type PayOSChannel struct {
	HostID      int64
	ChecksumKey []byte
}

type PayOSChannelStore struct {
	db     RowQuerier
	cipher *ChannelKeyCipher
}

func NewPayOSChannelStore(db RowQuerier, c *ChannelKeyCipher) *PayOSChannelStore {
	return &PayOSChannelStore{db: db, cipher: c}
}

// ChannelTokenHash is what gets stored and looked up; the raw token never touches the DB.
func ChannelTokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ResolvePayOSChannel maps a webhook URL token to its Host and checksum key.
// Malformed, unknown and revoked tokens all return ErrUnknownChannel (-> 401).
func (s *PayOSChannelStore) ResolvePayOSChannel(ctx context.Context, token string) (PayOSChannel, error) {
	if !channelTokenPattern.MatchString(token) {
		return PayOSChannel{}, ErrUnknownChannel
	}
	var ch PayOSChannel
	var blob []byte
	if err := s.db.QueryRow(ctx, selectPayOSChannelSQL, ChannelTokenHash(token)).Scan(&ch.HostID, &blob); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PayOSChannel{}, ErrUnknownChannel
		}
		return PayOSChannel{}, fmt.Errorf("select payos channel: %w", err)
	}
	key, err := s.cipher.Decrypt(blob)
	if err != nil {
		return PayOSChannel{}, fmt.Errorf("channel host %d: %w", ch.HostID, err)
	}
	ch.ChecksumKey = key
	return ch, nil
}
