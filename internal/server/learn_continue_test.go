package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// twoActsCourse is a Course of two activities and no Range: a knowledge check, then a quiz.
func twoActsCourse(title string) map[string]string {
	return map[string]string{"course.yml": "title: " + title + `
units:
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No."}
          - {key: x, text: x, feedback: "Yes."}
        answer: x
  - kind: quiz
    key: final
    title: Final quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`}
}

// Continue resumes the unit last worked on of the version and sitting taken now, as the standing reads work, launches
// too: a quiz opened in a Public Course nobody assigned is what Home offers; in an assigned
// Course the second activity, opened first, is what both screens offer; who is moved to a new version starts fresh at the first.
func TestContinueResumesTheAUWorkedOnInTheVersionTakenNow(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	cy := a.addPerson("cy@example.com", false, false)
	dee := a.addPerson("dee@example.com", false, false)
	a.publicCourse(admin, "pubq", finalQuizCourse())
	quiz := fmt.Sprintf("quiz final au=%d", a.auIndex(cy, "pubq", "final"))
	if got := continueOf(a.home(cy)["continue"]); got != "none" {
		t.Fatalf("Home before any work: %s", got)
	}
	l, start := a.playAU(cy, "pubq", a.auIndex(cy, "pubq", "final"), "")
	if start.status != 200 {
		t.Fatalf("start: %d %v", start.status, start.body)
	}
	if r := a.auDo(cy, l, "responses", map[string]any{"responses": map[string]string{"q": "b"}}); r.status != 200 {
		t.Fatalf("save an answer: %d %v", r.status, r.body)
	}
	a.agree(t, "a Public quiz with a saved answer", cy, "pubq", quiz)

	a.privateCourse(admin, "acts", twoActsCourse("Acts"))
	a.assign(admin, map[string]any{"kind": "course", "slug": "acts", "personIds": []any{a.personID(admin, "dee@example.com")}})
	practice := fmt.Sprintf("knowledge_check practice au=%d", a.auIndex(dee, "acts", "practice"))
	final := fmt.Sprintf("quiz final au=%d", a.auIndex(dee, "acts", "final"))
	a.agree(t, "assigned, nothing done", dee, "acts", practice)
	a.playAU(dee, "acts", a.auIndex(dee, "acts", "final"), "")
	a.agree(t, "the second activity opened first", dee, "acts", final)
	// A Review is no work to resume.
	a.playAU(dee, "acts", a.auIndex(dee, "acts", "practice"), "Review")
	a.agree(t, "after a Review of the first", dee, "acts", final)
	// A new version: the work on the old one steers nothing.
	v2 := a.privateCourse(admin, "acts", twoActsCourse("Acts again"))
	a.agree(t, "a new version, which moves nobody", dee, "acts", final)
	a.moved(admin, v2, 0, true)
	a.agree(t, "moved to the new version", dee, "acts", practice)
}

// A page left open on v1 asks for v1's unit: once moved to v2, with another AU at that place, the launch is refused as changed
// and nothing is launched or ended; asked for v2's unit, it launches.
func TestALaunchFromAStalePageLaunchesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.geoAssigned(admin, "trainee@example.com")
	how := "https://publisher.example/geology/au/how"
	if r := a.launchAU(trainee, "geo", 0, map[string]any{"version": v1, "unit": how}); r.status != 201 {
		t.Fatalf("launch v1's first AU: %d %v", r.status, r.body)
	}
	xml := strings.ReplaceAll(geologyXML, "/au/how", "/au/origin")
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": xml, "lesson one/index.html": "<p>one</p>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})})
	v2 := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.moved(admin, v2, 0, true)
	launches := a.launches()
	for _, want := range []map[string]any{{"version": v1, "unit": how}, {"version": v2, "unit": how}, {"version": v1, "unit": "https://publisher.example/geology/au/origin"}} {
		if r := a.launchAU(trainee, "geo", 0, want); r.status != 409 || r.body["code"] != "changed" {
			t.Fatalf("a stale launch %v: %d %v", want, r.status, r.body)
		}
	}
	if now := a.launches(); !slices.Equal(now, launches) {
		t.Fatalf("a stale launch changed something: %v, was %v", now, launches)
	}
	if r := a.launchAU(trainee, "geo", 0, map[string]any{"version": v2, "unit": "https://publisher.example/geology/au/origin"}); r.status != 201 {
		t.Fatalf("launch v2's first AU: %d %v", r.status, r.body)
	}
}

