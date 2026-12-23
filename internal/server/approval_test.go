package server_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// testDeploy launches a Blueprint version and lets Ludus report the deploy successful, as a test deploy does.
func (a *app) testDeploy(cookie string, blueprintID any) float64 {
	a.t.Helper()
	id := a.launch(cookie, map[string]any{"blueprintId": blueprintID})["id"].(float64)
	var lr string
	eventually(a.t, "a deploy to start", func() bool {
		for k, r := range a.ludus.Ranges() {
			if r.RangeState == "DEPLOYING" {
				lr = k
				return true
			}
		}
		return false
	})
	a.ludus.FinishDeploy(lr, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	return id
}

// Submit is the handoff: a Candidate needs a Rank, not a test deploy.
func TestACandidateWithoutATestDeployCanBeApprovedWithARank(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	ad := bs["ad-basic"]
	if slices.ContainsFunc(ad["blocks"].([]any), func(b any) bool { return strings.Contains(b.(string), "test deploy") }) {
		t.Fatalf("a missing test deploy blocks: %v", ad["blocks"])
	}
	for _, rank := range []string{"", "Z", "s+"} {
		if r := a.approveBlueprint(cookie, ad["id"], rank); r.status != 400 {
			t.Fatalf("rank %q: %d %v", rank, r.status, r.body)
		}
	}
	if r := a.approveBlueprint(cookie, ad["id"], "S+"); r.status != 200 {
		t.Fatalf("approve without a test deploy: %d %v", r.status, r.body)
	}
	_, bs = a.blueprints(cookie)
	if got := bs["ad-basic"]; got["status"] != "approved" || got["rank"] != "S+" {
		t.Fatalf("after approval: %v", got)
	}
	if r := a.approveBlueprint(cookie, ad["id"], "B"); r.status != 409 {
		t.Fatalf("approve twice: %d %v", r.status, r.body)
	}
	if got := a.auditActions(); !slices.Equal(got[len(got)-2:], []string{"forge.approve", "forge.approve_untested"}) {
		t.Fatalf("audit: %v", got)
	}
}

// testDeployOf reads a Blueprint version's test deploy as its review shows it.
func (a *app) testDeployOf(cookie, slug string) map[string]any {
	a.t.Helper()
	_, bs := a.blueprints(cookie)
	td, _ := bs[slug]["testDeploy"].(map[string]any)
	return td
}

// The review shows the latest test deploy of a Candidate, not the first one that passed.
func TestTheReviewShowsTheLatestTestDeploy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	ad := bs["ad-basic"]
	if td := a.testDeployOf(cookie, "ad-basic"); td["state"] != "none" || td["at"] != nil {
		t.Fatalf("before any test deploy: %v", td)
	}

	id := a.launch(cookie, map[string]any{"blueprintId": ad["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	if td := a.testDeployOf(cookie, "ad-basic"); td["state"] != "running" || td["at"] == nil {
		t.Fatalf("while deploying: %v", td)
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp1").RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	if td := a.testDeployOf(cookie, "ad-basic"); td["state"] != "passed" {
		t.Fatalf("after a passing deploy: %v", td)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
	a.waitGone(cookie, id)
	if td := a.testDeployOf(cookie, "ad-basic"); td["state"] != "passed" {
		t.Fatalf("destroying a passed test deploy forgot it: %v", td)
	}

	again := a.launch(cookie, map[string]any{"blueprintId": ad["id"]})["id"].(float64)
	a.waitState(cookie, again, "deploying")
	var lr string
	for k, r := range a.ludus.Ranges() {
		if r.RangeState == "DEPLOYING" {
			lr = k
		}
	}
	a.ludus.FinishDeploy(lr, "ERROR")
	a.waitState(cookie, again, "failed")
	if td := a.testDeployOf(cookie, "ad-basic"); td["state"] != "failed" || !strings.Contains(td["error"].(string), "ERROR") {
		t.Fatalf("a later failed test deploy: %v", td)
	}
	if td := a.testDeployOf(cookie, "kali-desktop"); td["state"] != "none" {
		t.Fatalf("another Range design's test deploy: %v", td)
	}
}

// unverified reads a Candidate's unverified Dependencies from its review as "kind name: reason".
func (a *app) unverified(cookie, slug string) []string {
	a.t.Helper()
	_, bs := a.blueprints(cookie)
	out := []string{}
	for _, u := range bs[slug]["unverified"].([]any) {
		u := u.(map[string]any)
		out = append(out, u["kind"].(string)+" "+u["name"].(string)+": "+u["reason"].(string))
	}
	slices.Sort(out)
	return out
}

// The review names the Dependencies no passing test deploy has used: not installed yet, or never tested with it.
func TestTheReviewNamesUnverifiedDependencies(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	kali := bs["kali-desktop"]
	// A built-in template is on the server since Submit; only a test deploy can verify it.
	want := []string{
		"role guildhall_xrdp: not installed on the Ludus server yet",
		"template debian-13-x64-server-template: no passing test deploy used it",
		"template kali-x64-desktop-template: no passing test deploy used it",
	}
	if got := a.unverified(cookie, "kali-desktop"); !slices.Equal(got, want) {
		t.Fatalf("before anything: %q", got)
	}
	for _, d := range kali["dependencies"].([]any) {
		if r := a.approveDependency(cookie, d.(map[string]any)["id"]); r.status != 204 {
			t.Fatalf("approve a Dependency: %d %v", r.status, r.body)
		}
	}
	// Approved is not installed.
	if got := a.unverified(cookie, "kali-desktop"); !slices.Contains(got, "role guildhall_xrdp: not installed on the Ludus server yet") {
		t.Fatalf("approved, not installed: %q", got)
	}
	a.installAll(cookie)
	want = []string{
		"role guildhall_xrdp: no passing test deploy used it",
		"template debian-13-x64-server-template: no passing test deploy used it",
		"template kali-x64-desktop-template: no passing test deploy used it",
	}
	if got := a.unverified(cookie, "kali-desktop"); !slices.Equal(got, want) {
		t.Fatalf("installed, not tested: %q", got)
	}
	a.testDeploy(cookie, kali["id"])
	if got := a.unverified(cookie, "kali-desktop"); len(got) != 0 {
		t.Fatalf("after a passing test deploy: %q", got)
	}
}

// A release's note, what its author tells the reviewer, is optional and kept with the release it was given for; it never
// reaches the Ranges page.
func TestTheAuthorsNoteAtSubmitShowsInTheReview(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	const note = "All VMs came up; xrdp answers on the Kali VM."
	kali := a.must(200, a.freeze(cookie, "blueprints/kali-desktop"))
	if r := a.step(cookie, kali["id"], "submit", map[string]any{"note": strings.Repeat("x", 4001)}); r.status != 400 {
		t.Fatalf("a note too long: %d %v", r.status, r.body)
	}
	if r := a.step(cookie, kali["id"], "submit", map[string]any{"note": note}); r.status != 200 || r.body["note"] != note {
		t.Fatalf("submit with a note: %d %v", r.status, r.body)
	}
	ad := a.must(200, a.freeze(cookie, "blueprints/ad-basic"))
	if r := a.step(cookie, ad["id"], "submit", map[string]any{}); r.status != 200 || r.body["note"] != "" {
		t.Fatalf("submit without a note: %d %v", r.status, r.body)
	}
	// The same content sent again is refused, its note too.
	if r := a.step(cookie, kali["id"], "submit", map[string]any{"note": "another"}); r.status != 409 {
		t.Fatalf("submit again: %d %v", r.status, r.body)
	}
	if r := a.release(cookie, kali["id"]); r["note"] != note {
		t.Fatalf("after another submit: %v", r["note"])
	}
	if r := a.approve(cookie, kali["id"], "E"); r.status != 200 || r.body["note"] != note {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	if status, body, _ := a.raw("GET", "/api/designs", trainee); status != 200 || !strings.Contains(body, "kali-desktop") || strings.Contains(body, note) {
		t.Fatalf("the Ranges page: %d %s", status, body)
	}
}

// A test deploy destroyed before it finished did not pass, and says so.
func TestATestDeployDestroyedWhileRunningDidNotPass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
	a.waitGone(cookie, id)
	if td := a.testDeployOf(cookie, "kali-desktop"); td["state"] != "failed" || !strings.Contains(td["error"].(string), "destroyed") {
		t.Fatalf("a test deploy destroyed while running: %v", td)
	}
}

// dependencies opens the Admin page Roles and templates's data and returns it by "kind name".
func (a *app) dependencies(cookie string) (int, map[string]map[string]any) {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+"/api/dependencies", nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var list []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	out := map[string]map[string]any{}
	for _, d := range list {
		out[d["kind"].(string)+" "+d["name"].(string)] = d
	}
	return res.StatusCode, out
}

// New roles, collections and templates run on the Ludus host with its keys in reach: only an Admin lets them in, by
// either step, and only an Admin sees or installs them. An Author approves a design that brings none.
func TestOnlyAdminsApproveNewCode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeBlueprint("plain", "debian-13-x64-server-template")
	bs := a.submitted(admin)
	author := a.author("author@example.com")
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	kali, plain := a.releaseOf("blueprint_id", bs["kali-desktop"]["id"]), a.releaseOf("blueprint_id", bs["plain"]["id"])
	digest := a.release(admin, kali)["digest"]

	for _, step := range []string{"approve", "code"} {
		r := a.step(author, kali, step, map[string]any{"digest": digest, "rank": "C", "reason": "tested before"})
		if r.status != 403 || !strings.Contains(errText(r), "guildhall_xrdp") || !strings.Contains(errText(r), "an Admin") {
			t.Fatalf("an Author's %s of new code: %d %v", step, r.status, r.body)
		}
		if e := find(t, a.auditEvents(admin, url.Values{"action": {"access.denied"}}), "access.denied", "author@example.com", "route:POST /api/forge/releases/{id}/review/{step}"); e["outcome"] != "denied" {
			t.Fatalf("the refusal's event: %v", e)
		}
		for who, cookie := range map[string]string{"an Instructor": instructor, "a Trainee": trainee} {
			if r := a.step(cookie, kali, step, map[string]any{"digest": digest, "rank": "C", "reason": "tested before"}); r.status != 403 {
				t.Fatalf("%s's %s: %d", who, step, r.status)
			}
		}
	}
	_, deps := a.dependencies(admin)
	xrdp := deps["role guildhall_xrdp"]
	for _, who := range []string{author, instructor, trainee} {
		if status, _ := a.dependencies(who); status != 403 {
			t.Fatalf("Dependencies page for a non-Admin: %d", status)
		}
		if r := a.install(who, xrdp["id"]); r.status != 403 {
			t.Fatalf("a non-Admin installs: %d", r.status)
		}
	}
	if xrdp["status"] != "candidate" || len(a.ludus.Installs()) != 0 {
		t.Fatalf("after the refusals: %v %+v", xrdp, a.ludus.Installs())
	}
	// Templates the server has already are no new code.
	if r := a.approve(author, plain, "C"); r.status != 200 {
		t.Fatalf("an Author approves a design with no new code: %d %v", r.status, r.body)
	}
	if r := a.approve(admin, kali, "C"); r.status != 200 || len(a.ludus.Installs()) != 1 {
		t.Fatalf("an Admin approves new code: %d %v", r.status, r.body)
	}
	// The same role again, in the design's next release, is not new.
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": func(s string) string { return s + "\n# newer\n" }})
	if r := a.approve(author, a.must(200, a.submit(author, "kali-desktop"))["id"], "C"); r.status != 200 {
		t.Fatalf("an Author approves code already let in: %d %v", r.status, r.body)
	}
}

// editContent changes files in the content folder: path to new content, or to nil to delete the file.
func (a *app) editContent(edits map[string]func(string) string) {
	a.t.Helper()
	for p, edit := range edits {
		f := filepath.Join(a.content, p)
		b, err := os.ReadFile(f)
		if err == nil && edit == nil {
			err = os.Remove(f)
		} else if err == nil {
			err = os.WriteFile(f, []byte(edit(string(b))), 0o644)
		}
		if err != nil {
			a.t.Fatal(err)
		}
	}
}

// blueprintVersions returns every Blueprint version with this slug, oldest first.
func (a *app) blueprintVersions(cookie, slug string) []map[string]any {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+"/api/blueprints", nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var list, out []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	for _, b := range list {
		if b["slug"] == slug {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(x, y map[string]any) int { return int(x["id"].(float64) - y["id"].(float64)) })
	return out
}

func TestANewerSeedMakesANewCandidateAndLeavesTheApprovedVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	a.testDeploy(cookie, bs["kali-desktop"]["id"])
	if r := a.approveBlueprint(cookie, bs["kali-desktop"]["id"], "D"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.installAll(cookie)

	// More work in the folder changes the xrdp role and kali-desktop's VM size.
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One more step\n  ansible.builtin.debug: {}\n" },
		"blueprints/kali-desktop/range-config.yml":    func(s string) string { return strings.Replace(s, "ram_gb: 4", "ram_gb: 6", 1) },
	})
	if r := a.submit(cookie, "kali-desktop"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("submit again: %d %v", r.status, r.body)
	}
	vs := a.blueprintVersions(cookie, "kali-desktop")
	if len(vs) != 2 {
		t.Fatalf("versions: %v", vs)
	}
	old, next := vs[0], vs[1]
	if old["id"] != bs["kali-desktop"]["id"] || old["status"] != "approved" || old["rank"] != "D" || old["rangeConfig"] != bs["kali-desktop"]["rangeConfig"] {
		t.Fatalf("the approved version changed: %v", old)
	}
	if next["status"] != "candidate" || next["version"] != "1.0.0" || next["rangeConfig"] == old["rangeConfig"] {
		t.Fatalf("new Candidate: %v", next)
	}
	warns := strings.Join(toStrings(next["warnings"]), " ")
	if !strings.Contains(warns, "role guildhall_xrdp") || !strings.Contains(warns, "Kali desktop v1.0.0") {
		t.Fatalf("warnings: %s", warns)
	}
	var newRole map[string]any
	for _, d := range next["dependencies"].([]any) {
		if d := d.(map[string]any); d["kind"] == "role" {
			newRole = d
		}
	}
	if newRole["status"] != "candidate" || !slices.Equal(toStrings(newRole["affects"]), []string{"Kali desktop v1.0.0"}) {
		t.Fatalf("the new role version: %v", newRole)
	}

	if r := a.approveBlueprint(cookie, next["id"], "D"); r.status != 200 {
		t.Fatalf("approve the new version: %d %v", r.status, r.body)
	}
	vs = a.blueprintVersions(cookie, "kali-desktop")
	if vs[0]["status"] != "replaced" || vs[1]["status"] != "approved" || vs[0]["rank"] != "D" {
		t.Fatalf("after approving the new version: %v %v", vs[0]["status"], vs[1]["status"])
	}
	if n := len(a.ludus.Installs()); n != 2 {
		t.Fatalf("approving the new version installed: %+v", a.ludus.Installs())
	}
	if got := a.auditActions(); !slices.Equal(got[len(got)-3:], []string{"catalog.install_dependency", "forge.approve", "forge.approve_untested"}) {
		t.Fatalf("audit: %v", got)
	}

	// Ludus now holds the new role version only. The old one is history: Install refuses it and Ludus is left as it
	// is.
	var oldRole map[string]any
	for _, d := range a.blueprintVersions(cookie, "kali-desktop")[0]["dependencies"].([]any) {
		if d := d.(map[string]any); d["kind"] == "role" {
			oldRole = d
		}
	}
	if oldRole["status"] != "replaced" || oldRole["id"] == newRole["id"] {
		t.Fatalf("the old role version: %v", oldRole)
	}
	installs := a.ludus.Installs()
	if !strings.Contains(installs[1].Files["tasks/main.yml"], "One more step") {
		t.Fatalf("the new role version installed: %v", installs[1].Files)
	}
	if r := a.install(cookie, oldRole["id"]); r.status != 409 || r.body["code"] != "historical_dependency" {
		t.Fatalf("reinstall the old role version: %d %v", r.status, r.body)
	}
	if got := a.ludus.Installs(); len(got) != 2 {
		t.Fatalf("installs after the refusal: %+v", got)
	}
}

// xrdpFiles is the starter content's guildhall_xrdp role, by path inside the role.
func xrdpFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	role := os.DirFS(filepath.Join("..", "..", "starter", "ansible", "roles", "guildhall_xrdp"))
	err := fs.WalkDir(role, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(role, p)
		out[p] = string(b)
		return err
	})
	if err != nil || len(out) < 3 {
		t.Fatalf("the starter role: %v %v", out, err)
	}
	return out
}

