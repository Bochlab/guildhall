package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// What the learner's outline, staff's roster, a person's evidence,
// the Assignments page and the Courses list say, each from the one standing.

// startedUnits is the units of Course slug as its page reads them for cookie, by key: whether each was worked on.
func (a *app) startedUnits(cookie, slug string) map[string]bool {
	a.t.Helper()
	r := a.do("GET", "/api/learn/courses/"+slug, nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("the Course: %d %v", r.status, r.body)
	}
	out := map[string]bool{}
	for _, u := range r.body["units"].([]any) {
		u := u.(map[string]any)
		out[fmt.Sprint(u["key"])] = u["started"] == true
	}
	return out
}

// An untouched unit is told apart from one worked on: nothing is started until the learner opens it, then only that
// one; a Review starts nothing, and who is moved to a new version starts fresh.
func TestTheOutlineTellsAnUntouchedUnitFromOneWorkedOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	dee := a.addPerson("dee@example.com", false, false)
	a.privateCourse(admin, "acts", twoActsCourse("Acts"))
	a.assign(admin, map[string]any{"kind": "course", "slug": "acts", "personIds": []any{a.personID(admin, "dee@example.com")}})
	if got := a.startedUnits(dee, "acts"); got["practice"] || got["final"] {
		t.Fatalf("started before any work: %v", got)
	}
	a.playAU(dee, "acts", a.auIndex(dee, "acts", "practice"), "Review")
	if got := a.startedUnits(dee, "acts"); got["practice"] || got["final"] {
		t.Fatalf("started by a Review: %v", got)
	}
	a.playAU(dee, "acts", a.auIndex(dee, "acts", "final"), "")
	if got := a.startedUnits(dee, "acts"); got["practice"] || !got["final"] {
		t.Fatalf("after opening the quiz: %v", got)
	}
	a.moved(admin, a.privateCourse(admin, "acts", twoActsCourse("Acts again")), 0, true)
	if got := a.startedUnits(dee, "acts"); got["practice"] || got["final"] {
		t.Fatalf("a new version: %v", got)
	}
}

// Staff read each activity of a person's version apart from its Range Units (whether it counts, whether it is met, a
// quiz's submissions and best score), the version beside each standing on the roster, and on the Assignments page
// which units count; the Courses list counts an imported Course's activities.
func TestStaffSeeEachActivityWhatCountsAndTheVersionOfEachStanding(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	aid := a.personID(admin, "alice@example.com")
	a.approvedKali(admin)
	// A CTF: its knowledge check and quiz are practice, only its Range Unit counts.
	ctf := mixqCourse()
	ctf["course.yml"] = strings.Replace(ctf["course.yml"], "title: MixQ\n", "title: MixQ\nstyle: ctf\n", 1) + quizUnit
	ctfID := a.privateCourse(admin, "mixq", ctf)
	acts := a.privateCourse(admin, "acts", twoActsCourse("Acts"))
	for _, slug := range []string{"mixq", "acts"} {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{aid}}); r.status != 201 {
			t.Fatalf("assign %s: %d %v", slug, r.status, r.body)
		}
	}
	a.answerAU(alice, "mixq", "check", "zqwrong")
	a.answerAU(alice, "mixq", "check", "zqright")
	l, _ := a.playAU(alice, "acts", a.auIndex(alice, "acts", "final"), "")
	if r := a.auDo(alice, l, "responses", map[string]any{"responses": map[string]string{"q": "a"}}); r.status != 200 {
		t.Fatalf("submit the quiz: %d %v", r.status, r.body)
	}

	activities := func(id any) string {
		r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", id, aid), nil, "Cookie", admin)
		if r.status != 200 {
			t.Fatalf("the person's evidence: %d %v", r.status, r.body)
		}
		var out []string
		for _, x := range r.body["activities"].([]any) {
			x := x.(map[string]any)
			out = append(out, fmt.Sprintf("%v %v counted=%v satisfied=%v n=%v best=%v", x["kind"], x["key"], x["counted"], x["satisfied"], x["submissions"], x["best"]))
		}
		return strings.Join(out, "|")
	}
	if got, want := activities(ctfID), "knowledge_check practice counted=false satisfied=false n=0 best=<nil>|quiz check counted=false satisfied=false n=2 best=100"; got != want {
		t.Fatalf("the CTF's activities: %s, want %s", got, want)
	}
	// The quiz counts as its result is recorded, before any Close or sweep.
	if got, want := activities(acts), "knowledge_check practice counted=true satisfied=false n=0 best=<nil>|quiz final counted=true satisfied=true n=1 best=100"; got != want {
		t.Fatalf("the Course's activities once the quiz is recorded: %s, want %s", got, want)
	}

	// A Candidate keeps the key final for another quiz, Geometry: read from it, alice's evidence is v1's, titled as v1
	// titles it, and v1's Timeline is the one behind it; the Candidate's own Timeline titles the key as it does.
	v2files := twoActsCourse("Acts")
	v2files["course.yml"] = strings.Replace(v2files["course.yml"], "title: Final quiz", "title: Geometry", 1)
	a.writeCourse("acts", v2files)
	v2 := a.submitCourse(admin, "acts").body["courseId"]
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", v2, aid), nil, "Cookie", admin)
	var titles []string
	for _, x := range r.body["activities"].([]any) {
		titles = append(titles, fmt.Sprint(x.(map[string]any)["title"]))
	}
	if r.body["measuredId"] != acts || r.body["measuredVersion"] != 1.0 || strings.Join(titles, ",") != "Practice,Final quiz" {
		t.Fatalf("alice read from the Candidate: measured %v v%v, %v", r.body["measuredId"], r.body["measuredVersion"], titles)
	}
	for id, want := range map[any]string{acts: "1 Final quiz", v2: "2 Geometry"} {
		tl := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline", id, aid), nil, "Cookie", admin).body
		if got := fmt.Sprintf("%v %v", tl["version"], tl["titles"].(map[string]any)["final"]); got != want {
			t.Fatalf("the Timeline of %v: %s, want %s", id, got, want)
		}
	}

	_, roster := a.list(admin, fmt.Sprintf("/api/courses/%v/trainees", ctfID))
	if len(roster) != 1 || roster[0]["version"] != 1.0 || roster[0]["held"] != nil {
		t.Fatalf("the roster: %v", roster)
	}

	counted := map[string]string{}
	for _, x := range a.assignments(admin) {
		var us []string
		for _, u := range x["units"].([]any) {
			u := u.(map[string]any)
			us = append(us, fmt.Sprintf("%v=%v", u["key"], u["counted"]))
		}
		counted[fmt.Sprint(x["slug"])] = strings.Join(us, " ")
	}
	if counted["mixq"] != "practice=false one=true check=false" || counted["acts"] != "practice=true final=true" {
		t.Fatalf("what counts on the Assignments page: %v", counted)
	}

	a.geoAssigned(admin)
	_, list := a.list(admin, "/api/courses")
	for _, c := range list {
		if want := map[string]any{"geo": 3.0, "acts": nil, "mixq": nil}[fmt.Sprint(c["slug"])]; c["activities"] != want {
			t.Fatalf("%v's activities on the Courses list: %v, want %v", c["slug"], c["activities"], want)
		}
	}
}
