package server_test

import (
	"fmt"
	"testing"
)

// twoUnitCourse is a Course of two Range Units on kali-desktop, each passed by the flag abc.
func twoUnitCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Two Units
units:
  - key: one
    title: First
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
  - key: two
    title: Second
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
`,
		"one.md": "Find it.\n",
	}
}

func (a *app) home(cookie string) map[string]any {
	a.t.Helper()
	r := a.do("GET", "/api/home", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("Home: %d %v", r.status, r.body)
	}
	return r.body
}

// continueTo is Home's Continue as "course/unit", and whether the person already worked on it; empty when none.
func continueTo(h map[string]any) (string, bool) {
	c, ok := h["continue"].(map[string]any)
	if !ok {
		return "", false
	}
	return c["course"].(string) + "/" + c["unit"].(string), c["started"] == true
}

func assignedOf(h map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range h["assigned"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func TestHomeOffersTheUnitLastWorkedOnOrTheNextOneAndWhatIsAssigned(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	other := a.addPerson("other@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)

	// Nothing yet: no Continue, nothing assigned.
	if h := a.home(trainee); h["continue"] != nil || len(assignedOf(h)) != 0 || h["today"] != dayFrom(0) {
		t.Fatalf("an empty Home: %v", h)
	}

	a.privateCourse(admin, "two-units", twoUnitCourse())
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "two-units", "personIds": []any{tid},
		"opensOn": dayFrom(-1), "closesOn": dayFrom(5), "dueOn": dayFrom(3)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}

	// Assigned: the Course shows with its window and due date, and Continue offers its first unit.
	h := a.home(trainee)
	as := assignedOf(h)
	if len(as) != 1 || as[0]["title"] != "Two Units" || as[0]["opensOn"] != dayFrom(-1) || as[0]["closesOn"] != dayFrom(5) ||
		as[0]["dueOn"] != dayFrom(3) || as[0]["open"] != true || as[0]["createdBy"] == "" || len(as[0]["units"].([]any)) != 2 {
		t.Fatalf("assigned: %v", as)
	}
	if _, leaks := as[0]["people"]; leaks {
		t.Fatalf("a Trainee's Home lists who else is on the Assignment: %v", as[0])
	}
	if to, started := continueTo(h); to != "two-units/one" || started {
		t.Fatalf("Continue before any work: %v", h["continue"])
	}
	// Someone the Assignment does not reach sees none of it.
	if h := a.home(other); h["continue"] != nil || len(assignedOf(h)) != 0 {
		t.Fatalf("another Trainee's Home: %v", h)
	}

	// Passing the first unit moves Continue on to the next one.
	a.passOne(trainee, "guildhallp2", "two-units")
	h = a.home(trainee)
	if to, started := continueTo(h); to != "two-units/two" || started {
		t.Fatalf("Continue after passing the first unit: %v", h["continue"])
	}
	if as := assignedOf(h); len(as) != 1 || as[0]["unitsPassed"] != 1.0 || as[0]["pastDue"] != false {
		t.Fatalf("assigned after one unit: %v", as)
	}

	// Launching the second makes it the unit last worked on.
	r = a.launchUnit(trainee, "two-units", "two")
	if r.status != 202 {
		t.Fatalf("launch the second unit: %d %v", r.status, r.body)
	}
	if to, started := continueTo(a.home(trainee)); to != "two-units/two" || !started {
		t.Fatalf("Continue after launching the second unit: %v %v", to, started)
	}

	// Its Range destroyed before any Submit, the Course is still the one to continue.
	a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", r.body["id"]), nil, "Cookie", trainee)
	a.waitGone(trainee, r.body["id"].(float64))
	if to, _ := continueTo(a.home(trainee)); to != "two-units/two" {
		t.Fatalf("Continue once the Range is gone: %v", to)
	}
}

func TestHomeKeepsAPassedCourseAsPassedAndSkipsAUnitThatCannotBeLaunchedYet(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	a.privateCourse(admin, "later", twoUnitCourse())
	for _, req := range []map[string]any{
		{"kind": "course", "slug": "one-flag", "personIds": []any{tid}, "dueOn": dayFrom(-1)},
		{"kind": "course", "slug": "later", "personIds": []any{tid}, "opensOn": dayFrom(2)},
	} {
		if r := a.assign(admin, req); r.status != 201 {
			t.Fatalf("assign %v: %d %v", req["slug"], r.status, r.body)
		}
	}

	// Not open yet: listed, but Continue offers only what can be launched today.
	h := a.home(trainee)
	if to, _ := continueTo(h); to != "one-flag/one" {
		t.Fatalf("Continue: %v", h["continue"])
	}
	for _, x := range assignedOf(h) {
		if x["slug"] == "one-flag" && x["pastDue"] != true {
			t.Fatalf("a Course past its due date: %v", x)
		}
		if x["slug"] == "later" && x["open"] != false {
			t.Fatalf("a Course not open yet: %v", x)
		}
	}

	// Passed, the Course stays on Home as passed, no longer past due, so finished work is told apart from work never
	// assigned; Continue offers it no more, and nothing else can be launched today.
	a.passOne(trainee, "guildhallp2", "one-flag")
	h = a.home(trainee)
	if h["continue"] != nil {
		t.Fatalf("Continue with nothing launchable: %v", h["continue"])
	}
	as := assignedOf(h)
	if len(as) != 2 {
		t.Fatalf("assigned after passing one: %v", as)
	}
	for _, x := range as {
		switch x["slug"] {
		case "one-flag":
			if x["status"] != "passed" || x["passedAt"] == nil || x["pastDue"] != false || x["unitsPassed"] != x["unitsTotal"] {
				t.Fatalf("the passed Course on Home: %v", x)
			}
		case "later":
			if x["status"] != "not_started" || x["passedAt"] != nil {
				t.Fatalf("the Course not started: %v", x)
			}
		}
	}
}
