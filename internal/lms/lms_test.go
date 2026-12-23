package lms

import (
	"testing"
	"time"
)

// What was used stays used for an hour at least, and is forgotten in the end.
func TestOnceKnowsWhatWasUsedForAnHour(t *testing.T) {
	var o once
	at, key := time.Now(), [32]byte{1}
	for i, x := range []struct {
		after time.Duration
		first bool
	}{{0, true}, {0, false}, {59 * time.Minute, false}, {61 * time.Minute, false}, {3 * time.Hour, true}, {3*time.Hour + time.Minute, false}} {
		if got := o.first(key, at.Add(x.after)); got != x.first {
			t.Errorf("%d, after %s: %v", i, x.after, got)
		}
	}
	if len(o.now)+len(o.old) > 2 {
		t.Errorf("%d and %d kept", len(o.now), len(o.old))
	}
}
