package main

import (
	"os"
	"strings"
	"testing"
)

// Every case here must be refused BEFORE a connection is attempted: the DSN points nowhere, so a
// case that got past validation would fail with a connect error instead of the expected message.
func TestRun_RefusesBadInputBeforeConnecting(t *testing.T) {
	const deadDSN = "postgres://nobody:nopw@127.0.0.1:1/none?connect_timeout=1"
	valid := []string{"add-host", "-name", "Villa Soc Son", "-email", "host@example.vn", "-user-id", "1234567890123456789"}

	cases := []struct {
		name    string
		args    []string
		dsn     string
		wantMsg string
	}{
		{"no subcommand", nil, deadDSN, "usage: hostctl add-host"},
		{"unknown subcommand", []string{"drop-host"}, deadDSN, "usage: hostctl add-host"},
		{"missing name", []string{"add-host", "-email", "a@x.vn", "-user-id", "777"}, deadDSN, "are required"},
		{"missing email", []string{"add-host", "-name", "A", "-user-id", "777"}, deadDSN, "are required"},
		{"missing user id", []string{"add-host", "-name", "A", "-email", "a@x.vn"}, deadDSN, "are required"},
		{"user id with space", []string{"add-host", "-name", "A", "-email", "a@x.vn", "-user-id", "77 7"}, deadDSN, "are required"},
		{"user id with quote", []string{"add-host", "-name", "A", "-email", "a@x.vn", "-user-id", "7';--"}, deadDSN, "are required"},
		{"user id too long", []string{"add-host", "-name", "A", "-email", "a@x.vn", "-user-id", strings.Repeat("7", 65)}, deadDSN, "are required"},
		{"unknown flag", append([]string{"add-host", "-role", "admin"}, valid[1:]...), deadDSN, "flag provided but not defined"},
		{"no DATABASE_URL", valid, "", "DATABASE_URL is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string {
				if key == "DATABASE_URL" {
					return tc.dsn
				}
				return ""
			}
			err := run(tc.args, getenv, os.Stdout)
			if err == nil {
				t.Fatalf("run(%q) = nil, want an error containing %q", tc.args, tc.wantMsg)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("run(%q) = %q, want it to contain %q", tc.args, err, tc.wantMsg)
			}
		})
	}
}

// A connect failure must name the step and must not echo the DSN (it carries the owner password).
func TestRun_ConnectErrorDoesNotLeakDSN(t *testing.T) {
	const secret = "s3cr3t-owner-pw"
	dsn := "postgres://villasync:" + secret + "@127.0.0.1:1/villasync?connect_timeout=1"
	args := []string{"add-host", "-name", "A", "-email", "a@x.vn", "-user-id", "777"}

	err := run(args, func(string) string { return dsn }, os.Stdout)
	if err == nil {
		t.Fatal("run against a closed port = nil, want a connect error")
	}
	if !strings.HasPrefix(err.Error(), "connect: ") {
		t.Fatalf("error = %q, want it to start with %q", err, "connect: ")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("connect error leaks the DSN password: %q", err)
	}
}
