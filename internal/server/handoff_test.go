package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// deployingRange waits for a Ludus Range of the user to be deploying that is not in seen, and returns its ID.
func (a *app) deployingRange(seen ...string) string {
	a.t.Helper()
	var id string
	eventually(a.t, "a new deploy to start", func() bool {
		for k, r := range a.ludus.Ranges() {
			if r.RangeState == "DEPLOYING" && !slices.Contains(seen, k) {
				id = k
				return true
			}
		}
		return false
	})
	return id
}

// writeTwoWorkstations writes a Blueprint whose Workstation may be either of two built-in Windows templates.
func (a *app) writeTwoWorkstations(id string) {
	a.t.Helper()
	p := filepath.Join(a.content, "blueprints", id)
	checkFixture(a.t, os.MkdirAll(p, 0o755))
	checkFixture(a.t, os.WriteFile(filepath.Join(p, "blueprint.yml"), []byte("id: "+id+"\nname: "+id+"\nversion: 1.0.0\nconfig: range-config.yml\ndescription: A test.\n"), 0o644))
	checkFixture(a.t, os.WriteFile(filepath.Join(p, "range-config.yml"), []byte("ludus:\n  - vm_name: \"{{ range_id }}-desk\"\n    hostname: desk\n    template: win11-22h2-x64-enterprise-template\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 4\n    cpus: 2\n"), 0o644))
	checkFixture(a.t, os.WriteFile(filepath.Join(p, "guildhall.yml"), []byte("workstation:\n  vm: \"{{ range_id }}-desk\"\n  default: win11-22h2-x64-enterprise-template\n  allowed: [win11-22h2-x64-enterprise-template, win2022-server-x64-template]\n"), 0o644))
}

// A passing test deploy verifies only the Workstation template it ran; the other allowed one stays unverified.
func TestATestDeployVerifiesOnlyTheWorkstationTemplateItUsed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.writeTwoWorkstations("desks")
	if r := a.submit(cookie, "desks"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, bs := a.blueprints(cookie)
	for _, d := range bs["desks"]["dependencies"].([]any) {
		a.approveDependency(cookie, d.(map[string]any)["id"])
	}
	id := a.testDeploy(cookie, bs["desks"]["id"])
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
	a.waitGone(cookie, id)
	want := []string{
		"template win2022-server-x64-template: the passing test deploy used another Workstation template",
	}
	if got := a.unverified(cookie, "desks"); !slices.Equal(got, want) {
		t.Fatalf("after a test deploy of the default Workstation: %q", got)
	}
}

// Ludus runs a user's own collection before the global one, so a launch is refused while the person holds one
// of a collection the Blueprint uses, as for a role, or a role named like one of that collection.
func TestALaunchIsRefusedWhileTheLudusUserHoldsItsOwnCopyOfACollection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	first := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64) // makes the person's Ludus user
	a.waitState(cookie, first, "deploying")
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	if r := a.submit(cookie, "colls"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, bs = a.blueprints(cookie)
	a.ludus.SetUserCollections("guildhallp1", "community.general")
	r := a.tryLaunch(cookie, map[string]any{"blueprintId": bs["colls"]["id"]})
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "community.general") {
		t.Fatalf("launch with a shadowing collection: %d %v", r.status, r.body)
	}
	// Nor a role named like one that the collection holds. One of another collection is not in the way.
	a.ludus.SetUserCollections("guildhallp1")
	a.ludus.SetUserRoles("guildhallp1", "community.general.sudo", "community.general_extra.sudo")
	r = a.tryLaunch(cookie, map[string]any{"blueprintId": bs["colls"]["id"]})
	if said, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(said, "the role community.general.sudo,") {
		t.Fatalf("launch with a copy of a collection's role: %d %v", r.status, r.body)
	}
	if td := a.testDeployOf(cookie, "colls"); td["state"] != "none" {
		t.Fatalf("a refused launch is no test deploy: %v", td)
	}
}

// The check runs again when a launch leaves the Launch Queue: a copy added meanwhile fails the test deploy.
func TestAQueuedTestDeployIsCheckedAgainForOwnCopiesWhenItStarts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	if r := a.submit(cookie, "colls"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, bs = a.blueprints(cookie)
	if r := a.setSettings(cookie, limitsOn(10, 1000, 1)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	first := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64)
	a.waitState(cookie, first, "deploying")
	lr := a.deployingRange()
	waiting := a.launch(cookie, map[string]any{"blueprintId": bs["colls"]["id"]})
	if waiting["state"] != "queued" {
		t.Fatalf("a second deploy past the limit: %v", waiting)
	}
	a.ludus.SetUserCollections("guildhallp1", "community.general")
	a.ludus.FinishDeploy(lr, "SUCCESS")
	if r := a.waitState(cookie, waiting["id"].(float64), "failed"); !strings.Contains(r["error"].(string), "community.general") {
		t.Fatalf("the queued launch: %v", r)
	}
	if td := a.testDeployOf(cookie, "colls"); td["state"] != "failed" || !strings.Contains(td["error"].(string), "community.general") {
		t.Fatalf("its test deploy: %v", td)
	}
}

