package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// newKillable is a started app whose process kill ends as kill -9 would.
func newKillable(t *testing.T) *app {
	t.Helper()
	a := newUnstartedApp(t)
	a.newProcess()
	a.start()
	return a
}

// dieAfter arranges that Guildhall is killed once Ludus has done the next request of method to path, before Guildhall hears
// of it. The returned func waits for that.
func (a *app) dieAfter(method, path string) func() {
	done, release := a.ludus.LoseReply(method, path)
	a.t.Cleanup(release)
	return func() {
		a.t.Helper()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			a.t.Fatalf("Guildhall never sent %s %s", method, path)
		}
		a.kill()
		release()
	}
}

// calls counts the requests of method to path the fake was sent since the setup.
func (a *app) calls(method, path string) int {
	n := 0
	for _, c := range a.ludus.Calls()[a.setup:] {
		if c.Method == method && c.Path == path {
			n++
		}
	}
	return n
}

// noneLeft checks that no Range is left in Ludus, and none in Guildhall's records, but the Admin's own test deploy.
func (a *app) noneLeft() {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM ranges WHERE person_id <> 1").Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	left := a.ludus.Ranges()
	maps.DeleteFunc(left, func(_ string, r fakeludus.Range) bool { return r.Owner == "guildhallp1" })
	if len(left) != 0 || n != 0 {
		a.t.Fatalf("left in Ludus %v, in Guildhall %d", left, n)
	}
	if ids := a.ludus.Outlived(); len(ids) != 0 {
		a.t.Fatalf("deleted while the deploy still ran: %v", ids)
	}
}

// launchSteps are the changes a Range Unit's launch makes in Ludus, in order.
var launchSteps = [][2]string{
	{"PUT", "/api/v2/ansible/role/fromtar"}, // the grader role
	{"POST", "/api/v2/user"},
	{"POST", "/api/v2/ranges/create"},
	{"PUT", "/api/v2/range/config"},
	{"POST", "/api/v2/ranges/assign"},
	{"POST", "/api/v2/range/deploy"},
	{"POST", "/api/v2/snapshots/create"},
}

// unitReady approves what the flags unit needs and returns the Admin's and a Trainee's cookies.
func (a *app) unitReady() (admin, trainee string) {
	a.t.Helper()
	admin = a.adminCookie()
	trainee = a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	a.setup = len(a.ludus.Calls())
	return admin, trainee
}

