// Package asmexport builds the 15-column residence report (ASM, Luật Cư trú 68/2020 Điều 30) as an
// .xlsx written straight to the response: nothing touches disk, the CCCD column stays text so
// leading zeros survive, and the 23:00 filing deadline is checked in Vietnam time.
package asmexport

import (
	"fmt"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

const (
	ASMColumnCount = 15
	ExportDeadline = 23
	DateFormat     = "02/01/2006"

	// NationalityVN fills column 5 for a guest identified by a Vietnamese CCCD. A foreign passport
	// holder is not checked in through the CCCD flow at all, so no other value can occur here.
	NationalityVN = "Việt Nam"
)

type GuestRecord struct {
	SequenceNo    int
	FullName      string
	DateOfBirth   string
	Gender        string
	Nationality   string
	Ethnicity     string
	IDNumber      string
	IDIssueDate   string
	IDIssuePlace  string
	PermanentAddr string
	CurrentAddr   string
	CheckInDate   string
	CheckOutDate  string
	RoomNumber    string
	Notes         string
}

var ASMHeaders = [ASMColumnCount]string{
	"STT",
	"Họ và tên",
	"Ngày sinh",
	"Giới tính",
	"Quốc tịch",
	"Dân tộc",
	"Số CCCD/Hộ chiếu",
	"Ngày cấp",
	"Nơi cấp",
	"Địa chỉ thường trú",
	"Địa chỉ hiện tại",
	"Ngày đến",
	"Ngày đi",
	"Số phòng",
	"Ghi chú",
}

// ValidateExportTime enforces the daily reporting deadline (Luật Cư trú 68/2020 Điều 30: a stay is
// notified the same day, before 23:00). The hour MUST be read in Vietnam time: the api image is
// distroless with no tzdata, so a bare time.Now() reports UTC and would shift the cutoff by 7h.
// now is passed in so callers and tests share one clock.
func ValidateExportTime(now time.Time) error {
	hour := now.In(vntime.Location).Hour()
	if hour >= ExportDeadline {
		return fmt.Errorf("export deadline passed: hour %d (ICT) >= %d", hour, ExportDeadline)
	}
	return nil
}

func BuildRows(records []GuestRecord) [][]interface{} {
	rows := make([][]interface{}, 0, len(records)+1)

	header := make([]interface{}, ASMColumnCount)
	for i, h := range ASMHeaders {
		header[i] = h
	}
	rows = append(rows, header)

	for _, r := range records {
		row := []interface{}{
			r.SequenceNo,
			r.FullName,
			r.DateOfBirth,
			r.Gender,
			r.Nationality,
			r.Ethnicity,
			r.IDNumber,
			r.IDIssueDate,
			r.IDIssuePlace,
			r.PermanentAddr,
			r.CurrentAddr,
			r.CheckInDate,
			r.CheckOutDate,
			r.RoomNumber,
			r.Notes,
		}
		rows = append(rows, row)
	}

	return rows
}
