package asmexport

import (
	"context"
	"fmt"
	"time"
)

const (
	ASMColumnCount   = 15
	ExportDeadline   = 23
	DateFormat       = "02/01/2006"
)

type GuestRecord struct {
	SequenceNo     int
	FullName       string
	DateOfBirth    string
	Gender         string
	Nationality    string
	Ethnicity      string
	IDNumber       string
	IDIssueDate    string
	IDIssuePlace   string
	PermanentAddr  string
	CurrentAddr    string
	CheckInDate    string
	CheckOutDate   string
	RoomNumber     string
	Notes          string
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

func ValidateExportTime(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	hour := time.Now().Hour()
	if hour >= ExportDeadline {
		return fmt.Errorf("export deadline passed: current hour %d >= %d", hour, ExportDeadline)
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

func FormatIDNumberAsString(idNumber string) string {
	return idNumber
}
