package server_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// reviewedBody is what the Admin page Roles and templates sends for a version it showed: the installed version it replaces and the
// Approved Blueprints it affects.
func reviewedBody(d map[string]any) map[string]any {
	return map[string]any{"replacing": d["replacing"], "affects": d["affects"], "affectsIds": d["affectsIds"], "restore": d["restores"]}
}

// A version replaced by a later install is history: Install never puts it back over the current copy, whether the
// request carries what a page showed before the replacement, what it shows now, or nothing at all.
// Each refusal is a 409 that writes nothing to Ludus.
func TestAReplacedVersionIsNeverInstalledAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin) // role version 1, installed
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	stale := reviewedBody(v1) // as the page showed v1 while it was the installed copy
	v2 := a.newXrdpVersion(admin, "Two")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	v1 = a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	if v1["status"] != "replaced" {
		t.Fatalf("v1 after installing v2: %v", v1)
	}
	for name, body := range map[string]any{"stale": stale, "current": reviewedBody(v1), "abbreviated": nil, "empty": map[string]any{}} {
		before := len(a.ludus.Calls())
		r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), body, "Cookie", admin)
		if r.status != 409 || r.body["code"] != "historical_dependency" {
			t.Fatalf("%s request for the replaced v1: %d %v", name, r.status, r.body)
		}
		if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
			t.Fatalf("%s request for the replaced v1 changed Ludus: %v", name, got)
		}
	}
	if got := a.installedRows(admin, "role", "guildhall_xrdp"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed: %v", got)
	}
	// The current copy still installs again, which repairs drift.
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("reinstall v2: %d %v", r.status, r.body)
	}
}

// An approved version that was never installed is history too once a later version of its name has been installed:
// installing it would roll the shared copy back.
func TestAnOlderApprovedVersionIsNotInstalledOverANewerOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	v2 := a.newXrdpVersion(admin, "Two")
	v3 := a.newXrdpVersionElsewhere(admin, "Three")
	if r := a.install(admin, v3["id"]); r.status != 204 {
		t.Fatalf("install v3: %d %v", r.status, r.body)
	}
	v2 = a.dependencyRows(admin, "role", "guildhall_xrdp")[1]
	before := len(a.ludus.Calls())
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin); r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("install the older v2: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls: %v", got)
	}
}

// A request that raced an install of a newer version waits for it, then finds its target replaced and is refused
// without reaching Ludus, though it carried no review to compare.
func TestARacingReinstallOfAVersionBeingReplacedIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	v2 := a.newXrdpVersion(admin, "Two")
	base := len(a.ludus.Calls())
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/ansible/role/fromtar")
	defer release()
	first, second := make(chan resp, 1), make(chan resp, 1)
	go func() {
		first <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin)
	}()
	a.awaitHold(reached, first)
	go func() { second <- a.install(admin, v1["id"]) }()   // eligible when sent: v1 is the installed copy
	a.waitForClaimWaiter("dependency role guildhall_xrdp") // v1's request waits on the name's claim while v2's install holds it
	release()
	if r := <-first; r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	if r := <-second; r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("the racing reinstall of v1: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[base:]); !slices.Equal(got, []string{"PUT /ansible/role/fromtar"}) {
		t.Fatalf("Ludus writes: %v", got)
	}
	if got := a.installedRows(admin, "role", "guildhall_xrdp"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed: %v", got)
	}
}

// awaitHold waits, at most ten seconds, until the first request reaches the Ludus call held for it; one answered
// before that fails the test with its status and body, so a refusal shows at once.
func (a *app) awaitHold(reached <-chan struct{}, first <-chan resp) {
	a.t.Helper()
	select {
	case <-reached:
	case r := <-first:
		a.t.Fatalf("the first request was answered before it reached Ludus: %d %v", r.status, r.body)
	case <-time.After(10 * time.Second):
		a.t.Fatal("the first request never reached Ludus")
	}
}

// An older install could put an older version back over a newer one. The version installed now is the
// current copy whatever its age: it installs again (drift repair), and the newer replaced one is history.
func TestTheInstalledVersionInstallsAgainAfterAnEarlierRollback(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	v2 := a.newXrdpVersion(admin, "Two")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	// What the release before left after an Admin installed v1 again over v2.
	a.sql("UPDATE dependencies SET status = 'replaced', installed_at = NULL WHERE id = $1", v2["id"])
	a.sql("UPDATE dependencies SET status = 'approved', installed_at = now() WHERE id = $1", v1["id"])
	rows := a.dependencyRows(admin, "role", "guildhall_xrdp")
	if rows[0]["installed"] != true || rows[0]["historical"] != false || rows[1]["historical"] != true {
		t.Fatalf("versions: %v", rows)
	}
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), reviewedBody(rows[0]), "Cookie", admin); r.status != 204 {
		t.Fatalf("reinstall the installed v1: %d %v", r.status, r.body)
	}
	before := len(a.ludus.Calls())
	if r := a.install(admin, v2["id"]); r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("install the replaced v2: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls: %v", got)
	}
}

