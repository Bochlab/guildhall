package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// dependencyRows lists every Dependency version of kind and name, oldest first.
func (a *app) dependencyRows(cookie, kind, name string) []map[string]any {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+"/api/dependencies", nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var list, out []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	for _, d := range list {
		if d["kind"] == kind && d["name"] == name {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(x, y map[string]any) int { return int(x["id"].(float64) - y["id"].(float64)) })
	return out
}

// newXrdpVersion changes the folder's guildhall_xrdp role, submits Kali desktop, and approves the new role version alone,
// as an Admin does to test deploy the Candidate; it returns that version's row.
func (a *app) newXrdpVersion(cookie, step string) map[string]any {
	a.t.Helper()
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: " + step + "\n  ansible.builtin.debug: {}\n" },
	})
	if r := a.submit(cookie, "kali-desktop"); r.status != 200 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	rows := a.dependencyRows(cookie, "role", "guildhall_xrdp")
	d := rows[len(rows)-1]
	if r := a.approveDependency(cookie, d["id"]); r.status != 204 {
		a.t.Fatalf("approve the role version: %d %v", r.status, r.body)
	}
	return a.dependencyRows(cookie, "role", "guildhall_xrdp")[len(rows)-1]
}

// newXrdpVersionElsewhere is newXrdpVersion brought by another Blueprint, a copy of kali-desktop named kali-two, so
// a kali-desktop Candidate is not replaced by a newer Submit of its own.
func (a *app) newXrdpVersionElsewhere(cookie, step string) map[string]any {
	a.t.Helper()
	src, dst := filepath.Join(a.content, "blueprints", "kali-desktop"), filepath.Join(a.content, "blueprints", "kali-two")
	if _, err := os.Stat(dst); err != nil {
		if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
			a.t.Fatal(err)
		}
	}
	a.editContent(map[string]func(string) string{
		"blueprints/kali-two/blueprint.yml": func(s string) string {
			return strings.NewReplacer("id: kali-desktop", "id: kali-two", "name: Kali desktop", "name: Kali two").Replace(s)
		},
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: " + step + "\n  ansible.builtin.debug: {}\n" },
	})
	if r := a.submit(cookie, "kali-two"); r.status != 200 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	rows := a.dependencyRows(cookie, "role", "guildhall_xrdp")
	d := rows[len(rows)-1]
	if r := a.approveDependency(cookie, d["id"]); r.status != 204 {
		a.t.Fatalf("approve the role version: %d %v", r.status, r.body)
	}
	return a.dependencyRows(cookie, "role", "guildhall_xrdp")[len(rows)-1]
}

// installed is the IDs of the versions of kind and name Guildhall records installed.
func (a *app) installedRows(cookie, kind, name string) []any {
	var out []any
	for _, d := range a.dependencyRows(cookie, kind, name) {
		if d["installed"] == true {
			out = append(out, d["id"])
		}
	}
	return out
}

// An Approved Blueprint whose copy was replaced runs the installed one, so the next install and a repair of the
// installed copy name it too.
func TestInstallNamesEveryApprovedBlueprintThatRunsTheName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin) // Kali desktop v1.0.0 on role version 1, installed
	v2 := a.newXrdpVersion(admin, "Two")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	v3 := a.newXrdpVersion(admin, "Three")
	if got := toStrings(v3["affects"]); !slices.Equal(got, []string{"Kali desktop v1.0.0"}) {
		t.Fatalf("installing v3 affects: %v", got)
	}
	// A repair of the installed copy changes what Kali desktop runs too.
	v2 = a.dependencyRows(admin, "role", "guildhall_xrdp")[1]
	if got := toStrings(v2["affects"]); !slices.Equal(got, []string{"Kali desktop v1.0.0"}) {
		t.Fatalf("reinstalling v2 affects: %v", got)
	}
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("reinstall v2: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "catalog.install_dependency" || !slices.Equal(toStrings(l["affects"]), []string{"Kali desktop v1.0.0"}) {
		t.Fatalf("audit of the repair: %v", l)
	}
}