// Two sibling blocks of one title are two blocks: their AUs carry different block IDs.
func TestTwoBlocksOfOneTitleStayApart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	xml := strings.Replace(geologyXML, `  <au id="https://publisher.example/geology/au/wrap">`, `  <block id="https://publisher.example/geology/block/intro2">
    <title><langstring lang="en-US">Intro</langstring></title>
    <description><langstring lang="en-US">Again</langstring></description>
  <au id="https://publisher.example/geology/au/wrap">`, 1)
	xml = strings.Replace(xml, "    <url>wrap.html</url>\n  </au>", "    <url>wrap.html</url>\n  </au>\n  </block>", 1)
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": xml, "lesson one/index.html": "<p>one</p>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})})
	id := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	c := a.learn(trainee, "geo").body
	how, wrap := unitByKey(c, "https://publisher.example/geology/au/how"), unitByKey(c, "https://publisher.example/geology/au/wrap")
	if how["block"] != "Intro" || wrap["block"] != "Intro" || how["blockId"] == wrap["blockId"] || how["blockId"] != "https://publisher.example/geology/block/intro" {
		t.Fatalf("two blocks of one title: %v %v / %v %v", how["block"], how["blockId"], wrap["block"], wrap["blockId"])
	}
}

// A publisher's AU that completed and failed with a score reads apart: completed, not passed, its score; its rule
// (Completed) met in the standing. In an Exam nothing is shown.
func TestAPublishersOutcomesReadApart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	if r := a.do("GET", "/api/learn/courses/geo/outcomes", nil, "Cookie", trainee); r.status != 200 || len(r.body["aus"].([]any)) != 0 {
		t.Fatalf("outcomes before any work: %d %v", r.status, r.body)
	}
	l := a.started(trainee, 0)
	put := func(st map[string]any, _ int) {
		t.Helper()
		if r := a.put(l, st); r.status != 204 {
			t.Fatalf("%v: %d %s", st["verb"], r.status, r.body)
		}
	}
	put(l.stmt("initialized", l.activity, true, nil), 0)
	put(l.stmt("completed", l.activity, true, func(st map[string]any) { st["result"] = map[string]any{"completion": true, "duration": "PT1M"} }), 1)
	put(l.stmt("failed", l.activity, true, func(st map[string]any) {
		st["result"] = map[string]any{"success": false, "score": map[string]any{"scaled": 0.4}, "duration": "PT1M"}
	}), 2)
	r := a.do("GET", "/api/learn/courses/geo/outcomes", nil, "Cookie", trainee)
	aus, _ := r.body["aus"].([]any)
	if r.status != 200 || len(aus) != 1 {
		t.Fatalf("outcomes: %d %v", r.status, r.body)
	}
	o := aus[0].(map[string]any)
	if r.body["version"] != float64(a.learn(trainee, "geo").body["id"].(float64)) || o["key"] != "https://publisher.example/geology/au/how" {
		t.Fatalf("the outcomes' version and key: %v", r.body)
	}
	if o["au"] != 0.0 || o["completed"] != true || o["passed"] != false || o["score"] != 0.4 {
		t.Fatalf("the AU's outcome: %v", o)
	}
	// Another person reads none of it.
	other := a.addPerson("other@example.com", false, false)
	a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "other@example.com")}})
	if r := a.do("GET", "/api/learn/courses/geo/outcomes", nil, "Cookie", other); r.status != 200 || len(r.body["aus"].([]any)) != 0 {
		t.Fatalf("another person's outcomes: %d %v", r.status, r.body)
	}
}

// An Assignment's units are what the Course launches, each by its kind: activities without a Blueprint, Rank or XP, a
// publisher's AUs, and Range Units with theirs.
func TestAnAssignmentListsEveryKindOfUnit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.privateCourse(admin, "acts", twoActsCourse("Acts"))
	a.privateCourse(admin, "mixq", mixqCourse())
	a.geoAssigned(admin, "trainee@example.com")
	a.writeCourse("reading", map[string]string{
		"course.yml": "title: Reading\nunits:\n  - page: plain.md\n  - kind: page\n    key: intro\n    title: Intro\n    page: intro.md\n    move_on: Completed\n  - kind: knowledge_check\n    key: kc\n    title: Check\n    questions:\n      - key: q\n        prompt: Pick a\n        answer: a\n        choices:\n          - {key: a, text: A, feedback: Yes}\n          - {key: b, text: B, feedback: No}\n",
		"intro.md":   "# Intro\n", "plain.md": "# Plain\n",
	})
	if r := a.approveCourse(admin, a.submitFolder(admin, "reading")); r.status != 200 {
		t.Fatalf("approve reading: %d %v", r.status, r.body)
	}
	tid := a.personID(admin, "trainee@example.com")
	a.assign(admin, map[string]any{"kind": "course", "slug": "reading", "personIds": []any{tid}})
	a.assign(admin, map[string]any{"kind": "course", "slug": "acts", "personIds": []any{tid}})
	a.assign(admin, map[string]any{"kind": "course", "slug": "mixq", "personIds": []any{tid}})
	want := map[string]string{
		"acts":    "knowledge_check practice|quiz final",
		"reading": "page intro|knowledge_check kc",
		"mixq":    "knowledge_check practice|range one",
		"geo":     "publisher https://publisher.example/geology/au/how|publisher https://publisher.example/geology/au/quiz|publisher https://publisher.example/geology/au/wrap",
	}
	for _, x := range a.home(trainee)["assigned"].([]any) {
		x := x.(map[string]any)
		var kinds []string
		for _, u := range x["units"].([]any) {
			u := u.(map[string]any)
			kinds = append(kinds, fmt.Sprintf("%v %v", u["kind"], u["key"]))
			if u["kind"] != "range" && (u["blueprint"] != "" || u["rank"] != "" || u["xp"] != 0.0) {
				t.Fatalf("%v: an activity with a Range's marks: %v", x["slug"], u)
			}
		}
		if got := strings.Join(kinds, "|"); got != want[fmt.Sprint(x["slug"])] {
			t.Fatalf("%v's units on Home: %v, want %v", x["slug"], got, want[fmt.Sprint(x["slug"])])
		}
		delete(want, fmt.Sprint(x["slug"]))
	}
	if len(want) != 0 {
		t.Fatalf("not on Home: %v", want)
	}
}