// sql changes the database directly, to set up a state an earlier release left.
func (a *app) sql(query string, args ...any) {
	a.t.Helper()
	if err := a.pool.Tx(context.Background(), func(tx *db.Tx) error {
		_, err := tx.ExecContext(context.Background(), query, args...)
		return err
	}); err != nil {
		a.t.Fatal(err)
	}
}

// A Blueprint approved on v1, which no one installed, while another Blueprint's v2 was installed: v2's review names it,
// v1 becomes replaced, and the Blueprint runs v2 with a warning that says so instead of asking for an install Guildhall
// refuses.
func TestABlueprintOnASkippedVersionRunsTheInstalledOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	kali := a.submitted(admin)["kali-desktop"]
	if r := a.approveBlueprint(admin, kali["id"], "E"); r.status != 200 { // v1 approved, not installed
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	v2 := a.newXrdpVersionElsewhere(admin, "Two")
	if got := toStrings(v2["affects"]); !slices.Equal(got, []string{"Kali desktop v1.0.0"}) {
		t.Fatalf("installing v2 affects: %v", got)
	}
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	v1 = a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	if v1["status"] != "replaced" || v1["historical"] != true {
		t.Fatalf("v1 after v2 installed: %v", v1)
	}
	if w := a.warnings(admin, "kali-desktop"); !strings.Contains(w, "replaced on the Ludus server by another version") || strings.Contains(w, "cannot launch until") {
		t.Fatalf("warnings: %s", w)
	}
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64), "deploying")
	// Ludus loses the shared role: the warning says the Blueprint cannot launch until the current version is installed
	// again, launch is refused, v1 stays history, and installing v2 again brings it back.
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	if w := a.warnings(admin, "kali-desktop"); !strings.Contains(w, "no longer holds") || !strings.Contains(w, "cannot launch until") || strings.Contains(w, "which its Ranges now run") {
		t.Fatalf("warnings with the role gone: %s", w)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 409 {
		t.Fatalf("launch with the role gone: %d %v", r.status, r.body)
	}
	if r := a.install(admin, v1["id"]); r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("install v1: %d %v", r.status, r.body)
	}
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2 again: %d %v", r.status, r.body)
	}
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "1.0.0")
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64), "deploying")
}

// A Candidate whose Dependency is older than a version installed since is warned of it before Approval: Guildhall never
// installs that version, so its Ranges would run the installed one.
func TestACandidateOnAnOlderVersionIsWarnedBeforeApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: Two\n  ansible.builtin.debug: {}\n" },
	})
	if r := a.submit(admin, "kali-desktop"); r.status != 200 { // a Candidate on v2, not approved
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	v3 := a.newXrdpVersionElsewhere(admin, "Three")
	if r := a.install(admin, v3["id"]); r.status != 204 {
		t.Fatalf("install v3: %d %v", r.status, r.body)
	}
	next := a.blueprintVersions(admin, "kali-desktop")[1]
	if w := strings.Join(toStrings(next["warnings"]), " "); !strings.Contains(w, "older than the version installed on Ludus") {
		t.Fatalf("Candidate warnings: %s", w)
	}
	// Installing the historical Candidate is refused as history, not told to approve and install it.
	if r := a.install(admin, a.dependencyRows(admin, "role", "guildhall_xrdp")[1]["id"]); r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("install of the historical Candidate: %d %v", r.status, r.body)
	}
	// Ludus loses the role: the Candidate is told once that it cannot launch until the installed version is installed
	// again, never that it runs that version nor that Guildhall installed its own.
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	w := strings.Join(toStrings(a.blueprintVersions(admin, "kali-desktop")[1]["warnings"]), " ")
	if !strings.Contains(w, "no longer holds") || !strings.Contains(w, "cannot launch until") || strings.Contains(w, "run the installed version") || strings.Contains(w, "though Guildhall installed it") {
		t.Fatalf("Candidate warnings with the role gone: %s", w)
	}
	if r := a.approveBlueprint(admin, next["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if v2 := a.dependencyRows(admin, "role", "guildhall_xrdp")[1]; v2["status"] != "replaced" {
		t.Fatalf("v2 approved after v3 was installed: %v", v2)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": next["id"]}, "Cookie", admin); r.status != 409 {
		t.Fatalf("launch with the role gone: %d %v", r.status, r.body)
	}
}

