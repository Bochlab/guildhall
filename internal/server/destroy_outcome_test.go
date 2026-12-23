package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// terminal is every observation that ends a Range in Guildhall's records: it commits with the removal of the row.
var terminal = []string{"range.destroyed", "range.found_absent", "range.not_ours", "range.destroy_cancelled"}

// rangeTrail is the audit's events of Range id, oldest first, as an Admin reads them.
func (a *app) rangeTrail(admin string, id float64) []map[string]any {
	a.t.Helper()
	events := a.rangeAudit(admin, id)
	slices.Reverse(events)
	return events
}

// waitTrail waits until the trail of Range id holds action, and returns the trail.
func (a *app) waitTrail(admin string, id float64, action string) []map[string]any {
	a.t.Helper()
	var trail []map[string]any
	eventually(a.t, action+" in the audit", func() bool {
		trail = a.rangeTrail(admin, id)
		return slices.Contains(actions(trail), action)
	})
	return trail
}

// checkTrail checks the trail's actions in order, and that each event after the cause names the cause: its correlation
// and reason, with the worker as principal.
func checkTrail(t *testing.T, trail []map[string]any, correlation, reason string, want ...string) {
	t.Helper()
	if got := actions(trail); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("trail %v, want %v: %v", got, want, trail)
	}
	ends := 0
	for _, e := range trail {
		if slices.Contains(terminal, e["action"].(string)) {
			ends++
		}
		if e["action"] == "range.destroy" || e["action"] == "range.destroy_retry" {
			continue
		}
		if e["principal"] != "guildhall" || e["correlation"] != correlation || e["reason"] != nilIfEmpty(reason) {
			t.Fatalf("observation %v, want Guildhall under %q for %q", e, correlation, reason)
		}
	}
	if ends > 1 {
		t.Fatalf("%d terminal observations: %v", ends, trail)
	}
}

// deletes counts the deletes of Ludus Range lr the fake was sent.
func deletes(f *fakeludus.Server, lr string) int {
	n := 0
	for _, c := range f.Calls() {
		if c.Method == "DELETE" && c.Path == "/api/v2/range" && c.Query.Get("rangeID") == lr {
			n++
		}
	}
	return n
}

