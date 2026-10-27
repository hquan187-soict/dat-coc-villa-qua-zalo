package httpjson

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Rejections log the matched route pattern, never the raw path (it may carry a token).
func TestError_LogsRoutePatternNotPath(t *testing.T) {
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/truststay/{token}", func(w http.ResponseWriter, r *http.Request) {
		Error(w, r, log, http.StatusNotFound, "not_found")
	})
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/public/truststay/SECRETtoken.sig", nil))
	if strings.Contains(logs.String(), "SECRETtoken") || !strings.Contains(logs.String(), `"route":"GET /public/truststay/{token}"`) {
		t.Fatalf("logs = %s", logs.String())
	}
}
