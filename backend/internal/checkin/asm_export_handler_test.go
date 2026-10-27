package checkin

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func readZipEntry(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip open: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer func() {
			if cerr := rc.Close(); cerr != nil {
				t.Errorf("close %s: %v", name, cerr)
			}
		}()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}
	t.Fatalf("entry %s not found", name)
	return ""
}

func callerCtx(hostID int64, role tenant.Role) context.Context {
	return tenant.WithSubject(tenant.WithRole(tenant.WithHostID(context.Background(), hostID), role), "host_1")
}

type fakeExportStore struct {
	rows []exportRow
	err  error
}

func (f *fakeExportStore) CheckedIn(context.Context, int64, string, string) ([]exportRow, error) {
	return f.rows, f.err
}

// fakeVault returns a fixed CCCD per blob, or an error to model tampered ciphertext. profile is
// the plaintext OpenProfile hands back (nil = every profile blob is unreadable).
type fakeVault struct {
	err     error
	profile []byte
}

func (v fakeVault) Decrypt([]byte) (string, error) {
	if v.err != nil {
		return "", v.err
	}
	return "001099012345", nil
}

func (v fakeVault) OpenProfile([]byte) ([]byte, error) {
	if v.profile == nil {
		return nil, errors.New("profile rejected")
	}
	return append([]byte(nil), v.profile...), nil
}

// atNoonICT pins the handler's clock inside the reporting window, so no test depends on the hour
// the suite happens to run at (the 23:00 ICT cutoff is covered on its own below).
func atNoonICT() time.Time {
	return time.Date(2026, 11, 6, 12, 0, 0, 0, vntime.Location)
}

// newExportHandlerAtNoon builds the handler with its clock pinned, so these tests assert the
// export itself and never the hour the suite runs at.
func newExportHandlerAtNoon(vault Decrypter, store exportReader, log *slog.Logger) *ASMExportHandler {
	h := NewASMExportHandler(vault, store, log)
	h.now = atNoonICT
	return h
}

func serveExport(t *testing.T, h *ASMExportHandler, ctx context.Context, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/checkins/export"+query, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const okRange = "?from=2026-11-01&to=2026-11-30"

func sampleRows() []exportRow {
	return []exportRow{{guestName: "Nguyễn Văn A", idEnc: []byte{0x01, 0x02}, checkIn: "05/11/2026", checkOut: "06/11/2026", roomMask: 1, propertyName: "Villa X"}}
}

func TestASMExport_NonHost_Forbidden(t *testing.T) {
	h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{}, discardLog())
	if rec := serveExport(t, h, callerCtx(7, tenant.RoleCTV), okRange); rec.Code != http.StatusForbidden {
		t.Fatalf("code=%d want 403", rec.Code)
	}
	if rec := serveExport(t, h, context.Background(), okRange); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no-caller code=%d want 401", rec.Code)
	}
}

func TestASMExport_BadRange(t *testing.T) {
	h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{}, discardLog())
	for _, q := range []string{"", "?from=2026-11-30&to=2026-11-01", "?from=bad&to=2026-11-01", "?from=2026-01-01&to=2027-01-02"} {
		if rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), q); rec.Code != http.StatusBadRequest {
			t.Fatalf("q=%q code=%d want 400", q, rec.Code)
		}
	}
	// Exactly 366 inclusive calendar days (leap year 2024: Jan 1..Dec 31) is allowed.
	if rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), "?from=2024-01-01&to=2024-12-31"); rec.Code != http.StatusOK {
		t.Fatalf("366-day leap range code=%d want 200", rec.Code)
	}
}

func TestASMExport_Success_StreamsXLSXWithTextCCCD(t *testing.T) {
	h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{rows: sampleRows()}, discardLog())
	rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Fatalf("content-type=%q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".xlsx") {
		t.Fatalf("content-disposition=%q", cd)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing no-store")
	}
	body := rec.Body.Bytes()
	if !bytes.HasPrefix(body, []byte("PK")) { // a zip (xlsx) stream
		t.Fatalf("body is not a zip/xlsx")
	}
	sheet := readZipEntry(t, body, "xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet, `r="G2" t="inlineStr"`) || !strings.Contains(sheet, "001099012345") {
		t.Fatalf("CCCD not text-preserved in export:\n%s", sheet)
	}
	// roomMask 1 (bit 0) exports as 1-based "1" matching UI Phòng 1, never "0".
	if !strings.Contains(sheet, `<c r="N2" t="inlineStr"><is><t xml:space="preserve">1</t></is></c>`) {
		t.Fatalf("roomMask 1 did not export as \"1\" in N2:\n%s", sheet)
	}
	if got := roomLabel(0b101); got != "1,3" {
		t.Fatalf("roomLabel(0b101) = %q, want 1,3", got)
	}
}

