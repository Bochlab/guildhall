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

func TestALinkToAUnitNamesOneOfTheCourse(t *testing.T) {
	read := func(first string) error {
		_, err := readCourse(fstest.MapFS{
			"courses/x/course.yml": {Data: []byte("title: X\nunits:\n  - {kind: page, key: one, title: One, page: one.md}\n  - {kind: page, key: two, title: Two, page: two.md}\n")},
			"courses/x/one.md":     {Data: []byte(first)},
			"courses/x/two.md":     {Data: []byte("Text.")},
		}, nil, false, "courses/x", "x", nil, "")
		return err
	}
	for _, fine := range []string{"See [the next one](#two).", "Type `[x](#three)`.", "```text\n[x](#three)\n```\n", "[the web](https://example.com/#three)"} {
		if err := read(fine); err != nil {
			t.Errorf("%q: %v", fine, err)
		}
	}
	if err := read("See [the third](#three)."); err == nil || !strings.Contains(err.Error(), "unit 1") || !strings.Contains(err.Error(), "#three") {
		t.Errorf("a link to no unit: %v", err)
	}
}
