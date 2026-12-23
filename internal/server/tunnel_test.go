package server_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/tunnel"
)

// silent is a tunnel whose far end stopped answering a while ago.
func silent() *tunnel.Status {
	return &tunnel.Status{User: "guildhall", Endpoint: "192.0.2.10:51820", Handshake: time.Now().Add(-4 * time.Minute)}
}

// rightAnswers passes every Check of stateCourse.
func rightAnswers(vm *fakevm.VM) {
	vm.Answers = map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "active\n"}, "cat /tmp/guildhall.txt": {Out: "hello\n"}, "id backdoor": {Exit: 1}}
}

// While the tunnel is down, launches and the console work, and a Submit waits with the reason and is graded by itself
// once the tunnel is back, never as failed. So is one whose tunnel breaks while its Checks run.
func TestASubmitWaitsForTheTunnel(t *testing.T) {
	t.Parallel()
	for name, breaks := range map[string]func(vm *fakevm.VM){
		"down before the Submit": func(vm *fakevm.VM) { vm.NoTunnel = silent() },
		"breaks under it":        func(vm *fakevm.VM) { vm.Breaks = silent() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.approvedKali(admin)
			a.publicCourse(admin, "states", stateCourse())
			a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = silent() })
			id, _, _ := a.deployedUnit(trainee, "guildhallp2", "states") // a launch needs no tunnel
			if got := a.redeem(a.ticket(trainee, id), trainee); got != 101 {
				t.Fatalf("the console: %d", got)
			}
			a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil; rightAnswers(vm); breaks(vm) })

			sent := a.submitUnit(trainee, "states", "one", nil)
			if sent.status != 202 {
				t.Fatalf("submit: %d %v", sent.status, sent.body)
			}
			last := func() map[string]any {
				at := a.unit(trainee, "states")["attempts"].([]any)
				return at[len(at)-1].(map[string]any)
			}
			eventually(t, "the reason it waits", func() bool { return strings.Contains(fmt.Sprint(last()["note"]), "no connection to your Range") })
			time.Sleep(300 * time.Millisecond) // several more tries
			if at := last(); at["gradedAt"] != nil {
				t.Fatalf("graded without the tunnel: %v", at)
			}
			a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil })
			eventually(t, "the Attempt graded", func() bool { return last()["gradedAt"] != nil })
			if at := last(); at["passed"] != true || at["points"] != 25.0 || at["note"] != nil {
				t.Fatalf("graded once the tunnel is back: %v", at)
			}
		})
	}
}

// Guildhall's access to a Range revoked in Ludus is granted again, and the Submit is graded.
func TestAnUnreachableRangeIsShownAndItsGrantRenewed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "states", stateCourse())
	a.deployedUnit(trainee, "guildhallp2", "states")
	lr := rangeOf(t, a.ludus, "guildhallp2")
	const grader = "Tunnel into Ranges"

	a.ludus.DropGrant(lr.RangeID, "guildhall")
	a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Down = true })
	res := results(a.graded(trainee, "states", nil))
	if !strings.Contains(fmt.Sprint(res["hello"]["reason"]), "could not reach the VM") {
		t.Fatalf("a VM out of reach while the tunnel works: %v", res)
	}
	if !slices.Contains(a.ludus.Ranges()[lr.RangeID].Grants, "guildhall") {
		t.Fatal("Guildhall did not renew its grant")
	}
	if s, _ := a.health(admin); s[grader]["state"] != "degraded" || !strings.Contains(fmt.Sprint(s[grader]["detail"]), lr.RangeID) {
		t.Fatalf("health with a Range out of reach: %v", s[grader])
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })
	if at := a.graded(trainee, "states", nil); at["passed"] != true {
		t.Fatalf("back in reach: %v", at)
	}
	if s, _ := a.health(admin); s[grader]["state"] != "ok" {
		t.Fatalf("health with the Range back: %v", s[grader])
	}
}

// examStates is an Exam whose one Range Unit has the state Checks of stateCourse and one Submit.
func examStates() map[string]string {
	c := stateCourse()
	c["course.yml"] = strings.Replace(c["course.yml"], "title: States\n", "title: States\nstyle: exam\n", 1)
	return c
}

