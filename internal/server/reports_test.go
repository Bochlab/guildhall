package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func (a *app) reportUnit(cookie, slug, unit string, version any, kind, note string) resp {
	a.t.Helper()
	return a.do("POST", "/api/learn/courses/"+slug+"/units/"+unit+"/report", map[string]any{"version": version, "kind": kind, "note": note}, "Cookie", cookie)
}

// A learner reports a unit in a few words. Its Authors read it beside the project with the version it was about and
// without who sent it, a new release closes none, and one is closed with a reason.
func TestALearnersReportReachesTheAuthorsUntilTheyCloseIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice, bob := a.addPerson("alice@example.com", false, false), a.addPerson("bob@example.com", false, false)
	author := a.author("author@example.com")
	a.approvedKali(admin)
	v1 := a.publicCourse(admin, "miss", missCourse(""))
	project := a.count("SELECT id FROM projects WHERE slug = 'miss'")
	at := fmt.Sprintf("/api/forge/projects/%d/reports", project)
	list := func(which string) []any {
		t.Helper()
		body := a.must(200, a.do("GET", at, nil, "Cookie", author))
		if s := fmt.Sprint(body); strings.Contains(s, "alice") || strings.Contains(s, "bob") {
			t.Fatalf("the reports name who sent them: %s", s)
		}
		return body[which].([]any)
	}
	count := func() any {
		t.Helper()
		return a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%d", project), nil, "Cookie", author))["project"].(map[string]any)["reports"]
	}

	for range 2 { // the same one again, as after a lost answer, is one
		a.must(204, a.reportUnit(alice, "miss", "quiz", v1, "wrong", "  <b>Two</b>\n has  no right answer "))
	}
	for what, r := range map[string]struct {
		unit, kind, note string
		version          any
		status           int
	}{
		"no such kind":         {"quiz", "bad", "", v1, 400},
		"too long":             {"quiz", "wrong", strings.Repeat("x", 501), v1, 400},
		"text turned around":   {"quiz", "wrong", "a \u202e b", v1, 400},
		"no such unit":         {"nope", "wrong", "", v1, 404},
		"no such version":      {"quiz", "wrong", "", 999, 404},
		"another unit's words": {"practice", "unclear", "", v1, 204},
	} {
		if got := a.reportUnit(alice, "miss", r.unit, r.version, r.kind, r.note); got.status != r.status {
			t.Errorf("%s: %d %v", what, got.status, got.body)
		}
	}
	if got := a.reportUnit(alice, "nothere", "quiz", v1, "wrong", ""); got.status != 404 {
		t.Errorf("a Course they do not have: %d", got.status)
	}

	// A new release keeps them, and one about the version before is still taken from a page left open.
	a.publicCourse(admin, "miss", missCourse("  - {kind: page, key: more, title: More, page: one.md}\n"))
	a.must(204, a.reportUnit(bob, "miss", "quiz", v1, "outdated", ""))
	open := list("open")
	if len(open) != 3 || count() != 3.0 {
		t.Fatalf("open reports: %v, %v on the project", open, count())
	}
	first := open[0].(map[string]any)
	if first["unit"] != "quiz" || first["title"] != "Quiz" || first["version"] != 1.0 || first["kind"] != "wrong" || first["note"] != "<b>Two</b> has no right answer" {
		t.Fatalf("the first: %v", first)
	}

	closing := fmt.Sprintf("%s/%v/close", at, first["id"])
	for _, reason := range []string{"", "  ", strings.Repeat("x", 501)} {
		if r := a.do("POST", closing, map[string]any{"reason": reason}, "Cookie", author); r.status != 400 {
			t.Errorf("closed for %q: %d", reason, r.status)
		}
	}
	a.privateCourse(admin, "other", oneFlagCourse())
	other := a.count("SELECT id FROM projects WHERE slug = 'other'")
	if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%d/reports/%v/close", other, first["id"]), map[string]any{"reason": "x"}, "Cookie", author); r.status != 409 {
		t.Errorf("closed from another project: %d %v", r.status, r.body)
	}
	a.must(204, a.do("POST", closing, map[string]any{"reason": "Right, fixed in the next release"}, "Cookie", author))
	if r := a.do("POST", closing, map[string]any{"reason": "again"}, "Cookie", author); r.status != 409 {
		t.Errorf("closed twice: %d %v", r.status, r.body)
	}
	closed := list("closed")
	if len(closed) != 1 || closed[0].(map[string]any)["reason"] != "Right, fixed in the next release" || closed[0].(map[string]any)["closedBy"] != "author@example.com" || count() != 2.0 {
		t.Fatalf("closed: %v, %v open", closed, count())
	}

	// So many and no more: three by one person on one unit. A closed one makes room.
	for i := range 3 {
		a.must(204, a.reportUnit(alice, "miss", "quiz", v1, "unclear", fmt.Sprint(i)))
	}
	if r := a.reportUnit(alice, "miss", "quiz", v1, "unclear", "one more"); r.status != 409 {
		t.Fatalf("a fourth open one: %d %v", r.status, r.body)
	}
	a.must(204, a.reportUnit(bob, "miss", "quiz", v1, "unclear", "from someone else"))
}

// While someone sits an Exam it takes no report, and neither does it before an Instructor signed it off.
func TestAnExamTakesAReportOnceItIsSignedOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	course, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	slug := a.dbRows("SELECT slug FROM courses WHERE id = $1", course)[0]
	send := func(want int, when string) {
		t.Helper()
		if r := a.reportUnit(trainee, slug, "one", course, "wrong", ""); r.status != want {
			t.Fatalf("%s: %d %v", when, r.status, r.body)
		}
	}
	send(409, "while it is open")
	a.examTaken(admin, trainee, course, tid)
	send(409, "while it waits for a sign-off")
	a.must(204, a.signOff(admin, asg, tid, "failed", ""))
	send(204, "signed off")
}
