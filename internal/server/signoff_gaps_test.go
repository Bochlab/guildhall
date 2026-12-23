package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Bundle B's gap: an Exam made of a publisher's package and a Range appendix signs off its Range Unit alone: one fact
// for its Range Unit and one waiver of that unit's AU on a pass; the publisher's AU is left as it is.
func TestAComposedExamSignsOffItsRangeUnitOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.writeCourse("exam", map[string]string{"cmi5.zip": publisherZip(t), "course.yml": strings.Replace(sidecar, "style: ctf", "style: exam", 1), "flag.md": "Find it.\n"})
	courseID := a.submitFolder(admin, "exam")
	if r := a.approveCourse(admin, courseID); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	asg := r.body["id"]
	a.examUnitDeployed(trainee, "guildhallp2", "flag")
	if r := a.submitUnit(trainee, "exam", "flag", map[string]string{"f": "secret-canary"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	eventually(t, "graded", func() bool {
		at, _ := a.traineeUnits(admin, courseID, tid)["flag"]["attempts"].([]any)
		return len(at) == 1 && at[0].(map[string]any)["gradedAt"] != nil
	})
	if r := a.endExam(instructor, asg, tid); r.status != 204 {
		t.Fatalf("end: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "passed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	_, f := a.signed()
	w := a.statementsOf("waived")
	if len(f) != 1 || get(f[0].body, "object", "id") != "https://guildhall.invalid/range-unit/exam/flag" || get(f[0].body, "result", "success") != true {
		t.Fatalf("the signed result: %v", f)
	}
	if idx := unitByKey(a.learn(trainee, "exam").body, "flag")["rangeAU"]; len(w) != 1 || float64(w[0].au) != idx {
		t.Fatalf("waivers: %v, the Range Unit's AU %v", w, idx)
	}
}

// Bundle B's gap: the Exam's close day passes while a Submit waits on its Range's lock: refused, with no Attempt and
// no Submit used.
func TestASubmitWaitingPastTheExamsCloseDayIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	courseID, _ := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	l := a.rangeLaunch(trainee, "exam", "one", "") // launched and started before the Submit waits
	used := func() any { return a.learn(trainee, "exam").body["units"].([]any)[1].(map[string]any)["submitsUsed"] }
	before := used()
	// The Submit is waiting for its Range's lock when the close day passes; the check after the lock refuses it.
	r := a.waitedSubmit(func() resp { return a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "abc"}) },
		func() { a.offset.Store(int64(36 * time.Hour)) })
	// Its grant, the sitting's days, ended under it: the launch is no longer open.
	if r.status != 409 || r.body["code"] != "au_closed" || !strings.Contains(fmt.Sprint(r.body["error"]), "no longer open") {
		t.Fatalf("a Submit past the close day: %d %v", r.status, r.body)
	}
	a.offset.Store(0)
	if got := used(); got != before {
		t.Fatalf("Submits used: %v, were %v", got, before)
	}
	time.Sleep(300 * time.Millisecond)
	if at := a.traineeUnits(admin, courseID, tid)["one"]["attempts"].([]any); len(at) != 0 {
		t.Fatalf("Attempts: %v", at)
	}
}
