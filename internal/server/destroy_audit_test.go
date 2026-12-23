package server_test

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/audit"
)

// destroyRange presses Destroy (or Leave the Launch Queue) on Range id as cookie.
func (a *app) destroyRange(cookie string, id float64) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
}

// rangeAudit is the audit's events for Range id, newest first, as an Admin reads them.
func (a *app) rangeAudit(admin string, id float64) []map[string]any {
	a.t.Helper()
	return a.auditEvents(admin, url.Values{"target": {fmt.Sprintf("range:%d", int(id))}})
}

// deployedKali launches kali-desktop as cookie (Ludus user ludusUser) and waits until it is deployed.
func (a *app) deployedKali(cookie, ludusUser string, blueprint any) (float64, string) {
	a.t.Helper()
	id := a.launch(cookie, map[string]any{"blueprintId": blueprint})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	lr := rangeOf(a.t, a.ludus, ludusUser).RangeID
	a.ludus.FinishDeploy(lr, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	return id, lr
}

// Each Destroy leaves its cause in the Admin audit, in the transaction that starts it: who asked, whose Range, its
// Ludus ID once it has one, why (owner, Admin, leaving the Launch Queue) and the request. A second press while the
// first is under way requeues the work as a retry and leaves the first cause in place. A refusal is its own event and
// answers exactly as a Range that does not exist; only Admins read any of it.
func TestADestroyLeavesItsCauseInTheAudit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin) // its test deploy stays, holding kali-desktop's RAM
	kali, ram := a.submitted(admin)["kali-desktop"]["id"], a.submitted(admin)["kali-desktop"]["ramGB"].(float64)
	owner := a.personID(admin, "trainee@example.com")

	id, lr := a.deployedKali(trainee, "guildhallp2", kali)

	// A double click: the second press waits until the first commits, then finds it
	// being destroyed. The worker is held meanwhile, so the Range is still there for the second press.
	worker, releaseWorker := a.holdQuery(fmt.Sprintf("claim range %d", int(id)))
	committing, releaseCommit := a.holdQuery("commit after StartDestroy")
	press := func(cookie string) <-chan resp {
		ch := make(chan resp, 1)
		go func() { ch <- a.destroyRange(cookie, id) }()
		return ch
	}
	missing := a.destroyRange(other, 999999)
	firstCh := press(trainee)
	<-committing
	refusedCh := press(other)
	a.waitForWriter()
	secondCh := press(admin)
	eventually(t, "the second press waits for the first", func() bool { return a.waiting() == 2 })
	releaseCommit()

	// Someone else's Range answers as one that does not exist, also while it is being destroyed.
	refused := <-refusedCh
	if refused.status != 404 || missing.status != 404 || fmt.Sprint(refused.body) != fmt.Sprint(missing.body) {
		t.Fatalf("refusal: %d %v, missing: %d %v", refused.status, refused.body, missing.status, missing.body)
	}

	first, second := <-firstCh, <-secondCh
	if first.status != 202 || second.status != 202 {
		t.Fatalf("double click: %d %v, %d %v", first.status, first.body, second.status, second.body)
	}
	<-worker
	releaseWorker()
	a.waitGone(trainee, id)

	// The worker's observations follow the requests; destroy_outcome_test.go checks them.
	events := slices.DeleteFunc(a.rangeAudit(admin, id), func(e map[string]any) bool { return e["principal"] == "guildhall" })
	if got := actions(events); strings.Join(got, " ") != "range.destroy_refused range.destroy_retry range.destroy" {
		t.Fatalf("events of range:%d: %v", int(id), got)
	}
	target := fmt.Sprintf("range:%d", int(id))
	for i, want := range []struct {
		principal, outcome, reason, ludus, correlation string
		owner                                          any
	}{
		{"other@example.com", "denied", "", "", refused.header.Get("X-Request-Id"), nil},
		{adminEmail, "ok", "admin", lr, second.header.Get("X-Request-Id"), owner},
		{"trainee@example.com", "ok", "owner", lr, first.header.Get("X-Request-Id"), owner},
	} {
		e := events[i]
		if e["principal"] != want.principal || e["target"] != target || e["outcome"] != want.outcome || e["correlation"] != want.correlation ||
			e["reason"] != nilIfEmpty(want.reason) || e["ludusRangeId"] != nilIfEmpty(want.ludus) || e["ownerId"] != want.owner {
			t.Fatalf("event %d: %v, want %+v", i, e, want)
		}
	}
	// If the database committed but its reply was lost, the separate failure write must not contradict it.
	for _, accepted := range []resp{first, second} {
		err := audit.New(a.pool, 0).Record(t.Context(), audit.Event{Action: "range.destroy_failed", Target: target,
			Outcome: audit.Failed, Correlation: accepted.header.Get("X-Request-Id")})
		got := slices.DeleteFunc(a.auditFor(admin, accepted), func(e map[string]any) bool { return e["principal"] == "guildhall" })
		if err == nil || len(got) != 1 || got[0]["outcome"] != "ok" {
			t.Fatalf("by correlation: %v, failure write: %v", got, err)
		}
	}
	if r := a.auditRead(trainee, url.Values{"target": {target}}); r.status != 403 {
		t.Fatalf("a Trainee reads the audit: %d", r.status)
	}

	// An Admin destroying another person's Range.
	id2, lr2 := a.deployedKali(trainee, "guildhallp2", kali)
	if r := a.destroyRange(admin, id2); r.status != 202 {
		t.Fatalf("Admin destroy: %d %v", r.status, r.body)
	}
	e := find(t, a.rangeAudit(admin, id2), "range.destroy", adminEmail, "")
	if e["reason"] != "admin" || e["ownerId"] != owner || e["ludusRangeId"] != lr2 {
		t.Fatalf("Admin destroy event: %v", e)
	}
	a.waitGone(trainee, id2)

	// Leaving the Launch Queue: nothing in Ludus yet, so no Ludus ID.
	if r := a.setSettings(admin, limitsOn(5, ram*1.5, 10)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	waiting := a.launch(trainee, map[string]any{"blueprintId": kali})
	if waiting["state"] != "queued" {
		t.Fatalf("a launch past the Server Budget in use: %v", waiting)
	}
	id3 := waiting["id"].(float64)
	if r := a.destroyRange(trainee, id3); r.status != 202 {
		t.Fatalf("leave the Launch Queue: %d %v", r.status, r.body)
	}
	e = find(t, a.rangeAudit(admin, id3), "range.destroy", "trainee@example.com", "")
	if e["reason"] != "owner_left_queue" || e["ownerId"] != owner || e["ludusRangeId"] != nil {
		t.Fatalf("leaving the Launch Queue: %v", e)
	}
	a.waitGone(trainee, id3)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// A Destroy whose cause cannot be kept starts nothing: the cause, the move to destroying and the queued job commit
// together or not at all, and the request fails. The failure is its own event, with no error text in it.
func TestADestroyThatCannotKeepItsCauseStartsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	id := a.testDeploy(admin, a.submitted(admin)["kali-desktop"]["id"])
	for _, fault := range []struct{ name, query string }{
		{"the audit event", "RecordAuditEvent"},
		{"the move to destroying", "StartDestroy"},
		{"the queued job", "AddJob"},
	} {
		stop := a.failNth(1, fault.query, "canary-injected-fault") // not the audit of the failure
		jobs := len(a.jobs("destroy"))
		r := a.destroyRange(admin, id)
		if r.status != 500 {
			t.Fatalf("%s fails: %d %v", fault.name, r.status, r.body)
		}
		if got := a.ranges(admin)[id]["state"]; got != "deployed" {
			t.Fatalf("%s fails: the Range is %v", fault.name, got)
		}
		if got := len(a.jobs("destroy")); got != jobs {
			t.Fatalf("%s fails: %d jobs, %d before", fault.name, got, jobs)
		}
		events := a.auditFor(admin, r)
		if got := actions(events); len(got) != 1 || got[0] != "range.destroy_failed" || events[0]["outcome"] != "failed" || events[0]["reason"] != "owner" {
			t.Fatalf("%s fails: events %v", fault.name, events)
		}
		stop()
	}
	if raw := a.auditRead(admin, nil); strings.Contains(fmt.Sprint(raw.body), "canary-injected-fault") {
		t.Fatalf("the audit holds an error's text: %v", raw.body)
	}
	if r := a.destroyRange(admin, id); r.status != 202 {
		t.Fatalf("destroy once all works: %d %v", r.status, r.body)
	}
	a.waitGone(admin, id)
	if got := actions(a.rangeAudit(admin, id)); strings.Join(got, " ") != "range.destroyed range.destroy_sent range.destroy range.destroy_failed range.destroy_failed range.destroy_failed" {
		t.Fatalf("events: %v", got)
	}
}

