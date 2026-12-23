package server_test

import (
	"fmt"
	"testing"
	"time"
)

// A generated activity's result counts as it is recorded, before its tab closes. The sweeps here
// run at start and then not again, so nothing but the action itself can refresh the standing.

// countsCourse has a page, a knowledge check and a quiz that each count on completion alone: a failed quiz counts.
func countsCourse() map[string]string {
	return map[string]string{"course.yml": `title: Counts
units:
  - kind: page
    key: intro
    title: Intro
    page: intro.md
    move_on: Completed
  - kind: knowledge_check
    key: practice
    title: Practice
    move_on: Completed
    questions:
      - {key: run, prompt: "Which letter runs a file?", choices: [{key: r, text: r, feedback: "No."}, {key: x, text: x, feedback: "Yes."}], answer: x}
  - kind: quiz
    key: final
    title: Final
    move_on: Completed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`, "intro.md": "# Intro\n"}
}

// noSweepApp is an app whose sweeps run once at start and then not again in the test.
func noSweepApp(t *testing.T) *app {
	a := newUnstartedApp(t)
	a.sweep = time.Hour
	a.start()
	return a
}

// counted is what a separate Home read and staff's roster say of person's standing in Course slug (version id).
func (a *app) counted(admin, cookie string, person, id any, slug string) string {
	a.t.Helper()
	e := a.everywhere(admin, cookie, person, id, nil, slug)
	home := ""
	for k, v := range e {
		if len(k) > 5 && k[:5] == "home " {
			home = v
		}
	}
	return fmt.Sprintf("home %s | roster %s", home, atless(map[string]string{"x": e["trainees"]})["x"])
}

// A page read, a knowledge check completed and a quiz failed under a rule that asks only for completion each count
// on Home and the roster at once, with no Close and no sweep; a quiz failed under a Passed rule does not, whatever
// its score. A Review records nothing and counts nothing.
func TestAGeneratedActivityCountsBeforeItsTabCloses(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	pid := a.personID(admin, "sam@example.com")
	id := a.privateCourse(admin, "counts", countsCourse())
	acts := a.privateCourse(admin, "acts", twoActsCourse("Acts"))
	for _, slug := range []string{"counts", "acts"} {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{pid}}); r.status != 201 {
			t.Fatalf("assign %s: %d %v", slug, r.status, r.body)
		}
	}
	step := func(what, want string) {
		t.Helper()
		if got := a.counted(admin, sam, pid, id, "counts"); got != want {
			t.Fatalf("%s: %s, want %s", what, got, want)
		}
	}

	rv, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "intro"), "Review")
	if r := a.auDo(sam, rv, "complete", nil); r.status != 409 {
		t.Fatalf("a Review's complete: %d %v", r.status, r.body)
	}
	page, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "intro"), "")
	if r := a.auDo(sam, page, "complete", nil); r.status != 200 {
		t.Fatalf("complete the page: %d %v", r.status, r.body)
	}
	step("the page read", "home 1/3 | roster in_progress 1/3")

	kc, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "practice"), "")
	if r := a.auDo(sam, kc, "responses", map[string]any{"responses": map[string]string{"run": "r"}}); r.status != 200 {
		t.Fatalf("answer the check: %d %v", r.status, r.body)
	}
	step("the check completed", "home 2/3 | roster in_progress 2/3")

	quiz, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "final"), "")
	r := a.auDo(sam, quiz, "responses", map[string]any{"responses": map[string]string{"q": "b"}})
	if res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any); r.status != 200 || res["passed"] != false {
		t.Fatalf("fail the quiz: %d %v", r.status, r.body)
	}
	step("the quiz failed, completed", "home 3/3 passed | roster passed 3/3 +at")

	// A Passed rule: a failed quiz counts for nothing, its score aside.
	final, _ := a.playAU(sam, "acts", a.auIndex(sam, "acts", "final"), "")
	if r := a.auDo(sam, final, "responses", map[string]any{"responses": map[string]string{"q": "b"}}); r.status != 200 {
		t.Fatalf("fail the Passed quiz: %d %v", r.status, r.body)
	}
	if got := a.counted(admin, sam, pid, acts, "acts"); got != "home 0/2 | roster in_progress 0/2" {
		t.Fatalf("a failed quiz under a Passed rule: %s", got)
	}
}

// A result sent again (its answer was lost on the way to the browser) is recorded and counted once.
func TestAResultSentAgainCountsOnce(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	pid := a.personID(admin, "sam@example.com")
	id := a.privateCourse(admin, "counts", countsCourse())
	a.assign(admin, map[string]any{"kind": "course", "slug": "counts", "personIds": []any{pid}})

	page, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "intro"), "")
	if r := a.auDo(sam, page, "complete", nil); r.status != 200 {
		t.Fatalf("the page read: %d %v", r.status, r.body)
	}
	if got, want := a.counted(admin, sam, pid, id, "counts"), "home 1/3 | roster in_progress 1/3"; got != want {
		t.Fatalf("after the first: %s, want %s", got, want)
	}
	if r := a.auDo(sam, page, "complete", nil); r.status != 200 {
		t.Fatalf("the retry: %d %v", r.status, r.body)
	}
	if got, want := a.counted(admin, sam, pid, id, "counts"), "home 1/3 | roster in_progress 1/3"; got != want {
		t.Fatalf("after the retry: %s, want %s", got, want)
	}
	if n := len(a.statementsOf("completed")); n != 1 {
		t.Fatalf("%d completions", n)
	}

	quiz, _ := a.playAU(sam, "counts", a.auIndex(sam, "counts", "final"), "")
	ans := map[string]any{"responses": map[string]string{"q": "b"}}
	if r := a.auDo(sam, quiz, "responses", ans); r.status != 200 {
		t.Fatalf("the quiz: %d %v", r.status, r.body)
	}
	if r := a.auDo(sam, quiz, "responses", ans); r.status != 200 {
		t.Fatalf("the quiz retry: %d %v", r.status, r.body)
	}
	if got, want := a.counted(admin, sam, pid, id, "counts"), "home 2/3 | roster in_progress 2/3"; got != want {
		t.Fatalf("after the quiz retry: %s, want %s", got, want)
	}
	if n := len(a.statementsOf("failed")); n != 1 {
		t.Fatalf("%d quiz results", n)
	}
}