// Two Admins installing two versions of one role at once: the second waits for the first, then is refused because
// what it reviewed changed, and Guildhall records one installed copy.
func TestInstallsOfOneNameAreSerializedAndCheckedAgainstTheReview(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
	v2 := a.newXrdpVersion(admin, "Two")
	v3 := a.newXrdpVersion(admin, "Three")
	reviewed := func(d map[string]any) map[string]any {
		return map[string]any{"replacing": d["replacing"], "affects": d["affects"], "affectsIds": d["affectsIds"]}
	}
	if v2["replacing"] != v1["id"] || v3["replacing"] != v1["id"] {
		t.Fatalf("replacing: %v %v, want %v", v2["replacing"], v3["replacing"], v1["id"])
	}
	base := len(a.ludus.Calls())
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/ansible/role/fromtar")
	defer release()
	first, second := make(chan resp, 1), make(chan resp, 1)
	go func() {
		first <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), reviewed(v2), "Cookie", admin)
	}()
	<-reached
	tries := a.triesFor("dependency role guildhall_xrdp")
	go func() {
		second <- a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v3["id"]), reviewed(v3), "Cookie", admin)
	}()
	eventually(t, "the second waits for the first", func() bool { return tries() > 0 })
	uploads := func() int {
		n := 0
		for _, c := range a.ludus.Calls()[base:] {
			if c.Path == "/api/v2/ansible/role/fromtar" {
				n++
			}
		}
		return n
	}
	if n := uploads(); n != 0 { // the held one is logged once released; the second must not reach Ludus at all
		t.Fatalf("uploads while the first install is held: %d", n)
	}
	release()
	if r := <-first; r.status != 204 {
		t.Fatalf("the first install: %d %v", r.status, r.body)
	}
	if r := <-second; r.status != 409 || !strings.Contains(r.body["error"].(string), "changed") {
		t.Fatalf("the second install: %d %v", r.status, r.body)
	}
	if n := uploads(); n != 1 {
		t.Fatalf("uploads: %d", n)
	}
	if got := a.installedRows(admin, "role", "guildhall_xrdp"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed versions: %v", got)
	}
}

// When Ludus answers that it holds no global role or collection at all, an installed one is missing, not unobserved;
// when Ludus cannot answer, nothing is claimed.
func TestTheLastGlobalRoleRemovedShowsMissing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	if _, deps := a.dependencies(admin); deps["role guildhall_xrdp"]["drift"] != "missing" {
		t.Fatalf("with an empty inventory: %v", deps["role guildhall_xrdp"])
	}
	if w := a.warnings(admin, "kali-desktop"); !strings.Contains(w, "no longer") {
		t.Fatalf("review warnings: %s", w)
	}
	a.ludus.FailOnce("GET", "/api/v2/ansible", "")
	if _, deps := a.dependencies(admin); deps["role guildhall_xrdp"]["drift"] != "" {
		t.Fatalf("when Ludus fails: %v", deps["role guildhall_xrdp"])
	}
}

// A launch never consumes a Range for a Blueprint whose role Ludus no longer holds, nor a test deploy of a Candidate
// whose Dependency was approved and never installed.
func TestALaunchIsRefusedWhileADependencyIsMissingFromLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	kali := a.submitted(admin)["kali-desktop"]
	a.approvedKali(admin)
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	before := len(a.ludus.Calls())
	r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee)
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "role guildhall_xrdp") {
		t.Fatalf("launch with the role gone: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("a refused launch changed Ludus: %v", got)
	}
	// Another version on the server is a warning, not a refusal.
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "9.9.9")
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64), "deploying")

	// A Candidate whose new role version was approved but not installed never deploys on another copy: its test waits
	// for the launch above, which reads that one, and then brings its own.
	a.newXrdpVersion(admin, "Two")
	next := a.blueprintVersions(admin, "kali-desktop")[1]
	installs := len(a.ludus.Installs())
	test := a.launch(admin, map[string]any{"blueprintId": next["id"]})["id"].(float64)
	eventually(t, "a test run that waits", func() bool {
		return strings.Contains(fmt.Sprint(a.ranges(admin)[test]["error"]), "Another Range is deploying")
	})
	if len(a.ludus.Installs()) != installs {
		t.Fatal("the role changed under a deploy")
	}
	a.ludus.FinishDeploy(a.deployingRange(), "SUCCESS")
	a.waitState(admin, test, "deploying")
	if len(a.ludus.Installs()) != installs+1 {
		t.Fatalf("a test run on another copy than its own: %v", a.ludus.Installs())
	}
}