// Ludus has made the Range, but the launch worker has not recorded the create yet.
func TestDestroyKeepsTheAllocatedIDDuringCreate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	created, release := a.ludus.LoseReply("POST", "/api/v2/ranges/create")
	id := a.launch(admin, map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]})["id"].(float64)
	<-created
	lr := rangeOf(t, a.ludus, "guildhallp1")
	r := a.destroyRange(admin, id)
	release()
	if r.status != 202 {
		t.Fatalf("destroy during create: %d %v", r.status, r.body)
	}
	a.waitGone(admin, id)
	if e := find(t, a.rangeAudit(admin, id), "range.destroy", adminEmail, ""); e["ludusRangeId"] != lr.RangeID {
		t.Fatalf("destroy during create: %v, want Ludus Range ID %q", e, lr.RangeID)
	}
}

// A signed-in request with no usable ID still leaves a refusal, without keeping text from the URL.
func TestDestroyRefusesAMalformedIDWithoutKeepingIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	const path = "/api/ranges/canary-invalid-id/destroy"
	if r := a.do("POST", path, nil); r.status != 401 || len(a.auditFor(admin, r)) != 0 {
		t.Fatalf("anonymous request: %d %v", r.status, r.body)
	}
	r := a.do("POST", path, nil, "Cookie", admin)
	events := a.auditFor(admin, r)
	if r.status != 404 || len(events) != 1 || strings.Contains(fmt.Sprint(events), "canary-invalid-id") {
		t.Fatalf("refusal: %d %v", r.status, events)
	}
	find(t, events, "range.destroy_refused", adminEmail, "range")
}