// An approval installs under its Dependencies' names' locks: one with an older role version, given while a newer version
// installs, waits, and then never puts the older one back. It says so, goes live on the installed copy when it is
// published, and launches.
func TestAnApprovalWaitsForAnInstallOfARoleItBrings(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One\n  ansible.builtin.debug: {}\n" },
	})
	if r := a.submit(admin, "kali-desktop"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[1] // a Candidate
	next := a.blueprintVersions(admin, "kali-desktop")[1]
	rel := a.releaseOf("blueprint_id", next["id"])
	v2 := a.newXrdpVersionElsewhere(admin, "Two")
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/ansible/role/fromtar")
	defer release()
	first, second := make(chan resp, 1), make(chan resp, 1)
	go func() {
		first <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin)
	}()
	a.awaitHold(reached, first)
	go func() {
		second <- a.approve(admin, rel, "E")
	}()
	a.waitForClaimWaiter("dependency role guildhall_xrdp")
	release()
	if r := <-first; r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	if r := <-second; r.status != 409 || !strings.Contains(errText(r), "never installs it over the current copy") {
		t.Fatalf("approve v1: %d %v", r.status, r.body)
	}
	if v1 = a.dependencyRows(admin, "role", "guildhall_xrdp")[1]; v1["status"] != "replaced" {
		t.Fatalf("v1 approved while v2 installed: %v", v1)
	}
	if got := a.installedRows(admin, "role", "guildhall_xrdp"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed: %v", got)
	}
	if r := a.step(admin, rel, "publish", nil); r.status != 200 || r.body["state"] != "published" {
		t.Fatalf("publish: %d %v", r.status, r.body)
	}
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": next["id"]})["id"].(float64), "deploying")
}

// A Candidate on a version approved on its own and skipped since is never told to install it: its review says the
// version is history and names the copy its Ranges run.
func TestACandidateOnASkippedVersionIsNotToldToInstallIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One\n  ansible.builtin.debug: {}\n" },
	})
	if r := a.submit(admin, "kali-desktop"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[1]
	if r := a.approveDependency(admin, v1["id"]); r.status != 204 {
		t.Fatalf("approve v1: %d %v", r.status, r.body)
	}
	v2 := a.newXrdpVersionElsewhere(admin, "Two")
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewedBody(v2), "Cookie", admin); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	next := a.blueprintVersions(admin, "kali-desktop")[1]
	w := strings.Join(toStrings(next["warnings"]), " ")
	if strings.Contains(w, "Installing its role guildhall_xrdp") || strings.Contains(w, "replaces the role of that name") || !strings.Contains(w, "never installs it again") {
		t.Fatalf("Candidate warnings: %s", w)
	}
	if got := fmt.Sprint(next["unverified"]); !strings.Contains(got, "reason:history: a later version was installed, so Guildhall never installs this one") {
		t.Fatalf("unverified: %v", got)
	}
}

// A Blueprint on a skipped collection version runs the installed one: a Ludus copy at another version than that is
// reported with both versions and only warns, and a copy gone blocks launch until the installed version is installed
// again.
func TestASkippedCollectionIsComparedWithTheInstalledVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	collection := func(slug, version string) any {
		a.writeBlueprint(slug, "debian-13-x64-server-template")
		checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", slug, "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: "+version+"\n"), 0o644))
		if r := a.submit(admin, slug); r.status != 200 {
			t.Fatalf("submit %s: %d %v", slug, r.status, r.body)
		}
		id := a.blueprintVersions(admin, slug)[0]["id"]
		if r := a.approveBlueprint(admin, id, "E"); r.status != 200 {
			t.Fatalf("approve %s: %d %v", slug, r.status, r.body)
		}
		return id
	}
	first := collection("colls", "9.0.0") // not installed
	collection("colls-next", "10.0.0")
	rows := a.dependencyRows(admin, "collection", "community.general")
	v10 := rows[len(rows)-1]
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v10["id"]), reviewedBody(v10), "Cookie", admin); r.status != 204 {
		t.Fatalf("install 10.0.0: %d %v", r.status, r.body)
	}
	a.ludus.SetGlobalVersion("collection", "community.general", "11.0.0") // changed outside Guildhall
	if w := a.warnings(admin, "colls"); !strings.Contains(w, "11.0.0") || !strings.Contains(w, "10.0.0") || strings.Contains(w, "which its Ranges now run") {
		t.Fatalf("warnings with 11.0.0 on Ludus: %s", w)
	}
	a.launch(admin, map[string]any{"blueprintId": first}) // a version that differs only warns
	a.ludus.SetGlobalVersion("collection", "community.general", "")
	if w := a.warnings(admin, "colls"); !strings.Contains(w, "no longer holds") || !strings.Contains(w, "cannot launch until") || !strings.Contains(w, "10.0.0") {
		t.Fatalf("warnings with the collection gone: %s", w)
	}
	if r := a.install(admin, rows[0]["id"]); r.status != 409 || r.body["code"] != "historical_dependency" || !strings.Contains(fmt.Sprint(r.body["error"]), "requirements.yml") || strings.Contains(fmt.Sprint(r.body["error"]), "Content Folder") {
		t.Fatalf("install 9.0.0: %d %v", r.status, r.body)
	}
}
