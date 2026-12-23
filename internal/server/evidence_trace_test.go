package server_test

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// timelineOf is the person's whole Timeline of version id read a page of limit at a time, checked to give each event
// once and in order, as one read of everything does, once the work behind it has settled.
func (a *app) timelineOf(admin string, id, person any, limit int) []map[string]any {
	a.t.Helper()
	var out []map[string]any
	eventually(a.t, "the paged Timeline the same as the whole", func() bool {
		var ok bool
		out, ok = a.pagedTimeline(admin, id, person, limit)
		return ok
	})
	return out
}

// pagedTimeline is timelineOf once: false when the pages differ from the whole.
func (a *app) pagedTimeline(admin string, id, person any, limit int) ([]map[string]any, bool) {
	a.t.Helper()
	whole := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline?limit=200", id, person), nil, "Cookie", admin)
	if whole.status != 200 {
		a.t.Fatalf("the Timeline: %d %v", whole.status, whole.body)
	}
	var paged []any
	for before := ""; ; {
		q := fmt.Sprintf("?limit=%d", limit)
		if before != "" {
			q += "&before=" + url.QueryEscape(before)
		}
		p := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline%s", id, person, q), nil, "Cookie", admin)
		if p.status != 200 {
			a.t.Fatalf("a page: %d %v", p.status, p.body)
		}
		paged = append(paged, p.body["events"].([]any)...)
		next, _ := p.body["next"].(string)
		if next == "" {
			break
		}
		before = next
	}
	var out []map[string]any
	for _, e := range paged {
		out = append(out, e.(map[string]any))
	}
	return out, fmt.Sprint(paged) == fmt.Sprint(whole.body["events"])
}

// noEvidenceOfAnswers fails when the evidence holds an answer, a response or a Check's output.
func noEvidenceOfAnswers(t *testing.T, what string, v any, answers ...string) {
	t.Helper()
	s := fmt.Sprint(v)
	for _, x := range append([]string{"response", "expected", "Expected", "Found"}, answers...) {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(x) + `\b`).MatchString(s) {
			t.Fatalf("%s holds %q: %s", what, x, s)
		}
	}
}

// Two publisher AUs of one title and no key read apart on the Timeline, each launch by its place in the package.
func TestTwoAUsOfOneTitleReadApart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	xml := strings.Replace(geologyXML, "Wrap up", "How rocks form", 1)
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": xml, "lesson one/index.html": "<p>one</p>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})})
	id := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{tid}})
	a.started(trainee, 0)
	a.started(trainee, 2)
	units := map[string]bool{}
	for _, e := range a.timelineOf(admin, id, tid, 1) {
		if e["kind"] == "launch" {
			units[fmt.Sprint(e["unit"])] = true
		}
	}
	if !units["How rocks form (AU 1)"] || !units["How rocks form (AU 3)"] || len(units) != 2 {
		t.Fatalf("the launches' units: %v", units)
	}
	// Their titles, as staff read them on the Timeline and in Activities, keep the place too.
	tl := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline", id, tid), nil, "Cookie", admin).body
	if ts := tl["titles"].(map[string]any); ts["How rocks form (AU 1)"] != "How rocks form (AU 1)" || ts["How rocks form (AU 3)"] != "How rocks form (AU 3)" {
		t.Fatalf("the Timeline's titles: %v", ts)
	}
	var titles []string
	for _, x := range a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", id, tid), nil, "Cookie", admin).body["activities"].([]any) {
		titles = append(titles, fmt.Sprint(x.(map[string]any)["title"]))
	}
	if !slices.Contains(titles, "How rocks form (AU 1)") || !slices.Contains(titles, "How rocks form (AU 3)") {
		t.Fatalf("the Activities' titles: %v", titles)
	}
}

