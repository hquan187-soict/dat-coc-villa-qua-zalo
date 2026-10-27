// Command cccdrotate re-encrypts stored citizen-ID (CCCD) ciphertexts from the current AES-256-GCM
// key to the next one, bumping the AAD version. It is an ops job run once per rotation, like
// migrate. It decrypts each row in RAM with the current key and re-encrypts with the next; plaintext
// is never written to disk or logs. The run is idempotent and resumable: a row already on the next
// version is skipped, so an interrupted run can simply be re-run.
//
//	DATABASE_URL=... CCCD_ENC_KEY=... CCCD_HMAC_KEY=... CCCD_ENC_KEY_NEXT=... \
//	  cccdrotate -from-version v1 -to-version v2
//
// Set CCCD_HMAC_KEY_NEXT only to also rotate the blind-index key (recomputes id_number_hmac).
// Connect as a role that reads EVERY booking (owner/superuser), not the RLS-scoped app role.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
)

const (
	envEncKeyNext = "CCCD_ENC_KEY_NEXT"
	envMacKeyNext = "CCCD_HMAC_KEY_NEXT"
	runTimeout    = 30 * time.Minute
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(os.Args[1:], os.Getenv, log); err != nil {
		fmt.Fprintln(os.Stderr, "cccdrotate:", err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string, log *slog.Logger) error {
	fs := flag.NewFlagSet("cccdrotate", flag.ContinueOnError)
	fromVer := fs.String("from-version", cccdvault.DefaultVersion, "current AAD version of stored rows")
	toVer := fs.String("to-version", "v2", "AAD version to rotate rows to")
	batch := fs.Int("batch", defaultBatchLimit, "rows fetched per batch")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *fromVer == *toVer {
		return errors.New("-from-version and -to-version must differ")
	}
	if *batch <= 0 {
		return errors.New("-batch must be positive")
	}
	dsn := getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}

	cur, next, reHMAC, err := buildVaults(getenv, *fromVer, *toVer)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	rot := &Rotator{db: pool, cur: cur, next: next, batch: *batch, reHMAC: reHMAC}
	res, err := rot.Run(ctx)
	log.InfoContext(ctx, "cccd rotation finished",
		"from", *fromVer, "to", *toVer, "rehmac", reHMAC,
		"scanned", res.Scanned, "rotated", res.Rotated, "skipped", res.Skipped, "conflicted", res.Conflicted)
	if err == nil && res.Conflicted > 0 {
		// Those rows still sit on the OLD key. Exit non-zero so nobody retires that key yet.
		return fmt.Errorf("%d booking(s) changed during the rotation and were left untouched: run the same command again", res.Conflicted)
	}
	return err
}

// buildVaults loads the current keys (CCCD_ENC_KEY/CCCD_HMAC_KEY) and the next enc key
// (CCCD_ENC_KEY_NEXT), reusing the current HMAC key unless CCCD_HMAC_KEY_NEXT is set. Decoded key
// bytes are wiped once the vaults hold their own copies. reHMAC is true iff the HMAC key changed.
func buildVaults(getenv func(string) string, fromVer, toVer string) (cur, next *cccdvault.Vault, reHMAC bool, err error) {
	enc, err := decodeKey(getenv, cccdvault.EnvEncKey)
	if err != nil {
		return nil, nil, false, err
	}
	defer clear(enc)
	mac, err := decodeKey(getenv, cccdvault.EnvMacKey)
	if err != nil {
		return nil, nil, false, err
	}
	defer clear(mac)
	encNext, err := decodeKey(getenv, envEncKeyNext)
	if err != nil {
		return nil, nil, false, err
	}
	defer clear(encNext)

	macNext := mac
	if getenv(envMacKeyNext) != "" {
		macNext, err = decodeKey(getenv, envMacKeyNext)
		if err != nil {
			return nil, nil, false, err
		}
		defer clear(macNext)
		reHMAC = true
	}

	cur, err = cccdvault.NewVaultVersion(enc, mac, fromVer)
	if err != nil {
		return nil, nil, false, fmt.Errorf("current vault: %w", err)
	}
	next, err = cccdvault.NewVaultVersion(encNext, macNext, toVer)
	if err != nil {
		return nil, nil, false, fmt.Errorf("next vault: %w", err)
	}
	return cur, next, reHMAC, nil
}

func decodeKey(getenv func(string) string, name string) ([]byte, error) {
	raw := getenv(name)
	if raw == "" {
		return nil, fmt.Errorf("%s: %w", name, cccdvault.ErrMissingKey)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: not valid base64: %w", name, cccdvault.ErrInvalidKey)
	}
	if len(key) != cccdvault.KeySize {
		clear(key)
		return nil, fmt.Errorf("%s: %w", name, cccdvault.ErrInvalidKey)
	}
	return key, nil
}
