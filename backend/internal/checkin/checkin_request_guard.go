package checkin

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

// 12 digits + a name fit in well under 1 KB; anything bigger (e.g. an embedded image) is refused.
const maxBodyBytes = 1 << 10

// checkinRequest is the ONLY accepted shape: zero-image, the client already decoded the QR in RAM.
type checkinRequest struct {
	IDNumber string `json:"idNumber"`
	FullName string `json:"fullName"`
}

type requestError struct {
	status int
	code   string
}

// decodeCheckinRequest enforces JSON content type, a 1 KB cap, no unknown fields and a single
// JSON value. Decoder error text is never surfaced: it is mapped to a fixed code.
func decodeCheckinRequest(w http.ResponseWriter, r *http.Request) (checkinRequest, *requestError) {
	var req checkinRequest
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return req, &requestError{http.StatusUnsupportedMediaType, "unsupported_media_type"}
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, bodyError(err)
	}
	// Reject trailing values such as `{...}{"image":"..."}`.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return req, bodyError(err)
	}
	return req, nil
}

func bodyError(err error) *requestError {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return &requestError{http.StatusRequestEntityTooLarge, "payload_too_large"}
	}
	return &requestError{http.StatusBadRequest, "invalid_body"}
}
