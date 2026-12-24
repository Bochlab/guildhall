package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

func (a *app) reviews(cookie string) (int, []map[string]any) {
	a.t.Helper()
	status, list := a.list(cookie, "/api/reviews")
	if status == 200 { // the menu's count, made by another query
		if n := a.badges(cookie)["teach"]; n != float64(len(list)) {
			a.t.Fatalf("%v Exams to review counted, %d listed", n, len(list))
		}
	}
	return status, list
}

// waitingExams is how many Exams wait for a review.
func (a *app) waitingExams(cookie string) int {
	a.t.Helper()
	st, list := a.reviews(cookie)
	if st != 200 {
		a.t.Fatalf("reviews: %d", st)
	}
	return len(list)
}

func TestTheReviewsPageListsExamsReadyForReviewOldestFirstForStaffOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	for _, e := range []string{"second@example.com", "third@example.com", "fourth@example.com"} {
		a.addPerson(e, false, false)
	}
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, second, third, fourth := a.personID(admin, "trainee@example.com"), a.personID(admin, "second@example.com"),
		a.personID(admin, "third@example.com"), a.personID(admin, "fourth@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "exam", examCourse())
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid, second, third}, "opensOn": dayFrom(0), "closesOn": dayFrom(0)}).body["id"]
	later := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{fourth}, "opensOn": dayFrom(0), "closesOn": dayFrom(5)}).body["id"]

	// Nothing is ready yet, and only staff read the list.
	if st, list := a.reviews(instructor); st != 200 || len(list) != 0 {
		t.Fatalf("the Reviews before any is ready: %d %v", st, list)
	}
	if st, _ := a.reviews(trainee); st != 403 {
		t.Fatalf("a Trainee reads the Reviews: %d", st)
	}

	// Ended by an Instructor: ready from then, the one ended first listed first.
	a.endExam(instructor, asg, second)
	time.Sleep(10 * time.Millisecond) // so that the times of the two differ
	a.endExam(admin, asg, tid)
	_, list := a.reviews(instructor)
	if len(list) != 2 || list[0]["personId"] != second || list[1]["personId"] != tid || list[1]["email"] != "trainee@example.com" ||
		list[1]["assignmentId"] != asg || list[1]["course"] != "exam" || list[1]["title"] != "Final Exam" || list[1]["why"] != "ended" ||
		list[1]["endedBy"] != "admin@example.com" || list[1]["readyAt"] == nil || list[1]["closesOn"] != dayFrom(0) {
		t.Fatalf("the Reviews once two are ended: %v", list)
	}

	// The close day passing makes the rest of that Assignment ready, after those ended before it; one still open is not.
	a.advance(48 * time.Hour)
	_, list = a.reviews(admin)
	if len(list) != 3 || list[2]["personId"] != third || list[2]["why"] != "closed" {
		t.Fatalf("the Reviews after the close day: %v", list)
	}
	for _, x := range list {
		if x["assignmentId"] == later {
			t.Fatalf("an open sitting is listed: %v", x)
		}
	}
	if !strings.HasPrefix(list[2]["readyAt"].(string), dayFrom(1)) {
		t.Fatalf("ready at the end of its close day: %v", list[2]["readyAt"])
	}
}

func (a *app) review(cookie string, assignment, person any) resp {
	a.t.Helper()
	return a.do("GET", fmt.Sprintf("/api/reviews/%v/%v", assignment, person), nil, "Cookie", cookie)
}

func (a *app) signOff(cookie string, assignment, person any, result, note string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/reviews/%v/%v", assignment, person), map[string]any{"result": result, "note": note}, "Cookie", cookie)
}

// examTaken has the Trainee (Ludus user guildhallp2) take the whole Exam: unit one answered right, unit two wrong twice.
// It returns once every Attempt is graded.
func (a *app) examTaken(admin, trainee string, courseID, person any) {
	a.t.Helper()
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		a.t.Fatalf("submit one: %d %v", r.status, r.body)
	}
	a.examUnitDeployed(trainee, "guildhallp2", "two")
	for _, answer := range []string{"nope", "still nope"} {
		if r := a.submitUnit(trainee, "exam", "two", map[string]string{"fixed": answer}); r.status != 202 {
			a.t.Fatalf("submit two: %d %v", r.status, r.body)
		}
	}
	eventually(a.t, "every Exam Attempt graded", func() bool {
		for _, u := range a.traineeUnits(admin, courseID, person) {
			for _, at := range u["attempts"].([]any) {
				if at.(map[string]any)["gradedAt"] == nil {
					return false
				}
			}
		}
		return true
	})
}

