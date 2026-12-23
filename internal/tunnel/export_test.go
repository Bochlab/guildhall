package tunnel

import (
	"context"
	"net/netip"
	"time"
)

// SetLookup answers name lookups with f, and tries again after retry while the tunnel is down. Before Run.
func (t *Tunnel) SetLookup(f func(ctx context.Context, network, host string) ([]netip.Addr, error), retry time.Duration) {
	t.lookup, t.retry = f, retry
}