// An Exam's Submit is never lost to the tunnel or a slow Ludus: with the tunnel down it is refused and not used, one
// already taken waits, and one whose Range is gone from Ludus before it could be read waits for staff,
// and is given back once an Admin destroys that Range.
func TestAnExamsSubmitIsNotSpentWithoutTheTunnel(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"range kept", "range lost", "range lost, then the sitting ends"} {
		t.Run(tc, func(t *testing.T) {
			t.Parallel()
			lost, ended := tc != "range kept", strings.HasSuffix(tc, "ends")
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			a.approvedKali(admin)
			course := a.privateCourse(admin, "exam", examStates())
			asg := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
			if asg.status != 201 {
				t.Fatalf("assign: %d %v", asg.status, asg.body)
			}
			id, _, _ := a.deployedUnit(trainee, "guildhallp2", "exam")
			lr := rangeOf(t, a.ludus, "guildhallp2")
			a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.NoTunnel = silent() })

			r := a.submitUnit(trainee, "exam", "one", nil)
			if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "none was used") {
				t.Fatalf("a Submit without the tunnel: %d %v", r.status, r.body)
			}
			if u := a.examUnit(trainee, "one"); u["submitsUsed"] != nil || u["blocked"] != nil {
				t.Fatalf("after the refusal: %v", u)
			}

			a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel, vm.Breaks = nil, silent() }) // up at the Submit, down at its grading
			if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
				t.Fatalf("submit: %d %v", r.status, r.body)
			}
			staff := func() map[string]any {
				return a.traineeUnits(admin, course, tid)["one"]["attempts"].([]any)[0].(map[string]any)
			}
			eventually(t, "the reason it waits", func() bool { return strings.Contains(fmt.Sprint(staff()["note"]), "no connection") })
			if at := staff(); at["gradedAt"] != nil {
				t.Fatalf("graded without the tunnel: %v", at)
			}
			if u := a.examUnit(trainee, "one"); u["submitsUsed"] != 1.0 || !strings.Contains(fmt.Sprint(u["attempts"].([]any)[0].(map[string]any)["note"]), "no connection") {
				t.Fatalf("the unit while its Submit waits: %v", u)
			}
			said := len(a.statements())
			// Between two gradings: one that had just found the Range to be ours would go on to read its VMs.
			reached, goOn := a.holdQuery("GetAttempt")
			<-reached
			if lost {
				a.replace(lr, lr.Owner)
			}
			a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil })
			goOn()
			if lost {
				eventually(t, "the wait for staff", func() bool { return strings.Contains(fmt.Sprint(staff()["note"]), "waits for staff") })
				// Its owner cannot make Guildhall forget the Range, which would give the Submit back.
				if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/power", int(id)), map[string]any{"on": false}, "Cookie", trainee); r.status != 404 {
					t.Fatalf("power: %d %v", r.status, r.body)
				}
				a.goesOn()
				if at := staff(); at["gradedAt"] != nil || a.examUnit(trainee, "one")["submitsUsed"] != 1.0 {
					t.Fatalf("while it waits for staff: %v", at)
				}
				a.destroyRange(admin, id)
			}
			eventually(t, "graded", func() bool { return staff()["gradedAt"] != nil })
			u := a.examUnit(trainee, "one")
			if !lost {
				if staff()["passed"] != true || u["submitsUsed"] != 1.0 {
					t.Fatalf("graded once the tunnel is back: %v, unit %v", staff(), u)
				}
				return
			}
			at := u["attempts"].([]any)[0].(map[string]any)
			if staff()["passed"] != false || u["submitsUsed"] != nil || u["blocked"] != nil || at["givenBack"] != true || !strings.Contains(fmt.Sprint(at["note"]), "does not count") {
				t.Fatalf("a Submit whose Range was gone: %v, unit %v", staff(), u)
			}
			// It is no result: no statement, no score, no line of an export, and nothing a sign-off can pass.
			if st := a.statements(); len(st) != said {
				t.Fatalf("the statements after the Submit was given back: %v", st[said:])
			}
			scores, err := db.New(a.pool).VersionScores(context.Background(), int64(course.(float64)))
			if err != nil || len(scores) != 0 {
				t.Fatalf("the scores: %v %v", scores, err)
			}
			if xs, err := db.New(a.pool).ExportAttempts(context.Background(), db.ExportAttemptsParams{}); err != nil || len(xs) != 0 {
				t.Fatalf("the export: %v %v", xs, err)
			}
			if ended {
				if r := a.endExam(admin, asg.body["id"], tid); r.status != 204 {
					t.Fatalf("end: %d %v", r.status, r.body)
				}
				if r := a.signOff(admin, asg.body["id"], tid, "passed", ""); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "has no Submit") {
					t.Fatalf("passed on a Submit that was given back: %d %v", r.status, r.body)
				}
				return
			}
			// The Submit is there to use, on a new Range.
			a.waitGone(trainee, id)
			a.ludus.RemoveRange(lr.RangeID) // the other one, which Guildhall left alone
			a.deployedUnit(trainee, "guildhallp2", "exam")
			if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
				t.Fatalf("submit again: %d %v", r.status, r.body)
			}
		})
	}
}

// A Range whose Windows events Checks need the logs read at deploy waits for the tunnel, as they could never be graded
// without; the wait says why.
func TestADeployThatNeedsTheLogsReadWaitsForTheTunnel(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "win", winEventsCourse())
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = silent() })
	id := a.launchUnit(trainee, "win", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	rg := rangeOf(t, a.ludus, "guildhallp2")
	_, _, password := winVars(t, rg.Config)
	a.vm.Set(func(vm *fakevm.VM) { vm.WinPassword = password })
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	eventually(t, "the reason it waits", func() bool {
		return strings.Contains(fmt.Sprint(a.ranges(trainee)[id]["error"]), "no connection to it yet")
	})
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = nil })
	if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
		t.Fatalf("deployed: %v", r)
	}
}
