// Command hostctl bootstraps the first Host for ops (W2): the OAuth web login requires a host +
// a host_members row to already exist. Usage:
//
//	DATABASE_URL=... hostctl add-host -name "Chu nha" -email a@x.vn -user-id 7770001
//
// -user-id is the Zalo user id that will own this host (from cmd/zaloprobe / U2).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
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

func run(args []string, getenv func(string) string, stdout *os.File) error {
	if len(args) == 0 || args[0] != "add-host" {
		return errors.New("usage: hostctl add-host -name <n> -email <e> -user-id <zalo id>")
	}
	fs := flag.NewFlagSet("add-host", flag.ContinueOnError)
	name := fs.String("name", "", "host display name")
	email := fs.String("email", "", "host contact email (unique)")
	userID := fs.String("user-id", "", "Zalo user id of the owning Host")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *name == "" || *email == "" || !userIDPattern.MatchString(*userID) {
		return errors.New("-name, -email and a valid -user-id are required")
	}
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
	defer func() { _ = conn.Close(ctx) }()
	return addHost(ctx, conn, *name, *email, *userID, stdout)
}

const (
	insertHostSQL    = `INSERT INTO hosts (name, email) VALUES ($1, $2) RETURNING id`
	setHostRLSSQL    = `SELECT set_config('app.current_host_id', $1::text, true)`
	insertMemberSQL2 = `INSERT INTO host_members (host_id, user_id, display_name, role) VALUES ($1, $2, $3, 'host')`
)

// addHost inserts the host, then (inside its RLS scope) the owning host_members row, in one txn.
func addHost(ctx context.Context, conn *pgx.Conn, name, email, userID string, stdout *os.File) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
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
	_, err = fmt.Fprintf(stdout, "host_id=%d\n", hostID)
	return err
}
