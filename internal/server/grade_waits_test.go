package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/jobs"
)

// An Exam's Submit waits for its grade without a limit, also past its Exam's end: given back then, a correct one would be
// lost for good. Service health names it, so staff see it.
func TestAnExamsSubmitWaitsWithoutALimit(t *testing.T) {
	t.Parallel()
	w := waitingSubmit(t, true)
	w.lifetime()
	if r := w.endExam(w.admin, w.assignment, w.tid); r.status != 204 {
		t.Fatalf("end: %d %v", r.status, r.body)
	}
	w.sql("UPDATE attempts SET created_at = $1", db.At(time.Now().Add(-2*time.Hour)))
	w.advance(20 * 24 * time.Hour)
	w.goesOn()
	if at := w.staff(); at["gradedAt"] != nil || w.ranges(w.trainee)[w.id]["state"] != "deployed" {
		t.Fatalf("after 20 days: %v", at)
	}
	_, work := w.health(w.admin)
	if g := work["Grading"]; g["state"] != "degraded" || !strings.Contains(fmt.Sprint(g["recovery"]), "trainee@example.com") || !strings.Contains(fmt.Sprint(g["recovery"]), "exam/one") {
		t.Fatalf("Service health does not name it: %v", g)
	}
	w.tunnelBack()
	eventually(t, "graded", func() bool { return w.staff()["gradedAt"] != nil })
	if at := w.staff(); at["passed"] != true || at["points"] != 25.0 || at["givenBack"] == true {
		t.Fatalf("graded once the tunnel is back: %v", at)
	}
	w.waitGone(w.trainee, w.id)
}

// A Range that vanished from Ludus right after a Submit was taken on it is no failed result. An ordinary Submit is given
// back. An Exam's waits for staff, as someone with a Ludus key of their own could remove the Range to gain a Submit.
func TestARangeGoneFromLudusIsNoFailedResult(t *testing.T) {
	t.Parallel()
	for _, exam := range []bool{false, true} {
		t.Run(fmt.Sprintf("exam %v", exam), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			a.approvedKali(admin)
			files := stateCourse()
			if exam {
				files = examStates()
			}
			course := a.privateCourse(admin, "exam", files)
			if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
				t.Fatalf("assign: %d %v", r.status, r.body)
			}
			id, _, _ := a.deployedUnit(trainee, "guildhallp2", "exam")
			lr := rangeOf(t, a.ludus, "guildhallp2")
			reached, release := a.ludus.HoldRequest("GET", "/api/v2/range") // the grading's, after the Submit was taken
			defer release()
			a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Down = true })
			if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
				t.Fatalf("submit: %d %v", r.status, r.body)
			}
			<-reached
			a.ludus.RemoveRange(lr.RangeID)
			release()
			staff := func() map[string]any {
				return a.traineeUnits(admin, course, tid)["one"]["attempts"].([]any)[0].(map[string]any)
			}
			if exam {
				eventually(t, "the reason it waits", func() bool { return strings.Contains(fmt.Sprint(staff()["note"]), "waits for staff") })
				a.goesOn()
				if at := staff(); at["gradedAt"] != nil {
					t.Fatalf("graded without staff: %v", at)
				}
				if _, work := a.health(admin); !strings.Contains(fmt.Sprint(work["Grading"]["recovery"]), "trainee@example.com") {
					t.Fatalf("Service health does not name it: %v", work["Grading"])
				}
				a.destroyRange(admin, id)
			}
			eventually(t, "given back", func() bool { return staff()["gradedAt"] != nil })
			if at := staff(); at["givenBack"] != true || at["passed"] != false {
				t.Fatalf("a Submit whose Range vanished: %v", at)
			}
		})
	}
}

// A 403 about one Range says that its owner may not use it, not that Guildhall's key is refused: the Range fails, and does
// not wait for an Admin to mend a link that works. So does one whose owner's Ludus user is gone.
func TestARangeLudusRefusesItsOwnerFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		breaks func(a *app, rangeID string)
		says   string
	}{
		"access taken away":    {func(a *app, id string) { a.ludus.SetOwner(id, "someone") }, "may not use it"},
		"the user was removed": {func(a *app, id string) { a.ludus.RemoveUser("guildhallp2") }, "Ludus user"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.approvedKali(admin)
			a.rg.Stop(t.Context())
			id := a.launch(trainee, map[string]any{"blueprintId": a.blueprintVersions(admin, "kali-desktop")[0]["id"]})["id"].(float64)
			a.sql("UPDATE jobs SET attempts = $1", jobs.Tries-1) // the next failure is its last
			a.start()
			a.waitState(trainee, id, "deploying")
			c.breaks(a, rangeOf(t, a.ludus, "guildhallp2").RangeID)
			if r := a.waitState(trainee, id, "failed"); !strings.Contains(fmt.Sprint(r["error"]), c.says) {
				t.Fatalf("its owner reads: %v", r["error"])
			}
		})
	}
}

// Access taken away may be given back: Ludus's 403 about one Range fails it at the fifth try, and no sooner.
func TestARangeWaitsForAccessTakenAwayToBeGivenBack(t *testing.T) {
	t.Parallel()
	for _, back := range []bool{true, false} {
		t.Run(fmt.Sprintf("given back %v", back), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.approvedKali(admin)
			id := a.launch(trainee, map[string]any{"blueprintId": a.blueprintVersions(admin, "kali-desktop")[0]["id"]})["id"].(float64)
			a.waitState(trainee, id, "deploying")
			lr := rangeOf(t, a.ludus, "guildhallp2")
			a.ludus.SetOwner(lr.RangeID, "someone")
			for try := 1; try < 5; try++ {
				eventually(t, fmt.Sprint("try ", try), func() bool { left := a.jobs("range"); return len(left) == 1 && int(left[0].Attempts) == try })
				if r := a.ranges(trainee)[id]; r["state"] != "deploying" {
					t.Fatalf("after try %d: %v", try, r)
				}
				if try == 4 && back {
					a.ludus.SetOwner(lr.RangeID, lr.Owner)
					a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
				}
				a.sql("UPDATE jobs SET run_at = $1", db.At(time.Now()))
			}
			if back {
				a.waitState(trainee, id, "deployed")
			} else if r := a.waitState(trainee, id, "failed"); !strings.Contains(fmt.Sprint(r["error"]), "may not use it") {
				t.Fatalf("its owner reads: %v", r["error"])
			}
		})
	}
}
