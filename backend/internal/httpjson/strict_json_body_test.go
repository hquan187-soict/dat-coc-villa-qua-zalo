package httpjson

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type sample struct {
	ID int64 `json:"id"`
}

func decode(t *testing.T, contentType, body string) (sample, *RequestError) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	var dst sample
	return dst, DecodeStrict(httptest.NewRecorder(), req, 64, &dst)
}

func TestDecodeStrictAccepts(t *testing.T) {
	for _, ct := range []string{"application/json", "application/json; charset=utf-8"} {
		got, reqErr := decode(t, ct, `{"id":7}`)
		if reqErr != nil || got.ID != 7 {
			t.Errorf("%s: got %+v, %+v", ct, got, reqErr)
		}
	}
}

func TestDecodeStrictRejects(t *testing.T) {
	cases := []struct {
		name, ct, body string
		status         int
		code           string
	}{
		{"no content type", "", `{"id":7}`, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"multipart", "multipart/form-data; boundary=x", `{"id":7}`, http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"unknown field", "application/json", `{"id":7,"accountNo":"1"}`, http.StatusBadRequest, "invalid_body"},
		{"trailing value", "application/json", `{"id":7}{"id":8}`, http.StatusBadRequest, "invalid_body"},
		{"wrong type", "application/json", `{"id":"7"}`, http.StatusBadRequest, "invalid_body"},
		{"empty", "application/json", ``, http.StatusBadRequest, "invalid_body"},
		{"not json", "application/json", `nope`, http.StatusBadRequest, "invalid_body"},
		{"too large", "application/json", `{"id":7` + strings.Repeat(" ", 80) + `}`, http.StatusRequestEntityTooLarge, "payload_too_large"},
	}
	for _, c := range cases {
		_, reqErr := decode(t, c.ct, c.body)
		if reqErr == nil || reqErr.Status != c.status || reqErr.Code != c.code {
			t.Errorf("%s: got %+v, want %d %s", c.name, reqErr, c.status, c.code)
		}
	}
}
