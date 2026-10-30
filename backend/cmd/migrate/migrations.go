package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type migration struct {
	version  string // file name without .sql, e.g. "013_web_sessions"
	sql      string
	checksum []byte // sha256 of the raw file bytes
	selfTxn  bool   // file opens its own BEGIN -> run verbatim, never nest a txn (N5)
}

var beginRe = regexp.MustCompile(`(?im)^\s*BEGIN\s*;`)

// readMigrations loads *.sql from dir in filename order, each with its sha256 checksum. Filenames
// carry the monotonic version prefix (001.., 013..), so lexical order is apply order.
func readMigrations(dir string) ([]migration, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return nil, fmt.Errorf("glob migrations: %w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no migrations found in %s", dir)
	}
	sort.Strings(files)
	out := make([]migration, 0, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filepath.Base(f), err)
		}
		sum := sha256.Sum256(b)
		out = append(out, migration{
			version:  strings.TrimSuffix(filepath.Base(f), ".sql"),
			sql:      string(b),
			checksum: sum[:],
			selfTxn:  beginRe.Match(b),
		})
	}
	return out, nil
}
