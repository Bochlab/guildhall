package server_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// install installs a Dependency on Ludus as an Admin does from the Admin page Roles and templates.
func (a *app) install(cookie string, id any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", id), nil, "Cookie", cookie)
}

// A release and its review change nothing on the Ludus server. Its approval installs exactly the new code it brings and
// that is not there yet, each version once: no built-in template is built, and nothing of another release comes along.
func TestApprovalInstallsOnlyTheReleasesOwnNewCode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	before := len(a.ludus.Calls())
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	bs := a.submitted(cookie)
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("a release changed Ludus: %v", got)
	}
	if r := a.approveBlueprint(cookie, bs["ad-basic"]["id"], "C"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("approving a design with no code of its own changed Ludus: %v", got)
	}
	if r := a.approveBlueprint(cookie, bs["kali-desktop"]["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"PUT /ansible/role/fromtar"}) {
		t.Fatalf("approving a design with a role: %v", got)
	}
	_, deps := a.dependencies(cookie)
	xrdp := deps["role guildhall_xrdp"]
	if xrdp["status"] != "approved" || xrdp["installed"] != true || xrdp["installedAt"] == nil ||
		!slices.Equal(usedByLabels(xrdp["usedBy"]), []string{"Kali desktop v1.0.1", "Linux server v1.0.0", "SSH gateway v1.0.0", "Small network v1.0.0"}) {
		t.Fatalf("xrdp row: %v", xrdp)
	}
	if tpl := deps["template kali-x64-desktop-template"]; tpl["status"] != "approved" || tpl["build"] != "not built" {
		t.Fatalf("kali template row: %v", tpl)
	}
	if c := deps["collection community.general"]; c["status"] != "candidate" || c["installed"] != false {
		t.Fatalf("the collection of a design still in review: %v", c)
	}
	// The next version of the design, with the same role, installs nothing again.
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": func(s string) string { return s + "\n# newer\n" }})
	if r := a.approve(cookie, a.submit(cookie, "kali-desktop").body["id"], "E"); r.status != 200 {
		t.Fatalf("approve the next version: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Installs()); n != 1 {
		t.Fatalf("installs: %+v", a.ludus.Installs())
	}
}

// installAll installs every approved Dependency not installed yet, as an Admin does from the Admin page Roles and templates.
func (a *app) installAll(cookie string) {
	a.t.Helper()
	_, deps := a.dependencies(cookie)
	for _, d := range deps {
		if d["status"] == "approved" && d["installed"] == false {
			if r := a.install(cookie, d["id"]); r.status != 204 {
				a.t.Fatalf("install %s %s: %d %v", d["kind"], d["name"], r.status, r.body)
			}
		}
	}
}

// An Admin installs an approved Dependency on Ludus with an explicit action, which names the Approved content whose
// copy it replaces and writes an audit line; nobody else can, and nothing unapproved is installed.
func TestAnAdminInstallsADependencyOnLudusAndSeesWhatItAffects(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	bs := a.submitted(admin)
	_, deps := a.dependencies(admin)
	xrdp := deps["role guildhall_xrdp"]
	if r := a.install(admin, xrdp["id"]); r.status != 409 || !strings.Contains(r.body["error"].(string), "approve it first") {
		t.Fatalf("install a Candidate Dependency: %d %v", r.status, r.body)
	}
	if r := a.approveDependency(admin, xrdp["id"]); r.status != 204 { // approved, and its install failed
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	for _, who := range []string{instructor, trainee, a.author("author@example.com")} {
		if r := a.install(who, xrdp["id"]); r.status != 403 {
			t.Fatalf("a non-Admin installs: %d %v", r.status, r.body)
		}
	}
	if len(a.ludus.Installs()) != 0 {
		t.Fatalf("installed before an Admin asked: %+v", a.ludus.Installs())
	}

	if r := a.install(admin, xrdp["id"]); r.status != 204 {
		t.Fatalf("install: %d %v", r.status, r.body)
	}
	if got := a.ludus.Installs(); len(got) != 1 || got[0].Name != "guildhall_xrdp" || !got[0].Global || !got[0].Force || !maps.Equal(got[0].Files, xrdpFiles(t)) {
		t.Fatalf("installs: %+v", got)
	}
	if l := a.lastAudit(); l["action"] != "catalog.install_dependency" || l["name"] != "guildhall_xrdp" || l["actor"] != "admin@example.com" {
		t.Fatalf("audit: %v", l)
	}
	_, deps = a.dependencies(admin)
	if x := deps["role guildhall_xrdp"]; x["installed"] != true || x["installedAt"] == nil || x["status"] != "approved" {
		t.Fatalf("after install: %v", x)
	}
	if r := a.approveBlueprint(admin, bs["kali-desktop"]["id"], "E"); r.status != 200 || len(a.ludus.Installs()) != 1 {
		t.Fatalf("approve with its role installed: %d %v, %+v", r.status, r.body, a.ludus.Installs())
	}
	// A built-in template is on the server already: installing it starts its build.
	if r := a.install(admin, deps["template kali-x64-desktop-template"]["id"]); r.status != 204 {
		t.Fatalf("build a template: %d %v", r.status, r.body)
	}
	if st, _ := a.ludus.TemplateState("kali-x64-desktop-template"); st != "building" {
		t.Fatalf("kali template: %q", st)
	}

	// A new version of the role in a Candidate would replace the copy Kali desktop v1.0.1 runs. An Admin lets it in, for
	// a test run, and its install fails; installing it from the Admin page Roles and templates says whose copy it replaced.
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One more step\n  ansible.builtin.debug: {}\n" },
	})
	a.submit(admin, "kali-desktop")
	var newRole map[string]any
	for _, d := range a.blueprintVersions(admin, "kali-desktop")[1]["dependencies"].([]any) {
		if d := d.(map[string]any); d["kind"] == "role" {
			newRole = d
		}
	}
	if newRole["installed"] != false || !slices.Equal(toStrings(newRole["affects"]), []string{"Kali desktop v1.0.1"}) {
		t.Fatalf("the new role version: %v", newRole)
	}
	if r := a.approveDependency(admin, newRole["id"]); r.status != 204 {
		t.Fatalf("approve the new version: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Installs()); n != 1 {
		t.Fatalf("approving the new version installed: %+v", a.ludus.Installs())
	}
	if r := a.install(admin, newRole["id"]); r.status != 204 {
		t.Fatalf("install the new version: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "catalog.install_dependency" || !slices.Equal(toStrings(l["affects"]), []string{"Kali desktop v1.0.1"}) {
		t.Fatalf("audit: %v", l)
	}
	if got := a.ludus.Installs(); len(got) != 2 || !strings.Contains(got[1].Files["tasks/main.yml"], "One more step") {
		t.Fatalf("installs: %+v", got)
	}
	for _, v := range a.blueprintVersions(admin, "kali-desktop")[0]["dependencies"].([]any) {
		if v := v.(map[string]any); v["id"] == xrdp["id"] && (v["status"] != "replaced" || v["installed"] != false) {
			t.Fatalf("the old role version: %v", v)
		}
	}
}

// Letting new code in puts no role on Ludus. A test run brings it before its Range is made, and tries again when Ludus
// refuses it. A design in review is no one else's to launch.
func TestATestRunIsMadeOnlyOnceItsRoleIsOnLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	kali := a.submitted(admin)["kali-desktop"]
	rel := a.releaseOf("blueprint_id", kali["id"])
	before := len(a.ludus.Calls())
	if r := a.do("POST", fmt.Sprintf("/api/forge/releases/%d/test", rel), map[string]any{"unit": ""}, "Cookie", admin); r.status != 403 || !strings.Contains(errText(r), "an Admin lets that in") {
		t.Fatalf("a test run before the code was let in: %d %v", r.status, r.body)
	}
	if r := a.codeOnly(admin, rel); r.status != 204 {
		t.Fatalf("let the code in: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 || len(a.ranges(admin)) != 0 {
		t.Fatalf("letting the code in changed Ludus: %v, and left the Ranges %v", got, a.ranges(admin))
	}
	// Ludus refuses the role: no Range deploys without it, and the reason shows.
	a.ludus.RefuseOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	id := a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(admin, id, "deploying")
	calls := changes(a.ludus.Calls()[before:])
	last := func(call string) int {
		for i := len(calls) - 1; i >= 0; i-- {
			if strings.HasPrefix(calls[i], call) {
				return i
			}
		}
		return -1
	}
	if role, made := last("PUT /ansible/role/fromtar"), slices.IndexFunc(calls, func(c string) bool { return strings.HasPrefix(c, "POST /ranges/create") }); role < 0 || made < role || len(a.ludus.Installs()) != 1 {
		t.Fatalf("the Range was made before its role was there: %v", calls)
	}
	a.waitState(admin, a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64), "deploying")
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("a Trainee launches a design in review: %d %v", r.status, r.body)
	}
}

