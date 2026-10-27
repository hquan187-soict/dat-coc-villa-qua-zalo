package checkin

import (
	"net/http"
	"strings"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
)

// 12 digits, a name and the four short QR profile fields (the longest being a ~300-rune
// address) fit in well under 2 KB; anything bigger (e.g. an embedded image) is refused.
const maxBodyBytes = 2 << 10

// checkinRequest is the ONLY accepted shape: zero-image, the client already decoded the QR in RAM.
// The four profile fields are the ASM columns the QR carries; they are optional, so a
// manual (no-QR) check-in and an older Mini App build still submit just the first two. Dates keep
// the QR's DDMMYYYY shape.
type checkinRequest struct {
	IDNumber         string `json:"idNumber"`
	FullName         string `json:"fullName"`
	DateOfBirth      string `json:"dateOfBirth"`
	Gender           string `json:"gender"`
	PermanentAddress string `json:"permanentAddress"`
	IDIssueDate      string `json:"issueDate"`
}

// profile groups the optional fields for validation and sealing.
func (r checkinRequest) profile() GuestProfile {
	return GuestProfile{
		DateOfBirth:      r.DateOfBirth,
		Gender:           r.Gender,
		PermanentAddress: strings.TrimSpace(r.PermanentAddress),
		IDIssueDate:      r.IDIssueDate,
	}
}

type requestError struct {
	status int
	code   string
}

// decodeCheckinRequest enforces JSON content type, a 2 KB cap, no unknown fields and a single
// JSON value via httpjson.DecodeStrict. Decoder error text is never surfaced.
func decodeCheckinRequest(w http.ResponseWriter, r *http.Request) (checkinRequest, *requestError) {
	var req checkinRequest
	if reqErr := httpjson.DecodeStrict(w, r, maxBodyBytes, &req); reqErr != nil {
		return req, &requestError{reqErr.Status, reqErr.Code}
	}
	return req, nil
}
