package catalog_test

import (
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// A quiz passes on the share of weight correct, compared at the two decimals its pass mark is published with.
func TestAPassMarkIsReachedByOneRule(t *testing.T) {
	for _, c := range []struct {
		correct, total int
		mark           float64
		want           bool
	}{
		{4, 5, 0.8, true},   // exactly at the mark
		{4, 5, 0.81, false}, // one hundredth over
		{3, 4, 0.75, true},
		{2, 3, 0.67, true}, // 0.6667 shows as 0.67
		{2, 3, 0.66, true},
		{2, 3, 0.68, false},
		{1, 3, 0.34, false}, // 0.3333 shows as 0.33
		{0, 3, 0.01, false},
		{3, 3, 1, true},
		{0, 0, 0.5, false}, // nothing to score passes nothing
		{0, 3, 0.01, false},
		{1, 100, 0.01, true},
		{5, 8, 0.63, true}, // 0.625 shows as 0.63
		{5, 8, 0.64, false},
		{23, 40, 0.58, true},      // 0.575
		{5, 8, 0.625, true},       // the exact share, which a Range Unit may ask for
		{62, 100, 0.624, false},   // rounding down takes nothing away, and gives nothing
		{624, 1000, 0.624, true},  // though it shows as 0.62
		{21, 30, 0.7, true},       // 0.7 * 30 is a little over 21
		{299, 300, 1, false},      // all of them is all of them, though it shows as 100 percent
		{299, 300, 0.99, true},    // and 99 percent is not all of them
		{0, 300, 0.000001, false}, // nothing passes nothing
	} {
		if got := catalog.Reaches(c.correct, c.total, c.mark); got != c.want {
			t.Errorf("%d of %d at %v: %v, want %v", c.correct, c.total, c.mark, got, c.want)
		}
	}
}