// A Destroy ends in one observation that carries its cause: a Range in Ludus is confirmed gone after the delete was
// sent, and one still in the Launch Queue is cancelled without reaching Ludus.
func TestADestroyEndsInOneObservationOfItsCause(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	kali, ram := a.submitted(admin)["kali-desktop"]["id"], a.submitted(admin)["kali-desktop"]["ramGB"].(float64)
	owner := a.personID(admin, "trainee@example.com")

	id, lr := a.deployedKali(trainee, "guildhallp2", kali)
	r := a.destroyRange(trainee, id)
	if r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(trainee, id)
	trail := a.rangeTrail(admin, id)
	checkTrail(t, trail, r.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_sent", "range.destroyed")
	for _, e := range trail {
		if e["ownerId"] != owner || e["ludusRangeId"] != lr || e["outcome"] != "ok" {
			t.Fatalf("event %v", e)
		}
	}

	if r := a.setSettings(admin, limitsOn(5, ram*1.5, 10)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	waiting := a.launch(trainee, map[string]any{"blueprintId": kali})
	if waiting["state"] != "queued" {
		t.Fatalf("a launch past the Server Budget in use: %v", waiting)
	}
	id2 := waiting["id"].(float64)
	r = a.destroyRange(trainee, id2)
	a.waitGone(trainee, id2)
	trail = a.rangeTrail(admin, id2)
	checkTrail(t, trail, r.header.Get("X-Request-Id"), "owner_left_queue", "range.destroy", "range.destroy_cancelled")
	if trail[1]["ludusRangeId"] != nil {
		t.Fatalf("a queued Range has a Ludus ID: %v", trail[1])
	}
}

// A delete Ludus does not answer stays uncertain: Guildhall polls, and a Range Ludus leaves out of its list is not taken
// as gone. Only Ludus saying it has no Range under the ID ends it, as destroyed, since the delete was sent.
func TestAnUnansweredDeleteStaysUncertainUntilLudusConfirmsTheRangeGone(t *testing.T) {
	t.Parallel()
	a := newApp(t, func(c *ludus.Config) { c.Timeout = time.Second })
	admin := a.adminCookie()
	id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
	a.ludus.StallDeleteOnce(lr)
	r := a.destroyRange(admin, id)
	a.waitTrail(admin, id, "range.destroy_unanswered")
	a.ludus.HideFromList(lr) // Ludus cannot read its VMs and leaves it out of the list, though it is there
	time.Sleep(300 * time.Millisecond)
	if got := a.ranges(admin)[id]; got == nil || got["state"] != "destroying" {
		t.Fatalf("the Range after an unanswered delete: %v", got)
	}
	trail := a.rangeTrail(admin, id)
	checkTrail(t, trail, r.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_unanswered")
	if trail[1]["outcome"] != "failed" {
		t.Fatalf("unanswered: %v", trail[1])
	}
	a.ludus.RemoveRange(lr) // Ludus finished the delete on its own
	a.waitGone(admin, id)
	checkTrail(t, a.rangeTrail(admin, id), r.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_unanswered", "range.destroyed")
	if n := deletes(a.ludus, lr); n != 1 {
		t.Fatalf("%d deletes sent", n)
	}
}

// An unanswered delete whose record rolls back still holds off the next send: the mark that a delete may have gone out
// commits before the call, so the retry waits out Ludus's own limit rather than sending a second forced delete while
// the first may still run. Ludus then dropping the Range is found absent, not reported as Guildhall's confirmed destroy.
func TestAnUnansweredDeleteWhoseRecordRollsBackIsNotSentAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t, func(c *ludus.Config) { c.Timeout = time.Second })
	admin := a.adminCookie()
	id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
	a.failNth(2, "RecordAuditEvent", "canary-injected-fault") // the first is of the press, the second of the delete
	a.ludus.StallDeleteOnce(lr)
	was := a.ran("RecordAuditEvent")
	r := a.destroyRange(admin, id)
	eventually(t, "the delete's record", func() bool { return a.ran("RecordAuditEvent") >= was+2 }) // reading the audit records too
	a.waitTrail(admin, id, "range.destroy_retrying")
	time.Sleep(8 * time.Second) // past the first retries
	if n := deletes(a.ludus, lr); n != 1 {
		t.Fatalf("%d deletes sent while the first may still run", n)
	}
	if got := a.ranges(admin)[id]; got == nil || got["state"] != "destroying" {
		t.Fatalf("the Range: %v", got)
	}
	a.ludus.RemoveRange(lr) // the first delete finished in Ludus
	a.waitGone(admin, id)
	checkTrail(t, a.rangeTrail(admin, id), r.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_retrying", "range.found_absent")
}

// The delete reached Ludus but the transaction that would record it rolled back. Only what survived is reported: the
// failed step, then a Range Ludus no longer has, never a confirmed destroy.
func TestALostLocalCommitAfterTheDeleteReportsOnlyWhatSurvived(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
	a.failNth(2, "commit after RecordAuditEvent", "canary-injected-fault") // the first is of the press, the second of the delete
	r := a.destroyRange(admin, id)
	a.waitGone(admin, id)
	trail := a.rangeTrail(admin, id)
	checkTrail(t, trail, r.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_retrying", "range.found_absent")
	if trail[1]["outcome"] != "failed" || strings.Contains(fmt.Sprint(trail), "canary-injected-fault") {
		t.Fatalf("retrying: %v", trail[1])
	}
	if _, ok := a.ludus.Ranges()[lr]; ok || deletes(a.ludus, lr) != 1 {
		t.Fatalf("Ludus: present %v, %d deletes", ok, deletes(a.ludus, lr))
	}
}

// A worker stopped while its delete is in flight, and a second job for the same Range, still end the destroy in one
// observation under the first cause.
func TestARestartAndDuplicateWorkObserveADestroyOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	id, lr := a.deployedKali(trainee, "guildhallp2", a.submitted(admin)["kali-desktop"]["id"])
	a.ludus.StallDeleteOnce(lr)
	first := a.destroyRange(trainee, id)
	eventually(t, "the delete in flight", func() bool { return deletes(a.ludus, lr) == 1 })
	if r := a.destroyRange(admin, id); r.status != 202 { // a second job, queued behind the first
		t.Fatalf("retry: %d %v", r.status, r.body)
	}
	a.start() // a restart: the delete in flight is cut off, and its step rolls back
	// The delete may still be running in Ludus: neither the restarted worker nor the second job sends another yet.
	time.Sleep(500 * time.Millisecond)
	if n := deletes(a.ludus, lr); n != 1 {
		t.Fatalf("%d deletes after the restart", n)
	}
	if got := a.ranges(trainee)[id]; got == nil || got["state"] != "destroying" {
		t.Fatalf("after the restart: %v", got)
	}
	a.ludus.RemoveRange(lr) // the cut-off delete finished in Ludus
	a.waitGone(trainee, id)
	// No send survived in Guildhall's records, so the absence is found, not confirmed as Guildhall's destroy.
	trail := a.rangeTrail(admin, id)
	checkTrail(t, trail, first.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_retry", "range.found_absent")
	if trail[1]["principal"] != adminEmail || trail[1]["reason"] != "admin" {
		t.Fatalf("retry: %v", trail[1])
	}
	time.Sleep(200 * time.Millisecond) // the second job finds nothing left
	if got := actions(a.rangeTrail(admin, id)); len(got) != 3 {
		t.Fatalf("after the duplicate: %v", got)
	}
}

// Range Lifetime starts a destroy of its own, by Guildhall under a sweep's correlation. A press during it is a retry
// that keeps that cause, and a sweep after a press leaves the press as the cause.
func TestALifetimeSweepAndAPressKeepWhicheverCameFirst(t *testing.T) {
	t.Parallel()
	t.Run("sweep first", func(t *testing.T) {
		t.Parallel()
		a, trainee, id, lr := unitRange(t, true)
		admin := a.adminLogin()
		a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")
		for other := range a.ranges(admin) { // the test deploy's Range would end its lifetime too
			if other != id {
				a.destroyRange(admin, other)
				a.waitGone(admin, other)
			}
		}
		reached, release := a.holdQuery(fmt.Sprintf("claim range %d", int(id)))
		a.advance(5 * time.Hour)
		<-reached
		press := a.destroyRange(trainee, id)
		if press.status != 202 {
			t.Fatalf("press: %d %v", press.status, press.body)
		}
		release()
		a.waitGone(trainee, id)
		trail := a.rangeTrail(admin, id)
		sweep := trail[0]["correlation"].(string)
		if trail[0]["principal"] != "guildhall" || trail[0]["reason"] != "lifetime" || !strings.HasPrefix(sweep, "sweep-") || trail[0]["ludusRangeId"] != lr.RangeID {
			t.Fatalf("the sweep's cause: %v", trail[0])
		}
		checkTrail(t, trail, sweep, "lifetime", "range.destroy", "range.destroy_retry", "range.destroy_sent", "range.destroyed")
		pressAt, _ := time.Parse(time.RFC3339Nano, trail[1]["at"].(string))
		sentAt, _ := time.Parse(time.RFC3339Nano, trail[2]["at"].(string))
		if sentAt.Before(pressAt) {
			t.Fatalf("delete dated before the press that preceded it: %v", trail)
		}
		if trail[1]["principal"] != "trainee@example.com" || trail[1]["correlation"] != press.header.Get("X-Request-Id") {
			t.Fatalf("the press: %v", trail[1])
		}
	})
	t.Run("press first", func(t *testing.T) {
		t.Parallel()
		a, trainee, id, lr := unitRange(t, true)
		admin := a.adminLogin()
		a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")
		reached, release := a.holdQuery(fmt.Sprintf("claim range %d", int(id)))
		press := a.destroyRange(trainee, id)
		<-reached
		a.advance(5 * time.Hour)
		time.Sleep(300 * time.Millisecond) // several sweeps
		release()
		a.waitGone(trainee, id)
		checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_sent", "range.destroyed")
	})
}

// Removing a person's Ludus user, or the person, gives each of their Ranges its own cause in the Admin's request. A
// Range its owner was already destroying keeps the owner's press as its cause.
func TestRemovingAPersonGivesEachRangeTheAdminsRequest(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	gone := a.addPerson("gone@example.com", false, false)       // guildhallp3
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	owner, other := a.personID(admin, "trainee@example.com"), a.personID(admin, "gone@example.com")
	// Each is deployed before the next launches, so the one Ludus is deploying is the new one.
	deployed := func(cookie string) (float64, string) {
		id := a.launch(cookie, map[string]any{"blueprintId": kali})["id"].(float64)
		a.waitState(cookie, id, "deploying")
		lr := a.deployingRange()
		a.ludus.FinishDeploy(lr, "SUCCESS")
		a.waitState(cookie, id, "deployed")
		return id, lr
	}
	pressed, _ := deployed(trainee)
	left, lrLeft := deployed(trainee)
	theirs, _ := deployed(gone)

	worker, release := a.holdQuery(fmt.Sprintf("claim range %d", int(pressed)))
	press := a.destroyRange(trainee, pressed)
	<-worker
	for _, p := range []any{owner, other} {
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", p), map[string]any{"disabled": true}, "Cookie", admin); r.status/100 != 2 {
			t.Fatalf("disable: %d %v", r.status, r.body)
		}
	}
	// A launch is history that keeps its person; without it the person goes.
	if _, err := a.pool.ExecContext(t.Context(), "DELETE FROM blueprint_launches WHERE person_id = $1", other); err != nil {
		t.Fatal(err)
	}
	longEmail := strings.Repeat("a", 250) + "@example.com"
	remover := a.addPerson(longEmail, true, false)
	removeUser := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", owner), nil, "Cookie", remover)
	removePerson := a.do("POST", fmt.Sprintf("/api/people/%v/delete", other), nil, "Cookie", remover)
	if removeUser.status != 202 || removePerson.status != 202 {
		t.Fatalf("remove: %d %v, %d %v", removeUser.status, removeUser.body, removePerson.status, removePerson.body)
	}
	release()
	for _, id := range []float64{pressed, left, theirs} {
		a.waitGone(admin, id)
	}

	trail := a.rangeTrail(admin, pressed)
	checkTrail(t, trail, press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_retry", "range.destroy_sent", "range.destroyed")
	if e := trail[1]; e["principal"] != longEmail[:254] || e["reason"] != "ludus_user_removed" || e["correlation"] != removeUser.header.Get("X-Request-Id") {
		t.Fatalf("the removal on a Range already going: %v", e)
	}
	trail = a.rangeTrail(admin, left)
	checkTrail(t, trail, removeUser.header.Get("X-Request-Id"), "ludus_user_removed", "range.destroy", "range.destroy_sent", "range.destroyed")
	if e := trail[0]; e["principal"] != longEmail[:254] || e["ownerId"] != owner || e["ludusRangeId"] != lrLeft {
		t.Fatalf("the removal's cause: %v", e)
	}
	trail = a.rangeTrail(admin, theirs)
	checkTrail(t, trail, removePerson.header.Get("X-Request-Id"), "person_deleted", "range.destroy", "range.destroy_sent", "range.destroyed")
	if trail[0]["principal"] != longEmail[:254] || trail[0]["ownerId"] != other {
		t.Fatalf("the deletion's cause: %v", trail[0])
	}
}

// A Range another took the ID of is left alone and forgotten, and a Reset that finds its Range gone or replaced
// forgets it too: none of them is reported as a destroy.
func TestARangeFoundGoneOrReplacedIsNeverReportedDestroyed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		reset      bool
		change     func(a *app, lr fakeludus.Range) int
	}{
		{"replaced before Destroy", "range.not_ours", false, func(a *app, lr fakeludus.Range) int { return a.replace(lr, lr.Owner) }},
		{"replaced before Reset", "range.not_ours", true, func(a *app, lr fakeludus.Range) int { return a.replace(lr, lr.Owner) }},
		{"gone before Reset", "range.found_absent", true, func(a *app, lr fakeludus.Range) int {
			a.ludus.RemoveRange(lr.RangeID)
			return len(a.ludus.Calls())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, trainee, id, lr := unitRange(t, false)
			admin := a.adminLogin()
			a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
			a.waitState(trainee, id, "deployed")
			before := c.change(a, lr)
			path := "/api/ranges/%v/destroy"
			if c.reset {
				path = "/api/ranges/%v/reset"
			}
			r := a.do("POST", fmt.Sprintf(path, id), nil, "Cookie", trainee)
			if r.status != 202 {
				t.Fatalf("%s: %d %v", path, r.status, r.body)
			}
			a.waitGone(trainee, id)
			trail := a.rangeTrail(admin, id)
			want := []string{c.want}
			if !c.reset {
				want = []string{"range.destroy", c.want}
				checkTrail(t, trail, r.header.Get("X-Request-Id"), "owner", want...)
			} else if got := actions(trail); strings.Join(got, " ") != c.want || trail[0]["reason"] != nil || trail[0]["principal"] != "guildhall" {
				t.Fatalf("after Reset: %v", trail)
			}
			if c.want == "range.not_ours" {
				a.leftAlone(trainee, id, lr.RangeID, before)
			}
		})
	}
}

// Retries run out: Guildhall says so and the Range stays being destroyed. The job is gone, and an Admin's retry
// finishes the destroy under the first cause, which the Range itself kept.
func TestRetriesRunOutAndALaterRetryFinishesUnderTheFirstCause(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	id, lr := a.deployedKali(trainee, "guildhallp2", a.submitted(admin)["kali-desktop"]["id"])
	a.rg.Stop(t.Context()) // no worker takes the job before it is at its last try
	a.ludus.FailDeleteOnce(lr)
	first := a.destroyRange(trainee, id)
	a.sql("UPDATE jobs SET attempts = $1 WHERE kind = 'destroy'", jobs.Tries-1)
	a.start()
	a.waitTrail(admin, id, "range.destroy_gave_up")
	if got := a.ranges(trainee)[id]; got == nil || got["state"] != "destroying" {
		t.Fatalf("after retries ran out: %v", got)
	}
	eventually(t, "the job gone", func() bool { return len(a.jobs("destroy")) == 0 })
	retry := a.destroyRange(admin, id)
	a.waitGone(trainee, id)
	trail := a.rangeTrail(admin, id)
	checkTrail(t, trail, first.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_gave_up", "range.destroy_retry", "range.destroy_sent", "range.destroyed")
	if trail[1]["outcome"] != "failed" || trail[2]["correlation"] != retry.header.Get("X-Request-Id") {
		t.Fatalf("trail: %v", trail)
	}
	// Read again after a restart, by the first request's correlation.
	a.start()
	if got := actions(a.auditFor(admin, first)); len(got) != 4 {
		t.Fatalf("by correlation after a restart: %v", got)
	}
}

// Reset can be looking up a missing Range when a Destroy commits. Its observation ends that destroy.
func TestResetFindingAbsenceKeepsAConcurrentDestroyCause(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	admin := a.adminLogin()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.ludus.RemoveRange(lr.RangeID)
	reached, release := a.ludus.HoldStatus(lr.RangeID)
	defer release()
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/reset", id), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	<-reached
	press := a.destroyRange(trainee, id)
	release()
	a.waitGone(trainee, id)
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.found_absent")
}

// A stale Power request can find the same replacement as the destroy worker. Only one removes the row.
func TestPowerAndDestroyForgetAReplacementOnce(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	admin := a.adminLogin()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	before := a.replace(lr, lr.Owner)
	a.ludus.HideFromList(lr.RangeID)
	reached, release := a.ludus.HoldStatus(lr.RangeID)
	defer release()
	response := make(chan resp, 1)
	go func() {
		response <- a.do("POST", fmt.Sprintf("/api/ranges/%v/power", id), map[string]any{"on": false}, "Cookie", trainee)
	}()
	<-reached
	press := a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	release()
	if r := <-response; r.status != 404 {
		t.Fatalf("power: %d %v", r.status, r.body)
	}
	a.leftAlone(trainee, id, lr.RangeID, before)
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.not_ours")
}

// A failed Reset lookup belongs to Reset even if a Destroy started while the lookup was in flight.
func TestResetFailureIsNotADestroyRetry(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	admin := a.adminLogin()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.ludus.HideFromList(lr.RangeID)
	reached, release := a.ludus.HoldStatus(lr.RangeID)
	defer release()
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/reset", id), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	<-reached
	a.ludus.FailOnce("GET", "/api/v2/range", "")
	worker, resume := a.holdQuery(fmt.Sprintf("claim range %d", int(id)))
	press := a.destroyRange(trainee, id)
	<-worker
	release()
	eventually(t, "Reset failed", func() bool {
		for _, job := range a.jobs("range") {
			if job.Error != "" {
				return true
			}
		}
		return false
	})
	resume()
	a.waitGone(trainee, id)
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_sent", "range.destroyed")
}

// Waiting for its turn to mark the attempt can outlast the Range we just identified.
func TestDestroyRechecksIdentityAfterMarkingTheAttempt(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	admin := a.adminLogin()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	reached, release := a.holdQuery("MarkDestroyAttempt")
	press := a.destroyRange(trainee, id)
	<-reached
	before := a.replace(lr, lr.Owner)
	release()
	a.leftAlone(trainee, id, lr.RangeID, before)
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.not_ours")
}

// A proxy in front of Ludus answering 502, 503 or 504 says nothing of the delete behind it, which may still run: the
// mark stays, so the retries poll and send nothing more, and Ludus dropping the Range is found absent.
func TestAProxyErrorOnTheDeleteKeepsTheAttempt(t *testing.T) {
	t.Parallel()
	for _, status := range []int{502, 503, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
			a.ludus.FailNext("DELETE", "/api/v2/range", "guildhallp1", status)
			press := a.destroyRange(admin, id)
			a.waitTrail(admin, id, "range.destroy_retrying")
			time.Sleep(3 * time.Second) // past the first retries
			row, err := db.New(a.pool).GetRange(t.Context(), int64(id))
			if err != nil || !row.DestroyAttemptedAt.Valid || row.DestroySentAt.Valid || deletes(a.ludus, lr) != 1 {
				t.Fatalf("after %d: attempt %v, send %v, %d deletes, error %v", status, row.DestroyAttemptedAt.Valid, row.DestroySentAt.Valid, deletes(a.ludus, lr), err)
			}
			a.ludus.RemoveRange(lr) // the delete behind the proxy finished
			a.waitGone(admin, id)
			checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.destroy_retrying", "range.found_absent")
		})
	}
}

// An uncertain delete holds off the next one for ten minutes from its mark, not longer: under a nine-minute-old mark
// the worker only polls, and past ten minutes it sends again, which Ludus answers, so the Range ends destroyed.
func TestAnUncertainDeleteIsSentAgainOnlyAfterTenMinutes(t *testing.T) {
	t.Parallel()
	a := newApp(t, func(c *ludus.Config) { c.Timeout = time.Second })
	admin := a.adminCookie()
	id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
	a.ludus.StallDeleteOnce(lr)
	press := a.destroyRange(admin, id)
	a.waitTrail(admin, id, "range.destroy_unanswered")
	// The job polls under the mark until it hands back; a retry press queues another that sees the older marks.
	a.sql("UPDATE ranges SET destroy_attempted_at = $2, destroy_sent_at = $2 WHERE id = $1", int64(id), db.At(time.Now().Add(-9*time.Minute)))
	a.destroyRange(admin, id)
	before := len(a.ludus.Calls())
	eventually(t, "polls under the mark", func() bool { return len(a.ludus.Calls()) >= before+5 })
	if n := deletes(a.ludus, lr); n != 1 {
		t.Fatalf("%d deletes under a nine-minute-old mark", n)
	}
	a.sql("UPDATE ranges SET destroy_attempted_at = $2, destroy_sent_at = $2 WHERE id = $1", int64(id), db.At(time.Now().Add(-11*time.Minute)))
	a.waitGone(admin, id)
	if n := deletes(a.ludus, lr); n != 2 {
		t.Fatalf("%d deletes once the mark is past ten minutes", n)
	}
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner",
		"range.destroy", "range.destroy_unanswered", "range.destroy_retry", "range.destroy_sent", "range.destroyed")
}

