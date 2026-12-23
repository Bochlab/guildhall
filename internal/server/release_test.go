package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// moveTo gives Course release id to the people of Assignment asg (0: every one).
func (a *app) moveTo(cookie string, id, asg any, everyone bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/courses/%v/move", id), map[string]any{"assignmentId": asg, "everyone": everyone}, "Cookie", cookie)
}

// moved is moveTo, which must go through.
func (a *app) moved(cookie string, id, asg any, everyone bool) {
	a.t.Helper()
	if r := a.moveTo(cookie, id, asg, everyone); r.status != 200 {
		a.t.Fatalf("move to release %v: %d %v", id, r.status, r.body)
	}
}

// withUnitTwo is oneFlagCourse with a second Range Unit.
func withUnitTwo() map[string]string {
	files := oneFlagCourse()
	files["course.yml"] += "  - key: two\n    title: Two\n    blueprint: kali-desktop\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}\n"
	return files
}

// A new release moves nobody: who passed, started, or was given the old one reads the same everywhere, and only
// MoveCourse changes that: new people only, or everyone who has not passed.
func TestANewReleaseMovesNobodyUntilStaffChoose(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	passed := a.addPerson("passed@example.com", false, false) // guildhallp2
	started := a.addPerson("started@example.com", false, false)
	fresh := a.addPerson("fresh@example.com", false, false)
	pid, sid, fid := a.personID(admin, "passed@example.com"), a.personID(admin, "started@example.com"), a.personID(admin, "fresh@example.com")
	a.approvedKali(admin)
	v1 := a.privateCourse(admin, "one-flag", oneFlagCourse())
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{pid, sid, fid}}).body["id"]
	a.passOne(passed, "guildhallp2", "one-flag")
	a.playAU(started, "one-flag", 0, "")

	read := func(when string, want map[string]string) {
		t.Helper()
		for email, w := range want {
			cookie, id := map[string]string{"passed": passed, "started": started, "fresh": fresh}[email], map[string]any{"passed": pid, "started": sid, "fresh": fid}[email]
			units := w[strings.LastIndex(w, " ")+1:]
			homeWant := units
			if strings.HasPrefix(w, "passed") {
				homeWant, w = units+" passed", w+" +at"
			}
			now := a.courseVersions(admin, "one-flag")
			same(t, when+", "+email, a.everywhere(admin, cookie, id, int64(now[len(now)-1]["id"].(float64)), nil, "one-flag"), w, homeWant)
		}
	}
	before := map[string]string{"passed": "passed 1/1", "started": "in_progress 0/1", "fresh": "not_started 0/1"}
	read("before", before)

	v2 := a.newVersion(admin, "one-flag", withUnitTwo())
	read("a new release", before)
	as := a.assignments(admin)[asg.(float64)]
	if n, _ := as["newer"].(map[string]any); as["version"] != 1.0 || n["version"] != 2.0 || fmt.Sprint(n["courseId"]) != fmt.Sprint(v2) {
		t.Fatalf("the Assignment says: version %v, newer %v", as["version"], as["newer"])
	}

	// A Trainee moves nobody, an old release takes nobody.
	if r := a.moveTo(started, v2, asg, true); r.status != 403 {
		t.Fatalf("a Trainee moves people: %d %v", r.status, r.body)
	}
	if r := a.moveTo(admin, v1, asg, true); r.status != 409 {
		t.Fatalf("move to a replaced release: %d %v", r.status, r.body)
	}

	if r := a.moveTo(admin, v2, asg, false); r.status != 200 || r.body["moved"] != 0.0 {
		t.Fatalf("new people only: %d %v", r.status, r.body)
	}
	read("new people only", map[string]string{"passed": "passed 1/1", "started": "in_progress 0/1", "fresh": "not_started 0/2"})
	if r := a.moveTo(admin, v2, asg, true); r.status != 200 || r.body["moved"] != 1.0 || r.body["kept"] != 1.0 {
		t.Fatalf("everyone: %d %v", r.status, r.body)
	}
	read("everyone", map[string]string{"passed": "passed 1/1", "started": "not_started 0/2", "fresh": "not_started 0/2"})
	// Reports and records keep the work with the release it was done on.
	counts := func(id any) string {
		r := a.report(admin, id)
		return fmt.Sprintf("%v people, %v started, %v passed", r["people"], r["started"], r["satisfied"])
	}
	if got := counts(v1); got != "2 people, 2 started, 1 passed" {
		t.Fatalf("the old release's report: %s", got)
	}
	if got := counts(v2); got != "2 people, 0 started, 0 passed" {
		t.Fatalf("the new release's report: %s", got)
	}
	if _, old := a.exported(admin, "statements", map[string]any{"person": pid, "version": v1}, 100); len(old) == 0 {
		t.Fatal("the old release's records of who passed it are not exported")
	}
	if st, _, _ := a.startExport(admin, "statements", map[string]any{"person": pid, "version": v2}); st == 201 {
		if _, now := a.exported(admin, "statements", map[string]any{"person": pid, "version": v2}, 100); len(now) != 0 {
			t.Fatalf("records of work nobody did on the new release: %d", len(now))
		}
	}
	if n := len(a.auditOf("course.move")); n != 2 {
		t.Fatalf("audited moves: %d", n)
	}
}