func TestAReviewShowsEveryRangeUnitsAttemptsWithWhatEachCheckExpectedAndFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})

	// Not ready yet: nothing to review.
	if r := a.review(instructor, asg, tid); r.status != 409 {
		t.Fatalf("a review before it is ready: %d %v", r.status, r.body)
	}
	a.examTaken(admin, trainee, courseID, tid)

	_, list := a.reviews(instructor)
	if len(list) != 1 || list[0]["why"] != "submits" || list[0]["submits"] != 3.0 || list[0]["submitsAllowed"] != 3.0 {
		t.Fatalf("the Reviews once every Submit is used: %v", list)
	}
	r := a.review(instructor, asg, tid)
	if r.status != 200 || r.body["email"] != "trainee@example.com" || r.body["title"] != "Final Exam" || r.body["result"] != nil {
		t.Fatalf("the review: %d %v", r.status, r.body)
	}
	units := r.body["units"].([]any)
	one, two := units[0].(map[string]any), units[1].(map[string]any)
	if len(units) != 2 || one["key"] != "one" || two["key"] != "two" || len(one["attempts"].([]any)) != 1 || len(two["attempts"].([]any)) != 2 {
		t.Fatalf("the review's units: %v", units)
	}
	at := one["attempts"].([]any)[0].(map[string]any)
	res := at["results"].([]any)[0].(map[string]any)
	if at["passed"] != true || at["points"] != 10.0 || res["expected"] != "abc" || res["found"] != "abc" || res["passed"] != true || res["description"] != "The answer" {
		t.Fatalf("unit one's Attempt: %v", at)
	}
	last := two["attempts"].([]any)[0].(map[string]any)["results"].([]any)[0].(map[string]any)
	if last["found"] != "still nope" || last["passed"] != false {
		t.Fatalf("unit two's last Attempt: %v", last)
	}

	// Only staff read a review, and only of someone sitting the Exam through that Assignment.
	for name, x := range map[string]resp{
		"the Trainee their own": a.review(trainee, asg, tid),
		"another Trainee":       a.review(other, asg, tid),
	} {
		if x.status != 403 {
			t.Fatalf("%s reads the review: %d %v", name, x.status, x.body)
		}
	}
	if r := a.review(instructor, asg, oid); r.status != 404 {
		t.Fatalf("a review of someone not on the Assignment: %d %v", r.status, r.body)
	}
}

