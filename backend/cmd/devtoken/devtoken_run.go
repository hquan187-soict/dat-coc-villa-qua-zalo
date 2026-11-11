package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const privateKeyEnv = "DEVTOKEN_PRIVATE_KEY"

var errUsage = errors.New("usage")

type options struct {
	genKey, keyFile, kid, sub, role string
	hid                             int64
	ttl                             time.Duration
}

func run(args []string, getenv func(string) string, out io.Writer) error {
	o, err := parseFlags(args)
	if err != nil {
		return err
	}
	if o.genKey != "" {
		return genKey(o, out)
	}
	priv, err := loadPrivateKey(o.keyFile, getenv)
	if err != nil {
		return err
	}
	p := auth.Principal{Subject: o.sub, HostID: o.hid, Role: tenant.Role(o.role)}
	raw, err := auth.IssueToken(priv, o.kid, p, time.Now(), o.ttl)
	if err != nil {
		return fmt.Errorf("issue (sub/hid/role/kid/ttl ≤ %s): %w", auth.MaxTokenLifetime, err)
	}
	_, err = fmt.Fprintln(out, raw)
	return err
}

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("devtoken", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.genKey, "gen-key", "", "write a new private seed to this path (0600) and print kid:pub")
	fs.StringVar(&o.keyFile, "key-file", "", "file holding the base64 private seed (else $"+privateKeyEnv+")")
	fs.StringVar(&o.kid, "kid", "", "key id, must match AUTH_JWT_PUBLIC_KEYS")
	fs.StringVar(&o.sub, "sub", "", "user id")
	fs.Int64Var(&o.hid, "hid", 0, "host id")
	fs.StringVar(&o.role, "role", "", "host|ctv")
	fs.DurationVar(&o.ttl, "ttl", auth.MaxTokenLifetime, "token lifetime (≤ 15m)")
	if err := fs.Parse(args); err != nil {
		return options{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("%w: unexpected arguments", errUsage)
	}
	return o, nil
}

// genKey creates the seed file exclusively (never overwrites) and prints only the public half.
func genKey(o options, out io.Writer) (err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("generate key: %w", err)
	}
	if _, err := auth.ParseKeySet(o.kid + ":" + auth.EncodePublicKey(pub)); err != nil {
		return fmt.Errorf("kid: %w", err)
	}
	f, err := os.OpenFile(o.genKey, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create key file: %w", err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close key file: %w", cerr))
		}
	}()
	if _, err := fmt.Fprintln(f, base64.StdEncoding.EncodeToString(priv.Seed())); err != nil {
		return fmt.Errorf("write key file: %w", err)
	}
	_, err = fmt.Fprintf(out, "%s:%s\n", o.kid, auth.EncodePublicKey(pub))
	return err
}

func loadPrivateKey(keyFile string, getenv func(string) string) (ed25519.PrivateKey, error) {
	if keyFile != "" {
		b, err := os.ReadFile(keyFile) //nolint:gosec // dev tool reads the operator-chosen key path
		if err != nil {
			return nil, fmt.Errorf("read key file: %w", err)
		}
		return auth.ParsePrivateSeed(string(b))
	}
	if v := getenv(privateKeyEnv); v != "" {
		return auth.ParsePrivateSeed(v)
	}
	return nil, fmt.Errorf("%w: need -key-file or $%s", errUsage, privateKeyEnv)
}
