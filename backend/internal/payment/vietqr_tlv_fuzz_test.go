package payment

import (
	"context"
	"testing"
)

// FuzzParseTLV: seed corpus runs in plain `go test`; `go test -fuzz=FuzzParseTLV` explores further.
// Invariants: never panic; a successful parse accounts for every input byte (4-byte header + value).
func FuzzParseTLV(f *testing.F) {
	for _, seed := range []string{
		"", "000201010212", "00-1AB", "00+2AB", "0A01X", "0002", "38150010A0000007270101X",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		fields, err := ParseTLV(context.Background(), data)
		if err != nil {
			return
		}
		total := 0
		for _, fl := range fields {
			total += 4 + len(fl.Value)
		}
		if total != len(data) {
			t.Fatalf("parsed %d bytes of %d for %q", total, len(data), data)
		}
	})
}
