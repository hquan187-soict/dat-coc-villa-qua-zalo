package checkin

import (
	"fmt"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/asmexport"
)

// asmRecords maps stored rows onto the 15 ASM columns (Luật Cư trú 68/2020 Điều 30).
//
// Where each column comes from:
//
//	1 STT, 12 Ngày đến, 13 Ngày đi, 14 Số phòng -> the booking
//	2 Họ và tên, 7 Số CCCD                      -> the check-in (CCCD decrypted in RAM only)
//	3 Ngày sinh, 4 Giới tính, 8 Ngày cấp,
//	  10 Địa chỉ thường trú                     -> the sealed QR profile
//	5 Quốc tịch                                 -> "Việt Nam": the guest was identified by a CCCD
//	11 Địa chỉ hiện tại                         -> the stay's own address (properties.address)
//	6 Dân tộc, 9 Nơi cấp, 15 Ghi chú            -> not in the QR and not stored: left blank for the
//	                                               Host to fill before filing the report
//
// A row whose profile is absent or unreadable keeps columns 3/4/8/10 blank instead of failing the
// whole export: one bad legacy blob must not deny the Host the rest of the day's report.
func asmRecords(rows []exportRow, vault Decrypter, onProfileError func(index int, err error)) ([]asmexport.GuestRecord, error) {
	records := make([]asmexport.GuestRecord, 0, len(rows))
	for i, r := range rows {
		id, err := vault.Decrypt(r.idEnc)
		if err != nil {
			return nil, fmt.Errorf("decrypt row %d: %w", i, err)
		}
		rec := asmexport.GuestRecord{
			SequenceNo:   i + 1,
			FullName:     r.guestName,
			Nationality:  asmexport.NationalityVN,
			IDNumber:     id,
			CurrentAddr:  r.propertyAddr,
			CheckInDate:  r.checkIn,
			CheckOutDate: r.checkOut,
			RoomNumber:   roomLabel(r.roomMask),
		}
		if len(r.profileEnc) > 0 {
			p, err := openProfile(vault, r.profileEnc)
			if err != nil {
				onProfileError(i, err)
			} else {
				rec.DateOfBirth = FormatQRDate(p.DateOfBirth)
				rec.Gender = p.Gender
				rec.IDIssueDate = FormatQRDate(p.IDIssueDate)
				rec.PermanentAddr = p.PermanentAddress
			}
		}
		records = append(records, rec)
	}
	return records, nil
}

// openProfile decrypts and parses one sealed profile, wiping the plaintext before returning.
func openProfile(vault Decrypter, blob []byte) (GuestProfile, error) {
	pt, err := vault.OpenProfile(blob)
	if err != nil {
		return GuestProfile{}, fmt.Errorf("open guest profile: %w", err)
	}
	defer clear(pt)
	return ParseGuestProfile(pt)
}
