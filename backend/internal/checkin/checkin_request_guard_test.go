package checkin

import (
	"net/http"
	"strings"
	"testing"
)

// Zero-image: API chỉ nhận {idNumber, fullName}. Mọi field khác (ảnh, base64, MRZ...) -> 400.
func TestCheckin_RejectsImageOrUnknownFields(t *testing.T) {
	bodies := []string{
		`{"idNumber":"001099012345","fullName":"A","image":"iVBORw0KGgo="}`,
		`{"idNumber":"001099012345","fullName":"A","frame":[0,0,0]}`,
		`{"idNumber":"001099012345","fullName":"A"}{"image":"x"}`,
		`not json`,
		`{"idNumber":1234,"fullName":"A"}`,
	}
	for _, body := range bodies {
		hs := newHarness(t)
		rec := hs.do(7, checkinURL, jsonCT, body)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_body" {
			t.Errorf("%s: status = %d, want 400 invalid_body", body, rec.Code)
		}
		if len(hs.store.calls) != 0 {
			t.Errorf("%s: store không được gọi", body)
		}
		hs.assertNoPII(t, rec, validCCCD)
	}
}

// Body > 1 KB (vd ảnh nhúng) -> 413 trước khi parse xong.
func TestCheckin_OversizedBody_413(t *testing.T) {
	hs := newHarness(t)
	body := `{"idNumber":"001099012345","fullName":"` + strings.Repeat("A", 2048) + `"}`
	rec := hs.do(7, checkinURL, jsonCT, body)
	if rec.Code != http.StatusRequestEntityTooLarge || errorCode(t, rec) != "payload_too_large" {
		t.Fatalf("status = %d, want 413 payload_too_large", rec.Code)
	}
	if len(hs.store.calls) != 0 {
		t.Error("store không được gọi")
	}
}

// Upload file/ảnh (multipart, image/*) -> 415.
func TestCheckin_NonJSONContentType_415(t *testing.T) {
	for _, ct := range []string{"multipart/form-data; boundary=x", "image/jpeg", "text/plain", ""} {
		hs := newHarness(t)
		rec := hs.do(7, checkinURL, ct, validBody)
		if rec.Code != http.StatusUnsupportedMediaType || errorCode(t, rec) != "unsupported_media_type" {
			t.Errorf("%q: status = %d, want 415", ct, rec.Code)
		}
	}
	hs := newHarness(t)
	if rec := hs.do(7, checkinURL, "application/json; charset=utf-8", validBody); rec.Code != http.StatusNoContent {
		t.Errorf("application/json; charset=utf-8 phải được nhận, got %d", rec.Code)
	}
}

// CCCD sai tỉnh/giới tính/độ dài -> 422 invalid_cccd; không echo input ra response/log.
func TestCheckin_InvalidCCCD_422(t *testing.T) {
	for _, cccd := range []string{"000099012345", "097099012345", "001499012345", "00109901234", "00109901234x"} {
		hs := newHarness(t)
		rec := hs.do(7, checkinURL, jsonCT, `{"idNumber":"`+cccd+`","fullName":"Nguyen Van A"}`)
		if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_cccd" {
			t.Errorf("%s: status = %d, want 422 invalid_cccd", cccd, rec.Code)
		}
		if len(hs.store.calls) != 0 {
			t.Errorf("%s: store không được gọi", cccd)
		}
		hs.assertNoPII(t, rec, cccd)
	}
}

func TestCheckin_InvalidFullName_422(t *testing.T) {
	for _, name := range []string{"", "   ", `Nguyen\nA`, strings.Repeat("A", 101)} {
		hs := newHarness(t)
		rec := hs.do(7, checkinURL, jsonCT, `{"idNumber":"001099012345","fullName":"`+name+`"}`)
		if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_full_name" {
			t.Errorf("%q: status = %d, want 422 invalid_full_name", name, rec.Code)
		}
		hs.assertNoPII(t, rec, validCCCD)
	}
}
