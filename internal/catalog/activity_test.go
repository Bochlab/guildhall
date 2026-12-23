package catalog_test

import (
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// A quiz passes on the share of weight correct, compared at the two decimals its pass mark is published with.
func TestAQuizPassesAtItsPassMarkComparedAtThePublishedPrecision(t *testing.T) {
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
	} {
		if got := catalog.QuizPassed(c.correct, c.total, c.mark); got != c.want {
			t.Errorf("%d of %d at %v: %v, want %v", c.correct, c.total, c.mark, got, c.want)
		}
	}
}
