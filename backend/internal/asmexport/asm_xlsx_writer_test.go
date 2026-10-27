package asmexport

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func readZipEntry(t *testing.T, data []byte, name string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip open: %v", err)
	}
	for _, f := range zr.File {
		if f.Name == name {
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
	}
	t.Fatalf("entry %s not found", name)
	return ""
}

func TestWriteXLSX(t *testing.T) {
	// A leading-zero CCCD in column 7: must survive as text, not be coerced to a number.
	records := []GuestRecord{{SequenceNo: 1, FullName: "Nguyễn Văn A", IDNumber: "001099012345",
		CheckInDate: "05/11/2026", CheckOutDate: "06/11/2026", RoomNumber: "101"}}
	rows := BuildRows(records)

	var buf bytes.Buffer
	if err := WriteXLSX(&buf, rows); err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}
	data := buf.Bytes()

	// Valid OOXML package: the required parts exist and the archive is readable.
	for _, part := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/worksheets/sheet1.xml"} {
		_ = readZipEntry(t, data, part)
	}

	sheet := readZipEntry(t, data, "xl/worksheets/sheet1.xml")
	// 15 header columns A1..O1.
	if !strings.Contains(sheet, `r="A1"`) || !strings.Contains(sheet, `r="O1"`) {
		t.Fatalf("missing 15-column header A1..O1:\n%s", sheet)
	}
	// Column 7 (G) on the data row is inline string text, preserving the leading zero.
	if !strings.Contains(sheet, `r="G2" t="inlineStr"`) {
		t.Fatalf("G2 not inlineStr text:\n%s", sheet)
	}
	if !strings.Contains(sheet, "001099012345") {
		t.Fatalf("CCCD text lost:\n%s", sheet)
	}
	// STT stays a number cell (no inlineStr on A2).
	if strings.Contains(sheet, `r="A2" t="inlineStr"`) {
		t.Fatalf("A2 (STT) should be numeric, got inlineStr:\n%s", sheet)
	}
}

func TestWriteXLSX_FormulaInjectionNeutralized(t *testing.T) {
	payloads := []string{"=CMD|' /C calc'!A0", "+SUM(1,2)", "-2+3", "@SUM(1,1)", "\t=1+1", "\r=1+1"}
	records := make([]GuestRecord, len(payloads))
	for i, p := range payloads {
		records[i] = GuestRecord{SequenceNo: i + 1, FullName: p, IDNumber: "001099012345", CurrentAddr: "Hà Nội"}
	}
	var buf bytes.Buffer
	if err := WriteXLSX(&buf, BuildRows(records)); err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}
	sheet := readZipEntry(t, buf.Bytes(), "xl/worksheets/sheet1.xml")
	// xml.EscapeText encodes leading "'" as "&#39;": none of the dangerous prefixes may start a <t> directly.
	for _, raw := range []string{`>=CMD`, `>+SUM`, `>-2+3`, `>@SUM`, ">\t=1", ">&#x9;=1", ">\r=1", ">&#xD;=1"} {
		if strings.Contains(sheet, raw) {
			t.Fatalf("unneutralized formula prefix %q in sheet:\n%s", raw, sheet)
		}
	}
	for _, want := range []string{`>&#39;=CMD`, `>&#39;+SUM`, `>&#39;-2+3`, `>&#39;@SUM`, `>Hà Nội<`} {
		if !strings.Contains(sheet, want) {
			t.Fatalf("missing sanitized cell %q in sheet:\n%s", want, sheet)
		}
	}
}