// Power can see a replacement while the worker is still recording a delete of the original Range.
func TestPowerFinishesBeforeDestroyRecordsItsSend(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	admin := a.adminLogin()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.ludus.HideFromList(lr.RangeID)
	reached, release := a.ludus.HoldStatus(lr.RangeID)
	defer release()
	answer := make(chan resp, 1)
	go func() {
		answer <- a.do("POST", fmt.Sprintf("/api/ranges/%v/power", id), map[string]any{"on": false}, "Cookie", trainee)
	}()
	a.awaitHold(reached, answer)
	// The write after the delete is the record of its send.
	var sent <-chan struct{}
	var resume func()
	deleted := make(chan struct{})
	a.ludus.During(func(call string) {
		if call == "DELETE /api/v2/range" || strings.HasPrefix(call, "DELETE /api/v2/range/") {
			sent, resume = a.holdQuery("turn")
			close(deleted)
		}
	})
	press := a.destroyRange(trainee, id)
	<-deleted
	select {
	case <-sent:
	case <-time.After(within):
		t.Fatal("destroy never reached its send record")
	}
	a.replace(lr, lr.Owner)
	release()
	if r := <-answer; r.status != 404 {
		t.Fatalf("power: %d %v", r.status, r.body)
	}
	resume()
	eventually(t, "destroy worker finished", func() bool {
		return len(a.jobs("destroy")) == 0
	})
	checkTrail(t, a.rangeTrail(admin, id), press.header.Get("X-Request-Id"), "owner", "range.destroy", "range.not_ours")
}
