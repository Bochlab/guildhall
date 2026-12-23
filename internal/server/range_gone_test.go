package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// waiting is a Submit that waits to be graded, as the tunnel went down right after it was sent.
type waiting struct {
	*app
	admin, trainee string
	tid            any     // the Trainee
	course         any     // the Course version
	assignment     any     // of an Exam, or of a Private Course
	launch         any     // the launch the Submit was made on
	id             float64 // the Range
	lr             fakeludus.Range
	said           int // the statements before
}

// waitingSubmit makes a Submit at stateCourse's unit wait: of an Exam, or of a Course assigned to the Trainee.
func waitingSubmit(t *testing.T, exam bool) *waiting {
	t.Helper()
	w := &waiting{app: newApp(t)}
	w.admin = w.adminCookie()
	w.trainee = w.addPerson("trainee@example.com", false, false)
	w.tid = w.personID(w.admin, "trainee@example.com")
	w.approvedKali(w.admin)
	files := stateCourse()
	if exam {
		files = examStates()
	}
	w.course = w.privateCourse(w.admin, "exam", files)
	r := w.assign(w.admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{w.tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(9)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	w.assignment = r.body["id"]
	w.id, _, _ = w.deployedUnit(w.trainee, "guildhallp2", "exam")
	w.lr = rangeOf(t, w.ludus, "guildhallp2")
	w.launch = w.rangeLaunch(w.trainee, "exam", "one", "")
	w.said = len(w.statements())
	w.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Breaks = silent() })
	if r := w.submitOn(w.trainee, w.launch, newAction(), nil); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	eventually(t, "the reason it waits", func() bool { return strings.Contains(fmt.Sprint(w.staff()["note"]), "no connection") })
	return w
}

// staff is the last Attempt as staff read it.
func (w *waiting) staff() map[string]any {
	w.t.Helper()
	return w.traineeUnits(w.admin, w.course, w.tid)["one"]["attempts"].([]any)[0].(map[string]any)
}

func (w *waiting) tunnelBack() { w.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil }) }

// notCounted waits until the Submit is given back, and checks that it is no result of any kind.
func (w *waiting) notCounted(why string) {
	w.t.Helper()
	eventually(w.t, "the Submit given back", func() bool { return w.staff()["gradedAt"] != nil })
	at := w.staff()
	if at["givenBack"] != true || at["passed"] != false || at["points"] != 0.0 || !strings.Contains(fmt.Sprint(at["note"]), why) || !strings.Contains(fmt.Sprint(at["note"]), "does not count") {
		w.t.Fatalf("a Submit whose Range went before it could be read: %v", at)
	}
	if st := w.statements(); len(st) != w.said {
		w.t.Fatalf("a Submit given back made statements: %v", st[w.said:])
	}
}

// lifetime turns Range Lifetime on, at 4 hours.
func (w *waiting) lifetime() {
	w.t.Helper()
	if r := w.setSettings(w.admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 4, "rangeLifetimeOn": true}); r.status != 204 {
		w.t.Fatalf("settings: %d %v", r.status, r.body)
	}
}

// goesOn waits until Guildhall has run five more Range Lifetime sweeps to their end, and five more runs of the jobs that
// wait, if any does: what it would do to something that must stay as it is, it has done by then.
func (a *app) goesOn() {
	a.t.Helper()
	sweeps, runs := a.ran("AnyLifetimeEnded")+6, a.ran("PutOffJob")+6 // the last one begun may not have ended
	eventually(a.t, "five more sweeps and runs", func() bool {
		return a.ran("AnyLifetimeEnded") >= sweeps && (a.ran("PutOffJob") >= runs || a.count("SELECT count(*) FROM jobs") == 0)
	})
}

// A Range whose Lifetime ends while a Submit on it waits stays until that Submit is graded, then goes.
func TestRangeLifetimeWaitsForASubmitToBeGraded(t *testing.T) {
	t.Parallel()
	for _, exam := range []bool{false, true} {
		t.Run(fmt.Sprintf("exam %v", exam), func(t *testing.T) {
			t.Parallel()
			w := waitingSubmit(t, exam)
			w.lifetime()
			w.advance(5 * time.Hour)
			w.goesOn()
			if r := w.ranges(w.trainee)[w.id]; r == nil || r["state"] != "deployed" {
				t.Fatalf("a Range with a Submit that waits, past its Lifetime: %v", r)
			}
			w.tunnelBack()
			eventually(t, "graded", func() bool { return w.staff()["gradedAt"] != nil })
			if at := w.staff(); at["passed"] != true || at["points"] != 25.0 || at["givenBack"] == true {
				t.Fatalf("graded once the tunnel is back: %v", at)
			}
			w.waitGone(w.trainee, w.id)
		})
	}
}

