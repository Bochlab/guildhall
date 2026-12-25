package catalog

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestAMisspelledSettingIsNamedInPlainWords(t *testing.T) {
	for in, want := range map[string]string{
		"title: X\nbogus: 1\n":                               `line 2: there is no setting "bogus" here`,
		"title: X\nunits:\n  - {kind: page, pgae: one.md}\n": `line 3: there is no setting "pgae" here`,
	} {
		_, err := readCourse(fstest.MapFS{"courses/x/course.yml": {Data: []byte(in)}}, nil, false, "courses/x", "x", nil, "")
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "struct") {
			t.Errorf("%q: %v; want %q", in, err, want)
		}
	}
}