func TestApprovalBlocksALinuxWorkstationWithoutXrdpAndWarns(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.editContent(map[string]func(string) string{
		"blueprints/ad-basic/blueprint.yml": func(s string) string {
			return regexp.MustCompile(`(?m)^description:.*\n`).ReplaceAllString(s, "")
		},
		"blueprints/ad-basic/guildhall.yml": nil,
	})
	cookie := a.adminCookie()
	bs := a.submitted(cookie)

	kali := bs["kali-desktop"]
	a.testDeploy(cookie, kali["id"])
	// Check refuses to make such a release (TestCheckNamesTheFieldOfEveryUnitsFirstProblem); the approval holds one all the same.
	a.sql("UPDATE blueprints SET range_config = replace(range_config, $2, '') WHERE id = $1", kali["id"], "    roles:\n      - guildhall_xrdp\n")
	_, bs = a.blueprints(cookie)
	if blocks := toStrings(bs["kali-desktop"]["blocks"]); len(blocks) != 1 || !strings.Contains(blocks[0], "guildhall_xrdp") {
		t.Fatalf("kali-desktop blocks: %v", blocks)
	}
	if r := a.approveBlueprint(cookie, kali["id"], "E"); r.status != 409 || !strings.Contains(r.body["error"].(string), "guildhall_xrdp") {
		t.Fatalf("approve without xrdp: %d %v", r.status, r.body)
	}

	ad := bs["ad-basic"]
	if w := strings.Join(toStrings(ad["warnings"]), " "); !strings.Contains(w, "no Workstation") || !strings.Contains(w, "no description") {
		t.Fatalf("ad-basic warnings: %v", w)
	}
	a.testDeploy(cookie, ad["id"])
	if r := a.approveBlueprint(cookie, ad["id"], "A"); r.status != 200 {
		t.Fatalf("warnings do not block: %d %v", r.status, r.body)
	}
}