// Guildhall's grader role ships with the binary: a fresh install launches a Course with Checks with no manual install,
// as Guildhall installs this version of its grader at the first Range Unit deploy that needs it, and only then.
func TestAFreshInstallLaunchesACourseWithChecks(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	if got := a.graderInstalls(); len(got) != 0 {
		t.Fatalf("grader installed before any Range Unit: %d", len(got))
	}
	a.waitState(trainee, a.launchUnit(trainee, "flags", "one").body["id"].(float64), "deploying")
	if got := a.graderInstalls(); len(got) != 1 {
		t.Fatalf("grader installs after the first Range Unit: %d", len(got))
	}
	_, deps := a.dependencies(admin)
	if g := deps["role guildhall_grader"]; g["status"] != "approved" || g["installed"] != true || g["installedAt"] == nil {
		t.Fatalf("the grader row: %v", g)
	}
	if l := a.logLines("audit"); !slices.ContainsFunc(l, func(m map[string]any) bool {
		return m["action"] == "ludus.install_role" && m["role"] == "guildhall_grader"
	}) {
		t.Fatal("no audit line for the grader install")
	}
	a.waitState(other, a.launchUnit(other, "flags", "one").body["id"].(float64), "deploying")
	if got := a.graderInstalls(); len(got) != 1 {
		t.Fatalf("grader installed again: %d", len(got))
	}
	if g := deps["role guildhall_grader"]; g["managed"] != true {
		t.Fatalf("the grader is not shown as managed by Guildhall: %v", g)
	}
	if r := a.install(admin, deps["role guildhall_grader"]["id"]); r.status != 409 || !strings.Contains(r.body["error"].(string), "Guildhall installs") {
		t.Fatalf("an Admin installs the grader: %d %v", r.status, r.body)
	}

	// Someone removes the grader from the server: the next launch that needs it puts it back, once, before its config.
	a.ludus.SetGlobalVersion("role", "guildhall_grader", "")
	third := a.addPerson("third@example.com", false, false)
	before := len(a.ludus.Calls())
	a.waitState(third, a.launchUnit(third, "flags", "one").body["id"].(float64), "deploying")
	if got := a.graderInstalls(); len(got) != 2 {
		t.Fatalf("grader installs after its removal: %d", len(got))
	}
	calls := changes(a.ludus.Calls()[before:])
	upload, config := slices.Index(calls, "PUT /ansible/role/fromtar"), slices.Index(calls, "PUT /range/config")
	if upload < 0 || config < 0 || upload > config {
		t.Fatalf("Ludus calls of the repairing launch: %v", calls)
	}
	repairs := slices.DeleteFunc(a.logLines("audit"), func(m map[string]any) bool {
		return m["action"] != "ludus.install_role" || m["role"] != "guildhall_grader"
	})
	if len(repairs) != 2 {
		t.Fatalf("grader install audit lines: %v", repairs)
	}
	fourth := a.addPerson("fourth@example.com", false, false)
	a.waitState(fourth, a.launchUnit(fourth, "flags", "one").body["id"].(float64), "deploying")
	if got := a.graderInstalls(); len(got) != 2 {
		t.Fatalf("grader installed again after the repair: %d", len(got))
	}
}