// A Destroy that lands while Guildhall waits for Ludus's answer wins over a SUCCESS that answer brings.
func TestADestroyDuringTheLastStatusReadIsNoPass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	lr := a.deployingRange()
	reached, release := a.ludus.HoldStatus(lr)
	defer release()
	a.ludus.FinishDeploy(lr, "SUCCESS")
	<-reached
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	release()
	a.waitGone(cookie, id)
	if td := a.testDeployOf(cookie, "kali-desktop"); td["state"] != "failed" {
		t.Fatalf("a test deploy destroyed during its last status read: %v", td)
	}
}

// Two test deploys at once: only the later one launched counts, whichever finishes last.
func TestOnlyTheLatestOfTwoTestDeploysCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	first := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, first, "deploying")
	lrFirst := a.deployingRange()
	second := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, second, "deploying")
	lrSecond := a.deployingRange(lrFirst)
	a.ludus.FinishDeploy(lrSecond, "SUCCESS")
	a.waitState(cookie, second, "deployed")
	a.ludus.FinishDeploy(lrFirst, "ERROR")
	a.waitState(cookie, first, "failed")
	if td := a.testDeployOf(cookie, "kali-desktop"); td["state"] != "passed" {
		t.Fatalf("the earlier test deploy failing after the later passed: %v", td)
	}
}

// Whether an approval needs a reason is decided by the test runs as they are when it is given, not as the approver saw
// them: one asked for on a passed test run is refused when a later one failed meanwhile.
func TestAnApprovalIsJudgedByTheTestRunsAsTheyAreNow(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	ad := a.submitted(cookie)["ad-basic"]
	rel := a.releaseOf("blueprint_id", ad["id"])
	a.testDeploy(cookie, ad["id"])
	seen := a.release(cookie, rel)
	if seen["untested"] != "" {
		t.Fatalf("after a passed test run: %v", seen["untested"])
	}
	again := a.launch(cookie, map[string]any{"blueprintId": ad["id"]})["id"].(float64)
	a.waitState(cookie, again, "deploying")
	a.ludus.FinishDeploy(a.deployingRange(), "ERROR")
	a.waitState(cookie, again, "failed")
	body := map[string]any{"digest": seen["digest"], "rank": "C"}
	if r := a.step(cookie, rel, "approve", body); r.status != 409 || !strings.Contains(errText(r), "Say why") {
		t.Fatalf("approve on a stale review: %d %v", r.status, r.body)
	}
	body["reason"] = "Ludus was full; the first test run is enough."
	if r := a.step(cookie, rel, "approve", body); r.status != 200 || r.body["reason"] != body["reason"] {
		t.Fatalf("approve with a reason: %d %v", r.status, r.body)
	}
}

// A note holding a NUL, or a longer one than a note may be, is refused before anything is recorded.
func TestANoteWithANULIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	up := a.must(200, a.upload(cookie, "blueprints/kali-desktop"))
	rel := a.must(200, a.freeze(cookie, "blueprints/kali-desktop"))
	for _, note := range []string{"ok\x00then", strings.Repeat("x", 4001)} {
		for what, r := range map[string]resp{
			"a save":            a.do("POST", fmt.Sprintf("/api/forge/projects/%v/save", up["projectId"]), map[string]any{"base": up["revision"], "note": note, "deleted": []string{"blueprints/kali-desktop/guildhall.yml"}}, "Cookie", cookie),
			"sending to review": a.step(cookie, rel["id"], "submit", map[string]any{"note": note}),
			"a return":          a.step(cookie, rel["id"], "return", map[string]any{"note": note}),
			"an approval":       a.step(cookie, rel["id"], "approve", map[string]any{"digest": rel["digest"], "rank": "E", "reason": note}),
		} {
			if r.status != 400 || !strings.Contains(r.body["error"].(string), "note") {
				t.Fatalf("%s with a bad note: %d %v", what, r.status, r.body)
			}
		}
	}
	if now := a.release(cookie, rel["id"]); now["state"] != "testing" || now["note"] != "" {
		t.Fatalf("a refused note changed the release: %v", now)
	}
	if revs := a.revisions(cookie, up["projectId"]); len(revs) != 1 {
		t.Fatalf("a refused note made a revision: %v", revs)
	}
}
