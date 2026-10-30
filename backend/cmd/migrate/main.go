// Command migrate applies versioned SQL migrations from infra/migrations to the DATABASE_URL
// target, idempotently and under a session advisory lock. It is the run-once deploy step (TASK 1,
// decision D2) that fixes schema drift: docker-entrypoint-initdb.d only seeds an EMPTY data dir, so
// an existing Postgres volume never receives migrations added later (009..013) -> web login 500.
//
//	DATABASE_URL=... migrate up                 # apply every missing migration
//	DATABASE_URL=... migrate status             # list each migration: applied / pending / DRIFT
//	DATABASE_URL=... migrate up -dir ./infra/migrations
//
// Migration file content is never printed; on drift only the version is reported.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultDir = "infra/migrations"

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string, stdout *os.File) error {
	if len(args) == 0 {
		return errors.New("usage: migrate <up|status> [-dir <path>]")
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	dir := fs.String("dir", defaultDir, "directory of *.sql migrations")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	dsn := getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()

	switch cmd {
	case "up":
		n, err := Up(ctx, pool, *dir)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "applied %d migration(s)\n", n)
		return err
	case "status":
		rows, err := Status(ctx, pool, *dir)
		if err != nil {
			return err
		}
		return printStatus(stdout, rows)
	default:
		return fmt.Errorf("unknown command %q (want up|status)", cmd)
	}
}

func printStatus(stdout *os.File, rows []statusRow) error {
	for _, r := range rows {
		state := "pending"
		switch {
		case r.drift:
			state = "DRIFT"
		case r.applied:
			state = "applied"
		}
		if _, err := fmt.Fprintf(stdout, "%-8s %s\n", state, r.version); err != nil {
			return err
		}
	}
	return nil
}