// quizUnit is a one-question quiz of mixq's question, the answer x.
const quizUnit = `  - kind: quiz
    key: check
    title: Check
    pass_mark: 1
    questions:
      - {key: run, prompt: "Which letter runs it?", choices: [{key: zqwrong, text: Zq wrong letter}, {key: zqright, text: Zq right letter}], answer: zqright}
`

// A quiz's recorded score is in its version's report, as a percentage, apart from the Range scores, and neither the report
// nor the Timeline holds an answer.
func TestTheReportCountsQuizzes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	aid := a.personID(admin, "alice@example.com")
	a.approvedKali(admin)
	v := a.publicCourse(admin, "mixq", func() map[string]string { f := mixqCourse(); f["course.yml"] += quizUnit; return f }())
	a.passOne(alice, "guildhallp2", "mixq")
	a.answerAU(alice, "mixq", "check", "zqwrong")
	a.answerAU(alice, "mixq", "check", "zqright")
	r := a.report(admin, v)
	if got := fmt.Sprint(r["quizzes"]); got != "[map[best:100 key:check submissions:2]]" {
		t.Fatalf("the report's quizzes: %s", got)
	}
	if strings.Contains(fmt.Sprint(r["scores"]), "check") { // a quiz makes no Range Attempt
		t.Fatalf("a quiz among the Range scores: %v", r["scores"])
	}
	noEvidenceOfAnswers(t, "the report", r, "abc", "Which letter", "zqwrong", "zqright", "Zq wrong letter", "Zq right letter")
	noEvidenceOfAnswers(t, "the Timeline", a.timelineOf(admin, v, aid, 3), "abc", "Which letter", "zqwrong", "zqright", "Zq wrong letter", "Zq right letter")
}

// An Exam's Submits through its Review each read apart on the Timeline, each linking its sitting's Review, with no
// answer or Check output.
func TestAnExamsSubmitsAndReviewReadOnTheTimeline(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	// The Exam's Submits, each answer one to look for: one right at one, two wrong at two.
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit one: %d %v", r.status, r.body)
	}
	a.examUnitDeployed(trainee, "guildhallp2", "two")
	for _, answer := range []string{"zq-answer-first", "zq-answer-second"} {
		if r := a.submitUnit(trainee, "exam", "two", map[string]string{"fixed": answer}); r.status != 202 {
			t.Fatalf("submit two: %d %v", r.status, r.body)
		}
	}
	eventually(t, "every Exam Attempt graded", func() bool {
		for _, u := range a.traineeUnits(admin, courseID, tid) {
			for _, at := range u["attempts"].([]any) {
				if at.(map[string]any)["gradedAt"] == nil {
					return false
				}
			}
		}
		return true
	})
	// Staff read each Check's output in the Attempts, never in the evidence.
	if units := fmt.Sprint(a.traineeUnits(admin, courseID, tid)); !strings.Contains(units, "zq-answer-second") {
		t.Fatalf("the Attempts' Check detail: %s", units)
	}
	a.endExam(admin, asg, tid)
	if r := a.signOff(admin, asg, tid, "passed", "Good."); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	events := a.timelineOf(admin, courseID, tid, 2)
	attempts, signed, review := 0, 0, false
	for _, e := range events {
		if strings.HasSuffix(fmt.Sprint(e["verb"]), "/scored") {
			signed++ // the sign-off, and one signed result of each unit, there at once
		}
		switch e["kind"] {
		case "attempt":
			attempts++
			if e["sitting"] != asg {
				t.Fatalf("an Attempt of no sitting: %v", e)
			}
		case "review":
			review = e["key"] == fmt.Sprintf("review/%v", asg) && e["state"] == "passed"
		}
	}
	if attempts != 3 || signed != 3 || !review {
		t.Fatalf("the Exam's events: %v", events)
	}
	noEvidenceOfAnswers(t, "the Timeline", events, "abc", "zq-answer-first", "zq-answer-second", "Good.")
	noEvidenceOfAnswers(t, "the report", a.report(admin, courseID), "abc", "zq-answer-first", "zq-answer-second", "Good.")
}