// finishDeploys ends each deploy in Ludus as it starts, until the test ends.
func (a *app) finishDeploys() {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() {
		for ctx.Err() == nil {
			for id, r := range a.ludus.Ranges() {
				if r.RangeState == "DEPLOYING" {
					a.ludus.FinishDeploy(id, "SUCCESS")
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	a.t.Cleanup(func() { cancel(); wg.Wait() })
}

// Guildhall killed after Ludus did a step of a launch and before it wrote that down carries on at the next start: one
// Ludus user, one Range, one deploy, and a Destroy that leaves nothing.
func TestAKillAfterAnyStepOfALaunchLosesAndRepeatsNothing(t *testing.T) {
	t.Parallel()
	for _, step := range launchSteps {
		t.Run(step[0]+" "+step[1], func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			_, trainee := a.unitReady()
			a.finishDeploys()
			died := a.dieAfter(step[0], step[1])
			id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
			died()
			a.restart()
			if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
				t.Fatalf("after the restart: %v", r)
			}
			lr := rangeOf(t, a.ludus, "guildhallp2") // fails unless it is one
			if users, creates, deploys := a.calls("POST", "/api/v2/user"), a.calls("POST", "/api/v2/ranges/create"), a.calls("POST", "/api/v2/range/deploy"); users != 1 || creates != 1 || deploys != 1 {
				t.Fatalf("%d users, %d creates, %d deploys sent", users, creates, deploys)
			}
			if !slices.Equal(lr.Grants, []string{"guildhall"}) || !slices.Equal(lr.Snapshots, slices.Compact(slices.Clone(lr.Snapshots))) || len(lr.Snapshots) != 1 {
				t.Fatalf("grants %v, snapshots %v", lr.Grants, lr.Snapshots)
			}
			a.destroyRange(trainee, id)
			a.waitGone(trainee, id)
			a.noneLeft()
		})
	}
}

// The same with a Destroy pressed before anything else happens after the restart, so the create or deploy whose
// outcome is not known is settled by the destroy.
func TestAKillDuringALaunchThenADestroyLeavesNothing(t *testing.T) {
	t.Parallel()
	for _, step := range launchSteps {
		t.Run(step[0]+" "+step[1], func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			_, trainee := a.unitReady()
			a.finishDeploys()
			died := a.dieAfter(step[0], step[1])
			id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
			died()
			a.restart()
			if r := a.destroyRange(trainee, id); r.status != 202 {
				t.Fatalf("destroy: %d %v", r.status, r.body)
			}
			a.waitGone(trainee, id)
			a.noneLeft()
		})
	}
}

// A create Ludus is still working on when Guildhall is killed and the Range destroyed: Ludus shows no Range yet, which is
// not taken for gone, and the Range is destroyed once it appears.
func TestADestroyWaitsForACreateThatMayStillFinish(t *testing.T) {
	t.Parallel()
	a := newKillable(t)
	admin, trainee := a.unitReady()
	reached, release := a.ludus.HoldRequest("POST", "/api/v2/ranges/create")
	defer release()
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	<-reached
	a.kill()
	a.restart()
	a.destroyRange(trainee, id)
	looks := a.calls("GET", "/api/v2/range/all")
	eventually(t, "the destroy looks for the Range", func() bool { return a.calls("GET", "/api/v2/range/all") >= looks+4 })
	if got := a.rangeTrail(admin, id); !slices.Equal(actions(got), []string{"range.destroy"}) {
		t.Fatalf("while Ludus may still make the Range: %v", got)
	}
	release()
	a.waitGone(trainee, id)
	a.noneLeft()
	if n := a.calls("POST", "/api/v2/ranges/create"); n != 1 {
		t.Fatalf("%d creates", n)
	}
}

// A create that never reached Ludus, as far as Ludus shows, is sent again only once no create can still be running.
func TestACreateIsSentAgainOnlyOnceTheLastIsOver(t *testing.T) {
	t.Parallel()
	a := newKillable(t)
	_, trainee := a.unitReady()
	reached, release := a.holdQuery("MarkCreateAttempt")
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	<-reached
	a.kill()
	release()
	a.sql("UPDATE ranges SET create_attempted_at = now() WHERE id = $1", int64(id)) // marked, then killed
	a.restart()
	looks := a.calls("GET", "/api/v2/range/all")
	eventually(t, "the launch looks for the Range", func() bool { return a.calls("GET", "/api/v2/range/all") >= looks+4 })
	if n := a.calls("POST", "/api/v2/ranges/create"); n != 0 {
		t.Fatalf("%d creates while the last may still be running", n)
	}
	a.sql("UPDATE ranges SET create_attempted_at = $2 WHERE id = $1", int64(id), db.At(time.Now().Add(-6*time.Minute)))
	a.waitState(trainee, id, "deploying")
	rangeOf(t, a.ludus, "guildhallp2")
}

// Guildhall killed after Ludus did a step of a Reset, a Destroy or a person's deletion finishes it at the next start.
func TestAKillAfterAnyLaterStepIsFinishedAtTheNextStart(t *testing.T) {
	t.Parallel()
	for _, step := range [][2]string{
		{"POST", "/api/v2/snapshots/rollback"}, {"PUT", "/api/v2/range/poweron"},
		{"DELETE", "/api/v2/range/*/vms"}, {"DELETE", "/api/v2/ranges/revoke"}, {"DELETE", "/api/v2/range"}, {"DELETE", "/api/v2/user"},
	} {
		t.Run(step[0]+" "+step[1], func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			admin, trainee := a.unitReady()
			a.finishDeploys()
			person := a.personID(admin, "trainee@example.com")
			id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
			a.waitState(trainee, id, "deployed")
			died := a.dieAfter(step[0], step[1])
			remove := func() {
				t.Helper()
				if r := a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
					t.Fatalf("disable: %d %v", r.status, r.body)
				}
				if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", person), nil, "Cookie", admin); r.status != 202 {
					t.Fatalf("delete the Ludus user: %d %v", r.status, r.body)
				}
			}
			reset := step[0] != "DELETE"
			if reset {
				if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
					t.Fatalf("reset: %d %v", r.status, r.body)
				}
			} else {
				remove()
			}
			died()
			a.restart()
			if reset {
				if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
					t.Fatalf("after the restart: %v", r)
				}
				if got := snapshotCalls(a.ludus); got[len(got)-1] != "poweron" || !slices.Contains(got, "rollback") {
					t.Fatalf("the Reset was not finished: %v", got)
				}
				return
			}
			eventually(t, "the Ludus user is gone from Guildhall and Ludus", func() bool {
				_, there := a.ludus.User("guildhallp2")
				return !there && a.person(admin, person)["ludusUserID"] != "guildhallp2"
			})
			a.noneLeft()
			if n := a.calls("DELETE", "/api/v2/range"); n != 1 {
				t.Fatalf("%d deletes", n)
			}
		})
	}
}

