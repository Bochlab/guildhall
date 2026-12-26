package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// examCourse is an Exam of two Range Units on kali-desktop, each passed by one flag answer; the second allows two Submits.
func examCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Final Exam
style: exam
units:
  - page: intro.md
    title: Read first
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc, hints: [Think of abc]}
  - key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    submits: 2
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
`,
		"intro.md": "Good luck.\n",
		"one.md":   "Find it.\n",
	}
}

// examAssigned approves kali-desktop and the Exam, and assigns it to the person with the days given.
func (a *app) examAssigned(admin string, person any, opens, closes string) (courseID, assignmentID any) {
	a.t.Helper()
	a.approvedKali(admin)
	courseID = a.privateCourse(admin, "exam", examCourse())
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{person}, "opensOn": opens, "closesOn": closes})
	if r.status != 201 {
		a.t.Fatalf("assign the Exam: %d %v", r.status, r.body)
	}
	return courseID, r.body["id"]
}

func TestAnExamStaysPrivateAndItsAssignmentNeedsDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	id, _ := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))

	if r := a.setVisibility(admin, id, true); r.status != 409 || !strings.Contains(r.body["error"].(string), "Exam") {
		t.Fatalf("make an Exam Public: %d %v", r.status, r.body)
	}
	if c := a.courseVersions(admin, "exam")[0]; c["public"] != false {
		t.Fatalf("the Exam: %v", c)
	}
	for name, req := range map[string]map[string]any{
		"no days":      {"kind": "course", "slug": "exam", "personIds": []any{tid}},
		"no open day":  {"kind": "course", "slug": "exam", "personIds": []any{tid}, "closesOn": dayFrom(1)},
		"no close day": {"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0)},
	} {
		if r := a.assign(admin, req); r.status != 400 || !strings.Contains(r.body["error"].(string), "open and close day") {
			t.Fatalf("assign an Exam with %s: %d %v", name, r.status, r.body)
		}
	}

	// An Exam whose Course is Public cannot be approved until it is made Private. Only the version in use decides: while
	// the Exam is a Candidate the Course may be made Public.
	a.writeCourse("one-flag", examCourse())
	next := a.submitCourse(admin, "one-flag").body["courseId"]
	if r := a.setVisibility(admin, next, true); r.status != 204 {
		t.Fatalf("make the Course Public while its Exam is only a Candidate: %d %v", r.status, r.body)
	}
	if c := a.courseVersions(admin, "one-flag")[0]; !strings.Contains(c["blocks"].([]any)[0].(string), "Private") {
		t.Fatalf("an Exam Candidate of a Public Course: %v", c)
	}
	if r := a.approveCourse(admin, next); r.status != 409 {
		t.Fatalf("approve it: %d %v", r.status, r.body)
	}
	a.setVisibility(admin, next, false)
	if r := a.approveCourse(admin, next); r.status != 200 {
		t.Fatalf("approve it once Private: %d %v", r.status, r.body)
	}

	// A Course never becomes an Exam, so no Assignment without days ever gives one.
	a.privateCourse(admin, "undated", oneFlagCourse())
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "undated", "personIds": []any{tid}}); r.status != 201 {
		t.Fatalf("assign the ordinary Course: %d %v", r.status, r.body)
	}
	a.writeCourse("undated", examCourse())
	exam := a.submitCourse(admin, "undated").body["courseId"]
	if c := a.courseVersions(admin, "undated")[1]; !strings.Contains(fmt.Sprint(c["blocks"]), "a release never changes it") {
		t.Fatalf("an Exam Candidate of an ordinary Course: %v", c)
	}
	if r := a.approveCourse(admin, exam); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "a release never changes it") {
		t.Fatalf("approve it: %d %v", r.status, r.body)
	}
}

// What an Exam launches is launched for it alone: its Range design is Private from its approval until the Exam is over.
func TestAnExamsRangeDesignIsLaunchedOnlyInTheExam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	a.writeCourse("exam", examCourse())
	exam := a.submitCourse(admin, "exam").body["courseId"]
	approve := func() resp { return a.approve(admin, a.releaseOf("course_id", exam), "") }
	if r := approve(); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "make the Range design Private first") {
		t.Fatalf("approve an Exam on a Public Range design: %d %v", r.status, r.body)
	}
	if r := a.setBlueprintVisibility(admin, kali, false); r.status != 204 {
		t.Fatalf("make the Range design Private: %d %v", r.status, r.body)
	}
	if r := approve(); r.status != 200 {
		t.Fatalf("approve the Exam: %d %v", r.status, r.body)
	}
	public := func() resp { return a.setBlueprintVisibility(admin, kali, true) }
	if r := public(); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "an Exam launches this Range design") {
		t.Fatalf("make the Range design of a live Exam Public: %d %v", r.status, r.body)
	}
	given := a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{a.personID(admin, "trainee@example.com")}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}))["id"]
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("launch the Exam's Range design from the Ranges page: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(trainee, "exam", "one"); r.status != 202 {
		t.Fatalf("launch it in the Exam: %d %v", r.status, r.body)
	}
	// Retired, it still goes on for whom it is assigned to, until its last day.
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", exam), nil, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("retire the Exam: %d %v", r.status, r.body)
	}
	if r := public(); r.status != 409 {
		t.Fatalf("make the Range design of an Exam that still runs Public: %d %v", r.status, r.body)
	}
	a.offset.Store(int64(3 * 24 * time.Hour))
	if r := public(); r.status != 204 {
		t.Fatalf("make the Range design Public once the Exam is over: %d %v", r.status, r.body)
	}
	// While it is Public the Exam opens no more: not by other days for its Assignment, nor brought back.
	who := []any{a.personID(admin, "trainee@example.com")}
	again := map[string]any{"kind": "course", "slug": "exam", "personIds": who, "opensOn": dayFrom(3), "closesOn": dayFrom(5)}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", given), again, "Cookie", admin); r.status != 400 || !strings.Contains(fmt.Sprint(r.body), "make that Private first") {
		t.Fatalf("open the Exam again: %d %v", r.status, r.body)
	}
	over := map[string]any{"kind": "course", "slug": "exam", "personIds": who, "opensOn": dayFrom(0), "closesOn": dayFrom(0)}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", given), over, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("change the Assignment and leave it over: %d %v", r.status, r.body)
	}
	back := func() resp {
		return a.do("POST", fmt.Sprintf("/api/courses/%v/bring-back", exam), map[string]any{}, "Cookie", admin)
	}
	if r := back(); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "make that Private first") {
		t.Fatalf("bring the Exam back: %d %v", r.status, r.body)
	}
	if r := a.setBlueprintVisibility(admin, kali, false); r.status != 204 {
		t.Fatalf("make the Range design Private again: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", given), again, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("open it once the Range design is Private: %d %v", r.status, r.body)
	}
	if r := back(); r.status/100 != 2 {
		t.Fatalf("bring it back then: %d %v", r.status, r.body)
	}
}

func TestTheCourseFileTakesTheExamStyleAndSubmitsOnlyForAnExam(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop")

	// The instructions explain Exams to whoever writes one.
	rules := a.instructions(admin)
	for _, want := range []string{"exam for an Exam", "`style: exam`", "`submits`", "open and close day", "never Check results, hints or the debrief", "Reset is allowed", "ready for review", "nothing passes, earns XP, or is recorded as a statement on its own", "a started Exam never moves"} {
		if !strings.Contains(rules, want) {
			t.Fatalf("the instructions lack %q", want)
		}
	}

	a.writeCourse("exam", examCourse())
	r := a.submitCourse(admin, "exam")
	if r.status != 200 {
		t.Fatalf("submit an Exam: %d %v", r.status, r.body)
	}
	c := a.courseVersions(admin, "exam")[0]
	units := c["units"].([]any)
	if c["style"] != "exam" || units[1].(map[string]any)["submits"] != 1.0 || units[2].(map[string]any)["submits"] != 2.0 {
		t.Fatalf("the Exam: %v", c)
	}

	for name, edit := range map[string]func(string) string{
		"submits in a course": func(s string) string { return strings.Replace(s, "style: exam", "style: course", 1) },
		"submits in a ctf":    func(s string) string { return strings.Replace(s, "style: exam", "style: ctf", 1) },
		"negative submits":    func(s string) string { return strings.Replace(s, "submits: 2", "submits: -1", 1) },
		"too many submits":    func(s string) string { return strings.Replace(s, "submits: 2", "submits: 101", 1) },
	} {
		files := examCourse()
		files["course.yml"] = edit(files["course.yml"])
		a.writeCourse("bad", files)
		if r := a.submitCourse(admin, "bad"); r.status != 422 || !strings.Contains(r.body["error"].(string), "submits") {
			t.Fatalf("%s: %d %v", name, r.status, r.body)
		}
	}
	files := examCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "style: exam", "style: quiz", 1)
	a.writeCourse("bad", files)
	if r := a.submitCourse(admin, "bad"); r.status != 422 || !strings.Contains(r.body["error"].(string), "course, ctf, or exam") {
		t.Fatalf("an unknown style: %d %v", r.status, r.body)
	}
}

func TestATraineeSeesAnExamsTitleAndDaysOutsideItsWindowAndItsUnitsInside(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	_, asg := a.examAssigned(admin, tid, dayFrom(1), dayFrom(1))

	// Hidden from anyone it is not assigned to.
	if _, cs := a.list(other, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("another Trainee's Courses: %v", cs)
	}
	if r := a.learn(other, "exam"); r.status != 404 {
		t.Fatalf("another Trainee opens it: %d %v", r.status, r.body)
	}

	// Before its day: the title and days, nothing more, and no launch.
	c := a.learn(trainee, "exam").body
	exam, _ := c["exam"].(map[string]any)
	if c["title"] != "Final Exam" || c["style"] != "exam" || len(c["units"].([]any)) != 0 || c["description"] != "" ||
		exam["assignmentId"] != asg || exam["opensOn"] != dayFrom(1) || exam["closesOn"] != dayFrom(1) || exam["state"] != "scheduled" ||
		!strings.Contains(exam["blocked"].(string), "opens on "+dayFrom(1)) {
		t.Fatalf("the Exam before its day: %v", c)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 1 || len(cs[0]["units"].([]any)) != 0 || cs[0]["exam"] == nil {
		t.Fatalf("the Trainee's Courses before its day: %v", cs)
	}
	if r := a.launchUnit(trainee, "exam", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "opens on") {
		t.Fatalf("launch before its day: %d %v", r.status, r.body)
	}
	for i := range 3 { // nor any of its AUs, the Range Units' that take a Submit included
		if r := a.launchAU(trainee, "exam", i, nil); r.status != 409 || !strings.Contains(r.body["error"].(string), "opens on") {
			t.Fatalf("launch AU %d before its day: %d %v", i, r.status, r.body)
		}
	}

	// On its day: the pages and Range Units, with the Submits each allows.
	a.advance(24 * time.Hour)
	c = a.learn(trainee, "exam").body
	exam = c["exam"].(map[string]any)
	if len(c["units"].([]any)) != 3 || unitOf(c, 0)["text"] != "Good luck.\n" || exam["state"] != "open" || exam["blocked"] != nil ||
		unitOf(c, 1)["submits"] != 1.0 || unitOf(c, 1)["submitsUsed"] != nil || unitOf(c, 2)["submits"] != 2.0 || unitOf(c, 1)["blocked"] != nil {
		t.Fatalf("the Exam on its day: %v", c)
	}
	if r := a.launchUnit(trainee, "exam", "one"); r.status != 202 {
		t.Fatalf("launch on its day: %d %v", r.status, r.body)
	}

	// Staff see it whole at any time, as an Exam to review rather than to take.
	if c := a.learn(admin, "exam").body; c["exam"] != nil || len(c["units"].([]any)) != 3 {
		t.Fatalf("an Admin's view: %v", c)
	}
}

// examUnitDeployed launches the Exam's Range Unit key and finishes its deploy.
func (a *app) examUnitDeployed(cookie, ludusUser, key string) float64 {
	a.t.Helper()
	r := a.launchUnit(cookie, "exam", key)
	if r.status != 202 {
		a.t.Fatalf("launch %s: %d %v", key, r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	for id, rg := range a.ludus.Ranges() {
		if rg.Owner == ludusUser && id != ludusUser && rg.RangeState == "DEPLOYING" {
			a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
		}
	}
	a.waitState(cookie, id, "deployed")
	return id
}

// examUnit is the Exam's Range Unit key as the person sees it.
func (a *app) examUnit(cookie, key string) map[string]any {
	a.t.Helper()
	for _, u := range a.learn(cookie, "exam").body["units"].([]any) {
		if u := u.(map[string]any); u["key"] == key {
			return u
		}
	}
	a.t.Fatalf("no unit %s", key)
	return nil
}

func TestAnExamCountsSubmitsShowsNoResultsAndPassesNothingOnItsOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	courseID, _ := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))

	one := a.examUnitDeployed(trainee, "guildhallp2", "one")
	r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"})
	if r.status != 202 || r.body["results"] == nil || len(r.body["results"].([]any)) != 0 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	// Graded as any Attempt, which staff see whole.
	var graded map[string]any
	eventually(t, "the Attempt graded", func() bool {
		u := a.traineeUnits(admin, courseID, tid)["one"]
		if at := u["attempts"].([]any); len(at) == 1 && at[0].(map[string]any)["gradedAt"] != nil {
			graded = at[0].(map[string]any)
		}
		return graded != nil
	})
	if graded["passed"] != true || graded["xp"] != nil {
		t.Fatalf("the Attempt as staff see it: %v", graded)
	}
	// The Trainee sees it was received and how many Submits remain: no points, results, or hints, and no pass or XP.
	u := a.examUnit(trainee, "one")
	at := u["attempts"].([]any)[0].(map[string]any)
	if u["submitsUsed"] != 1.0 || u["submits"] != 1.0 || u["passedAt"] != nil || at["passed"] != false || at["points"] != 0.0 ||
		at["total"] != 0.0 || len(at["results"].([]any)) != 0 || at["gradedAt"] != nil || u["blocked"] != "You have used this Range Unit's one Submit." {
		t.Fatalf("the unit as the Trainee sees it: %v", u)
	}
	if a.xp(trainee) != 0 {
		t.Fatalf("XP: %v", a.xp(trainee))
	}
	// Past the limit: refused, and no Attempt made.
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 409 || !strings.Contains(r.body["error"].(string), "one Submit") {
		t.Fatalf("a second Submit of a one-Submit unit: %d %v", r.status, r.body)
	}
	if n := len(a.examUnit(trainee, "one")["attempts"].([]any)); n != 1 {
		t.Fatalf("Attempts: %d", n)
	}

	// Reset is allowed and uses no Submit.
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(one)), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	a.waitState(trainee, one, "deployed")
	if u := a.examUnit(trainee, "one"); u["submitsUsed"] != 1.0 {
		t.Fatalf("after Reset: %v", u)
	}

	a.examUnitDeployed(trainee, "guildhallp2", "two")
	if r := a.submitUnit(trainee, "exam", "two", nil); r.status != 202 {
		t.Fatalf("the first of two Submits: %d %v", r.status, r.body)
	}
	if c := a.learn(trainee, "exam").body; c["exam"].(map[string]any)["state"] != "open" || unitOf(c, 2)["submitsUsed"] != 1.0 {
		t.Fatalf("one of two Submits used: %v", c["exam"])
	}

	// The last Submit makes it ready for review: the Trainee sees that, and can launch or submit nothing more.
	if r := a.submitUnit(trainee, "exam", "two", nil); r.status != 202 {
		t.Fatalf("the last Submit: %d %v", r.status, r.body)
	}
	c := a.learn(trainee, "exam").body
	if exam := c["exam"].(map[string]any); exam["state"] != "review" || !strings.Contains(exam["blocked"].(string), "waiting for review") {
		t.Fatalf("after the last Submit: %v", exam)
	}
	if r := a.submitUnit(trainee, "exam", "two", nil); r.status != 409 || !strings.Contains(r.body["error"].(string), "waiting for review") {
		t.Fatalf("a Submit after the last: %d %v", r.status, r.body)
	}

	// No statement says a result of the Exam before its sign-off, while a Course's Attempt made after it does at once.
	eventually(t, "every Exam Attempt graded", func() bool {
		for _, at := range a.traineeUnits(admin, courseID, tid)["two"]["attempts"].([]any) {
			if at.(map[string]any)["gradedAt"] == nil {
				return false
			}
		}
		return true
	})
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	a.passOne(other, "guildhallp3", "one-flag")
	eventually(t, "the Course's pass recorded", func() bool { return len(a.statementsOf("passed")) == 1 })
	for _, verb := range []string{"failed", "scored", "waived"} {
		if st := a.statementsOf(verb); len(st) != 0 {
			t.Fatalf("a result of the Exam: %v", st)
		}
	}
}

// traineeUnits is one person's Attempts in a Course as staff see them, by Range Unit key.
func (a *app) traineeUnits(cookie string, courseID, person any) map[string]map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", courseID, person), nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("the Trainee's Attempts: %d %v", r.status, r.body)
	}
	out := map[string]map[string]any{}
	for _, u := range r.body["units"].([]any) {
		out[u.(map[string]any)["key"].(string)] = u.(map[string]any)
	}
	return out
}

func (a *app) endExam(cookie string, assignment, person any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/assignments/%v/people/%v/end", assignment, person), nil, "Cookie", cookie)
}

func TestAnExamIsReadyForReviewWhenAnInstructorEndsItOrItsCloseDayPasses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "exam", examCourse())
	class := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, tid, class)
	asg := a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "classIds": []any{class}, "opensOn": dayFrom(0), "closesOn": dayFrom(0)}))["id"]
	asg2 := a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(0)}))["id"]
	if p := onIt(a.assignments(admin)[asg.(float64)])["trainee@example.com"]; p["examState"] != "open" {
		t.Fatalf("on the Assignments page before: %v", p)
	}

	// Only staff end it, only of an Exam, and only for someone on it.
	if r := a.endExam(trainee, asg, tid); r.status != 403 {
		t.Fatalf("a Trainee ends it: %d %v", r.status, r.body)
	}
	if r := a.endExam(instructor, asg, oid); r.status != 404 {
		t.Fatalf("end it for someone not on it: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	course := a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid}}).body["id"]
	if r := a.endExam(instructor, course, tid); r.status != 409 {
		t.Fatalf("end a Course that is no Exam: %d %v", r.status, r.body)
	}

	// The Class's grid: in progress while open, then waiting for review with the Submits used.
	cell := func() map[string]any {
		r := a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", instructor)
		return r.body["members"].([]any)[0].(map[string]any)["courses"].(map[string]any)["exam"].(map[string]any)
	}
	if c := cell(); c["submitsAllowed"] != nil {
		t.Fatalf("on the Class's grid while open: %v", c)
	}
	// It closes when its close day ends where Guildhall runs.
	now := time.Now()
	if at, err := time.Parse(time.RFC3339, a.learn(other, "exam").body["exam"].(map[string]any)["closesAt"].(string)); err != nil || !at.Equal(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("closes at %v %v", at, err)
	}

	if r := a.endExam(instructor, asg, tid); r.status != 204 {
		t.Fatalf("an Instructor ends it: %d %v", r.status, r.body)
	}
	if c := cell(); c["submitsAllowed"] == nil || c["submits"] != nil || c["status"] == "passed" {
		t.Fatalf("on the Class's grid once ended: %v", c)
	}
	if l := a.lastAudit(); l["action"] != "exam.end" || l["actor"] != "instructor@example.com" || l["assignment"] != asg || l["person"] != tid {
		t.Fatalf("audit line: %v", l)
	}
	if r := a.endExam(instructor, asg, tid); r.status != 409 {
		t.Fatalf("end it again: %d %v", r.status, r.body)
	}
	if exam := a.learn(trainee, "exam").body["exam"].(map[string]any); exam["state"] != "review" {
		t.Fatalf("the Trainee's Exam once ended: %v", exam)
	}
	if r := a.launchUnit(trainee, "exam", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "waiting for review") {
		t.Fatalf("launch once ended: %d %v", r.status, r.body)
	}
	if p := onIt(a.assignments(admin)[asg.(float64)])["trainee@example.com"]; p["examState"] != "review" {
		t.Fatalf("on the Assignments page once ended: %v", p)
	}
	if c := a.learn(other, "exam").body; c["exam"].(map[string]any)["state"] != "open" {
		t.Fatalf("another person's sitting: %v", c["exam"])
	}

	// The close day passing ends everyone's, and hides the Exam but its title and days.
	a.advance(48 * time.Hour)
	c := a.learn(other, "exam").body
	if c["exam"].(map[string]any)["state"] != "review" || len(c["units"].([]any)) != 0 {
		t.Fatalf("after the close day: %v", c)
	}
	if p := onIt(a.assignments(admin)[asg2.(float64)])["other@example.com"]; p["examState"] != "review" {
		t.Fatalf("on the Assignments page after the close day: %v", p)
	}
}
