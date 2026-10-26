package holdlock

import (
	"testing"
	"time"
)

func TestDualTTLConstants(t *testing.T) {
	if SoftTTL != 900*time.Second {
		t.Errorf("SoftTTL = %v, want 900s", SoftTTL)
	}
	if HardTTL != 1080*time.Second {
		t.Errorf("HardTTL = %v, want 1080s", HardTTL)
	}
	grace := HardTTL - SoftTTL
	if grace != 180*time.Second {
		t.Errorf("grace buffer = %v, want 180s (3m)", grace)
	}
}

func TestKeyFormat(t *testing.T) {
	locker := &DualTTLLocker{env: "prod"}
	key := locker.keyFor(101, "20261030")
	expected := "prod:villasync:hold_lock:101_20261030"
	if key != expected {
		t.Errorf("key = %q, want %q", key, expected)
	}
}
