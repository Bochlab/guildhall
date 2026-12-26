package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// trainees is a Course's Trainees tab, by email.
func (a *app) trainees(cookie string, courseID any) map[string]map[string]any {
	a.t.Helper()
	status, list := a.list(cookie, fmt.Sprintf("/api/courses/%v/trainees", courseID))
	if status != 200 {
		a.t.Fatalf("the Trainees tab: %d", status)
	}
	out := map[string]map[string]any{}
	for _, p := range list {
		out[p["email"].(string)] = p
	}
	return out
}

func TestACoursesTraineesTabShowsEveryoneTakingItAndHowFarEachIs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2, guildhallp2
	a.addPerson("waiting@example.com", false, false)
	a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	id := a.publicCourse(admin, "one-flag", oneFlagCourse())
	soc := a.newClass(admin, "SOC 2026-Q4").body["id"]
	a.joinClass(admin, a.personID(admin, "waiting@example.com"), soc)
	a.joinClass(admin, a.personID(admin, "trainee@example.com"), soc)
	a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{soc}, "dueOn": dayFrom(-1)})

	// Everyone an Assignment reaches, before they start; nobody else.
	ts := a.trainees(instructor, id)
	if w := ts["waiting@example.com"]; len(ts) != 2 || w["status"] != "not_started" || w["unitsPassed"] != 0.0 || w["units"] != 1.0 ||
		w["attempts"] != 0.0 || w["lastActivity"] != nil || w["pastDue"] != true || fmt.Sprint(w["classes"]) != "[SOC 2026-Q4]" || w["assigned"] != true {
		t.Fatalf("the Trainees tab before anyone starts: %v", ts)
	}

	// A pass: units passed, Attempts, and last activity.
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(a.passOne(trainee, "guildhallp2", "one-flag"))), nil, "Cookie", trainee)
	ts = a.trainees(admin, id)
	if p := ts["trainee@example.com"]; p["status"] != "passed" || p["unitsPassed"] != 1.0 || p["attempts"] != 1.0 || p["lastActivity"] == nil ||
		p["passedAt"] == nil || p["pastDue"] != false {
		t.Fatalf("the Trainee who passed: %v", p)
	}
	// Someone who launched a Range Unit and destroyed it without a Submit is still taking it.
	other := a.addPerson("starter@example.com", false, false) // guildhallp6
	rg := a.launchUnit(other, "one-flag", "one").body["id"].(float64)
	a.waitState(other, rg, "deploying")
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(rg)), nil, "Cookie", other)
	a.waitGone(other, rg)
	if p := a.trainees(admin, id)["starter@example.com"]; p["status"] != "in_progress" || p["attempts"] != 0.0 || p["lastActivity"] == nil {
		t.Fatalf("a launch whose Range is gone: %v", p)
	}
	// A Public Course lists who started it without an Assignment too.
	a.leaveClass(admin, a.personID(admin, "trainee@example.com"), soc)
	if p := a.trainees(admin, id)["trainee@example.com"]; p["status"] != "passed" || p["assigned"] != false || fmt.Sprint(p["classes"]) != "[]" {
		t.Fatalf("after leaving the Class: %v", p)
	}

	// Only staff.
	if status, _ := a.list(trainee, fmt.Sprintf("/api/courses/%v/trainees", id)); status != 403 {
		t.Fatalf("a Trainee opens the Trainees tab: %d", status)
	}
	if r := a.do("GET", "/api/courses/999999/trainees", nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("no such Course: %d %v", r.status, r.body)
	}
}