func TestPassingAnExamWritesTheCoursePassXPAndOneRecordPerRangeUnitOnlyAtSignOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examTaken(admin, trainee, courseID, tid)

	// Graded, yet nothing written: no XP, no pass, no statement.
	if a.xp(trainee) != 0 || len(a.statementsOf("scored")) != 0 || a.learn(trainee, "exam").body["passedAt"] != nil {
		t.Fatalf("before sign-off: %v XP, %v", a.xp(trainee), a.statementsOf("scored"))
	}

	// Only staff sign off, and only passed or failed.
	if r := a.signOff(trainee, asg, tid, "passed", ""); r.status != 403 {
		t.Fatalf("the Trainee signs off: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "maybe", ""); r.status != 400 {
		t.Fatalf("sign off as maybe: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "passed", "Well done. Unit two was close enough."); r.status != 204 {
		t.Fatalf("sign off passed: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "exam.signoff" || l["actor"] != "instructor@example.com" || l["assignment"] != asg || l["person"] != tid || l["result"] != "passed" {
		t.Fatalf("audit line: %v", l)
	}

	// The Course pass and XP for each Range Unit by its Rank (kali-desktop is E, 10 XP), unit two included.
	if a.xp(trainee) != 20 {
		t.Fatalf("XP: %v", a.xp(trainee))
	}
	units := a.traineeUnits(admin, courseID, tid)
	if units["one"]["passedAt"] == nil || units["two"]["passedAt"] == nil {
		t.Fatalf("the units as staff see them: %v", units)
	}
	// The Instructor's decision is one statement about the Exam, by their account and with the points of both units, all
	// in the sitting's registration. Each Range Unit's says its own result, unit two's a failure, and one waiver of each
	// unit's AU names the decision.
	decision, st := a.signed()
	waived := a.statementsOf("waived")
	if len(st) != 2 || len(waived) != 2 {
		t.Fatalf("%d signed results, %d waivers", len(st), len(waived))
	}
	var signer string
	if err := a.pool.QueryRowContext(t.Context(), "SELECT a.name FROM actors a JOIN people p ON p.id = a.person_id WHERE p.email = 'instructor@example.com'").Scan(&signer); err != nil {
		t.Fatal(err)
	}
	courses := slices.DeleteFunc(a.statementsOf("satisfied"), func(s said) bool {
		return !strings.HasSuffix(fmt.Sprint(get(s.body, "object", "definition", "type")), "/course")
	})
	if len(courses) != 1 || get(decision.body, "object", "id") != get(courses[0].body, "object", "id") || get(decision.body, "result", "success") != true ||
		!jsonEqual(get(decision.body, "result", "score"), map[string]any{"scaled": 0.5, "raw": 10, "min": 0, "max": 20}) ||
		!jsonEqual(get(decision.body, "context", "instructor"), map[string]any{"objectType": "Agent", "account": map[string]any{"homePage": "https://guildhall.invalid/person", "name": signer}}) ||
		len(decision.session) != 36 || slices.Contains(ids(get(decision.body, "context", "contextActivities", "category")), cmi5Category) ||
		len(ids(get(decision.body, "context", "contextActivities", "grouping"))) != 1 || strings.Contains(string(mustJSON(a.bodies())), "@example.com") {
		t.Fatalf("the decision: %s", mustJSON(decision.body))
	}
	for i, key := range []string{"one", "two"} {
		st, w := st[i], waived[i]
		if get(st.body, "result", "success") != (key == "one") || get(st.body, "context", "instructor") != nil || get(st.body, "object", "id") != "https://guildhall.invalid/range-unit/exam/"+key ||
			get(st.body, "context", "registration") != st.reg || st.reg != w.reg || decision.reg != w.reg || !strings.Contains(string(mustJSON(w.body)), decision.id) ||
			get(st.body, "actor", "account", "homePage") != "https://guildhall.invalid/person" {
			t.Fatalf("signed result %d: %v", i, st)
		}
	}
	if s := a.statementsOf("satisfied"); len(s) == 0 {
		t.Fatal("the Course is not satisfied after the passed sign-off")
	}

	// The Trainee sees passed and the note, still not the results.
	c := a.learn(trainee, "exam").body
	exam := c["exam"].(map[string]any)
	if exam["state"] != "passed" || exam["note"] != "Well done. Unit two was close enough." || c["passedAt"] == nil {
		t.Fatalf("the Trainee's Exam once passed: %v", c)
	}
	if at := unitOf(c, 1)["attempts"].([]any)[0].(map[string]any); len(at["results"].([]any)) != 0 || at["points"] != 0.0 {
		t.Fatalf("the Trainee's Attempt once passed: %v", at)
	}

	// Off the Reviews list, still readable, and final.
	if _, list := a.reviews(instructor); len(list) != 0 {
		t.Fatalf("the Reviews once signed off: %v", list)
	}
	if r := a.review(admin, asg, tid); r.status != 200 || r.body["result"] != "passed" || r.body["signedBy"] != "instructor@example.com" || r.body["signedAt"] == nil {
		t.Fatalf("the review once signed off: %d %v", r.status, r.body)
	}
	if r := a.signOff(admin, asg, tid, "failed", "changed my mind"); r.status != 409 || !strings.Contains(r.body["error"].(string), "final") {
		t.Fatalf("sign it off again: %d %v", r.status, r.body)
	}
}

func TestFailingAnExamWritesAFailedRecordPerRangeUnitAndNothingElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	asg2 := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}).body["id"]

	// Unit one passed, unit two never submitted, and the Instructor ends it.
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"})
	eventually(t, "the Attempt graded", func() bool {
		at := a.traineeUnits(admin, courseID, tid)["one"]["attempts"].([]any)
		return len(at) == 1 && at[0].(map[string]any)["gradedAt"] != nil
	})
	if r := a.signOff(instructor, asg, tid, "failed", ""); r.status != 409 || !strings.Contains(r.body["error"].(string), "not ready") {
		t.Fatalf("sign off while it is taken: %d %v", r.status, r.body)
	}
	a.endExam(instructor, asg, tid)

	// It cannot pass with a Range Unit never submitted.
	if r := a.signOff(instructor, asg, tid, "passed", ""); r.status != 409 || !strings.Contains(r.body["error"].(string), "Two") {
		t.Fatalf("pass it with a unit not submitted: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "failed", ""); r.status != 204 {
		t.Fatalf("fail it: %d %v", r.status, r.body)
	}
	// The decision is a failure, and its score counts unit two, never submitted, as none of its 10 points. Each unit still
	// says its own result, one's a pass, and nothing is waived: Passed stays unmet.
	decision, st := a.signed()
	if len(st) != 2 || get(decision.body, "result", "success") != false ||
		!jsonEqual(get(decision.body, "result", "score"), map[string]any{"scaled": 0.5, "raw": 10, "min": 0, "max": 20}) {
		t.Fatalf("%d signed results, the decision %v", len(st), decision)
	}
	for i, key := range []string{"one", "two"} {
		if get(st[i].body, "result", "success") != (key == "one") || (get(st[i].body, "result", "score") == nil) != (key == "two") || get(st[i].body, "object", "id") != "https://guildhall.invalid/range-unit/exam/"+key {
			t.Fatalf("signed result %d: %v", i, st[i])
		}
	}
	if w := a.statementsOf("waived"); len(w) != 0 {
		t.Fatalf("a failed sign-off waived %v", w)
	}
	if a.xp(trainee) != 0 || a.traineeUnits(admin, courseID, tid)["one"]["passedAt"] != nil {
		t.Fatalf("after a fail: %v XP, %v", a.xp(trainee), a.traineeUnits(admin, courseID, tid))
	}
	c := a.learn(trainee, "exam").body
	if exam := c["exam"].(map[string]any); exam["state"] != "failed" || exam["note"] != nil || c["passedAt"] != nil {
		t.Fatalf("the Trainee's Exam once failed: %v", c)
	}
	if r := a.launchUnit(trainee, "exam", "two"); r.status != 409 || !strings.Contains(r.body["error"].(string), "signed off") {
		t.Fatalf("launch once signed off: %d %v", r.status, r.body)
	}

	// Another Trainee cannot sign off either, theirs or anyone's.
	if r := a.signOff(other, asg2, oid, "passed", ""); r.status != 403 {
		t.Fatalf("a Trainee signs off their own: %d %v", r.status, r.body)
	}
}

