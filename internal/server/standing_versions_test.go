package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// quizCourse is a Course of one knowledge check, which counts.
func quizCourse(title string) map[string]string {
	f := mixqCourse()
	y := f["course.yml"]
	f["course.yml"] = "title: " + title + "\n" + y[strings.Index(y, "units:"):strings.Index(y, "  - key: one")]
	return f
}

// answerAU opens the activity key of slug in the player, answers its question run with choice, and closes it.
func (a *app) answerAU(cookie, slug, key, choice string) {
	a.t.Helper()
	l, _ := a.playAU(cookie, slug, a.auIndex(cookie, slug, key), "")
	if r := a.auDo(cookie, l, "responses", map[string]any{"responses": map[string]string{"run": choice}}); r.status != 200 {
		a.t.Fatalf("answer %s: %d %v", key, r.status, r.body)
	}
	if r := a.auDo(cookie, l, "close", nil); r.status != 204 {
		a.t.Fatalf("close %s: %d %v", key, r.status, r.body)
	}
}

// report is staff's report of Course version id.
func (a *app) report(admin string, id any) map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/report", id), nil, "Cookie", admin)
	if r.status != 200 {
		a.t.Fatalf("report %v: %d %v", id, r.status, r.body)
	}
	return r.body
}

// personRead is staff's read of the person on Course version id: their standing and units.
func (a *app) personRead(admin string, id, person any) map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", id, person), nil, "Cookie", admin)
	if r.status != 200 {
		a.t.Fatalf("the person read: %d %v", r.status, r.body)
	}
	return r.body
}

// An earlier version is measured on its own counted units, from its own package, after a new one is approved: a
// finished knowledge check stays 1/1 passed, a passed Range Unit beside an unmet check stays 1/2, and a partial
// Course shows its activity. Who passed stays there; who is moved to the new version is not started on it.
func TestAnEarlierVersionIsMeasuredOnItsOwnUnits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)
	tid, bid := a.personID(admin, "trainee@example.com"), a.personID(admin, "bob@example.com")
	a.approvedKali(admin)
	q1 := a.publicCourse(admin, "qz", quizCourse("Quiz"))
	m1 := a.publicCourse(admin, "mixq", mixqCourse())
	a.answerAU(trainee, "qz", "practice", "x")
	a.passOne(trainee, "guildhallp2", "mixq") // the Range Unit, not the check
	before := map[string]string{
		"qz":   view(a.personRead(admin, q1, tid)["standing"].(map[string]any), "passedAt", "units"),
		"mixq": view(a.personRead(admin, m1, tid)["standing"].(map[string]any), "passedAt", "units"),
	}
	if before["qz"] != "passed 1/1 +at" || before["mixq"] != "in_progress 1/2" {
		t.Fatalf("before: %v", before)
	}
	if row := a.trainees(admin, q1)["trainee@example.com"]; row["lastActivity"] == nil {
		t.Fatalf("a Course of activities shows no activity: %v", row)
	}
	if row, ok := a.trainees(admin, q1)["bob@example.com"]; ok || view(a.learn(bob, "qz").body["progress"].(map[string]any), "", "units") != "not_started 0/1" {
		t.Fatalf("bob started: %v %v", row, a.learn(bob, "qz").body["progress"])
	}
	_ = bid
	q2 := a.newVersion(admin, "qz", func() map[string]string { f := quizCourse("Quiz"); f["intro.md"] = "# Again\n"; return f }())
	m2 := a.newVersion(admin, "mixq", func() map[string]string { f := mixqCourse(); f["intro.md"] = "# Again\n"; return f }())
	a.moved(admin, q2, 0, true)
	a.moved(admin, m2, 0, true)
	check := func(when string) {
		t.Helper()
		for slug, id := range map[string]any{"qz": q1, "mixq": m1} {
			if got := view(a.personRead(admin, id, tid)["standing"].(map[string]any), "passedAt", "units"); got != before[slug] {
				t.Fatalf("%s: %s v1 reads %s, was %s", when, slug, got, before[slug])
			}
			tl := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline", id, tid), nil, "Cookie", admin)
			if got := view(tl.body["standing"].(map[string]any), "passedAt", "units"); got != before[slug] {
				t.Fatalf("%s: %s v1's Timeline reads %s, was %s", when, slug, got, before[slug])
			}
		}
		if r := a.report(admin, q1); r["units"] != 1.0 || r["people"] != 1.0 || r["started"] != 1.0 || r["satisfied"] != 1.0 || r["sessions"] != 1.0 {
			t.Fatalf("%s: qz v1's report: %v", when, r)
		}
		if r := a.report(admin, m1); r["units"] != 2.0 || r["people"] != 1.0 || r["started"] != 1.0 || r["satisfied"] != 0.0 {
			t.Fatalf("%s: mixq v1's report: %v", when, r)
		}
		for slug, id := range map[string]any{"qz": q2, "mixq": m2} {
			want, on := "not_started 0/2", id
			if slug == "qz" { // passed, so never moved: staff read the version the pass is of
				want, on = before[slug], q1
			}
			r := a.personRead(admin, id, tid)
			if got := view(r["standing"].(map[string]any), "passedAt", "units"); got != want || fmt.Sprint(r["measuredId"]) != fmt.Sprint(on) {
				t.Fatalf("%s: %s v2 reads %s on %v, want %s on %v", when, slug, got, r["measuredId"], want, on)
			}
			if r := a.report(admin, id); r["started"] != 0.0 || r["satisfied"] != 0.0 {
				t.Fatalf("%s: %s v2's report: %v", when, slug, r)
			}
		}
	}
	check("after the new versions")
	// The person read of v2 keeps the v1 pass as history: earned, not passed on v2.
	for _, u := range a.personRead(admin, m2, tid)["units"].([]any) {
		if u := u.(map[string]any); u["key"] == "one" && (u["passedAt"] != nil || u["earnedAt"] == nil) {
			t.Fatalf("v2's unit one: %v", u)
		}
	}
}