// What a passed Course opened in a Campaign stays open and counted through a release of it, and through a retirement of
// a Course the person started; one who did not start a retired Course cannot.
func TestAReleaseOrRetirementNeverTakesAPassOrAnOpenedCourseAway(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	late := a.addPerson("late@example.com", false, false)
	a.approvedKali(admin)
	a.privateCourse(admin, "file-basics", quizCourse("File basics"))
	shares := a.privateCourse(admin, "shared-folders", sharesCourse())
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, a.personID(admin, "sam@example.com"), soc)
	a.joinClass(admin, a.personID(admin, "late@example.com"), soc)
	if r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Windows shares", "goal": "Share a folder safely.",
		"courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}}); r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	a.answerAU(sam, "file-basics", "practice", "x")
	want := "1: 1 File basics passed 2 Shared folders not_started"
	if got := stepsView(a.campaignOn(sam)); got != want {
		t.Fatalf("before: %s", got)
	}

	v2 := a.newVersion(admin, "file-basics", quizCourse("File basics again"))
	a.moveTo(admin, v2, 0, true)
	if got := stepsView(a.campaignOn(sam)); got != want && got != strings.Replace(want, "File basics", "File basics again", 1) {
		t.Fatalf("after a release given to everyone: %s", got)
	}
	a.answerAU(sam, "shared-folders", "practice", "x")
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", shares), map[string]any{}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if got := stepsView(a.campaignOn(sam)); !strings.HasSuffix(got, "Shared folders in_progress") {
		t.Fatalf("a retired Course they started: %s", got)
	}
	if l := a.launchAU(sam, "shared-folders", a.auIndex(sam, "shared-folders", "practice"), nil); l.status != 201 {
		t.Fatalf("go on in a retired Course: %d %v", l.status, l.body)
	}
	a.answerAU(late, "file-basics", "practice", "x")
	if r := a.learn(late, "shared-folders"); r.status != 404 {
		t.Fatalf("a retired Course opened to someone new: %d %v", r.status, r.body)
	}
}

// A CTF's board ranks the release its Assignment gives: a new release leaves it, a move keeps it for staff and starts a
// fresh one.
func TestAScoreboardStaysWithTheReleaseItsAssignmentGives(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	a.approvedKali(admin)
	v1 := a.privateCourse(admin, "capture", ctfCourse())
	a.setScoreboard(admin, v1, true)
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}).body["id"]
	a.deployUnit(alice, "guildhallp2", "capture")
	a.graded(alice, "capture", map[string]string{"small": "abc"})
	files := ctfCourse()
	files["one.md"] = "Find them again.\n"
	v2 := a.newVersion(admin, "capture", files)
	want := "[[]/30 alice@example.com:10*]"
	if _, bs := a.boards(alice, "capture"); fmt.Sprint(bs) != want {
		t.Fatalf("after a release: %v", bs)
	}
	a.moveTo(admin, v2, asg, false)
	if _, bs := a.boards(alice, "capture"); fmt.Sprint(bs) != want { // she plays on with the old one, and its board
		t.Fatalf("after the move: %v", bs)
	}
	if _, bs := a.boards(admin, "capture"); fmt.Sprint(bs) != "[[]/30]" && fmt.Sprint(bs) != "[[]/30 ]" {
		t.Fatalf("the new board ranks who plays the new release: %v", bs)
	}
	if _, old := a.list(admin, fmt.Sprintf("/api/learn/courses/capture/scoreboards?version=%v", v1)); len(old) != 1 || old[0]["entries"].([]any)[0].(map[string]any)["points"] != 10.0 {
		t.Fatalf("the kept board: %v", old)
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v2), map[string]any{}, "Cookie", admin))
	if _, bs := a.boards(alice, "capture"); fmt.Sprint(bs) != want {
		t.Fatalf("after the CTF is retired: %v", bs)
	}
}

// A Submit still being graded when everyone moves may be the pass, so its person stays on the release they made it on.
func TestASubmitBeingGradedKeepsItsRelease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{a.personID(admin, "sam@example.com")}}).body["id"]
	a.deployUnit(sam, "guildhallp2", "one-flag")
	a.holdGrades()
	if r := a.submitUnit(sam, "one-flag", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	v2 := a.newVersion(admin, "one-flag", withUnitTwo())
	if r := a.moveTo(admin, v2, asg, true); r.status != 200 || r.body["moved"] != 0.0 || r.body["kept"] != 1.0 {
		t.Fatalf("everyone, with a Submit being graded: %d %v", r.status, r.body)
	}
	a.releaseGrades(a.personID(admin, "sam@example.com"))
	if c := a.learn(sam, "one-flag").body; c["version"] != 1.0 || c["passedAt"] == nil {
		t.Fatalf("after the grade: %v", c)
	}
}