// Ludus runs a user's own roles before the global ones, so a launch that adds Guildhall's grader is refused while the
// person's own Ludus user holds a role of that name, though no Blueprint declares it.
func TestARangeUnitLaunchIsRefusedWhileThePersonHoldsTheirOwnGrader(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	kali := a.submitted(admin)["kali-desktop"]
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	id := a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(trainee, id, "deploying")
	var user string
	for _, r := range a.ludus.Ranges() {
		if r.RangeState == "DEPLOYING" { // the Admin's test deploy is done
			user = r.Owner
		}
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", trainee)
	a.waitGone(trainee, id)

	a.ludus.SetUserRoles(user, "guildhall_grader")
	if r := a.launchUnit(trainee, "flags", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "guildhall_grader") {
		t.Fatalf("a Range Unit launch with her own grader role: %d %v", r.status, r.body)
	}
	// A launch from the Ranges page adds no grader, so her copy is not in its way.
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": kali["id"]})["id"].(float64), "deploying")
}

// warnings reads a Blueprint version's review warnings as one string.
func (a *app) warnings(cookie, slug string) string {
	a.t.Helper()
	_, bs := a.blueprints(cookie)
	return strings.Join(toStrings(bs[slug]["warnings"]), " ")
}

// Ludus keeps one copy of each role and collection, which anyone with an admin key can change. Where Ludus reports a
// version Guildhall compares it with the one it installed and warns the Admins and the review, rather than claiming the
// approved environment is frozen; where Ludus reports none, it says it cannot tell.
func TestDriftFromWhatWasApprovedIsShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	// A folder role whose meta/version.yml gives Ludus a version to report: never comparable with its content digest.
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "ansible", "roles", "guildhall_xrdp", "meta", "version.yml"), []byte("version: 1.2.3\n"), 0o644))
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	if r := a.submit(admin, "colls"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	bs := a.submitted(admin)
	for _, slug := range []string{"colls", "kali-desktop"} {
		if r := a.approveBlueprint(admin, bs[slug]["id"], "E"); r.status != 200 {
			t.Fatalf("approve %s: %d %v", slug, r.status, r.body)
		}
	}
	a.installAll(admin)
	_, deps := a.dependencies(admin)
	if c := deps["collection community.general"]; c["drift"] != "" || c["ludusVersion"] != "9.0.0" {
		t.Fatalf("as installed: %v", c)
	}
	if x := deps["role guildhall_xrdp"]; x["drift"] != "unknown" || x["ludusVersion"] != "1.2.3" {
		t.Fatalf("a folder role, whose version cannot be compared with its digest: %v", x)
	}
	// Ludus 2.3.11 answers a role with no version as JSON null, the string "null", or "(unknown version)".
	for _, v := range []string{"null", fakeludus.JSONNull, "(unknown version)"} {
		a.ludus.SetGlobalVersion("collection", "community.general", v)
		if _, deps := a.dependencies(admin); deps["collection community.general"]["drift"] != "unknown" || deps["collection community.general"]["ludusVersion"] != "" {
			t.Fatalf("Ludus reporting %q: %v", v, deps["collection community.general"])
		}
	}
	a.ludus.SetGlobalVersion("collection", "community.general", "9.0.0")
	if w := a.warnings(admin, "colls"); strings.Contains(w, "community.general") {
		t.Fatalf("warnings before any drift: %s", w)
	}

	// Someone upgrades the collection on the server and removes the role.
	a.ludus.SetGlobalVersion("collection", "community.general", "10.1.0")
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	_, deps = a.dependencies(admin)
	if c := deps["collection community.general"]; c["drift"] != "differs" || c["ludusVersion"] != "10.1.0" {
		t.Fatalf("after an upgrade outside Guildhall: %v", c)
	}
	if x := deps["role guildhall_xrdp"]; x["drift"] != "missing" {
		t.Fatalf("after a removal outside Guildhall: %v", x)
	}
	if w := a.warnings(admin, "colls"); !strings.Contains(w, "community.general") || !strings.Contains(w, "10.1.0") || !strings.Contains(w, "9.0.0") {
		t.Fatalf("colls warnings: %s", w)
	}
	if w := a.warnings(admin, "kali-desktop"); !strings.Contains(w, "guildhall_xrdp") || !strings.Contains(w, "no longer") {
		t.Fatalf("kali-desktop warnings: %s", w)
	}

	// Installing the approved version again puts it back.
	if r := a.install(admin, deps["collection community.general"]["id"]); r.status != 204 {
		t.Fatalf("install again: %d %v", r.status, r.body)
	}
	if _, deps = a.dependencies(admin); deps["collection community.general"]["drift"] != "" {
		t.Fatalf("after installing again: %v", deps["collection community.general"])
	}
}

// The instructions list as approved on this server only what Ludus holds: a role approved and not installed yet is not
// there for an author's Range.
func TestTheInstructionsListOnlyInstalledDependencies(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	if r := a.codeOnly(admin, a.releaseOf("blueprint_id", bs["kali-desktop"]["id"])); r.status != 204 {
		t.Fatalf("approve the code: %d %v", r.status, r.body)
	}
	roles := func() string {
		_, after, _ := strings.Cut(a.instructions(admin), "## Approved on this server")
		_, after, _ = strings.Cut(after, "Roles:\n")
		before, _, _ := strings.Cut(after, "Collections:")
		return before
	}
	if got := roles(); strings.Contains(got, "guildhall_xrdp") {
		t.Fatalf("an approved role not installed is listed: %q", got)
	}
	a.installAll(admin)
	if got := roles(); !strings.Contains(got, "guildhall_xrdp") {
		t.Fatalf("the installed role is not listed: %q", got)
	}
}
