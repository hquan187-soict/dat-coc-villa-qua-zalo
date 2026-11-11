// Command payossim sends ONE signed PayOS-shaped webhook to a local VillaSync API, so the deposit
// flow can be exercised without money and without a PayOS account. TEST TOOL ONLY.
//
// The API is not relaxed in any way: it verifies this webhook exactly as a real one, with the
// checksum key of a channel created by `hostctl add-payos-channel`. The only fake part is the
// sender. Two fences keep it away from a real system (loopback_fence.go):
//   - the target must be http://127.0.0.1, http://localhost or http://api:8080, path /webhooks/payos/
//   - APP_ENV must be dev or staging
//
// Usage (checksum key on stdin, never a flag):
//
//	APP_ENV=staging payossim -url http://127.0.0.1:8080/webhooks/payos/<token> \
//	    -amount 360000 -description "VS7K2M9QPA" -account 0011001234567 < checksum-key-file
//
// -at shifts the signed transfer time: "-20m" (relative) or "2026-11-13 16:30:00" (Vietnam time).
// -reference repeats a bank reference, which is how a duplicate delivery is simulated.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var (
	errRefused     = errors.New("refused")
	errNotAccepted = errors.New("the API did not accept the webhook")
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdin, os.Stdout, nil)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "payossim:", err)
		os.Exit(1)
	}
}

// run checks both fences and every input before a connection is opened. rt replaces the guarded
// transport in tests only.
func run(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout io.Writer, rt http.RoundTripper) error {
	fs := flag.NewFlagSet("payossim", flag.ContinueOnError)
	rawURL := fs.String("url", "", "webhook URL on this machine, including the channel token")
	amount := fs.Int64("amount", 0, "amount received, VND")
	description := fs.String("description", "", "transfer content (carries the VS… or VF… code)")
	account := fs.String("account", "", "receiving account number")
	reference := fs.String("reference", "", "bank reference (default: random; repeat one to simulate a duplicate)")
	at := fs.String("at", "", `signed transfer time: "-20m" or "2006-01-02 15:04:05" Vietnam time (default: now)`)
	orderCode := fs.Int64("order-code", 0, "PayOS order code (default: derived from the clock)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := checkEnv(getenv); err != nil {
		return err
	}
	target, err := checkTarget(*rawURL)
	if err != nil {
		return err
	}
	now := time.Now()
	txAt, err := parseAt(*at, now)
	if err != nil {
		return err
	}
	if *amount <= 0 || *description == "" {
		return errors.New("-amount (> 0) and -description are required")
	}
	key, err := readChecksumKey(stdin)
	if err != nil {
		return err
	}
	defer clear(key)

	tr := transfer{Amount: *amount, Description: *description, Account: *account, Reference: *reference, At: txAt, OrderCode: *orderCode}
	if tr.Reference == "" {
		if tr.Reference, err = randomReference(); err != nil {
			return err
		}
	}
	if tr.OrderCode == 0 {
		tr.OrderCode = now.UnixMilli() % 1_000_000_000_000
	}
	body, err := signedBody(key, tr)
	if err != nil {
		return err
	}
	status, answer, err := post(ctx, newClient(rt), target, body)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(stdout, "http_status=%d\nreference=%s\nresponse=%s\n", status, tr.Reference, answer); err != nil {
		return err
	}
	if status < 200 || status > 299 {
		return errNotAccepted
	}
	return nil
}