func TestStaffOpenAnyAttemptAndSeeWhatEachCheckExpectedAndFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	id := a.publicCourse(admin, "flags", flagCourse())
	tid := a.personID(admin, "trainee@example.com")

	rg := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, rg, "deploying")
	_, flags := seededFlags(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	root := flags["/root/flag.txt"]
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, rg, "deployed")
	first := a.graded(trainee, "flags", map[string]string{"fixed": "nope", "seeded": "guildhall-guess"})
	a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"})
	// The Range goes; what its seeded flags were stays with the Attempts.
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(rg)), nil, "Cookie", trainee)
	a.waitGone(trainee, rg)

	path := fmt.Sprintf("/api/courses/%v/trainees/%v", id, tid)
	r := a.do("GET", path, nil, "Cookie", instructor)
	if r.status != 200 || r.body["email"] != "trainee@example.com" {
		t.Fatalf("a Trainee's Attempts: %d %v", r.status, r.body)
	}
	units := r.body["units"].([]any)
	u := units[0].(map[string]any)
	ats := u["attempts"].([]any)
	if len(units) != 1 || u["key"] != "one" || u["title"] != "One" || u["passedAt"] == nil || len(ats) != 2 {
		t.Fatalf("the unit: %v", r.body)
	}
	at := ats[1].(map[string]any) // newest first
	if at["id"] != first["id"] || at["passed"] != false || at["points"] != 0.0 || at["total"] != 40.0 || at["courseVersion"] != 1.0 {
		t.Fatalf("the first Attempt: %v", at)
	}
	res := results(at)
	for key, want := range map[string]string{
		"fixed":      "kind:flag expect:match description:The fixed answer points:10 passed:false expected:answer-abc found:nope reason:",
		"not-decoy":  "kind:flag expect:no_match description:Not the decoy points:10 passed:false expected:answer-decoy found: reason:No answer was given.",
		"seeded":     "kind:seeded_flag expect:match description:The flag in root points:10 passed:false expected:" + root + " found:guildhall-guess reason:",
		"not-seeded": "kind:seeded_flag expect:no_match description:Anything but the tmp flag points:5 passed:false expected:" + flags["/tmp/other.txt"] + " found: reason:No answer was given.",
	} {
		x := res[key]
		got := fmt.Sprintf("kind:%v expect:%v description:%v points:%v passed:%v expected:%v found:%v reason:%v",
			x["kind"], x["expect"], x["description"], x["points"], x["passed"], str(x["expected"]), str(x["found"]), str(x["reason"]))
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", key, got, want)
		}
	}
	if s := res["state"]; s["command"] != "true" || s["vm"] == nil || s["expected"] != "exit 0" || s["passed"] != false {
		t.Errorf("the state Check: %v", s)
	}
	if res["seeded"]["required"] != true {
		t.Errorf("the required mark: %v", res["seeded"])
	}

	// A Trainee reaches none of it, not even their own: their Course page is their view.
	if r := a.do("GET", path, nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee opens Attempts: %d %v", r.status, r.body)
	}
	if r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/999999", id), nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("no such person: %d %v", r.status, r.body)
	}
	// The Trainee's own view still holds no expected answer or seeded flag, now the flags are kept with the Attempts.
	status, body, _ := a.raw("GET", "/api/learn/courses/flags", trainee)
	for _, s := range []string{root, "answer-abc", "\"expected\"", "guildhall-guess"} {
		if status != 200 || strings.Contains(body, s) {
			t.Fatalf("the Trainee's Course holds %q: %s", s, body)
		}
	}
}

// str is a JSON string, or empty when absent.
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func TestEachClassShowsAGridOfItsMembersAgainstTheirCourses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.addPerson("waiting@example.com", false, false)
	a.addPerson("outside@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	a.publicCourse(admin, "flags", flagCourse())
	soc := a.newClass(admin, "SOC 2026-Q4").body["id"]
	empty := a.newClass(admin, "Empty").body["id"]
	for _, e := range []string{"trainee@example.com", "waiting@example.com"} {
		a.joinClass(admin, a.personID(admin, e), soc)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{soc}, "dueOn": dayFrom(-1)})
	a.passOne(trainee, "guildhallp2", "one-flag")
	// The Trainee also started a Public Course on their own. The Class was not assigned it, so it is not on its page.
	a.launchUnit(trainee, "flags", "one")

	path := fmt.Sprintf("/api/classes/%v/progress", soc)
	r := a.do("GET", path, nil, "Cookie", instructor)
	if r.status != 200 || r.body["name"] != "SOC 2026-Q4" {
		t.Fatalf("the grid: %d %v", r.status, r.body)
	}
	var cols []string
	for _, c := range r.body["courses"].([]any) {
		c := c.(map[string]any)
		cols = append(cols, fmt.Sprint(c["slug"], " ", c["title"], " ", c["units"]))
	}
	if fmt.Sprint(cols) != "[one-flag One Flag 1]" {
		t.Fatalf("the grid's Courses: %v", cols)
	}
	rows := map[string]map[string]any{}
	for _, m := range r.body["members"].([]any) {
		rows[m.(map[string]any)["email"].(string)] = m.(map[string]any)
	}
	cell := func(email, slug string) string {
		c, ok := rows[email]["courses"].(map[string]any)[slug].(map[string]any)
		if !ok {
			return "-"
		}
		return fmt.Sprint(c["status"], " ", c["unitsPassed"], " ", c["pastDue"])
	}
	if len(rows) != 2 || rows["trainee@example.com"]["xp"] != 10.0 ||
		cell("trainee@example.com", "one-flag") != "passed 1 false" || cell("trainee@example.com", "flags") != "-" ||
		cell("waiting@example.com", "one-flag") != "not_started 0 true" || cell("waiting@example.com", "flags") != "-" {
		t.Fatalf("the grid's rows: %v", rows)
	}

	if r := a.do("GET", fmt.Sprintf("/api/classes/%v/progress", empty), nil, "Cookie", admin); r.status != 200 ||
		len(r.body["members"].([]any)) != 0 || len(r.body["courses"].([]any)) != 0 {
		t.Fatalf("an empty Class: %d %v", r.status, r.body)
	}
	if r := a.do("GET", path, nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee opens the grid: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/classes/999999/progress", nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("no such Class: %d %v", r.status, r.body)
	}
}
