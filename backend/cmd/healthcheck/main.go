// Command healthcheck is a tiny static binary for the distroless/static api image, which has no
// shell or curl: `HEALTHCHECK CMD ["/healthcheck"]` probes /healthz and exits 0 (healthy) or 1.
// HEALTHCHECK_URL overrides the target (default the local API). It never prints response bodies.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"
)

const (
	defaultURL = "http://127.0.0.1:8080/healthz"
	timeout    = 3 * time.Second
)

func main() {
	url := os.Getenv("HEALTHCHECK_URL")
	if url == "" {
		url = defaultURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := check(ctx, url, http.DefaultClient); err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		os.Exit(1)
	}
}

// check GETs url and returns an error unless the status is 2xx.
func check(ctx context.Context, url string, client *http.Client) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			fmt.Fprintln(os.Stderr, "healthcheck: close body:", cerr)
		}
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unhealthy: status %d", resp.StatusCode)
	}
	return nil
}