func TestRetireStopsLaunchesAndLeavesRunningRanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	bs := a.submitted(cookie)
	ad := bs["ad-basic"]
	path := fmt.Sprintf("/api/blueprints/%v/retire", ad["id"])
	if r := a.do("POST", path, nil, "Cookie", cookie); r.status != 409 {
		t.Fatalf("retire a Candidate: %d %v", r.status, r.body)
	}
	rg := a.testDeploy(cookie, ad["id"])
	a.approveBlueprint(cookie, ad["id"], "B")

	if r := a.do("POST", path, nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("Trainee retire: %d", r.status)
	}
	if r := a.do("POST", path, nil, "Cookie", cookie); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": ad["id"]}, "Cookie", cookie); r.status != 409 {
		t.Fatalf("launch a Retired Range design: %d %v", r.status, r.body)
	}
	if got := a.ranges(cookie)[rg]; got["state"] != "deployed" {
		t.Fatalf("the running Range: %v", got)
	}
	if r := a.do("POST", path, nil, "Cookie", cookie); r.status != 409 {
		t.Fatalf("retire twice: %d", r.status)
	}
	if r := a.do("POST", "/api/blueprints/999999/retire", nil, "Cookie", cookie); r.status != 404 {
		t.Fatalf("retire a missing Range design: %d", r.status)
	}
	if got := a.auditActions(); got[len(got)-1] != "catalog.retire_blueprint" {
		t.Fatalf("audit: %v", got)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}