func TestASMExport_DecryptError_500(t *testing.T) {
	h := newExportHandlerAtNoon(fakeVault{err: errors.New("tampered")}, &fakeExportStore{rows: sampleRows()}, discardLog())
	if rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange); rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d want 500", rec.Code)
	}
}

// The four QR-backed columns, the derived nationality and the stay's address must all
// land in the workbook, so a Host no longer fills 7 cells per guest by hand.
func TestASMExport_FillsProfileColumns(t *testing.T) {
	profile := []byte(`{"dob":"01011999","gender":"Nữ","paddr":"Xã Minh Trí, Sóc Sơn","issued":"02012021"}`)
	rows := sampleRows()
	rows[0].profileEnc = []byte{0xaa, 0xbb}
	rows[0].propertyAddr = "Thôn Thanh Hà, Ba Vì, Hà Nội"
	h := newExportHandlerAtNoon(fakeVault{profile: profile}, &fakeExportStore{rows: rows}, discardLog())
	rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d want 200", rec.Code)
	}
	sheet := readZipEntry(t, rec.Body.Bytes(), "xl/worksheets/sheet1.xml")
	// Dates are rendered DD/MM/YYYY, not the QR's DDMMYYYY.
	for _, want := range []string{"01/01/1999", "Nữ", "Việt Nam", "02/01/2021", "Xã Minh Trí, Sóc Sơn", "Thôn Thanh Hà, Ba Vì, Hà Nội"} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("missing %q in sheet:\n%s", want, sheet)
		}
	}
}

// An unreadable profile (wrong key, tampered row) must degrade those four cells to blank, not deny
// the Host the whole day's report.
func TestASMExport_UnreadableProfile_StillExports(t *testing.T) {
	rows := sampleRows()
	rows[0].profileEnc = []byte{0xaa, 0xbb}
	h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{rows: rows}, discardLog()) // profile nil -> OpenProfile errors
	rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d want 200", rec.Code)
	}
	sheet := readZipEntry(t, rec.Body.Bytes(), "xl/worksheets/sheet1.xml")
	if !strings.Contains(sheet, "001099012345") {
		t.Fatalf("CCCD column lost:\n%s", sheet)
	}
	if strings.Contains(sheet, "01/01/1999") {
		t.Fatalf("unreadable profile must not produce a date:\n%s", sheet)
	}
}

// Luật Cư trú 68/2020 Điều 30: past 23:00 Vietnam time the stay belongs to the next filing. The
// hour is read in ICT, so 17:00 UTC (= 00:00 ICT) is refused while 10:00 UTC (= 17:00 ICT) is not.
func TestASMExport_DeadlineIsICT(t *testing.T) {
	cases := map[string]struct {
		utcHour int
		want    int
	}{
		"10:00 UTC = 17:00 ICT": {10, http.StatusOK},
		"16:00 UTC = 23:00 ICT": {16, http.StatusConflict},
		"17:00 UTC = 00:00 ICT": {17, http.StatusOK},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{rows: sampleRows()}, discardLog())
			h.now = func() time.Time { return time.Date(2026, 11, 6, c.utcHour, 0, 0, 0, time.UTC) }
			if rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), okRange); rec.Code != c.want {
				t.Fatalf("code=%d want %d", rec.Code, c.want)
			}
		})
	}
	// Historical range (to < today ICT) stays downloadable after 23:00 ICT.
	h := newExportHandlerAtNoon(fakeVault{}, &fakeExportStore{rows: sampleRows()}, discardLog())
	h.now = func() time.Time { return time.Date(2026, 11, 6, 16, 30, 0, 0, time.UTC) } // 23:30 ICT on 2026-11-06
	if rec := serveExport(t, h, callerCtx(7, tenant.RoleHost), "?from=2026-11-01&to=2026-11-05"); rec.Code != http.StatusOK {
		t.Fatalf("historical export past 23:00 ICT: code=%d want 200", rec.Code)
	}
}