// A Submit waits three days at most: then it is given back, staff are told, and the Range ends as any other.
func TestASubmitIsGivenBackAfterThreeDays(t *testing.T) {
	t.Parallel()
	w := waitingSubmit(t, false)
	w.lifetime()
	w.advance(71 * time.Hour)
	w.goesOn()
	if at := w.staff(); at["gradedAt"] != nil || w.ranges(w.trainee)[w.id]["state"] != "deployed" {
		t.Fatalf("before the three days are over: %v", at)
	}

	// Staff see it wait long before that.
	if _, work := w.health(w.admin); work["Grading"]["state"] != "ok" {
		t.Fatalf("Grading while a Submit just began to wait: %v", work["Grading"])
	}
	w.sql("UPDATE attempts SET created_at = $1", db.At(time.Now().Add(-2*time.Hour)))
	if _, work := w.health(w.admin); work["Grading"]["state"] != "degraded" || work["Grading"]["oldestSeconds"].(float64) < 7200 || workCount(work["Grading"], "waiting") != 1 {
		t.Fatalf("Grading while a Submit waits for two hours: %v", work["Grading"])
	}

	w.advance(2 * time.Hour)
	w.notCounted("within 3 days")
	w.waitGone(w.trainee, w.id)
	if _, work := w.health(w.admin); work["Grading"]["state"] != "ok" || workCount(work["Grading"], "given back this week") != 1 {
		t.Fatalf("Grading after a Submit was given back: %v", work["Grading"])
	}
	ev := w.auditEvents(w.admin, map[string][]string{"action": {"attempt.given_back"}})
	if len(ev) != 1 || ev[0]["principal"] != "guildhall" || ev[0]["reason"] != "waited_too_long" {
		t.Fatalf("the audit: %v", ev)
	}
}

// However a Range goes before a Submit on it could be read, the Submit is not a failed one: it does not count, says so,
// and the same launch takes a Submit again.
func TestASubmitWhoseRangeGoesIsNeverAFailedOne(t *testing.T) {
	t.Parallel()
	press := func(w *waiting, path string) {
		w.t.Helper()
		if r := w.do("POST", path, nil, "Cookie", w.admin); r.status >= 300 {
			w.t.Fatalf("%s: %d %v", path, r.status, r.body)
		}
	}
	disable := func(w *waiting) { w.setPerson(true) }
	for name, tc := range map[string]struct {
		exam bool
		goes func(w *waiting)
	}{
		"its owner destroys it":    {false, func(w *waiting) { w.destroyRange(w.trainee, w.id) }},
		"an Admin destroys it":     {false, func(w *waiting) { w.destroyRange(w.admin, w.id) }},
		"an Admin destroys Exam's": {true, func(w *waiting) { w.destroyRange(w.admin, w.id) }},
		"an Admin destroys it, retired": {false, func(w *waiting) { // who started a retired Course still finishes it
			press(w, fmt.Sprintf("/api/courses/%v/retire", w.course))
			w.destroyRange(w.admin, w.id)
		}},
		"replaced in Ludus": {false, func(w *waiting) { w.replace(w.lr, w.lr.Owner) }},
		"their Ludus user deleted": {false, func(w *waiting) {
			disable(w)
			press(w, fmt.Sprintf("/api/people/%v/delete-ludus-user", w.tid))
		}},
		"their Ludus user deleted, Exam": {true, func(w *waiting) {
			disable(w)
			press(w, fmt.Sprintf("/api/people/%v/delete-ludus-user", w.tid))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := waitingSubmit(t, tc.exam)
			// Between two gradings: one that had just found the Range there would go on to read its VMs.
			reached, goOn := w.holdQuery("GetAttempt")
			<-reached
			tc.goes(w)
			w.tunnelBack()
			goOn()
			w.notCounted("gone before")
			if strings.Contains(name, "user deleted") {
				return // disabled, they take nothing
			}
			if name == "replaced in Ludus" {
				w.destroyRange(w.trainee, w.id)
			}
			w.waitGone(w.trainee, w.id)
			w.ludus.RemoveRange(w.lr.RangeID)
			w.deployedUnit(w.trainee, "guildhallp2", "exam")
			if r := w.submitOn(w.trainee, w.launch, newAction(), nil); r.status != 202 {
				t.Fatalf("submit again on the same launch: %d %v", r.status, r.body)
			}
			eventually(t, "graded", func() bool { return w.staff()["gradedAt"] != nil })
			if at := w.staff(); at["passed"] != true || at["givenBack"] == true {
				t.Fatalf("the Submit on the new Range: %v", at)
			}
		})
	}
}

