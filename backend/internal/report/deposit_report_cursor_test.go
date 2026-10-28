package report

import (
	"testing"
	"time"
)

func TestCursor_RoundTrip(t *testing.T) {
	at := time.Date(2026, 10, 27, 3, 4, 5, 123456000, time.UTC)
	got, err := decodeCursor(encodeCursor(at, 42))
	if err != nil || !got.createdAt.Equal(at) || got.id != 42 {
		t.Fatalf("round trip = %+v, %v", got, err)
	}
}

func TestCursor_RejectsTampering(t *testing.T) {
	for _, bad := range []string{"zzz", "", "OjE", encodeCursor(time.Unix(1, 0), 0), "LTE6Mg"} {
		if _, err := decodeCursor(bad); err == nil {
			t.Errorf("decodeCursor(%q) accepted", bad)
		}
	}
}
