package server_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// snapshotCalls lists the snapshot calls the fake got, as "create" or "rollback", with the power-ons between them.
func snapshotCalls(f *fakeludus.Server) []string {
	var out []string
	for _, c := range f.Calls() {
		switch c.Path {
		case "/api/v2/snapshots/create":
			out = append(out, "create")
		case "/api/v2/snapshots/rollback":
			out = append(out, "rollback")
		case "/api/v2/range/poweron":
			out = append(out, "poweron")
		}
	}
	return out
}

// The rollback leaves every VM stopped, so they boot after a Reset. The person is let in once they answer: a Submit
// before that would fail for nothing, and spend one of an Exam's.
func TestAResetEndsOnceTheVMsAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "states", stateCourse())
	id, _, _ := a.deployedUnit(trainee, "guildhallp2", "states")
	a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Down = true })
	reset := func() {
		t.Helper()
		if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
			t.Fatalf("reset: %d %v", r.status, r.body)
		}
		eventually(t, "the VMs powered on", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
	}
	reset()
	dials := func() (n int) { a.vm.Set(func(vm *fakevm.VM) { n = len(vm.Dialed) }); return n }
	was := dials()
	eventually(t, "the VMs asked again, and down", func() bool { return dials() >= was+3 })
	if r := a.submitUnit(trainee, "states", "one", nil); r.status != 409 {
		t.Fatalf("a Submit while the VMs boot: %d %v", r.status, r.body)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })
	a.waitState(trainee, id, "deployed")
	if at := a.graded(trainee, "states", nil); at["passed"] != true {
		t.Fatalf("after the VMs answer: %v", at)
	}
	if got := snapshotCalls(a.ludus); !slices.Equal(got, []string{"create", "rollback", "poweron"}) {
		t.Fatalf("the calls of one Reset: %v", got)
	}

	// Without the tunnel nobody can tell, and a Destroy does not wait for a boot.
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = silent() })
	reset()
	a.waitState(trainee, id, "deployed")
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel, vm.Down = nil, true })
	reset()
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
}

func TestResetRollsARangeUnitBackAndKeepsItsAttempts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())

	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	reset := func(cookie string) resp {
		return a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", cookie)
	}
	if r := reset(trainee); r.status != 409 {
		t.Fatalf("reset while deploying: %d %v", r.status, r.body)
	}
	_, flags := seededFlags(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	rid := rangeOf(t, a.ludus, "guildhallp2").RangeID
	a.ludus.FinishDeploy(rid, "SUCCESS")
	// The snapshot is taken before the Trainee is let in.
	a.waitState(trainee, id, "deployed")
	if got := snapshotCalls(a.ludus); !slices.Equal(got, []string{"create"}) {
		t.Fatalf("after deploy: %v", got)
	}
	at := a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": flags["/root/flag.txt"], "not-seeded": "other"})
	if at["passed"] != true {
		t.Fatalf("passing: %v", at)
	}
	passedAt := a.unit(trainee, "flags")["passedAt"]

	// Only the owner resets: not another person, not an Admin.
	if r := reset(other); r.status != 404 {
		t.Fatalf("another person resets: %d %v", r.status, r.body)
	}
	if r := reset(admin); r.status != 404 {
		t.Fatalf("an Admin resets: %d %v", r.status, r.body)
	}

	// Never while a Submit is being graded: the grader would read a Range mid-rollback.
	var personID int64
	a.pool.QueryRowContext(context.Background(), "SELECT person_id FROM ranges WHERE id = $1", int64(id)).Scan(&personID)
	if _, err := a.pool.ExecContext(context.Background(), `INSERT INTO attempts (person_id, course, unit, course_id, range_id, answers)
		SELECT $1, 'flags', 'one', course_id, range_id, '{}' FROM attempts WHERE range_id = $2 LIMIT 1`, personID, int64(id)); err != nil {
		t.Fatal(err)
	}
	if r := reset(trainee); r.status != 409 {
		t.Fatalf("reset while grading: %d %v", r.status, r.body)
	}
	a.pool.ExecContext(context.Background(), "DELETE FROM attempts WHERE graded_at IS NULL")

	// A rollback Proxmox refuses lets the Trainee back in, saying so; Reset again works.
	a.ludus.FailRollbackOnce(rid)
	if r := reset(trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	if r := a.waitState(trainee, id, "deployed"); !strings.HasPrefix(r["error"].(string), "Reset did not finish") {
		t.Fatalf("after a failed rollback: %v", r)
	}
	if r := reset(trainee); r.status != 202 {
		t.Fatalf("reset again: %d %v", r.status, r.body)
	}
	eventually(t, "the Range reset", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
	if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
		t.Fatalf("after reset: %v", r)
	}
	if got := snapshotCalls(a.ludus); !slices.Equal(got, []string{"create", "rollback", "rollback", "poweron"}) {
		t.Fatalf("after reset: %v", got)
	}
	u := a.unit(trainee, "flags")
	if u["passedAt"] != passedAt || len(u["attempts"].([]any)) != 1 {
		t.Fatalf("after reset: %v", u)
	}
	var lines int
	for _, l := range a.logLines("audit") {
		if l["action"] == "range.reset" && l["actor"] == "trainee@example.com" && l["range"] == id {
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("reset audit lines: %d", lines)
	}

	// A Range launched by itself has no snapshot and no Reset.
	pg := a.launch(admin, map[string]any{"blueprintId": a.blueprintVersions(admin, "kali-desktop")[0]["id"]})["id"].(float64)
	a.waitState(admin, pg, "deploying")
	for _, r := range a.ludus.Ranges() {
		if r.Owner == "guildhallp1" && r.RangeState == "DEPLOYING" {
			a.ludus.FinishDeploy(r.RangeID, "SUCCESS")
		}
	}
	a.waitState(admin, pg, "deployed")
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(pg)), nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("reset a Range by itself: %d %v", r.status, r.body)
	}
	if got := snapshotCalls(a.ludus); len(got) != 4 {
		t.Fatalf("a Range by itself snapshotted: %v", got)
	}
}