func TestAFolderRoleNamedLikeARoleAlreadyOnTheServerWarnsFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	onServer := func(b map[string]any) any {
		for _, d := range b["dependencies"].([]any) {
			if d := d.(map[string]any); d["kind"] == "role" {
				return d["onServer"]
			}
		}
		return nil
	}
	// No role of that name on the server: no warning.
	kali := a.submitted(cookie)["kali-desktop"]
	if onServer(kali) != false || strings.Contains(strings.Join(toStrings(kali["warnings"]), " "), "already on the Ludus server") {
		t.Fatalf("before: %v %v", kali["dependencies"], kali["warnings"])
	}

	// Ludus cannot answer: the approver is told the check did not run.
	a.ludus.RedirectTo("https://127.0.0.1:1")
	_, bs := a.blueprints(cookie)
	a.ludus.RedirectTo("")
	if w := strings.Join(toStrings(bs["kali-desktop"]["warnings"]), " "); !strings.Contains(w, "could not ask Ludus whether the role guildhall_xrdp is already on the server") {
		t.Fatalf("while Ludus cannot answer: %v", w)
	}

	// Someone installed a role of the same name on the server outside Guildhall.
	a.ludus.AddGlobalRole("guildhall_xrdp")
	_, bs = a.blueprints(cookie)
	kali = bs["kali-desktop"]
	warns := strings.Join(toStrings(kali["warnings"]), " ")
	if onServer(kali) != true || !strings.Contains(warns, "Installing its role guildhall_xrdp on Ludus replaces the role of that name already on the Ludus server") || !strings.Contains(warns, "No Approved Range design here uses it") {
		t.Fatalf("after: %v %v", kali["dependencies"], warns)
	}
	asked := false
	for _, c := range a.ludus.Calls() {
		asked = asked || (c.Method == "GET" && c.Path == "/api/v2/ansible" && c.Query.Get("userID") == "")
	}
	if !asked {
		t.Fatal("the review never asked Ludus for its global roles")
	}
	if _, deps := a.dependencies(cookie); deps["role guildhall_xrdp"]["onServer"] != true {
		t.Fatalf("Dependencies page: %v", deps["role guildhall_xrdp"])
	}
	// The Ranges page never asks Ludus about roles.
	before := len(a.ludus.Calls())
	a.bySlug(cookie, "/api/designs")
	for _, c := range a.ludus.Calls()[before:] {
		if c.Path == "/api/v2/ansible" {
			t.Fatalf("the Ranges page asked Ludus for roles: %+v", c)
		}
	}

	// Once Guildhall installed it, a new version's warning lists the Approved Blueprints that use it instead.
	a.testDeploy(cookie, kali["id"])
	if r := a.approveBlueprint(cookie, kali["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.installAll(cookie)
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One more step\n  ansible.builtin.debug: {}\n" },
	})
	a.submit(cookie, "kali-desktop")
	next := a.blueprintVersions(cookie, "kali-desktop")[1]
	warns = strings.Join(toStrings(next["warnings"]), " ")
	if onServer(next) != true || strings.Contains(warns, "No Approved Range design here uses it") || !strings.Contains(warns, "Kali desktop v1.0.0") {
		t.Fatalf("the next version: %v", warns)
	}
}