// A Destroy pressed while any step of a launch waits on Ludus ends with the Range gone.
func TestADestroyDuringAnyStepOfALaunchLeavesNothing(t *testing.T) {
	t.Parallel()
	for _, step := range launchSteps {
		t.Run(step[0]+" "+step[1], func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			_, trainee := a.unitReady()
			a.finishDeploys()
			arrived, let := make(chan struct{}), make(chan struct{})
			release := sync.OnceFunc(func() { close(let) })
			defer release()
			var once sync.Once
			a.ludus.During(func(call string) {
				if fakeludus.Is(call, step[0]+" "+step[1]) {
					once.Do(func() { close(arrived); <-let })
				}
			})
			id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
			<-arrived
			if r := a.destroyRange(trainee, id); r.status != 202 {
				t.Fatalf("destroy: %d %v", r.status, r.body)
			}
			a.waitForClaimWaiter(fmt.Sprintf("range %d", int(id))) // two jobs, one actor
			release()
			a.waitGone(trainee, id)
			a.noneLeft()
		})
	}
}

// Ludus deletes a Range under a running deploy, which then goes on making VMs nobody owns. So a Destroy stops the deploy
// first, and again when it does not know whether that worked.
func TestADestroyStopsTheDeployFirst(t *testing.T) {
	t.Parallel()
	const abort = "/api/v2/range/abort"
	goOn := func() {}
	refuse := func(a *app, rangeID string) { a.ludus.FailNext("POST", abort, a.ludus.Ranges()[rangeID].Owner, 500) }
	for _, tc := range []struct {
		name    string
		before  func(a *app, id float64, rangeID string) (after func())
		aborts  int
		deletes int
	}{
		{"running", func(*app, float64, string) func() { return goOn }, 1, 1},
		{"no process yet", func(a *app, _ float64, rangeID string) func() { a.ludus.NoProcess(rangeID, 1); return goOn }, 2, 1},
		{"its process died long ago", func(a *app, id float64, rangeID string) func() {
			a.ludus.NoProcess(rangeID, 2)
			a.sql("UPDATE ranges SET deploy_attempted_at = $2 WHERE id = $1", int64(id), db.At(time.Now().Add(-2*time.Minute)))
			return goOn
		}, 1, 1},
		{"the abort refused once", func(a *app, _ float64, rangeID string) func() { refuse(a, rangeID); return goOn }, 2, 1},
		{"the abort refused once aborted", func(a *app, id float64, rangeID string) func() {
			a.ludus.FinishDeploy(rangeID, "ABORTED")
			refuse(a, rangeID)
			return goOn
		}, 1, 1},
		{"the delete refused once", func(a *app, _ float64, rangeID string) func() { a.ludus.FailDeleteOnce(rangeID); return goOn }, 1, 2}, // its VMs are gone by then, and no deploy to stop
		{"killed after the abort", func(a *app, _ float64, _ string) func() {
			died := a.dieAfter("POST", abort)
			return func() { died(); a.restart() }
		}, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			_, trainee := a.unitReady()
			id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
			a.waitState(trainee, id, "deploying")
			var rangeID string
			for k, r := range a.ludus.Ranges() {
				if r.RangeState == "DEPLOYING" {
					rangeID = k
				}
			}
			after := tc.before(a, id, rangeID)
			if r := a.destroyRange(trainee, id); r.status != 202 {
				t.Fatalf("destroy: %d %v", r.status, r.body)
			}
			after()
			a.waitGone(trainee, id)
			a.noneLeft()
			if n := a.calls("POST", abort); n != tc.aborts {
				t.Errorf("%d aborts, want %d", n, tc.aborts)
			}
			if n := a.calls("DELETE", "/api/v2/range"); n != tc.deletes {
				t.Errorf("%d deletes, want %d", n, tc.deletes)
			}
			if tc.name == "running" && !slices.Contains(a.auditActions(), "ludus.abort_deploy") {
				t.Error("the audit does not say that the deploy was stopped")
			}
		})
	}
}

