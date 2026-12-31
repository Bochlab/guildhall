package server_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// withKey asks as an API key does.
func (a *app) withKey(key, method, path, body string) int {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func (a *app) key(cookie string) string {
	a.t.Helper()
	return a.keyFor(cookie, "")
}

func (a *app) keyFor(cookie, opens string) string {
	a.t.Helper()
	return a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 7, "opens": opens}, "Cookie", cookie))["key"].(string)
}

func (a *app) testUnit(cookie string, release any, unit string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", release), map[string]any{"unit": unit}, "Cookie", cookie)
}

// deployed lets Ludus finish the deploy of cookie's Range id, with the grader let into its VMs.
func (a *app) deployed(cookie string, id float64) {
	a.t.Helper()
	a.waitState(cookie, id, "deploying")
	lr := a.ludus.Ranges()[a.deployingRange()]
	if strings.Contains(lr.Config, "guildhall_grader") {
		key, _ := graderVars(a.t, lr.Config)
		a.vm.Set(func(vm *fakevm.VM) { vm.Key = key })
	}
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
}

// A test run's Range goes by itself: two hours after the run failed, half an hour after it passed, or a day after it began when nobody does the
// solution, whatever the Range Lifetime is.
func TestATestRangeGoesByItself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.sql("UPDATE settings SET range_lifetime_on = false")
	own := a.launch(admin, map[string]any{"blueprintId": a.publishedDesign(admin, "kali-desktop")["id"]})["id"].(float64)
	a.deployed(admin, own)
	a.writeCourse("states", stateCourse())
	rel := a.must(200, a.freeze(admin, "courses/states"))
	wrong := map[string]fakevm.Answer{"systemctl is-active ssh": {Exit: 3}, "cat /tmp/guildhall.txt": {Exit: 1}, "id backdoor": {Out: "uid=1\n"}}
	run := func(answers map[string]fakevm.Answer, state string) float64 {
		t.Helper()
		a.vm.Set(func(vm *fakevm.VM) { vm.Answers = answers })
		id := a.must(202, a.testUnit(admin, rel["id"], "one"))["id"].(float64)
		a.deployed(admin, id)
		a.testState(admin, rel["id"], state)
		return id
	}
	reason := func(id float64) any {
		t.Helper()
		for _, e := range a.rangeAudit(admin, id) {
			if e["action"] == "range.destroy" {
				return e["reason"]
			}
		}
		return nil
	}

	failed := run(map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "active\n"}, "cat /tmp/guildhall.txt": {Exit: 1}, "id backdoor": {Exit: 1}}, "failed")
	a.advance(119 * time.Minute)
	a.rounds(lifetimeSweep)
	if s := a.ranges(admin)[failed]["state"]; s != "deployed" {
		t.Fatalf("119 minutes after the run failed its Range is %q", s)
	}
	a.advance(2 * time.Minute)
	a.waitGone(admin, failed)
	if reason(failed) != "test_ended" {
		t.Fatalf("it went as %v", reason(failed))
	}

	waits := run(wrong, "solve")
	a.advance(23 * time.Hour)
	a.rounds(lifetimeSweep)
	if s := a.ranges(admin)[waits]["state"]; s != "deployed" {
		t.Fatalf("a run that waits for its solution since 23 hours has a Range that is %q", s)
	}
	a.advance(2 * time.Hour)
	a.waitGone(admin, waits)
	a.testState(admin, rel["id"], "failed")

	// A newer run of the same Range Unit, and the end of the release, give an older one up.
	first := run(wrong, "solve")
	second := run(wrong, "solve")
	a.rounds(lifetimeSweep)
	a.advance(31 * time.Minute)
	a.waitGone(admin, first)
	if s := a.ranges(admin)[second]["state"]; s != "deployed" {
		t.Fatalf("the newest run's Range is %q", s)
	}
	a.must(200, a.step(admin, rel["id"], "return", map[string]any{"note": "not yet"}))
	a.rounds(lifetimeSweep)
	a.advance(31 * time.Minute)
	a.waitGone(admin, second)
	if s := a.ranges(admin)[own]["state"]; s != "deployed" {
		t.Fatalf("a Range that is no test's is %q", s)
	}
}

// The test deploy of a Range design ends like any test run.
func TestADesignsTestRangeGoesByItself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.sql("UPDATE settings SET range_lifetime_on = false")
	rel := a.must(200, a.freeze(admin, "blueprints/kali-desktop"))
	a.must(200, a.step(admin, rel["id"], "code", map[string]any{"digest": rel["digest"]}))
	id := a.must(202, a.testUnit(admin, rel["id"], ""))["id"].(float64)
	a.deployed(admin, id)
	a.rounds(lifetimeSweep)
	a.advance(31 * time.Minute)
	a.waitGone(admin, id)
	if got := a.testState(admin, rel["id"], "passed"); got["problem"] != "" {
		t.Fatalf("the test run after its Range went: %v", got)
	}
}

// A key destroys the Ranges of its person's test runs and no other, and nobody holds more than two at once.
func TestAKeyDestroysOnlyItsOwnTestRanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	a.approvedKali(admin)
	a.writeCourse("states", stateCourse())
	rel := a.must(200, a.freeze(ann, "courses/states"))
	end := func(key string, id any) int {
		return a.withKey(key, "POST", fmt.Sprintf("/api/forge/ranges/%v/destroy", id), "{}")
	}
	key := a.key(ann)
	mine := a.must(202, a.testUnit(ann, rel["id"], "one"))["id"]
	a.must(202, a.testUnit(ann, rel["id"], "one"))
	if r := a.testUnit(ann, rel["id"], "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "2 test") {
		t.Fatalf("a third test Range: %d %v", r.status, r.body)
	}
	hers := a.must(202, a.testUnit(bob, rel["id"], "one"))["id"]
	own := a.launch(ann, map[string]any{"blueprintId": a.publishedDesign(admin, "kali-desktop")["id"]})["id"]
	for what, id := range map[string]any{"Bob's test Range": hers, "her own Range": own, "no Range": 999} {
		if s := end(key, id); s != 404 {
			t.Errorf("the key destroys %s: %d", what, s)
		}
	}
	if s := end(key, mine); s != 202 {
		t.Fatalf("the key and its own test Range: %d", s)
	}
	a.waitGone(ann, mine.(float64))
	a.must(202, a.testUnit(ann, rel["id"], "one"))

	// Whose run it is, everyone in the Forge reads; its Range, its solution and its end are the starter's, and an Admin's.
	shown := func(cookie string) map[string]any {
		return sliceOf(a.release(cookie, rel["id"])["tests"])[0].(map[string]any)
	}
	if x := shown(a.author("cyd@example.com")); x["by"] != "ann@example.com" || x["mine"] != false || x["rangeId"] != 0.0 {
		t.Fatalf("Ann's test run as another Author sees it: %v", x)
	}
	for _, c := range []string{ann, admin} {
		if x := shown(c); x["mine"] != true || x["rangeId"] == 0.0 || x["rangeEnds"] == nil {
			t.Fatalf("Ann's test run as she or an Admin sees it: %v", x)
		}
	}
	if r := a.do("POST", fmt.Sprintf("/api/forge/tests/%v/solved", shown(ann)["id"]), map[string]any{"answers": map[string]string{}}, "Cookie", bob); r.status != 403 {
		t.Fatalf("Bob grades Ann's test run: %d %v", r.status, r.body)
	}
}