// Home's Continue is the first counted unit still outstanding in the Course last worked on, else in one assigned, of
// any kind, launchable as Learn shows it: a knowledge check after a passed Range Unit, the check of a quiz-only
// Course, never a Course with nothing that counts, and nothing once all is done.
func TestContinuePointsAtTheFirstOutstandingCountedUnit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "qz", quizCourse("Quiz"))
	a.privateCourse(admin, "mixq", mixqCourse())
	a.writeCourse("auto", map[string]string{"course.yml": "title: Auto\nunits:\n  - page: intro.md\n", "intro.md": "# Intro\n"})
	if r := a.approveCourse(admin, a.submitFolder(admin, "auto")); r.status != 200 {
		t.Fatalf("approve auto: %d %v", r.status, r.body)
	}
	for _, s := range []string{"auto", "qz"} {
		a.assign(admin, map[string]any{"kind": "course", "slug": s, "personIds": []any{tid}})
	}
	next := func() string {
		c, _ := a.home(trainee)["continue"].(map[string]any)
		if c == nil {
			return "none"
		}
		return fmt.Sprintf("%v/%v %v au=%v", c["course"], c["unit"], c["kind"], c["au"])
	}
	learnAU := func(slug, key string) string { return fmt.Sprint(float64(a.auIndex(trainee, slug, key))) }
	if got, want := next(), "qz/practice knowledge_check au="+learnAU("qz", "practice"); got != want {
		t.Fatalf("a quiz-only Course: %s, want %s", got, want)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "mixq", "personIds": []any{tid}})
	a.passOne(trainee, "guildhallp2", "mixq") // worked on last, its Range Unit passed
	if got, want := next(), "mixq/practice knowledge_check au="+learnAU("mixq", "practice"); got != want {
		t.Fatalf("the mixed Course after its Range Unit: %s, want %s", got, want)
	}
	a.answerAU(trainee, "mixq", "practice", "x")
	eventually(t, "mixq passed", func() bool { return a.learn(trainee, "mixq").body["passedAt"] != nil })
	if got, want := next(), "qz/practice knowledge_check au="+learnAU("qz", "practice"); got != want {
		t.Fatalf("after mixq: %s, want %s", got, want)
	}
	a.answerAU(trainee, "qz", "practice", "x")
	eventually(t, "nothing to pick up", func() bool { return next() == "none" })
}
