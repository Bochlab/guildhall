package catalog

import (
	"fmt"
	"strings"
	"testing"
)

// A list shows a thing once: its approved version, else the newest in review, else the newest of the rest, and says when
// another waits for review, newer or older than the one shown.
func TestAListShowsEachThingOnce(t *testing.T) {
	type version struct {
		slug   string
		id     int64
		status string
	}
	for rows, want := range map[string]string{
		"ad 1 candidate, ad 2 candidate, ad 3 retired, ad 4 approved, old 9 replaced, old 7 retired": "ad 4 - true, old 9 - false",
		"kali 5 replaced, kali 6 candidate":                       "kali 6 - true",
		"lab 3 candidate, lab 2 approved, lab 1 replaced":         "lab 2 3 true",
		"b 2 retired, a 1 approved, b 5 candidate, b 4 candidate": "b 5 - true, a 1 - false",
		"": "",
	} {
		var vs []version
		for _, r := range strings.Split(rows, ", ") {
			var v version
			if n, _ := fmt.Sscan(r, &v.slug, &v.id, &v.status); n == 3 {
				vs = append(vs, v)
			}
		}
		var got []string
		for _, e := range oneEach(vs, func(v version) (string, int64, string) { return v.slug, v.id, v.status }) {
			newer := "-"
			if e.newer != nil {
				newer = fmt.Sprint(e.newer.id)
			}
			got = append(got, fmt.Sprintf("%s %d %s %t", e.shown.slug, e.shown.id, newer, e.waits))
		}
		if g := strings.Join(got, ", "); g != want {
			t.Errorf("%s: %q, want %q", rows, g, want)
		}
	}
}
