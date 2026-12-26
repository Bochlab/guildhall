package main

import (
	"math"
	"testing"
)

func TestMemoryGivenIsTheLowerLimit(t *testing.T) {
	info := "MemTotal:        2097152 kB\nMemFree:          100 kB\n"
	for _, c := range []struct {
		group, info string
		want        int64
	}{
		{"1073741824\n", info, 1 << 30}, {"max\n", info, 2 << 30}, {"4294967296\n", info, 2 << 30}, {"", info, 2 << 30}, {"", "", math.MaxInt64},
	} {
		if got := memoryGiven(c.group, c.info); got != c.want {
			t.Errorf("%q and %q: %d, want %d", c.group, c.info, got, c.want)
		}
	}
}