// boxedV1 publishes a Range design on a folder template of its own, which Ludus has built, and returns the template
// version.
func (a *app) boxedV1(cookie string) map[string]any {
	a.t.Helper()
	a.writeTemplate("box", "box-x64-template", map[string]string{"http/preseed.cfg": "v1\n"})
	a.writeBlueprint("boxed", "box-x64-template")
	r := a.submit(cookie, "boxed")
	if r.status != 200 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.publishBuilt(cookie, r.body["id"], "box-x64-template")
	return a.dependencyRows(cookie, "template", "box-x64-template")[0]
}

// boxedCode sends the same design to review and lets its template in, whose install then fails.
func (a *app) boxedCode(cookie string) map[string]any {
	a.t.Helper()
	a.writeTemplate("box", "box-x64-template", map[string]string{"http/preseed.cfg": "v1\n"})
	a.writeBlueprint("boxed", "box-x64-template")
	if r := a.codeOnly(cookie, a.must(200, a.submit(cookie, "boxed"))["id"]); r.status != 204 {
		a.t.Fatalf("let the template in: %d %v", r.status, r.body)
	}
	return a.dependencyRows(cookie, "template", "box-x64-template")[0]
}

// publishBuilt approves release id, which waits for Ludus to build its template, and publishes it once that is built.
func (a *app) publishBuilt(cookie string, id any, template string) {
	a.t.Helper()
	if r := a.approve(cookie, id, "E"); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "still building the template "+template) {
		a.t.Fatalf("approve before the build: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild(template)
	if r := a.step(cookie, id, "publish", nil); r.status != 200 || r.body["state"] != "published" {
		a.t.Fatalf("publish once built: %d %v", r.status, r.body)
	}
}

// A replacement that deleted the old template and then failed leaves the old version not installed, so installing it
// again restores its stored copy.
func TestAFailedTemplateReplacementCanBeRecovered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return "v2\n" }})
	a.submit(admin, "boxed")
	v2 := a.dependencyRows(admin, "template", "box-x64-template")[1]
	a.approveDependency(admin, v2["id"])
	a.ludus.FailOnce("PUT", "/api/v2/templates", "")
	if r := a.install(admin, v2["id"]); r.status < 500 {
		t.Fatalf("install v2 while Ludus fails: %d %v", r.status, r.body)
	}
	if _, ok := a.ludus.TemplateState("box-x64-template"); ok {
		t.Fatal("the fake still has the template")
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); len(got) != 0 {
		t.Fatalf("installed after the failed replacement: %v", got)
	}
	// Ludus removed the working template: that is audited, with who asked and whose copy it was.
	removed := slices.DeleteFunc(a.logLines("audit"), func(l map[string]any) bool { return l["action"] != "catalog.remove_template" })
	if len(removed) != 1 || removed[0]["actor"] != "admin@example.com" || removed[0]["dependency"] != v1["id"] ||
		removed[0]["version"] != v1["version"] || !slices.Equal(toStrings(removed[0]["affects"]), []string{"boxed v1.0.0"}) {
		t.Fatalf("audit of the removal: %v", removed)
	}
	v1 = a.dependencyRows(admin, "template", "box-x64-template")[0]
	if r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v1["id"]), reviewedBody(v1), "Cookie", admin); r.status != 204 { // a confirmed Restore
		t.Fatalf("restore v1: %d %v", r.status, r.body)
	}
	in := a.ludus.Installs()
	if last := in[len(in)-1]; last.Name != "box-x64-template" || last.Files["http/preseed.cfg"] != "v1\n" {
		t.Fatalf("restored: %+v", last)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v1["id"]}) {
		t.Fatalf("installed after the restore: %v", got)
	}
}