// An Admin can trace a graded Range after removal. The grade stays with the learner and secrets stay out of the audit.
func TestDestroyKeepsTheGradeAndExcludesRangeSecrets(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	flag := a.flagsReady(admin, trainee)
	at := a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": flag})
	u := a.unit(trainee, "flags")
	id := u["range"].(map[string]any)["id"].(float64)
	var marker, key, password string
	if err := a.pool.QueryRowContext(t.Context(), "SELECT ludus_marker, grader_key, grader_password FROM ranges WHERE id = $1", int64(id)).Scan(&marker, &key, &password); err != nil {
		t.Fatal(err)
	}
	r := a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", admin, "X-Request-Id", "untrusted-request-id")
	if r.status != 202 {
		t.Fatalf("Admin destroy: %d %v", r.status, r.body)
	}
	a.waitGone(trainee, id)
	after := a.unit(trainee, "flags")
	if at["passed"] != true || u["passedAt"] == nil || after["passedAt"] != u["passedAt"] || a.xp(trainee) != 10 ||
		after["attempts"].([]any)[0].(map[string]any)["id"] != at["id"] {
		t.Fatal("the learner lost a pass, XP or the graded Attempt")
	}

	trail := a.auditFor(admin, r)
	e := find(t, trail, "range.destroy", adminEmail, fmt.Sprintf("range:%d", int(id)))
	lines := a.auditOf("range.destroy")
	if len(lines) != 1 || lines[0]["request"] != e["correlation"] {
		t.Fatal("the diagnostic line does not identify the audited request")
	}
	raw := fmt.Sprint(trail, lines)
	for _, secret := range []string{marker, key, password, flag, "answer-abc", "untrusted-request-id"} {
		if secret == "" || strings.Contains(raw, secret) {
			t.Fatal("missing test secret or unsafe destroy audit")
		}
	}
}
