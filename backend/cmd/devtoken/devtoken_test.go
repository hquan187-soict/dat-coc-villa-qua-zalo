package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

func noEnv(string) string { return "" }

// gen-key writes a 0600 seed file and prints only the public "kid:key" line for the API env.
func TestGenKeyThenIssue(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "dev.key")
	var out bytes.Buffer
	if err := run([]string{"-gen-key", keyFile, "-kid", "dev1"}, noEnv, &out); err != nil {
		t.Fatalf("gen-key: %v", err)
	}
	st, err := os.Stat(keyFile)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v mode=%v", err, st)
	}
	seed, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	pubLine := strings.TrimSpace(out.String())
	if strings.Contains(pubLine, strings.TrimSpace(string(seed))) {
		t.Fatalf("gen-key printed the private seed")
	}
	keys, err := auth.ParseKeySet(pubLine)
	if err != nil {
		t.Fatalf("printed line is not a key set entry: %v", err)
	}

	out.Reset()
	if err := run([]string{"-key-file", keyFile, "-kid", "dev1", "-sub", "ctv_1", "-hid", "3", "-role", "ctv"}, noEnv, &out); err != nil {
		t.Fatalf("issue: %v", err)
	}
	p, err := auth.NewVerifier(keys).Verify(strings.TrimSpace(out.String()))
	if err != nil || p != (auth.Principal{Subject: "ctv_1", HostID: 3, Role: tenant.RoleCTV}) {
		t.Fatalf("Verify = %+v, %v", p, err)
	}
}

// gen-key never overwrites an existing key file.
func TestGenKey_RefusesOverwrite(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "dev.key")
	if err := os.WriteFile(keyFile, []byte("keep"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	if err := run([]string{"-gen-key", keyFile, "-kid", "dev1"}, noEnv, &bytes.Buffer{}); err == nil {
		t.Fatal("want error on existing file")
	}
}

func TestIssue_Rejects(t *testing.T) {
	cases := map[string][]string{
		"no key source":  {"-kid", "dev1", "-sub", "a", "-hid", "1", "-role", "host"},
		"ttl over 15m":   {"-kid", "dev1", "-sub", "a", "-hid", "1", "-role", "host", "-ttl", "16m"},
		"role admin":     {"-kid", "dev1", "-sub", "a", "-hid", "1", "-role", "admin"},
		"unknown flag":   {"-secret", "x"},
		"positional arg": {"extra"},
	}
	env := func(k string) string {
		if k == privateKeyEnv {
			return "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
		}
		return ""
	}
	for name, args := range cases {
		getenv := env
		if name == "no key source" {
			getenv = noEnv
		}
		if err := run(args, getenv, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