// A folder template installed whose build Ludus then refuses is audited as installed, and asking again only builds it.
func TestAnInstallIsAuditedWhenItsBuildIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.ludus.FailOnce("POST", "/api/v2/templates", "")
	if r := a.install(admin, v1["id"]); r.status < 500 {
		t.Fatalf("install while the build is refused: %d %v", r.status, r.body)
	}
	count := func(action string) int {
		n := 0
		for _, l := range a.logLines("audit") {
			if l["action"] == action && l["name"] == "box-x64-template" {
				n++
			}
		}
		return n
	}
	if n := count("catalog.install_dependency"); n != 1 {
		t.Fatalf("install audit lines: %d", n)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v1["id"]}) {
		t.Fatalf("installed: %v", got)
	}
	before := len(a.ludus.Calls())
	if r := a.install(admin, v1["id"]); r.status != 204 {
		t.Fatalf("build again: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"POST /templates"}) {
		t.Fatalf("Ludus calls of the retry: %v", got)
	}
	if n := count("catalog.install_dependency"); n != 1 {
		t.Fatalf("install audit lines after the retry: %d", n)
	}
	if n := count("catalog.build_template"); n != 1 {
		t.Fatalf("build audit lines: %d", n)
	}
}

// A refused inventory read at a launch that needs the grader is retried on the same Range, never a failed launch,
// and uploads nothing.
func TestARefusedGraderLookupIsRetried(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	a.waitState(trainee, a.launchUnit(trainee, "flags", "one").body["id"].(float64), "deploying")
	reached, release := a.ludus.HoldRequest("POST", "/api/v2/ranges/create")
	defer release()
	id := a.launchUnit(other, "flags", "one").body["id"].(float64)
	<-reached
	a.ludus.RefuseOnce("GET", "/api/v2/ansible", "") // after the launch's own checks, before the grader's
	release()
	if r := a.waitState(other, id, "deploying"); r["error"] != "" {
		t.Fatalf("the Range after a refused lookup: %v", r)
	}
	if got := a.graderInstalls(); len(got) != 1 {
		t.Fatalf("grader uploads: %d", len(got))
	}
}

// A failed replacement of a folder template leaves the old version replaced with no copy on Ludus: its Blueprints
// are refused until some version is installed; a retry of the new version then installs it and they run it, and an
// outside template of that name is never deleted.
func TestAFailedTemplateReplacementRetriedRunsTheNewVersionAndSparesOutsideCopies(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.boxedV1(admin)
	_, bs := a.blueprints(admin)
	boxed := bs["boxed"]["id"]
	if r := a.install(admin, v1["id"]); r.status != 204 {
		t.Fatalf("install v1: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("box-x64-template")
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return "v2\n" }})
	a.submit(admin, "boxed")
	v2 := a.dependencyRows(admin, "template", "box-x64-template")[1]
	a.approveDependency(admin, v2["id"])
	a.ludus.FailOnce("PUT", "/api/v2/templates", "")
	if r := a.install(admin, v2["id"]); r.status < 500 {
		t.Fatalf("install v2 while Ludus fails: %d %v", r.status, r.body)
	}
	if old := a.dependencyRows(admin, "template", "box-x64-template")[0]; old["status"] != "replaced" || old["installed"] != false {
		t.Fatalf("v1 after Ludus deleted it: %v", old)
	}
	r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": boxed}, "Cookie", trainee)
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "template box-x64-template") {
		t.Fatalf("launch with no copy of its template: %d %v", r.status, r.body)
	}

	// Someone puts another template of that name on the server: a retry deletes nothing and uploads nothing.
	a.ludus.AddTemplate("box-x64-template")
	before := len(a.ludus.Calls())
	r = a.install(admin, v2["id"])
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "not one that Guildhall installed") {
		t.Fatalf("retry with an outside copy: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("Ludus calls with an outside copy: %v", got)
	}

	// Gone again, the retry installs v2; v1 stays replaced, so boxed v1.0.0 runs v2 and the next preview names it.
	a.ludus.RemoveTemplate("box-x64-template")
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("retry v2: %d %v", r.status, r.body)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed after the retry: %v", got)
	}
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": boxed})["id"].(float64), "deploying")
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return "v3\n" }})
	a.submit(admin, "boxed")
	rows := a.dependencyRows(admin, "template", "box-x64-template")
	if got := toStrings(rows[len(rows)-1]["affects"]); !slices.Equal(got, []string{"boxed v1.0.0"}) {
		t.Fatalf("the next version affects: %v", got)
	}
}
