package holdlock

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestLocker(t *testing.T) (*DualTTLLocker, func()) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis start: %v", err)
	}
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cleanup := func() {
		if cerr := client.Close(); cerr != nil {
			t.Errorf("client close: %v", cerr)
		}
		mr.Close()
	}
	return NewDualTTLLocker(client, "test"), cleanup
}

// 2 CTV giữ phòng KHÁC nhau cùng villa/đêm -> không đụng nhau, cả 2 thắng.
func TestAcquire_DifferentRooms_SameNights_BothSucceed(t *testing.T) {
	locker, cleanup := newTestLocker(t)
	defer cleanup()
	ctx := context.Background()
	nights := []string{"20261030", "20261031"}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	masks := []uint64{0b0001, 0b0010}
	for i := range masks {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			errs[idx] = locker.Acquire(ctx, 101, masks[idx], nights, "idem-"+string(rune('A'+idx)))
		}(i)
	}
	close(start)
	wg.Wait()

	for i, e := range errs {
		if e != nil {
			t.Errorf("CTV %d phòng khác phải thắng, got err=%v", i, e)
		}
	}
	for _, m := range masks {
		for _, n := range nights {
			held, err := locker.IsActive(ctx, 101, n, m)
			if err != nil {
				t.Fatalf("IsActive: %v", err)
			}
			if !held {
				t.Errorf("mask %04b đêm %s phải được giữ", m, n)
			}
		}
	}
}

// 2 CTV giữ CÙNG phòng cùng đêm -> đúng 1 thắng, 1 thua ErrRoomConflict.
func TestAcquire_SameRoom_Contend_OneWinsOneLoses(t *testing.T) {
	locker, cleanup := newTestLocker(t)
	defer cleanup()
	ctx := context.Background()
	nights := []string{"20261030", "20261031"}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			errs[idx] = locker.Acquire(ctx, 101, 0b0001, nights, "idem-"+string(rune('A'+idx)))
		}(i)
	}
	close(start)
	wg.Wait()

	var won, lost int
	for _, e := range errs {
		switch {
		case e == nil:
			won++
		case errors.Is(e, ErrRoomConflict):
			lost++
		default:
			t.Errorf("lỗi lạ: %v", e)
		}
	}
	if won != 1 || lost != 1 {
		t.Errorf("cùng phòng: muốn 1 thắng/1 thua, got won=%d lost=%d", won, lost)
	}
}

// Multi-night all-or-nothing: 1 đêm conflict -> rollback TOÀN BỘ, đêm khác không dính bit.
func TestAcquire_MultiNight_AllOrNothing_Rollback(t *testing.T) {
	locker, cleanup := newTestLocker(t)
	defer cleanup()
	ctx := context.Background()

	// Seed: đêm giữa đã bị giữ mask 0b0001.
	if err := locker.Acquire(ctx, 101, 0b0001, []string{"20261031"}, "seed"); err != nil {
		t.Fatalf("seed acquire: %v", err)
	}

	err := locker.Acquire(ctx, 101, 0b0001, []string{"20261030", "20261031", "20261101"}, "idem-X")
	if !errors.Is(err, ErrRoomConflict) {
		t.Fatalf("muốn ErrRoomConflict, got %v", err)
	}

	for _, n := range []string{"20261030", "20261101"} {
		held, aerr := locker.IsActive(ctx, 101, n, 0b0001)
		if aerr != nil {
			t.Fatalf("IsActive: %v", aerr)
		}
		if held {
			t.Errorf("đêm %s phải trống sau rollback, nhưng đã bị ghi bit", n)
		}
	}
}

// Release chỉ xóa bit của chính booking (model A), đêm vẫn giữ mask CTV khác.
func TestRelease_ClearsOnlyOwnMask(t *testing.T) {
	locker, cleanup := newTestLocker(t)
	defer cleanup()
	ctx := context.Background()
	nights := []string{"20261030"}

	if err := locker.Acquire(ctx, 101, 0b0001, nights, "idem-A"); err != nil {
		t.Fatalf("acquire A: %v", err)
	}
	if err := locker.Acquire(ctx, 101, 0b0010, nights, "idem-B"); err != nil {
		t.Fatalf("acquire B: %v", err)
	}
	if err := locker.Release(ctx, 101, 0b0001, nights, "idem-A"); err != nil {
		t.Fatalf("release A: %v", err)
	}

	heldA, _ := locker.IsActive(ctx, 101, "20261030", 0b0001)
	if heldA {
		t.Error("mask A phải được giải phóng")
	}
	heldB, _ := locker.IsActive(ctx, 101, "20261030", 0b0010)
	if !heldB {
		t.Error("mask B phải còn giữ sau khi A release")
	}
}
