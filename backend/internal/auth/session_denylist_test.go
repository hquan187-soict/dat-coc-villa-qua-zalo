package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// denyFake implements DenyChecker + DenySetter for middleware/handler/logout tests.
type denyFake struct {
	mu     sync.Mutex
	denied map[string]time.Duration
	setErr error
	getErr error
}

func newDenyFake() *denyFake { return &denyFake{denied: map[string]time.Duration{}} }

func denyKey(hostID int64, sub string) string { return fmt.Sprintf("%d:%s", hostID, sub) }

func (d *denyFake) Deny(_ context.Context, hostID int64, sub string, ttl time.Duration) error {
	if d.setErr != nil {
		return d.setErr
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.denied[denyKey(hostID, sub)] = ttl
	return nil
}

func (d *denyFake) IsDenied(_ context.Context, hostID int64, sub string, _ time.Time) (bool, error) {
	if d.getErr != nil {
		return false, d.getErr
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.denied[denyKey(hostID, sub)]
	return ok, nil
}

func (d *denyFake) ttl(hostID int64, sub string) (time.Duration, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	t, ok := d.denied[denyKey(hostID, sub)]
	return t, ok
}

type obsSpy struct {
	rejected []string
	unavail  int
}

func (o *obsSpy) AuthRejected(reason string) { o.rejected = append(o.rejected, reason) }
func (o *obsSpy) DenylistUnavailable()       { o.unavail++ }

func newDenylistMini(t *testing.T) (*Denylist, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewDenylist(client, "test"), mr
}

func TestDenylist_HostScopedAndIssuedAtAware(t *testing.T) {
	d, mr := newDenylistMini(t)
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	d.now = func() time.Time { return now }
	ctx := context.Background()

	if err := d.Deny(ctx, 7, "zalo_1", 900*time.Second); err != nil {
		t.Fatalf("deny: %v", err)
	}
	// Token issued at or before revocation on host 7 -> denied.
	if denied, err := d.IsDenied(ctx, 7, "zalo_1", now); err != nil || !denied {
		t.Fatalf("same host older/equal iat = %v, %v; want true, nil", denied, err)
	}
	// Fresh token issued AFTER logout/re-login on host 7 -> admitted (no 15' self-lockout).
	if denied, err := d.IsDenied(ctx, 7, "zalo_1", now.Add(time.Second)); err != nil || denied {
		t.Fatalf("post-login fresh iat = %v, %v; want false, nil", denied, err)
	}
	// Same Zalo user on host 8 -> unaffected (no cross-tenant DoS).
	if denied, err := d.IsDenied(ctx, 8, "zalo_1", now); err != nil || denied {
		t.Fatalf("other host = %v, %v; want false, nil", denied, err)
	}
	key := "test:villasync:denylist:host:7:sub:zalo_1"
	if !mr.Exists(key) {
		t.Fatalf("key %q missing", key)
	}
	if ttl := mr.TTL(key); ttl <= 0 || ttl > 900*time.Second {
		t.Fatalf("ttl = %v, want (0, 900s]", ttl)
	}
}

func TestDenylist_UnknownSub_NotDenied(t *testing.T) {
	d, _ := newDenylistMini(t)
	denied, err := d.IsDenied(context.Background(), 7, "nobody", time.Now())
	if err != nil || denied {
		t.Fatalf("IsDenied = %v, %v; want false, nil", denied, err)
	}
}

func TestDenylist_RedisDown_ReturnsError(t *testing.T) {
	d, mr := newDenylistMini(t)
	mr.Close()
	if _, err := d.IsDenied(context.Background(), 7, "zalo_1", time.Now()); err == nil {
		t.Fatal("IsDenied on dead Redis returned nil error")
	}
}

func TestDenylist_ConcurrentDeny_NoRace(t *testing.T) {
	d, _ := newDenylistMini(t)
	now := time.Now()
	d.now = func() time.Time { return now }
	ctx := context.Background()
	var wg sync.WaitGroup
	subs := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"}
	for _, s := range subs {
		wg.Add(1)
		go func(sub string) {
			defer wg.Done()
			if err := d.Deny(ctx, 7, sub, time.Minute); err != nil {
				t.Errorf("deny %s: %v", sub, err)
			}
		}(s)
	}
	wg.Wait()
	for _, s := range subs {
		switch denied, err := d.IsDenied(ctx, 7, s, now); {
		case err != nil:
			t.Errorf("IsDenied %s: %v", s, err)
		case !denied:
			t.Errorf("sub %s not denied after concurrent Deny", s)
		}
	}
}

var errBoom = errors.New("redis boom")