// Guildhall killed after Ludus took a template and before it wrote that down does not know which version Ludus holds: it
// says so and leaves it to an Admin, and never uploads over it blindly.
func TestAKillDuringATemplateInstallLeavesTheVersionUnsure(t *testing.T) {
	t.Parallel()
	a := newKillable(t)
	admin := a.adminCookie()
	v1 := a.boxedCode(admin)
	died := a.dieAfter("PUT", "/api/v2/templates")
	a.installUntil(admin, v1["id"], died)
	row := a.row(admin, v1["id"])
	if row["installed"] == true || row["unsure"] != true {
		t.Fatalf("after the restart: %v", row)
	}
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), map[string]any{"adopt": true}, "Cookie", admin); r.status != 204 {
		t.Fatalf("confirm the copy Ludus holds: %d %v", r.status, r.body)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v1["id"]}) || a.calls("PUT", "/api/v2/templates") != 1 {
		t.Fatalf("installed: %v", got)
	}
}

// installUntil presses Install on a Dependency, waits for died, and starts Guildhall again.
func (a *app) installUntil(admin string, id any, died func()) {
	a.t.Helper()
	url, answered := a.url, make(chan struct{})
	go func() {
		defer close(answered)
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/dependencies/%v/install", url, id), nil)
		req.Header.Set("Cookie", admin)
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	}()
	died()
	<-answered
	a.restart()
}

// Killed after Ludus deleted the old version of a template, or took the build of the new one: pressing Install again
// ends with the new version alone, uploaded once.
func TestAKillDuringATemplateReplacementIsFinishedByInstallingAgain(t *testing.T) {
	t.Parallel()
	for _, step := range [][2]string{{"DELETE", "/api/v2/template"}, {"POST", "/api/v2/templates"}} {
		t.Run(step[0], func(t *testing.T) {
			t.Parallel()
			a := newKillable(t)
			admin := a.adminCookie()
			v1 := a.boxedV1(admin)
			if r := a.install(admin, v1["id"]); r.status != 204 {
				t.Fatalf("install v1: %d %v", r.status, r.body)
			}
			a.ludus.FinishBuild("box-x64-template")
			v2 := a.boxedNext(admin, "v2\n")
			a.setup = len(a.ludus.Calls())
			a.installUntil(admin, v2["id"], a.dieAfter(step[0], step[1]))
			if r := a.install(admin, v2["id"]); r.status != 204 {
				t.Fatalf("install v2 again: %d %v", r.status, r.body)
			}
			if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v2["id"]}) || a.row(admin, v2["id"])["unsure"] != false {
				t.Fatalf("installed: %v", got)
			}
			if n := a.calls("PUT", "/api/v2/templates"); n != 1 {
				t.Fatalf("%d uploads", n)
			}
		})
	}
}

// asks sends one request and returns its status, or an error when no answer came in time.
func (a *app) asks(limit time.Duration, method, path string, body any, cookie string) (int, error) {
	b, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, method, a.url+path, bytes.NewReader(b))
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

