package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// hostileXML is geologyXML with markup in an AU's title, as a publisher may write it: the review shows it as text.
var hostileXML = strings.Replace(geologyXML, "<title><langstring lang=\"en-US\">Quiz</langstring></title>",
	"<title><langstring lang=\"en-US\">&lt;img src=x onerror=alert(1)&gt; Quiz</langstring></title>", 1)

// outlineOf is the package detail's outline as one line per item: depth, kind, title and rules.
func outlineOf(d map[string]any) string {
	var out []string
	items, _ := d["outline"].([]any)
	for _, x := range items {
		it := x.(map[string]any)
		line := fmt.Sprintf("%v %v %v", it["depth"], it["kind"], it["title"])
		if it["kind"] != "block" {
			line += fmt.Sprintf(" au=%v %v/%v", it["au"], it["moveOn"], it["effectiveMoveOn"])
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// The review reads a version's composed outline: the publisher's blocks and AUs in their
// nesting, then the Range Unit Guildhall appended, each title as text, never markup, with the rule it was written with and
// the one the composed package carries. It is for staff only.
func TestTheReviewShowsTheComposedOutlineAsText(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": hostileXML, "lesson one/index.html": "<p>1</p>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"}), "course.yml": sidecar, "flag.md": "Find it.\n"})
	id := a.submitFolder(admin, "geo")
	d, _ := a.packageOf(admin, id)
	want := strings.Join([]string{
		"0 block Intro",
		"1 publisher How rocks form au=0 Completed/NotApplicable",
		"1 block Deeper",
		"2 publisher <img src=x onerror=alert(1)> Quiz au=1 Passed/NotApplicable",
		"0 publisher Wrap up au=2 NotApplicable/NotApplicable",
		"0 range Find the flag au=3 Passed/Passed",
	}, "\n")
	if got := outlineOf(d); got != want {
		t.Fatalf("the outline:\n%s\nwant\n%s", got, want)
	}
	if r := a.do("GET", fmt.Sprintf("/api/courses/%d/package", id), nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee reads the package detail: %d", r.status)
	}
}

// An authored Course's outline is its units in order, each with its kind.
func TestAnAuthoredCoursesOutlineIsItsUnits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("reading", map[string]string{
		"course.yml": "title: Reading\nunits:\n  - kind: page\n    key: intro\n    title: Intro\n    page: intro.md\n    move_on: Completed\n  - kind: knowledge_check\n    key: kc\n    title: Check\n    questions:\n      - key: q\n        prompt: Pick a\n        answer: a\n        choices:\n          - {key: a, text: A, feedback: Yes}\n          - {key: b, text: B, feedback: No}\n",
		"intro.md":   "# Intro\n",
	})
	id := a.submitFolder(admin, "reading")
	d, _ := a.packageOf(admin, id)
	if got := outlineOf(d); got != "0 page Intro au=0 Completed/Completed\n0 knowledge_check Check au=1 Completed/Completed" {
		t.Fatalf("the outline:\n%s", got)
	}
}
