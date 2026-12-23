// Package clock tells the time as Guildhall stamps what others read in order: it never goes back, whatever the host's
// clock does.
package clock

import (
	"sync"
	"time"
)

var (
	mu   sync.Mutex
	last time.Time
)

// Now is the time in UTC, to the millisecond, and never before one it told already: when the host's clock steps back it
// stands still until that catches up.
func Now() time.Time {
	mu.Lock()
	defer mu.Unlock()
	if t := time.Now().UTC().Truncate(time.Millisecond); t.After(last) {
		last = t
	}
	return last
}

// NotBefore keeps Now from telling a time before t, the last one stamped before a restart.
func NotBefore(t time.Time) {
	mu.Lock()
	defer mu.Unlock()
	if t.After(last) {
		last = t.UTC()
	}
}
