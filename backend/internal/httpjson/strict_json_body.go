// Package httpjson decodes request bodies strictly: one JSON object of a fixed shape, nothing
// more. Decoder error text is never surfaced; failures map to fixed status + code pairs.
package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// RequestError is a client error safe to return verbatim (no request content inside).
type RequestError struct {
	Status int
	Code   string
}

// DecodeStrict enforces Content-Type application/json, a maxBytes cap, no unknown fields
// (so smuggled fields such as an image or a bank account number are refused) and a single
// JSON value (trailing `{...}{...}` rejected).
func DecodeStrict(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) *RequestError {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return &RequestError{http.StatusUnsupportedMediaType, "unsupported_media_type"}
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return bodyError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return bodyError(err)
	}
	return nil
}

func bodyError(err error) *RequestError {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &RequestError{http.StatusRequestEntityTooLarge, "payload_too_large"}
	}
	return &RequestError{http.StatusBadRequest, "invalid_body"}
}