// During every single call Guildhall makes to Ludus, whatever the call is for, every connection to the database is free: so
// none is made while a transaction is open or a row read.
func TestNoLudusCallHoldsAConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, trainee := a.unitReady()
	free := func(ctx context.Context) error {
		return a.pool.Tx(ctx, func(*db.Tx) error { // the one for writing, and beside it the four for reading
			var all func(n int) error
			all = func(n int) error {
				if n == 0 {
					return nil
				}
				return a.pool.Snapshot(ctx, func(*db.Tx) error { return all(n - 1) })
			}
			return all(4)
		})
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	a.ludus.During(func(call string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		mu.Lock()
		defer mu.Unlock()
		seen[call] = true
		if err := free(ctx); err != nil {
			t.Errorf("a connection is held during %s: %v", call, err)
		}
	})
	a.finishDeploys()
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deployed")
	l := a.rangeLaunch(trainee, "flags", "one", "")
	if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc"}); r.status != 202 {
		t.Fatalf("Submit: %d %v", r.status, r.body)
	}
	eventually(t, "the Attempt is graded", func() bool {
		at, _ := a.launchRead(trainee, l).body["attempt"].(map[string]any)
		return at != nil && at["gradedAt"] != nil
	})
	if v := a.sessionVerbs(l); !slices.Equal(v, []string{"initialized", "failed", "terminated"}) { // with the grade
		t.Fatalf("the statements of the launch and its grade: %v", v)
	}
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("show the key: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	a.waitState(trainee, id, "deployed")
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	person := a.personID(admin, "trainee@example.com")
	a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", person), nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete the Ludus user: %d %v", r.status, r.body)
	}
	eventually(t, "the Ludus user is gone", func() bool { _, there := a.ludus.User("guildhallp2"); return !there })
	a.boxedV1(admin)
	v2 := a.boxedNext(admin, "v2\n")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install the next version: %d %v", r.status, r.body)
	}
	a.noneLeft()
	mu.Lock()
	defer mu.Unlock()
	for _, step := range append(slices.Clone(launchSteps), [][2]string{{"POST", "/api/v2/snapshots/rollback"}, {"PUT", "/api/v2/range/poweron"},
		{"DELETE", "/api/v2/range/*/vms"}, {"DELETE", "/api/v2/ranges/revoke"}, {"DELETE", "/api/v2/range"}, {"DELETE", "/api/v2/user"}, {"GET", "/api/v2/user/apikey"},
		{"PUT", "/api/v2/templates"}, {"POST", "/api/v2/templates"}, {"DELETE", "/api/v2/template"}}...) {
		k := step[0] + " " + step[1]
		if !slices.ContainsFunc(slices.Collect(maps.Keys(seen)), func(c string) bool { return fakeludus.Is(c, k) }) {
			t.Errorf("the test never saw %s", k)
		}
	}
}

// A Ludus that takes 30 seconds over every answer slows no one down who does not need one:
// with a launch and a destroy under way, sign-in and Submit answer at once. The Attempt is graded once Ludus has said
// the Range is still the one Guildhall made, and one that is not is graded as gone.
func TestASlowLudusHoldsUpNeitherSignInNorSubmit(t *testing.T) {
	t.Parallel()
	for _, replaced := range []bool{false, true} {
		t.Run(fmt.Sprint("replaced=", replaced), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			root := a.flagsReady(admin, trainee)
			l := a.rangeLaunch(trainee, "flags", "one", "")
			_, bs := a.blueprints(admin)
			pg := func() float64 {
				return a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
			}
			first := pg()
			a.waitState(admin, first, "deploying")

			slow := make(chan struct{})
			fast := sync.OnceFunc(func() { close(slow) })
			defer fast()
			calling := make(chan struct{})
			called := sync.OnceFunc(func() { close(calling) })
			a.ludus.During(func(string) {
				called()
				select {
				case <-slow:
				case <-time.After(30 * time.Second):
				}
			})
			a.destroyRange(admin, first)
			<-calling // a worker waits for Ludus now
			for range 3 {
				from := time.Now()
				status, err := a.asks(5*time.Second, "POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass}, "")
				if took := time.Since(from); err != nil || status/100 != 2 || took > 2*time.Second {
					t.Fatalf("sign-in: %d %v after %s", status, err, took)
				}
			}
			from := time.Now()
			r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"})
			if took := time.Since(from); r.status != 202 || took > 5*time.Second {
				t.Fatalf("Submit: %d %v after %s", r.status, r.body, took)
			}
			if at := a.launchRead(trainee, l).body["attempt"].(map[string]any); at["gradedAt"] != nil {
				t.Fatalf("graded before Ludus said which Range it is: %v", at)
			}
			if replaced {
				_, owner := a.flagsRange()
				a.replace(rangeOf(t, a.ludus, owner), owner)
			}
			fast()
			var at map[string]any
			eventually(t, "the Attempt is graded", func() bool {
				at, _ = a.launchRead(trainee, l).body["attempt"].(map[string]any)
				return at != nil && at["gradedAt"] != nil
			})
			if at["passed"] != !replaced {
				t.Fatalf("graded: %v", at)
			}
		})
	}
}