// setPerson disables or enables the Trainee.
func (w *waiting) setPerson(disabled bool) {
	w.t.Helper()
	if r := w.do("POST", fmt.Sprintf("/api/people/%v", w.tid), map[string]any{"disabled": disabled}, "Cookie", w.admin); r.status != 200 {
		w.t.Fatalf("disable: %d %v", r.status, r.body)
	}
}

// What ends the right to a Range or its content, but does not remove the Range, leaves a waiting Submit to be graded on
// it as it was taken. A Reset, which would wipe the evidence, is refused, and nobody but the owner may Reset at all.
func TestAWaitingSubmitIsGradedWhateverEndsAroundIt(t *testing.T) {
	t.Parallel()
	do := func(w *waiting, want int, cookie, path string) {
		w.t.Helper()
		if r := w.do("POST", path, nil, "Cookie", cookie); r.status != want {
			w.t.Fatalf("%s: want %d, got %d %v", path, want, r.status, r.body)
		}
	}
	for name, tc := range map[string]struct {
		exam bool
		ends func(w *waiting)
	}{
		"Reset": {false, func(w *waiting) {
			reset := fmt.Sprintf("/api/ranges/%d/reset", int(w.id))
			do(w, 409, w.trainee, reset)
			do(w, 404, w.admin, reset)
		}},
		"an Instructor": {false, func(w *waiting) {
			in := w.addPerson("instructor@example.com", false, true)
			do(w, 404, in, fmt.Sprintf("/api/ranges/%d/reset", int(w.id)))
			do(w, 404, in, fmt.Sprintf("/api/ranges/%d/destroy", int(w.id)))
		}},
		"the versions retired": {false, func(w *waiting) {
			do(w, 204, w.admin, fmt.Sprintf("/api/courses/%v/retire", w.course))
			do(w, 204, w.admin, fmt.Sprintf("/api/blueprints/%v/retire", w.submitted(w.admin)["kali-desktop"]["id"]))
		}},
		"the person disabled":    {false, func(w *waiting) { w.setPerson(true) }},
		"the Assignment deleted": {false, func(w *waiting) { do(w, 204, w.admin, fmt.Sprintf("/api/assignments/%v/delete", w.assignment)) }},
		"the Exam ended": {true, func(w *waiting) {
			do(w, 409, w.admin, fmt.Sprintf("/api/assignments/%v/delete", w.assignment)) // it holds the sitting
			do(w, 204, w.admin, fmt.Sprintf("/api/assignments/%v/people/%v/end", w.assignment, w.tid))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := waitingSubmit(t, tc.exam)
			tc.ends(w)
			w.goesOn()
			if r := w.ranges(w.admin)[w.id]; r == nil || r["state"] != "deployed" {
				t.Fatalf("the Range: %v", r)
			}
			w.tunnelBack()
			eventually(t, "graded", func() bool { return w.staff()["gradedAt"] != nil })
			if at := w.staff(); at["passed"] != true || at["points"] != 25.0 || at["givenBack"] == true {
				t.Fatalf("graded once the tunnel is back: %v", at)
			}
		})
	}
}

// Ludus refusing Guildhall's key while a VM is out of reach says nothing about the VM: the Submit waits.
func TestASubmitWaitsWhileLudusRefusesTheKey(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	course := a.publicCourse(admin, "states", stateCourse())
	a.deployedUnit(trainee, "guildhallp2", "states")
	tid := a.personID(admin, "trainee@example.com")
	staff := func() map[string]any {
		return a.traineeUnits(admin, course, tid)["one"]["attempts"].([]any)[0].(map[string]any)
	}
	lr := rangeOf(t, a.ludus, "guildhallp2").RangeID
	a.ludus.DropGrant(lr, "guildhall") // why the VM is out of reach
	a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Down = true })
	held, release := a.ludus.HoldRequest("POST", "/api/v2/ranges/assign/guildhall/"+lr)
	defer release()
	if r := a.submitUnit(trainee, "states", "one", nil); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	<-held
	a.ludus.DropKey(fakeludus.Key)
	release()
	eventually(t, "the reason it waits", func() bool { return staff()["note"] != nil })
	if at := staff(); at["gradedAt"] != nil {
		t.Fatalf("graded while Ludus refuses the key: %v", at)
	}
	a.ludus.AddKey(fakeludus.Key, "guildhall", true)
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })
	eventually(t, "graded", func() bool { return staff()["gradedAt"] != nil })
	if at := staff(); at["passed"] != true {
		t.Fatalf("graded once Ludus takes the key: %v", at)
	}
}
