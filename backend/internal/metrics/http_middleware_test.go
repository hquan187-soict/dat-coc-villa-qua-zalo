package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The middleware labels by the matched route pattern, not the raw path (no id leaks).
func TestMiddleware_RecordsRoutePatternNotPath(t *testing.T) {
	m := New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/holds/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := m.Middleware(mux)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/holds/987654321", nil))
	body := scrape(t, m)
	if !strings.Contains(body, `route="GET /api/holds/{id}"`) || strings.Contains(body, "987654321") {
		t.Fatalf("route label wrong: %s", firstLines(body, "http_request_duration"))
	}
	if !strings.Contains(body, `code_class="2xx"`) {
		t.Fatalf("missing code class: %s", firstLines(body, "http_request_duration"))
	}
}

// An unmatched path is bucketed as "unmatched", never recorded as the raw path.
func TestMiddleware_UnmatchedRoute(t *testing.T) {
	m := New()
	h := m.Middleware(http.NewServeMux())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/secret/123", nil))
	body := scrape(t, m)
	if strings.Contains(body, "/secret/123") {
		t.Fatalf("raw path leaked: %s", firstLines(body, "http_request_duration"))
	}
}

func TestMiddleware_ConcurrentRace(t *testing.T) {
	m := New()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := m.Middleware(mux)
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/ping", nil))
		}()
	}
	wg.Wait()
}
