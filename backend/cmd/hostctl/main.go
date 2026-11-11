// Command hostctl bootstraps the first Host for ops: the OAuth web login requires a host +
// a host_members row to already exist. Usage:
//
//	DATABASE_URL=... hostctl add-host -name "Chu nha" -email a@x.vn -user-id 7770001
//	DATABASE_URL=... PAYMENT_KEY_ENC_KEY=... hostctl add-payos-channel -host-id 1 < checksum-key-file
//
// -user-id is the Zalo user id that will own this host (from cmd/zaloprobe).
// add-payos-channel creates the webhook channel of one Host: it reads the PayOS checksum
// key from stdin, stores it AES-GCM-wrapped next to SHA-256(token), and prints the webhook path
// once (add_payos_channel.go).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
)

var userIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "hostctl:", err)
		os.Exit(1)
	}
}

const usage = "usage: hostctl add-host -name <n> -email <e> -user-id <zalo id>\n" +
	"       hostctl add-payos-channel -host-id <n> < checksum-key-file"

func run(args []string, getenv func(string) string, stdout *os.File) error {
	return dispatch(args, getenv, os.Stdin, stdout)
}

func dispatch(args []string, getenv func(string) string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "add-host":
		return runAddHost(args[1:], getenv, stdout)
	case "add-payos-channel":
		return runAddPayOSChannel(args[1:], getenv, stdin, stdout)
	default:
		return errors.New(usage)
	}
}

func runAddHost(args []string, getenv func(string) string, stdout io.Writer) error {
	fs := flag.NewFlagSet("add-host", flag.ContinueOnError)
	name := fs.String("name", "", "host display name")
	email := fs.String("email", "", "host contact email (unique)")
	userID := fs.String("user-id", "", "Zalo user id of the owning Host")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" || *email == "" || !userIDPattern.MatchString(*userID) {
		return errors.New("-name, -email and a valid -user-id are required")
	}
	return withConn(getenv, func(ctx context.Context, conn *pgx.Conn) error {
		return addHost(ctx, conn, *name, *email, *userID, stdout)
	})
}

// withConn opens the DATABASE_URL connection (10 s budget for the whole command), runs fn and
// closes it. A connect error names the step and never echoes the DSN.
func withConn(getenv func(string) string, fn func(ctx context.Context, conn *pgx.Conn) error) (err error) {
	dsn := getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		if cErr := conn.Close(ctx); cErr != nil {
			err = errors.Join(err, fmt.Errorf("close: %w", cErr))
		}
	}()
	return fn(ctx, conn)
}

const (
	insertHostSQL    = `INSERT INTO hosts (name, email) VALUES ($1, $2) RETURNING id`
	setHostRLSSQL    = `SELECT set_config('app.current_host_id', $1::text, true)`
	insertMemberSQL2 = `INSERT INTO host_members (host_id, user_id, display_name, role) VALUES ($1, $2, $3, 'host')`
)

// addHost inserts the host, then (inside its RLS scope) the owning host_members row, in one txn.
func addHost(ctx context.Context, conn *pgx.Conn, name, email, userID string, stdout io.Writer) (err error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
		}
	}()
	var hostID int64
	if err := tx.QueryRow(ctx, insertHostSQL, name, email).Scan(&hostID); err != nil {
		return fmt.Errorf("insert host: %w", err)
	}
	if _, err := tx.Exec(ctx, setHostRLSSQL, fmt.Sprint(hostID)); err != nil {
		return fmt.Errorf("set rls: %w", err)
	}
	if _, err := tx.Exec(ctx, insertMemberSQL2, hostID, userID, name); err != nil {
		return fmt.Errorf("insert membership: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	_, err = fmt.Fprintf(stdout, "host_id=%d\n", hostID)
	return err
}
