package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func listen(t *testing.T) net.Listener {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return ln
}

func waitStarted(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler never started")
	}
}

func get(ctx context.Context, url string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, resp.Body.Close()
}

// Cancel ctx while a request is in flight -> the request still completes, Serve returns nil.
func TestServe_GracefulShutdownDrainsInFlight(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	})
	ln := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := NewHTTPServer(ctx, ln.Addr().String(), h, nil)
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, srv, ln, 5*time.Second) }()

	got := make(chan int, 1)
	go func() {
		code, err := get(context.Background(), "http://"+ln.Addr().String()+"/")
		if err != nil {
			code = -1
		}
		got <- code
	}()
	waitStarted(t, started)
	cancel()
	time.Sleep(50 * time.Millisecond) // let Shutdown close the listener
	close(release)
	if code := <-got; code != http.StatusOK {
		t.Fatalf("in-flight request code=%d", code)
	}
	if err := <-served; err != nil {
		t.Fatalf("Serve = %v; want nil", err)
	}
}

// A handler that outlives the grace period -> Serve reports the deadline, not nil.
func TestServe_GraceExceeded(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	h := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
	})
	ln := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := NewHTTPServer(ctx, ln.Addr().String(), h, nil)
	served := make(chan error, 1)
	go func() { served <- Serve(ctx, srv, ln, 100*time.Millisecond) }()
	go func() {
		if _, err := get(context.Background(), "http://"+ln.Addr().String()+"/"); err != nil {
			return // connection closed by forced shutdown is expected
		}
	}()
	waitStarted(t, started)
	cancel()
	if err := <-served; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Serve = %v; want DeadlineExceeded", err)
	}
}

func TestNewHTTPServer_Timeouts(t *testing.T) {
	srv := NewHTTPServer(context.Background(), ":0", http.NotFoundHandler(), nil)
	if srv.ReadHeaderTimeout <= 0 || srv.ReadTimeout <= 0 || srv.WriteTimeout <= 0 || srv.IdleTimeout <= 0 || srv.MaxHeaderBytes <= 0 {
		t.Fatalf("missing timeouts: %+v", srv)
	}
}
