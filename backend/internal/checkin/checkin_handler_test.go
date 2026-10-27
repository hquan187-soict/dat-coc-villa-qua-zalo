package checkin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
)

const (
	validCCCD  = "001099012345" // tổng hợp, không phải người thật
	validBody  = `{"idNumber":"001099012345","fullName":"  Nguyễn Văn A "}`
	checkinURL = "/api/bookings/555/checkin"
	jsonCT     = "application/json"
)

type saveCall struct {
	hostID, bookingID int64
	g                 GuestIdentity
}

type fakeStore struct {
	calls []saveCall
	err   error
}

func (f *fakeStore) SaveGuestIdentity(_ context.Context, hostID, bookingID int64, g GuestIdentity) error {
	f.calls = append(f.calls, saveCall{hostID, bookingID, g})
	return f.err
}

type harness struct {
	mux   *http.ServeMux
	store *fakeStore
	vault *cccdvault.Vault
	logs  *bytes.Buffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	enc, mac := make([]byte, cccdvault.KeySize), make([]byte, cccdvault.KeySize)
	if _, err := rand.Read(enc); err != nil {
		t.Fatalf("rand: %v", err)
	}
	if _, err := rand.Read(mac); err != nil {
		t.Fatalf("rand: %v", err)
	}
	vault, err := cccdvault.NewVault(enc, mac)
	if err != nil {
		t.Fatalf("vault: %v", err)
	}
	hs := &harness{mux: http.NewServeMux(), store: &fakeStore{}, vault: vault, logs: &bytes.Buffer{}}
	NewHandler(vault, hs.store, slog.New(slog.NewJSONHandler(hs.logs, nil))).Register(hs.mux)
	return hs
}

// do gửi request; hostID > 0 = auth middleware đã gắn host vào ctx.
func (hs *harness) do(hostID int64, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if hostID > 0 {
		req = req.WithContext(hostCtx(req.Context(), hostID))
	}
	rec := httptest.NewRecorder()
	hs.mux.ServeHTTP(rec, req)
	return rec
}

// hostCtx is what the auth middleware puts on ctx for a Host.
func hostCtx(ctx context.Context, hostID int64) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(ctx, hostID), tenant.RoleHost), "host_1")
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response không phải JSON lỗi: %v", err)
	}
	return resp.Error
}

// assertNoPII: số CCCD không được xuất hiện trong response lẫn log.
func (hs *harness) assertNoPII(t *testing.T, rec *httptest.ResponseRecorder, cccd string) {
	t.Helper()
	if strings.Contains(rec.Body.String(), cccd) {
		t.Errorf("response lộ CCCD: %s", rec.Body.String())
	}
	if strings.Contains(hs.logs.String(), cccd) {
		t.Errorf("log lộ CCCD: %s", hs.logs.String())
	}
}

// Hợp lệ -> 204; lưu ciphertext (giải mã ra đúng) + blind index; tên đã trim; log chỉ id + status.
func TestCheckin_Valid_StoresEncrypted(t *testing.T) {
	hs := newHarness(t)
	rec := hs.do(7, checkinURL, jsonCT, validBody)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body.String())
	}
	if len(hs.store.calls) != 1 {
		t.Fatalf("store calls = %d, want 1", len(hs.store.calls))
	}
	c := hs.store.calls[0]
	if c.hostID != 7 || c.bookingID != 555 || c.g.FullName != "Nguyễn Văn A" {
		t.Errorf("store call = host %d booking %d name %q", c.hostID, c.bookingID, c.g.FullName)
	}
	if bytes.Contains(c.g.IDNumberEnc, []byte(validCCCD)) {
		t.Error("id_number_enc chứa plaintext")
	}
	if got, err := hs.vault.Decrypt(c.g.IDNumberEnc); err != nil || got != validCCCD {
		t.Errorf("ciphertext không giải mã ra CCCD gốc: err %v", err)
	}
	if want, err := hs.vault.BlindIndex(validCCCD); err != nil || !bytes.Equal(c.g.IDNumberHMAC, want) {
		t.Errorf("id_number_hmac sai: err %v", err)
	}
	if !strings.Contains(hs.logs.String(), `"booking_id":555`) {
		t.Errorf("log phải có booking_id: %s", hs.logs.String())
	}
	hs.assertNoPII(t, rec, validCCCD)
}

// Không có host trong ctx (chưa auth) -> 401, không chạm store.
func TestCheckin_NoHost_Unauthorized(t *testing.T) {
	hs := newHarness(t)
	rec := hs.do(0, checkinURL, jsonCT, validBody)
	if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "unauthorized" {
		t.Fatalf("status = %d, want 401 unauthorized", rec.Code)
	}
	if len(hs.store.calls) != 0 {
		t.Error("store không được gọi khi chưa auth")
	}
}

func TestCheckin_InvalidBookingID(t *testing.T) {
	hs := newHarness(t)
	for _, path := range []string{"/api/bookings/abc/checkin", "/api/bookings/0/checkin", "/api/bookings/-5/checkin"} {
		rec := hs.do(7, path, jsonCT, validBody)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_booking_id" {
			t.Errorf("%s: status = %d, want 400 invalid_booking_id", path, rec.Code)
		}
	}
	if len(hs.store.calls) != 0 {
		t.Error("store không được gọi")
	}
}

