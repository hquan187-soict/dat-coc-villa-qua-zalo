package holdlock

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// HeldRooms reads the hold mask of each night (YYYYMMDD) in one pipeline, read-only.
// A room counts while its own hard TTL runs: soft stamp "s:<i>" + (HardTTL - SoftTTL) > now.
// The key's EXPIRE is re-armed by any later hold on that night, so key existence alone could
// show a room held past its own 18'. Missing keys -> 0. Callers must have checked the
// property belongs to the tenant first: keys carry no host.
func (l *DualTTLLocker) HeldRooms(ctx context.Context, propertyID int64, nights []string, now time.Time) ([]uint64, error) {
	out := make([]uint64, len(nights))
	if len(nights) == 0 {
		return out, nil
	}
	cmds := make([]*redis.MapStringStringCmd, len(nights))
	pipe := l.client.Pipeline()
	for i, n := range nights {
		cmds[i] = pipe.HGetAll(ctx, l.keyFor(propertyID, n))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("read hold locks: %w", err)
	}
	grace := int64((HardTTL - SoftTTL) / time.Second)
	for i, cmd := range cmds {
		for field := range cmd.Val() {
			idx, ok := strings.CutPrefix(field, "r:")
			if !ok {
				continue
			}
			bit, err := strconv.Atoi(idx)
			if err != nil || bit < 0 || bit > 63 {
				continue // not written by Acquire; never trusted as a room
			}
			soft, err := strconv.ParseInt(cmd.Val()["s:"+idx], 10, 64)
			if err != nil || soft+grace <= now.Unix() {
				continue
			}
			out[i] |= 1 << uint(bit)
		}
	}
	return out, nil
}
