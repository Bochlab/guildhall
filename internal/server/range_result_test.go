package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/cmi5"
)

// delivered waits until the Attempt on launch is graded, its result filed with it, and returns it.
func (a *app) delivered(cookie string, launch any) map[string]any {
	a.t.Helper()
	var at map[string]any
	eventually(a.t, "the Attempt graded", func() bool {
		at, _ = a.launchRead(cookie, launch).body["attempt"].(map[string]any)
		return at != nil && at["gradedAt"] != nil
	})
	return at
}

// fullRooms leaves no registration room for anything more its activities send (cmi5.Used).
func (a *app) fullRooms() {
	a.t.Helper()
	a.useRoom("", cmi5.Used{Statements: cmi5.MaxStatements, StatementBytes: cmi5.MaxStatementBytes, Attached: cmi5.MaxAttached, Documents: cmi5.MaxDocuments, DocumentBytes: cmi5.MaxDocumentBytes})
}

// sessionVerbs are the verbs of the AU's own statements in launch's session, in order.
func (a *app) sessionVerbs(launch any) []string {
	a.t.Helper()
	s := ""
	for _, l := range a.launches() {
		if float64(l.id) == launch {
			s = l.session
		}
	}
	var out []string
	for _, st := range a.statements() {
		if st.session == s && !st.lms {
			out = append(out, st.verb)
		}
	}
	return out
}

// flagSatisfied reports whether the Flags Course's Range Unit counts.
func (a *app) flagSatisfied(cookie string) bool { return a.unit(cookie, "flags")["satisfied"] == true }

// A graded Range Attempt goes through its open session: a failure as failed then terminated, a later pass on a new
// launch as completed, passed and terminated, and then the unit and the Course count, however full the registration is.
func TestARangeResultGoesThroughItsOpenSession(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)

	l := a.rangeLaunch(trainee, "flags", "one", "")
	if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "wrong"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	if at := a.delivered(trainee, l); at["passed"] != false {
		t.Fatalf("the failed Attempt: %v", at)
	}
	if v := a.sessionVerbs(l); !slices.Equal(v, []string{"initialized", "failed", "terminated"}) {
		t.Fatalf("the first session's statements: %v", v)
	}
	if a.flagSatisfied(trainee) {
		t.Fatal("the unit counts after a failure")
	}

	l = a.rangeLaunch(trainee, "flags", "one", "")
	a.fullRooms()
	if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.delivered(trainee, l)
	if v := a.sessionVerbs(l); !slices.Equal(v, []string{"initialized", "completed", "passed", "terminated"}) {
		t.Fatalf("the second session's statements: %v", v)
	}
	res, _ := a.statementsOf("passed")[0].body["result"].(map[string]any) // 35 of the unit's 40 points
	if fmt.Sprint(res["score"]) != "map[scaled:0.875]" || res["success"] != true {
		t.Fatalf("the passed statement's result: %v", res)
	}
	if !a.flagSatisfied(trainee) || a.registrations() != 1 || len(a.statementsOf("satisfied")) == 0 {
		t.Fatal("the unit does not count after the pass")
	}
	if len(a.statementsOf("scored")) != 0 || len(a.statementsOf("waived")) != 0 {
		t.Fatalf("a result filed twice: %v", a.statements())
	}
}

// A result graded after its session closed: the session gets no outcome, the registration one scored fact, and an
// earned pass one waiver that names the fact. A later failure or pass on a unit satisfied already is a fact only: no
// failed, no second waiver.
func TestARangeResultAfterTheTabClosedIsAFactAndAWaiver(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}

	l := a.rangeLaunch(trainee, "flags", "one", "")
	a.fullRooms() // which refuses no word of Guildhall's
	reached, release := a.holdQuery("GetAttempt")
	if r := a.submitOn(trainee, l, newAction(), right); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	<-reached
	if r := a.auDo(trainee, l, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}
	release()
	if at := a.delivered(trainee, l); at["passed"] != true || a.xp(trainee) != 10 {
		t.Fatalf("the Attempt %v, XP %v", at, a.xp(trainee))
	}
	if v := a.sessionVerbs(l); !slices.Equal(v, []string{"initialized", "terminated"}) {
		t.Fatalf("the closed session's statements: %v", v)
	}
	facts, waivers := a.statementsOf("scored"), a.statementsOf("waived")
	if len(facts) != 1 || len(waivers) != 1 || !facts[0].lms || get(facts[0].body, "result", "success") != true ||
		get(facts[0].body, "context", "contextActivities", "other") != nil { // a row's number would count what others did
		t.Fatalf("facts %v, waivers %v", facts, waivers)
	}
	if reason := get(waivers[0].body, "result", "extensions", "https://w3id.org/xapi/cmi5/result/extensions/reason"); !strings.Contains(fmt.Sprint(reason), facts[0].id) {
		t.Fatalf("the waiver's reason %q names no fact %v", reason, facts[0].id)
	}
	if !a.flagSatisfied(trainee) {
		t.Fatal("the unit does not count after the waiver")
	}

	// A failure, then a pass, once the unit is satisfied: a fact each and nothing else.
	for _, answers := range []map[string]string{{"fixed": "wrong"}, right} {
		l := a.rangeLaunch(trainee, "flags", "one", "")
		if r := a.submitOn(trainee, l, newAction(), answers); r.status != 202 {
			t.Fatalf("submit: %d %v", r.status, r.body)
		}
		a.delivered(trainee, l)
		if v := a.sessionVerbs(l); !slices.Equal(v, []string{"initialized", "terminated"}) {
			t.Fatalf("a session on a satisfied unit: %v", v)
		}
	}
	if f, w := a.statementsOf("scored"), a.statementsOf("waived"); len(f) != 3 || len(w) != 1 || a.xp(trainee) != 10 {
		t.Fatalf("facts %d, waivers %d, XP %v", len(f), len(w), a.xp(trainee))
	}
}

// A pass graded after a relaunch, beside a newer failure: the pass is a fact and one waiver that ends the newer session
// with no outcome, and the failure is a fact alone. Guildhall never writes failed after a committed pass.
func TestADelayedPassAndANewerFailure(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	l1 := a.rangeLaunch(trainee, "flags", "one", "")
	reached, release := a.holdQuery("GetAttempt")
	if r := a.submitOn(trainee, l1, newAction(), map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	<-reached
	l2 := a.rangeLaunch(trainee, "flags", "one", "")
	reached, release2 := a.holdQuery("GetAttempt")
	if r := a.submitOn(trainee, l2, newAction(), map[string]string{"fixed": "wrong"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	<-reached
	release()
	a.delivered(trainee, l1)
	release2()
	a.delivered(trainee, l2)
	if v := a.sessionVerbs(l2); !slices.Equal(v, []string{"initialized", "terminated"}) {
		t.Fatalf("the newer session's statements: %v", v)
	}
	if n := len(a.statementsOf("failed")) + len(a.statementsOf("passed")); n != 0 {
		t.Fatalf("%d outcomes through a session", n)
	}
	if f, w := a.statementsOf("scored"), a.statementsOf("waived"); len(f) != 2 || len(w) != 1 || !a.flagSatisfied(trainee) || a.xp(trainee) != 10 {
		t.Fatalf("facts %d, waivers %d, satisfied %v, XP %v", len(f), len(w), a.flagSatisfied(trainee), a.xp(trainee))
	}
}