// Booking không có / thuộc host khác (RLS ẩn) -> 404; lỗi DB khác -> 500. Không lộ CCCD.
func TestCheckin_StoreErrors(t *testing.T) {
	cases := []struct {
		err      error
		status   int
		wantCode string
	}{
		{ErrBookingNotFound, http.StatusNotFound, "booking_not_found"},
		{errors.New("connection reset by peer"), http.StatusInternalServerError, "internal"},
	}
	for _, c := range cases {
		hs := newHarness(t)
		hs.store.err = c.err
		rec := hs.do(7, checkinURL, jsonCT, validBody)
		if rec.Code != c.status || errorCode(t, rec) != c.wantCode {
			t.Errorf("%v: status = %d, want %d %s", c.err, rec.Code, c.status, c.wantCode)
		}
		hs.assertNoPII(t, rec, validCCCD)
	}
}

// A scan submits the four QR columns too. They are sealed under the profile AAD (never as
// a CCCD) and the plaintext address never appears in the blob or the log.
func TestCheckin_WithProfile_SealsBlob(t *testing.T) {
	hs := newHarness(t)
	body := `{"idNumber":"001099012345","fullName":"Nguyễn Văn A","dateOfBirth":"01011999",` +
		`"gender":"Nam","permanentAddress":" Xã Minh Trí, Sóc Sơn ","issueDate":"02012021"}`
	rec := hs.do(7, checkinURL, jsonCT, body)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body.String())
	}
	g := hs.store.calls[0].g
	if len(g.ProfileEnc) == 0 {
		t.Fatal("profile không được seal")
	}
	if bytes.Contains(g.ProfileEnc, []byte("Minh Trí")) {
		t.Error("blob profile chứa plaintext")
	}
	if _, err := hs.vault.Decrypt(g.ProfileEnc); err == nil {
		t.Error("blob profile mở được như CCCD -> AAD không tách")
	}
	pt, err := hs.vault.OpenProfile(g.ProfileEnc)
	if err != nil {
		t.Fatalf("open profile: %v", err)
	}
	p, err := ParseGuestProfile(pt)
	if err != nil {
		t.Fatalf("parse profile: %v", err)
	}
	if p.PermanentAddress != "Xã Minh Trí, Sóc Sơn" || p.Gender != GenderMale || p.DateOfBirth != "01011999" {
		t.Errorf("profile sai: %+v", p)
	}
	if strings.Contains(hs.logs.String(), "Minh Trí") {
		t.Errorf("log lộ địa chỉ: %s", hs.logs.String())
	}
}

// Manual entry (no QR) sends only the two fields: still 204, profile column stays NULL.
func TestCheckin_WithoutProfile_StoresNil(t *testing.T) {
	hs := newHarness(t)
	if rec := hs.do(7, checkinURL, jsonCT, validBody); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if got := hs.store.calls[0].g.ProfileEnc; got != nil {
		t.Errorf("ProfileEnc = %v, want nil", got)
	}
}

// A half-filled or malformed profile is the client's bug: 422, and nothing is stored.
func TestCheckin_BadProfile_422(t *testing.T) {
	bodies := map[string]string{
		"thiếu gender":  `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"01011999","permanentAddress":"HN","issueDate":"02012021"}`,
		"ngày sinh sai": `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"32011999","gender":"Nam","permanentAddress":"HN","issueDate":"02012021"}`,
		"gender lạ":     `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"01011999","gender":"Khác","permanentAddress":"HN","issueDate":"02012021"}`,
		"địa chỉ rỗng":  `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"01011999","gender":"Nam","permanentAddress":"   ","issueDate":"02012021"}`,
		"ngày cấp rỗng": `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"01011999","gender":"Nam","permanentAddress":"HN","issueDate":""}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t)
			rec := hs.do(7, checkinURL, jsonCT, body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422 (body %s)", rec.Code, rec.Body.String())
			}
			if len(hs.store.calls) != 0 {
				t.Fatalf("store bị gọi dù profile sai")
			}
		})
	}
}

func TestCheckin_ProfileCrossValidation_422(t *testing.T) {
	mismatches := map[string]string{
		"gender mismatch 20c":  `{"idNumber":"001099012345","fullName":"A","dateOfBirth":"01011999","gender":"Nữ","permanentAddress":"HN","issueDate":"02012021"}`,
		"gender mismatch 21c":  `{"idNumber":"001201012345","fullName":"A","dateOfBirth":"01012001","gender":"Nữ","permanentAddress":"HN","issueDate":"02012021"}`,
		"century mismatch":     `{"idNumber":"001299012345","fullName":"A","dateOfBirth":"01011999","gender":"Nam","permanentAddress":"HN","issueDate":"02012021"}`,
		"birth year mismatch":  `{"idNumber":"001098012345","fullName":"A","dateOfBirth":"01011999","gender":"Nam","permanentAddress":"HN","issueDate":"02012021"}`,
		"female 21c wrong sex": `{"idNumber":"001301012345","fullName":"A","dateOfBirth":"01012001","gender":"Nam","permanentAddress":"HN","issueDate":"02012021"}`,
	}
	for name, body := range mismatches {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t)
			rec := hs.do(7, checkinURL, jsonCT, body)
			if rec.Code != http.StatusUnprocessableEntity || errorCode(t, rec) != "invalid_profile" {
				t.Fatalf("status=%d code=%q, want 422 invalid_profile", rec.Code, errorCode(t, rec))
			}
			if len(hs.store.calls) != 0 {
				t.Fatal("store must not be called on profile mismatch")
			}
		})
	}
	// Matching 21st-century female (0013 -> 20xx + Nữ) succeeds.
	hs := newHarness(t)
	ok21F := `{"idNumber":"001301012345","fullName":"Trần Thị B","dateOfBirth":"15082001","gender":"Nữ","permanentAddress":"HN","issueDate":"02012021"}`
	if rec := hs.do(7, checkinURL, jsonCT, ok21F); rec.Code != http.StatusNoContent {
		t.Fatalf("valid 21c female status=%d body=%s", rec.Code, rec.Body.String())
	}
}
