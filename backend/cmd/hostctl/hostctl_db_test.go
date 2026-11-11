package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
)

const (
	hostctlTestDB     = "villasync_hostctl_test"
	dropHostctlDBSQL  = `DROP DATABASE IF EXISTS villasync_hostctl_test WITH (FORCE)`
	createHostctlDB   = `CREATE DATABASE villasync_hostctl_test`
	countHostRoleSQL  = `SELECT count(*) FROM host_members WHERE host_id = $1 AND user_id = $2 AND role = 'host'`
	syntheticWrapSeed = "0123456789abcdef0123456789abcdef"
	syntheticPayOSKey = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
)

func TestHostctl_EndToEndAgainstPostgres(t *testing.T) {
	adminDSN := os.Getenv("TEST_DATABASE_URL")
	if adminDSN == "" {
		t.Skip("needs Postgres: set TEST_DATABASE_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	if _, err := admin.Exec(ctx, dropHostctlDBSQL); err != nil {
		if cErr := admin.Close(ctx); cErr != nil {
			t.Errorf("close admin: %v", cErr)
		}
		t.Fatalf("drop old test db: %v", err)
	}
	if _, err := admin.Exec(ctx, createHostctlDB); err != nil {
		if cErr := admin.Close(ctx); cErr != nil {
			t.Errorf("close admin: %v", cErr)
		}
		t.Fatalf("create test db: %v", err)
	}
	if err := admin.Close(ctx); err != nil {
		t.Fatalf("close admin: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		c, cErr := pgx.Connect(cctx, adminDSN)
		if cErr == nil {
			if _, dErr := c.Exec(cctx, dropHostctlDBSQL); dErr != nil {
				t.Errorf("cleanup drop db: %v", dErr)
			}
			if clErr := c.Close(cctx); clErr != nil {
				t.Errorf("cleanup close: %v", clErr)
			}
		}
	})

	poolCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	poolCfg.ConnConfig.Database = hostctlTestDB
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	files, err := filepath.Glob(filepath.Join("..", "..", "..", "infra", "migrations", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("find migrations: %v", err)
	}
	sort.Strings(files)
	for _, f := range files {
		sqlBytes, rErr := os.ReadFile(f)
		if rErr != nil {
			t.Fatalf("read %s: %v", f, rErr)
		}
		if _, eErr := pool.Exec(ctx, string(sqlBytes)); eErr != nil {
			t.Fatalf("apply %s: %v", f, eErr)
		}
	}

	parsedDSN, err := url.Parse(adminDSN)
	if err != nil {
		t.Fatalf("url parse dsn: %v", err)
	}
	parsedDSN.Path = "/" + hostctlTestDB
	testDSN := parsedDSN.String()
	wrapB64 := base64.StdEncoding.EncodeToString([]byte(syntheticWrapSeed))
	getenv := func(k string) string {
		switch k {
		case "DATABASE_URL":
			return testDSN
		case payment.EnvChannelKeyEncKey:
			return wrapB64
		default:
			return ""
		}
	}

	var out bytes.Buffer
	if err := dispatch([]string{"add-host", "-name", "Villa Hồ Tràm", "-email", "host@test.local", "-user-id", "zalo_777"}, getenv, strings.NewReader(""), &out); err != nil {
		t.Fatalf("add-host: %v", err)
	}
	if strings.TrimSpace(out.String()) != "host_id=1" {
		t.Fatalf("add-host stdout = %q, want host_id=1", out.String())
	}

	var memberCount int
	if err := pool.QueryRow(ctx, countHostRoleSQL, int64(1), "zalo_777").Scan(&memberCount); err != nil || memberCount != 1 {
		t.Fatalf("member count = %d, err = %v", memberCount, err)
	}

	out.Reset()
	if err := dispatch([]string{"add-payos-channel", "-host-id", "1"}, getenv, strings.NewReader(syntheticPayOSKey+"\n"), &out); err != nil {
		t.Fatalf("add-payos-channel: %v", err)
	}
	const prefix = "host_id=1\nwebhook_path=/webhooks/payos/"
	if !strings.HasPrefix(out.String(), prefix) {
		t.Fatalf("channel stdout = %q", out.String())
	}
	token := strings.TrimSpace(strings.TrimPrefix(out.String(), prefix))

	cipher, err := payment.NewChannelKeyCipher([]byte(syntheticWrapSeed))
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	ch, err := payment.NewPayOSChannelStore(pool, cipher).ResolvePayOSChannel(ctx, token)
	if err != nil {
		t.Fatalf("ResolvePayOSChannel: %v", err)
	}
	if ch.HostID != 1 || string(ch.ChecksumKey) != syntheticPayOSKey {
		t.Fatalf("channel = (host=%d, keyLen=%d)", ch.HostID, len(ch.ChecksumKey))
	}

	out.Reset()
	if err := dispatch([]string{"add-payos-channel", "-host-id", "999"}, getenv, strings.NewReader(syntheticPayOSKey), &out); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("unknown host-id = %v, want does not exist", err)
	}
}
