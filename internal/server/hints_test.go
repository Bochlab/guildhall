package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// hintCourse is a Course of one Range Unit whose first Check has three hints, with a debrief; style ctf or exam makes
// it one of those.
func hintCourse(style string) map[string]string {
	return map[string]string{
		"course.yml": `title: Hinted
style: ` + style + `
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    pass_mark: 0.5
    debrief: |
      CANARY-debrief: why it **worked**.
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc, hints: [CANARY-hint one, CANARY-hint two, CANARY-hint three]}
      - {key: other, kind: flag, description: Another, points: 10, answer: def, hints: [CANARY-other]}
      - {key: none, kind: flag, description: No help, points: 10, answer: ghi}
`,
		"one.md": "Find it.\n",
	}
}

// openHint opens the hint after the shown ones of a Check of the unit "one", on the version the person sees.
func (a *app) openHint(cookie, slug, check string, shown int) resp {
	a.t.Helper()
	return a.do("POST", "/api/learn/courses/"+slug+"/units/one/hint", map[string]any{"version": a.learn(cookie, slug).body["id"], "check": check, "shown": shown}, "Cookie", cookie)
}

// A learner opens a Check's hints one at a time, only after a Submit did not pass it, and reads the debrief once they
// passed. Until then neither leaves the server, they cost nothing, and an Instructor sees how many were used.
func TestHintsOpenOneAtATimeAndTheDebriefAfterThePass(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"course", "ctf"} {
		t.Run(style, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			a.approvedKali(admin)
			id := a.publicCourse(admin, "hinted", hintCourse(style))
			secret := func(when string) {
				t.Helper()
				if body := fmt.Sprint(a.learn(trainee, "hinted").body); strings.Contains(body, "CANARY") {
					t.Fatalf("%s the learner's Course holds what is not opened: %s", when, body)
				}
			}
			check := func(i int) map[string]any { return a.unit(trainee, "hinted")["checks"].([]any)[i].(map[string]any) }

			secret("before a Submit")
			if r := a.openHint(trainee, "hinted", "fixed", 0); r.status != 409 {
				t.Fatalf("a hint before any Submit: %d %v", r.status, r.body)
			}
			a.unitRange(trainee, "hinted", "one")
			a.graded(trainee, "hinted", map[string]string{"fixed": "no", "other": "def", "none": "no"})
			secret("after a failed Submit")
			if a, b, c := check(0), check(1), check(2); a["moreHints"] != 3.0 || b["moreHints"] != nil || c["moreHints"] != nil {
				t.Fatalf("what can be opened: %v %v %v", a, b, c)
			}

			// One at a time: the same request again opens no other, and none is skipped.
			for range 2 {
				if r := a.openHint(trainee, "hinted", "fixed", 0); r.status != 200 || fmt.Sprint(r.body["hints"]) != "[CANARY-hint one]" || r.body["moreHints"] != 2.0 {
					t.Fatalf("the first hint: %d %v", r.status, r.body)
				}
			}
			if r := a.openHint(trainee, "hinted", "fixed", 2); r.status != 409 {
				t.Fatalf("the third hint before the second: %d %v", r.status, r.body)
			}
			if r := a.openHint(trainee, "hinted", "fixed", 1); r.status != 200 || fmt.Sprint(r.body["hints"]) != "[CANARY-hint one CANARY-hint two]" {
				t.Fatalf("the second hint: %d %v", r.status, r.body)
			}
			for _, no := range []string{"other", "none"} { // one passed, and one without hints
				if r := a.openHint(trainee, "hinted", no, 0); r.status != 409 {
					t.Fatalf("a hint of %s: %d %v", no, r.status, r.body)
				}
			}
			if r := a.openHint(trainee, "hinted", "nope", 0); r.status != 404 {
				t.Fatalf("a hint of a Check that is not there: %d", r.status)
			}
			if r := a.do("POST", "/api/learn/courses/hinted/units/one/hint", map[string]any{"version": 999, "check": "fixed", "shown": 2}, "Cookie", trainee); r.status != 409 || r.body["code"] != "changed" {
				t.Fatalf("a hint of another version: %d %v", r.status, r.body)
			}

			// They cost no points, stay open after the pass, and the debrief is there with it.
			at := a.graded(trainee, "hinted", map[string]string{"fixed": "abc", "other": "def"})
			if at["passed"] != true || at["points"] != 20.0 {
				t.Fatalf("the pass: %v", at)
			}
			u := a.unit(trainee, "hinted")
			if k := u["checks"].([]any)[0].(map[string]any); fmt.Sprint(k["hints"]) != "[CANARY-hint one CANARY-hint two]" || k["moreHints"] != nil {
				t.Fatalf("the hints after the pass: %v", k)
			}
			if u["debrief"] != "CANARY-debrief: why it **worked**." || u["range"] == nil {
				t.Fatalf("the debrief beside the Range: %v", u["debrief"])
			}
			// Passed once, it stays theirs to read, though a later try fails.
			if at := a.graded(trainee, "hinted", map[string]string{"fixed": "no", "other": "no"}); at["passed"] != false {
				t.Fatalf("the later try: %v", at)
			}
			if u := a.unit(trainee, "hinted"); u["debrief"] != "CANARY-debrief: why it **worked**." {
				t.Fatalf("the debrief after a later try that failed: %v", u["debrief"])
			}
			// Another person has opened nothing.
			if body := fmt.Sprint(a.learn(a.addPerson("other@example.com", false, false), "hinted").body); strings.Contains(body, "CANARY") {
				t.Fatalf("another person reads them: %s", body)
			}
			// An Instructor sees how many were used.
			staff := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", id, tid), nil, "Cookie", admin).body
			if hints := staff["units"].([]any)[0].(map[string]any)["hints"]; fmt.Sprint(hints) != "[map[check:fixed of:3 opened:2]]" {
				t.Fatalf("the hints used: %v", hints)
			}
		})
	}
}

// An Exam shows neither hints nor the debrief: not to who takes it, nor to staff who look at it as a learner would.
func TestAnExamGivesNoHintsAndNoDebrief(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "hinted", hintCourse("exam"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "hinted", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.unitRange(trainee, "hinted", "one")
	if r := a.submitUnit(trainee, "hinted", "one", map[string]string{"fixed": "abc", "other": "def"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	eventually(t, "the Submit graded", func() bool {
		return a.count("SELECT count(*) FROM attempts WHERE graded_at IS NOT NULL AND passed") == 1
	})
	for who, cookie := range map[string]string{"the learner": trainee, "an Admin": admin} {
		if body := fmt.Sprint(a.learn(cookie, "hinted").body); strings.Contains(body, "CANARY") || strings.Contains(body, "moreHints") {
			t.Errorf("%s reads hints or the debrief: %s", who, body)
		}
		if r := a.openHint(cookie, "hinted", "none", 0); r.status != 409 || !strings.Contains(r.body["error"].(string), "Exam") {
			t.Errorf("a hint for %s: %d %v", who, r.status, r.body)
		}
	}
}