// A sign-off stands on graded Attempts: while one is still grading it is refused with the reason, so a 0 of 0 is
// never written to the records.
func TestASignOffWaitsUntilEveryAttemptIsGraded(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "exam", map[string]string{
		"course.yml": `title: Final Exam
style: exam
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
      - {key: up, kind: state, description: It is up, points: 5, vm: "{{ range_id }}-desktop", command: "true"}
`,
		"one.md": "Find it.\n",
	})
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}).body["id"]
	a.deployedUnit(trainee, "guildhallp2", "exam")
	release := func() {
		a.vm.Set(func(vm *fakevm.VM) {
			if vm.Hold != nil {
				close(vm.Hold)
				vm.Hold = nil
			}
		})
	}
	t.Cleanup(release)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Hold, vm.Answers["true"] = make(chan struct{}), fakevm.Answer{Out: "", Exit: 0}
	})
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}

	// Ready for review on its one Submit, but still grading: the sign-off is refused, both ways, and nothing written.
	r := a.review(instructor, asg, tid)
	if at := r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any); r.status != 200 || at["gradedAt"] != nil {
		t.Fatalf("the review while grading: %d %v", r.status, r.body)
	}
	for _, result := range []string{"passed", "failed"} {
		if r := a.signOff(instructor, asg, tid, result, ""); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "still grading") {
			t.Fatalf("sign off %s while grading: %d %v", result, r.status, r.body)
		}
	}
	if r := a.review(instructor, asg, tid); r.body["result"] != nil {
		t.Fatalf("signed off while grading: %v", r.body)
	}

	// Graded, it signs off on the points the Attempt earned.
	release()
	eventually(t, "the Attempt graded", func() bool {
		at := a.review(instructor, asg, tid).body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any)
		return at["gradedAt"] != nil
	})
	if r := a.signOff(instructor, asg, tid, "passed", ""); r.status != 204 {
		t.Fatalf("sign off once graded: %d %v", r.status, r.body)
	}
	if _, st := a.signed(); len(st) != 1 || get(st[0].body, "result", "score", "raw") != 15.0 || get(st[0].body, "result", "score", "max") != 15.0 {
		t.Fatalf("the signed result: %v", st)
	}
}
