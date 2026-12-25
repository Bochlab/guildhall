package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func missCourse(more string) map[string]string {
	f := oneFlagCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "    checks:", "    pass_mark: 0.5\n    checks:", 1) + `      - {key: other, kind: flag, description: The other one, points: 5, required: false, answer: CANARY}
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - {key: p, kind: fill_in, prompt: "Say it", answers: [CANARY], feedback: CANARY too}
  - kind: quiz
    key: quiz
    title: Quiz
    pass_mark: 1
    questions:
      - {key: q1, prompt: "One?", answer: y, choices: [{key: y, text: "Yes"}, {key: n, text: "No"}]}
      - {key: q2, prompt: "Two?", answer: y, choices: [{key: y, text: "Yes"}, {key: n, text: "No"}]}
` + more
	return f
}

// The report of what people get wrong counts people, not tries, on exactly one version, for everyone or one Class, the
// most missed first, and says nothing of what is right.
func TestWhatPeopleGetWrongIsCountedPerVersionAndClass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)
	a.approvedKali(admin)
	v1 := a.publicCourse(admin, "miss", missCourse(""))
	red := a.newClass(admin, "Red").body["id"]
	a.joinClass(admin, a.personID(admin, "bob@example.com"), red)
	misses := func(id any, class string) string {
		t.Helper()
		r := a.do("GET", fmt.Sprintf("/api/courses/%v/misses%s", id, class), nil, "Cookie", admin)
		if r.status != 200 || strings.Contains(fmt.Sprint(r.body), "CANARY") || strings.Contains(fmt.Sprint(r.body), "alice") {
			t.Fatalf("%v%s: %d %v", id, class, r.status, r.body)
		}
		var out []string
		for _, x := range r.body["rows"].([]any) {
			m := x.(map[string]any)
			s := fmt.Sprintf("%v/%v %v/%v", m["unit"], m["key"], m["missing"], m["tried"])
			if m["practice"] == true {
				s += " practice"
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	if got := misses(v1, ""); got != "" {
		t.Fatalf("before anyone tried: %s", got)
	}
	quiz := func(cookie, q1, q2 string) {
		t.Helper()
		id, _ := a.playAU(cookie, "miss", a.auIndex(cookie, "miss", "quiz"), "Normal")
		a.must(200, a.auDo(cookie, id, "responses", map[string]any{"responses": map[string]string{"q1": q1, "q2": q2}}))
		a.must(204, a.auDo(cookie, id, "close", nil))
	}
	quiz(alice, "y", "n")
	quiz(alice, "n", "n") // q1 was right once: she has it
	quiz(bob, "n", "n")
	id, _ := a.playAU(bob, "miss", a.auIndex(bob, "miss", "practice"), "Normal")
	a.must(200, a.auDo(bob, id, "responses", map[string]any{"responses": map[string]string{"p": "no idea"}}))
	a.passOne(alice, "guildhallp2", "miss") // the first Check; the other has no answer
	if got, want := misses(v1, ""), "quiz/q2 2/2, one/other 1/1, practice/p 1/1 practice, quiz/q1 1/2, one/fixed 0/1"; got != want {
		t.Fatalf("everyone: %s, want %s", got, want)
	}
	if got, want := misses(v1, fmt.Sprintf("?class=%v", red)), "practice/p 1/1 practice, quiz/q1 1/1, quiz/q2 1/1"; got != want {
		t.Fatalf("the Class: %s, want %s", got, want)
	}
	v2 := a.newVersion(admin, "miss", missCourse("  - {page: one.md, title: Read again}\n"))
	if got := misses(v2, ""); got != "" {
		t.Fatalf("the next version starts with nobody's: %s", got)
	}
}

// An Exam shows here only what someone signed off.
func TestAnExamShowsWhatPeopleGetWrongOnceItIsSignedOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	course, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	rows := func() []any {
		t.Helper()
		r := a.do("GET", fmt.Sprintf("/api/courses/%v/misses", course), nil, "Cookie", admin)
		a.must(200, r)
		return r.body["rows"].([]any)
	}
	a.examTaken(admin, trainee, course, tid)
	if got := rows(); len(got) != 0 {
		t.Fatalf("while it waits for a sign-off: %v", got)
	}
	a.must(204, a.signOff(admin, asg, tid, "failed", "Unit two"))
	if got := fmt.Sprint(rows()); !strings.Contains(got, "missing:1") || !strings.Contains(got, "unit:two") || !strings.Contains(got, "unit:one") {
		t.Fatalf("signed off: %v", got)
	}
}
