package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	probeToken  = "probe-zalo-token-XYZ"
	probeSecret = "probe-app-secret-0123456789"
	probeUserID = "4440009998887776665"
)

func TestRun_PrintsShapeOnly(t *testing.T) {
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("access_token") != probeToken || r.Header.Get("appsecret_proof") == "" {
			t.Errorf("headers missing")
		}
		if _, err := w.Write([]byte(`{"id":"` + probeUserID + `","error":0,"name":"Nguyen Van A"}`)); err != nil {
			t.Errorf("write: %v", err)
		}
	}))
	defer graph.Close()
	env := map[string]string{"ZALO_APP_SECRET": probeSecret, "ZALO_GRAPH_BASE_URL": graph.URL}
	out := &bytes.Buffer{}
	err := run(context.Background(), strings.NewReader(probeToken+"\n"), out, func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	got := out.String()
	for _, want := range []string{"http_status=200", "error_code=0", "has_id=true", "id_len=19", "verdict=ok"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q: %q", want, got)
		}
	}
	for _, secret := range []string{probeToken, probeSecret, probeUserID, "Nguyen"} {
		if strings.Contains(got, secret) {
			t.Fatalf("output leaks %q: %q", secret, got)
		}
	}
}

func TestRun_RejectsMissingInput(t *testing.T) {
	env := map[string]string{"ZALO_APP_SECRET": probeSecret}
	if err := run(context.Background(), strings.NewReader("\n"), &bytes.Buffer{}, func(k string) string { return env[k] }); err == nil {
		t.Fatal("empty token accepted")
	}
	if err := run(context.Background(), strings.NewReader(probeToken), &bytes.Buffer{}, func(string) string { return "" }); err == nil {
		t.Fatal("missing secret accepted")
	}
}
