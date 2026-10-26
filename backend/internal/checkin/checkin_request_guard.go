package checkin

import (
	"net/http"

	"github.com/your-username/villasync-truststay/backend/internal/httpjson"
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
// JSON value via httpjson.DecodeStrict. Decoder error text is never surfaced.
func decodeCheckinRequest(w http.ResponseWriter, r *http.Request) (checkinRequest, *requestError) {
	var req checkinRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxBodyBytes, &req); reqErr != nil {
		return req, &requestError{reqErr.Status, reqErr.Code}
	}
	return req, nil
}
