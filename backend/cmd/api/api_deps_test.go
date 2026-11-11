package main

import (
	"errors"
	"slices"
	"testing"
)

func TestCheckAppRoleFlags(t *testing.T) {
	if err := checkAppRoleFlags(false, false); err != nil {
		t.Fatalf("safe role rejected: %v", err)
	}
	for _, tc := range []struct {
		super, bypass bool
	}{
		{true, false},
		{false, true},
		{true, true},
	} {
		if err := checkAppRoleFlags(tc.super, tc.bypass); !errors.Is(err, errConfig) {
			t.Errorf("checkAppRoleFlags(%v, %v) = %v, want errConfig", tc.super, tc.bypass, err)
		}
	}
}

func TestExpandStayNights(t *testing.T) {
	got, err := expandStayNights("2026-11-28", "2026-12-01")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	want := []string{"2026-11-28", "2026-11-29", "2026-11-30"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if _, err := expandStayNights("bad", "2026-12-01"); err == nil {
		t.Fatal("invalid date accepted")
	}
}
