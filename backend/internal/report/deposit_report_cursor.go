package report

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

var errBadCursor = errors.New("report: bad cursor")

// cursor = last row of the previous page in (created_at DESC, id DESC) order. Opaque to the
// client (base64url "unixMicro:id"); tampering yields at worst another valid page of the
// caller's own tenant (RLS), never another Host's rows.
type cursor struct {
	createdAt time.Time
	id        int64
}

func encodeCursor(createdAt time.Time, id int64) string {
	raw := strconv.FormatInt(createdAt.UnixMicro(), 10) + ":" + strconv.FormatInt(id, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, errBadCursor
	}
	micro, idStr, ok := strings.Cut(string(raw), ":")
	if !ok {
		return cursor{}, errBadCursor
	}
	us, errUS := strconv.ParseInt(micro, 10, 64)
	id, errID := strconv.ParseInt(idStr, 10, 64)
	if errUS != nil || errID != nil || us <= 0 || id <= 0 {
		return cursor{}, errBadCursor
	}
	return cursor{createdAt: time.UnixMicro(us).UTC(), id: id}, nil
}