// rangeQuizCourse is a Range Unit, a page there only to read, a quiz and another Range Unit, in the order given by first
// and last (each "one" or "two"), with no description.
func rangeQuizCourse(first, last string) map[string]string {
	unit := func(key string) string {
		return "  - key: " + key + `
    title: Range ` + key + `
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
`
	}
	return map[string]string{"course.yml": "title: Mixed\nunits:\n" + unit(first) + `  - page: read.md
  - kind: quiz
    key: final
    title: Final quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
` + unit(last), "read.md": "# Read\n\nJust read.\n", "one.md": "Find it.\n"}
}

// In a Course of a Range Unit, a page, a quiz and another Range Unit, the reading stays in its place and passing the
// first Range Unit leads both screens to the quiz, never past it; when the later Range Unit is the one passed, both lead
// back to the first outstanding unit in order.
func TestAMixedCourseLeadsInItsOwnOrder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.approvedKali(admin)
	tid := a.personID(admin, "trainee@example.com")
	a.privateCourse(admin, "mixed", rangeQuizCourse("one", "two"))
	a.assign(admin, map[string]any{"kind": "course", "slug": "mixed", "personIds": []any{tid}})
	var order []string
	for _, u := range a.learn(trainee, "mixed").body["units"].([]any) {
		u := u.(map[string]any)
		order = append(order, fmt.Sprint(u["kind"], " ", u["key"]))
	}
	if got := strings.Join(order, ", "); got != "range one, page page:read.md, quiz final, range two" {
		t.Fatalf("the units in order: %s", got)
	}
	a.agree(t, "before", trainee, "mixed", "range one")
	a.passOne(trainee, "guildhallp2", "mixed")
	a.agree(t, "the first Range Unit passed", trainee, "mixed", fmt.Sprintf("quiz final au=%d", a.auIndex(trainee, "mixed", "final")))

	// The later Range Unit passed first: back to the first outstanding, in order.
	other := a.addPerson("other@example.com", false, false) // guildhallp3
	a.privateCourse(admin, "later", rangeQuizCourse("two", "one"))
	a.assign(admin, map[string]any{"kind": "course", "slug": "later", "personIds": []any{a.personID(admin, "other@example.com")}})
	a.passOne(other, "guildhallp3", "later")
	a.agree(t, "the later Range Unit passed", other, "later", "range two")
}

// A launch of a Public Course's only Range Unit, its Range destroyed before any Submit, still makes it the Course to
// continue on Home, as on its page; a newer version is not continued from the older one's launch.
func TestARangeLaunchWhoseRangeIsGoneStillContinues(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	r := a.launchUnit(trainee, "one-flag", "one")
	if r.status != 202 {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", r.body["id"]), nil, "Cookie", trainee)
	a.waitGone(trainee, r.body["id"].(float64))
	a.agree(t, "the Range gone, no Attempt", trainee, "one-flag", "range one")
	files := oneFlagCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "title: One Flag", "title: One Flag again", 1)
	v2 := a.publicCourse(admin, "one-flag", files)
	a.agree(t, "a new version, which moves nobody", trainee, "one-flag", "range one")
	a.moved(admin, v2, 0, true)
	if got := continueOf(a.home(trainee)["continue"]); got != "none" {
		t.Fatalf("Home once moved to a new version: %s", got)
	}
}
