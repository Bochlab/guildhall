package db

import (
	"context"
	"maps"
	"slices"
	"sync"
)

// Claim is a hold on some names, such as a Range, by one worker while it waits on Ludus: no other in this process takes
// one of them until Release. It needs no transaction and no clock. A database has one server (Serve), so a claim needs
// no row either, and one that crashed leaves nothing behind.
type Claim struct {
	of    *claims
	names []string
}

type claims struct {
	mu    sync.Mutex
	held  map[string]*Claim
	freed chan struct{} // closed at the next Release
}

// TryClaim claims name, or returns nil when another holds it.
func (d *DB) TryClaim(name string) *Claim {
	_ = d.hook(context.Background(), "claim "+name)
	c, _ := d.claims.take([]string{name})
	return c
}

// Claim claims every one of names together, waiting while another holds any.
func (d *DB) Claim(ctx context.Context, names ...string) (*Claim, error) {
	names = slices.Compact(slices.Sorted(slices.Values(names)))
	for {
		for _, n := range names {
			_ = d.hook(ctx, "claim "+n)
		}
		c, freed := d.claims.take(names)
		if c != nil {
			return c, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-freed:
		}
	}
}

func (s *claims) take(names []string) (*Claim, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held == nil {
		s.held, s.freed = map[string]*Claim{}, make(chan struct{})
	}
	if slices.ContainsFunc(names, func(n string) bool { return s.held[n] != nil }) {
		return nil, s.freed
	}
	c := &Claim{of: s, names: names}
	for _, n := range names {
		s.held[n] = c
	}
	return c, nil
}

// Unclaimed waits until every claim held now is released. One made meanwhile holds up nothing.
func (d *DB) Unclaimed(ctx context.Context) error {
	s := &d.claims
	s.mu.Lock()
	defer s.mu.Unlock()
	now := slices.Collect(maps.Values(s.held))
	for {
		now = slices.DeleteFunc(now, func(c *Claim) bool { return s.held[c.names[0]] != c })
		if len(now) == 0 {
			return nil
		}
		freed := s.freed
		s.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-freed:
		}
		s.mu.Lock()
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

// Release lets go.
func (c *Claim) Release() {
	c.of.mu.Lock()
	defer c.of.mu.Unlock()
	for _, n := range c.names {
		delete(c.of.held, n)
	}
	close(c.of.freed)
	c.of.freed = make(chan struct{})
}
