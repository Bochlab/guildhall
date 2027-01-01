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

// Two seeded flags written to one file on one VM would leave only the last one written, so
// Submit refuses them, whatever the spelling, and on Windows whatever the case.
func TestCourseSubmitRefusesTwoSeededFlagsAtOnePath(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop", "ad-basic")
	course := func(blueprint, vm, first, second string) map[string]string {
		return map[string]string{"one.md": "x", "course.yml": "title: S\nunits:\n  - key: one\n    title: One\n    blueprint: " + blueprint + "\n    instructions: one.md\n    checks:\n" +
			"      - {key: z, kind: seeded_flag, description: d, points: 1, vm: \"{{ range_id }}-" + vm + "\", path: '" + first + "'}\n" +
			"      - {key: a, kind: seeded_flag, description: d, points: 9, required: true, vm: \"{{ range_id }}-" + vm + "\", path: '" + second + "'}\n"}
	}
	for name, files := range map[string]map[string]string{
		"the same path":         course("kali-desktop", "desktop", "/root/flag.txt", "/root/flag.txt"),
		"another spelling":      course("kali-desktop", "desktop", "/root/flag.txt", "/root/./x/../flag.txt"),
		"Windows, another case": course("ad-basic", "dc", "C:\\Users\\Public\\flag.txt", "c:\\USERS\\public\\\\Flag.txt"),
	} {
		a.writeCourse("dup", files)
		r := a.submitCourse(admin, "dup")
		if msg, _ := r.body["error"].(string); r.status != 422 || !strings.Contains(msg, "writes its flag to the same file as") {
			t.Errorf("%s: %d %v", name, r.status, r.body)
		}
	}
	// Linux paths differ by case.
	a.writeCourse("dup", course("kali-desktop", "desktop", "/root/flag.txt", "/root/FLAG.txt"))
	if r := a.submitCourse(admin, "dup"); r.status != 200 {
		t.Errorf("Linux paths in another case: %d %v", r.status, r.body)
	}
}

// A copy on Ludus under the name of an uncertain folder template may be anyone's. Install
// refuses to take it as that version unless an Admin confirms it is, and never deletes it on the strength of the
// uncertain record, also when installing another version.
func TestAnUncertainFolderTemplateNeverAdoptsOrDeletesACopyUnconfirmed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return "v2\n" }})
	a.submit(admin, "boxed")
	v2 := a.dependencyRows(admin, "template", "box-x64-template")[1]
	a.ludus.RemoveTemplate("box-x64-template")
	a.ludus.AddTemplate("box-x64-template") // someone else's, put there after a kill during an install
	a.sql("UPDATE dependencies SET installed_at = NULL, installed_unsure = true WHERE id = $1", v1["id"])
	a.approveDependency(admin, v2["id"])

	installs, before := len(a.ludus.Installs()), len(a.ludus.Calls())
	for name, id := range map[string]any{"v1": v1["id"], "v2": v2["id"]} {
		r := a.install(admin, id)
		if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "cannot tell which version") && !strings.Contains(msg, "not one that Guildhall installed") {
			t.Fatalf("install %s with a copy of unknown version: %d %v", name, r.status, r.body)
		}
	}
	if r := a.install(admin, v1["id"]); !strings.Contains(r.body["error"].(string), "cannot tell which version") {
		t.Fatalf("install v1: %v", r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 || len(a.ludus.Installs()) != installs {
		t.Fatalf("Ludus was changed: %v", got)
	}
	// The refusal says it is the ambiguity an Admin can settle.
	if r := a.install(admin, v1["id"]); r.body["code"] != "ambiguous_template" {
		t.Fatalf("the refusal: %v", r.body)
	}
	// An Admin who knows the copy is v1 says so: Guildhall records it and writes nothing to Ludus.
	adopt := func(id any) resp { return a.adopt(admin, id) }
	if r := adopt(v1["id"]); r.status != 204 {
		t.Fatalf("adopt: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 || len(a.ludus.Installs()) != installs {
		t.Fatalf("adopting wrote to Ludus: %v", got)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v1["id"]}) {
		t.Fatalf("installed after adopting: %v", got)
	}
	// Replayed once v1 is no longer uncertain, and v2 installed over it, adopting changes nothing.
	if r := a.install(admin, v2["id"]); r.status != 204 {
		t.Fatalf("install v2: %d %v", r.status, r.body)
	}
	before = len(a.ludus.Calls())
	if r := adopt(v1["id"]); r.status != 409 {
		t.Fatalf("a replayed adopt: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("a replayed adopt wrote to Ludus: %v", got)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); !slices.Equal(got, []any{v2["id"]}) {
		t.Fatalf("installed after the replay: %v", got)
	}
}

// adopt sends the Admin page Roles and templates's second confirmation for Dependency id: what the Admin sees now, and adopt.
func (a *app) adopt(cookie string, id any) resp {
	a.t.Helper()
	var row map[string]any
	for _, d := range a.doList("GET", "/api/dependencies", cookie) {
		if d["id"] == id {
			row = d
		}
	}
	return a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", id),
		map[string]any{"replacing": row["replacing"], "affects": row["affects"], "affectsIds": row["affectsIds"], "adopt": true}, "Cookie", cookie)
}

// Adopting an uncertain folder template needs a copy on Ludus to adopt; with
// none it is refused and writes nothing, and a plain Install then restores the stored copy.
func TestAdoptingAnAbsentTemplateIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	v1 := a.boxedV1(admin)
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(string) string { return "v2\n" }})
	a.submit(admin, "boxed")
	a.ludus.RemoveTemplate("box-x64-template")
	a.sql("UPDATE dependencies SET installed_at = NULL, installed_unsure = true WHERE id = $1", v1["id"]) // as a kill during an install leaves it
	before := len(a.ludus.Calls())
	r := a.adopt(admin, v1["id"])
	if r.status != 409 {
		t.Fatalf("adopt with no copy: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); len(got) != 0 {
		t.Fatalf("adopt with no copy wrote to Ludus: %v", got)
	}
	if got := a.installedRows(admin, "template", "box-x64-template"); len(got) != 0 {
		t.Fatalf("installed: %v", got)
	}
}

// blueprintByID is the Blueprint version id as an approver sees it.
func (a *app) blueprintByID(cookie string, id any) map[string]any {
	a.t.Helper()
	r := a.doList("GET", "/api/blueprints", cookie)
	for _, b := range r {
		if b["id"] == id {
			return b
		}
	}
	a.t.Fatalf("no Range design %v", id)
	return nil
}

// doList GETs a JSON list.
func (a *app) doList(method, path, cookie string) []map[string]any {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var list []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	return list
}

// An Admin confirms an install for the published designs it affects as they saw them, so a
// design that goes live meanwhile makes it refuse. A design that goes live after such an install runs the newer copy, and
// says so: approving it never puts the older one back.
func TestApprovalAndInstallEachSeeWhatTheOtherChanged(t *testing.T) {
	t.Parallel()
	for _, order := range []string{"install first", "approve first"} {
		a := newApp(t)
		admin := a.adminCookie()
		kali := a.submitted(admin)["kali-desktop"]
		v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]
		a.approveDependency(admin, v1["id"])
		if r := a.install(admin, v1["id"]); r.status != 204 {
			t.Fatalf("%s: install v1: %d %v", order, r.status, r.body)
		}
		v2 := a.newXrdpVersionElsewhere(admin, "Two")
		install := func() resp {
			return a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]), map[string]any{"replacing": v2["replacing"], "affects": v2["affects"], "affectsIds": v2["affectsIds"]}, "Cookie", admin)
		}
		if order == "approve first" {
			if r := a.approveBlueprint(admin, kali["id"], "C"); r.status != 200 {
				t.Fatalf("%s: approve: %d %v", order, r.status, r.body)
			}
			if r := install(); r.status != 409 || !strings.Contains(r.body["error"].(string), "changed") {
				t.Fatalf("%s: install reviewed before the Approval: %d %v", order, r.status, r.body)
			}
			continue
		}
		if r := install(); r.status != 204 {
			t.Fatalf("%s: install v2: %d %v", order, r.status, r.body)
		}
		if w := fmt.Sprint(a.blueprintByID(admin, kali["id"])["warnings"]); !strings.Contains(w, "Its role guildhall_xrdp was replaced on the Ludus server") {
			t.Fatalf("%s: what the approver is told: %s", order, w)
		}
		installs := len(a.ludus.Installs())
		if r := a.approveBlueprint(admin, kali["id"], "C"); r.status != 200 {
			t.Fatalf("%s: approve: %d %v", order, r.status, r.body)
		}
		if got := a.installedRows(admin, "role", "guildhall_xrdp"); !slices.Equal(got, []any{v2["id"]}) || len(a.ludus.Installs()) != installs {
			t.Fatalf("%s: the approval put another version on Ludus: %v", order, got)
		}
	}
}

// A test run that waited in the Launch Queue is checked again when it leaves it. With a role it
// needs gone from Ludus meanwhile it fails with the reason, and nothing is created or deployed.
func TestAQueuedTestDeployIsCheckedForInstallsWhenItLeavesTheQueue(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	kali, ad := bs["kali-desktop"], bs["ad-basic"]
	a.codeOnly(admin, a.releaseOf("blueprint_id", kali["id"]))
	a.installAll(admin)
	if r := a.setSettings(admin, limitsOn(2, ad["ramGB"], 10)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	first := a.launch(admin, map[string]any{"blueprintId": ad["id"]})
	a.waitState(admin, first["id"].(float64), "deploying")
	test := a.launch(admin, map[string]any{"blueprintId": kali["id"]})
	if test["state"] != "queued" {
		t.Fatalf("the test deploy: %v", test)
	}
	a.ludus.SetGlobalVersion("role", "guildhall_xrdp", "")
	before := len(a.ludus.Calls())
	a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", first["id"]), nil, "Cookie", admin)
	a.waitGone(admin, first["id"].(float64))
	eventually(t, "the test deploy failed", func() bool {
		rg := a.ranges(admin)[test["id"].(float64)]
		msg, _ := rg["error"].(string)
		return rg["state"] == "failed" && strings.Contains(msg, "role guildhall_xrdp")
	})
	if td := a.blueprintByID(admin, kali["id"])["testDeploy"].(map[string]any); td["state"] != "failed" || !strings.Contains(td["error"].(string), "role guildhall_xrdp") {
		t.Fatalf("the test deploy: %v", td)
	}
	for _, c := range changes(a.ludus.Calls()[before:]) {
		if strings.HasPrefix(c, "POST /ranges/create") || strings.HasPrefix(c, "POST /range/deploy") || strings.HasPrefix(c, "PUT /range/config") {
			t.Fatalf("Ludus was asked to %s", c)
		}
	}
}

// A test deploy that ran another version of a pinned galaxy collection than the one approved
// does not verify it, even once Ludus holds the pinned version again; a test deploy that runs it does.
func TestATestDeployOfAnotherGalaxyVersionDoesNotVerifyThePinnedOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	if r := a.submit(admin, "colls"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	colls := a.submitted(admin)["colls"]
	coll := a.dependencyRows(admin, "collection", "community.general")[0]
	a.approveDependency(admin, coll["id"])
	if r := a.install(admin, coll["id"]); r.status != 204 {
		t.Fatalf("install: %d %v", r.status, r.body)
	}
	testWith := func(version string) {
		a.ludus.SetGlobalVersion("collection", "community.general", version)
		id := a.launch(admin, map[string]any{"blueprintId": colls["id"]})["id"].(float64)
		a.waitState(admin, id, "deploying")
		a.ludus.FinishDeploy(a.deployingRange(), "SUCCESS")
		a.waitState(admin, id, "deployed")
		a.ludus.SetGlobalVersion("collection", "community.general", "9.0.0") // put back outside Guildhall
	}
	unverified := func() string {
		for _, u := range a.blueprintByID(admin, colls["id"])["unverified"].([]any) {
			if u := u.(map[string]any); u["name"] == "community.general" {
				return u["reason"].(string)
			}
		}
		return ""
	}
	testWith("10.1.0")
	if why := unverified(); !strings.Contains(why, "10.1.0") {
		t.Fatalf("after a pass on 10.1.0: %q", why)
	}
	testWith("9.0.0")
	if why := unverified(); why != "" {
		t.Fatalf("after a pass on 9.0.0: %q", why)
	}
}

// A test deploy whose Range was replaced in Ludus under its ID ends failed, saying so, and
// the replacement is left alone; a newer test deploy of the same Candidate is not touched.
func TestATestDeployWhoseRangeWasReplacedFails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	kali := a.submitted(admin)["kali-desktop"]
	id := a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(admin, id, "deploying")
	lr := a.ludus.Ranges()[a.deployingRange()]
	before := a.replace(lr, lr.Owner)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS") // the other Range says SUCCESS
	a.leftAlone(admin, id, lr.RangeID, before)
	if td := a.blueprintByID(admin, kali["id"])["testDeploy"].(map[string]any); td["state"] != "failed" || !strings.Contains(td["error"].(string), "replaced") {
		t.Fatalf("the test deploy: %v", td)
	}

	// An older test deploy's Range replaced changes nothing of the newer one.
	old := a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(admin, old, "deploying")
	oldLR := a.ludus.Ranges()[a.deployingRange(lr.RangeID)]
	newer := a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(admin, newer, "deploying")
	before = a.replace(oldLR, oldLR.Owner)
	a.ludus.FinishDeploy(oldLR.RangeID, "SUCCESS")
	a.leftAlone(admin, old, oldLR.RangeID, before)
	if got := sliceOf(a.release(admin, a.releaseOf("blueprint_id", kali["id"]))["tests"]); got[0].(map[string]any)["state"] != "launching" {
		t.Fatalf("the newer test deploy: %v", got)
	}
}

// An Install reviewed before another version of an Approved Blueprint was approved
// under the same name and version is refused, though the labels it affects read the same.
func TestAnInstallReviewedBeforeAnApprovalUnderTheSameLabelIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin) // Kali desktop v1.0.1 on role version 1, installed
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": func(s string) string { return s + "\n# changed\n" }})
	changed := a.submit(admin, "kali-desktop").body["blueprintId"]
	v2 := a.newXrdpVersionElsewhere(admin, "Two")
	if got := toStrings(v2["affects"]); !slices.Equal(got, []string{"Kali desktop v1.0.1"}) {
		t.Fatalf("v2 affects: %v", got)
	}
	if r := a.approveBlueprint(admin, changed, "E"); r.status != 200 {
		t.Fatalf("approve the changed config: %d %v", r.status, r.body)
	}
	if now := a.dependencyRows(admin, "role", "guildhall_xrdp")[1]; !slices.Equal(toStrings(now["affects"]), toStrings(v2["affects"])) {
		t.Fatalf("the labels changed, so this is not the case under test: %v", now["affects"])
	}
	r := a.do("POST", fmt.Sprintf("/api/dependencies/%v/install", v2["id"]),
		map[string]any{"replacing": v2["replacing"], "affects": v2["affects"], "affectsIds": v2["affectsIds"]}, "Cookie", admin)
	if r.status != 409 || !strings.Contains(r.body["error"].(string), "changed") {
		t.Fatalf("install on the old review: %d %v", r.status, r.body)
	}
}

// When Ludus cannot say which versions it holds as a test deploy is sent, the test
// deploy proves no pinned version: they stay unverified.
func TestATestDeployWhoseVersionsCouldNotBeReadVerifiesNoPin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeBlueprint("colls", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "colls", "requirements.yml"), []byte("collections:\n  - name: community.general\n    version: 9.0.0\n"), 0o644))
	if r := a.submit(admin, "colls"); r.status != 200 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	colls := a.submitted(admin)["colls"]
	coll := a.dependencyRows(admin, "collection", "community.general")[0]
	a.approveDependency(admin, coll["id"])
	if r := a.install(admin, coll["id"]); r.status != 204 {
		t.Fatalf("install: %d %v", r.status, r.body)
	}
	a.ludus.SetGlobalVersion("collection", "community.general", "10.1.0")
	reached, release := a.ludus.HoldRequest("PUT", "/api/v2/range/config")
	id := a.launch(admin, map[string]any{"blueprintId": colls["id"]})["id"].(float64)
	<-reached
	a.ludus.FailOnce("GET", "/api/v2/ansible", "") // the read as the test deploy is sent, and only it
	release()
	a.waitState(admin, id, "deploying")
	a.ludus.FinishDeploy(a.deployingRange(), "SUCCESS")
	a.waitState(admin, id, "deployed")
	a.ludus.SetGlobalVersion("collection", "community.general", "9.0.0")
	for _, u := range a.blueprintByID(admin, colls["id"])["unverified"].([]any) {
		if u := u.(map[string]any); u["name"] == "community.general" {
			if !strings.Contains(u["reason"].(string), "could not") {
				t.Fatalf("reason: %v", u["reason"])
			}
			return
		}
	}
	t.Fatal("community.general is verified by a test deploy whose version is unknown")
}

// What a Blueprint's Dependencies run on Ludus is for staff review only: a Trainee's
// Ranges page and Course responses carry neither Dependencies nor what is installed.
func TestATraineeSeesNoDependencyDetail(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin) // with its installed role guildhall_xrdp
	a.publicCourse(admin, "flags", flagCourse())
	for _, path := range []string{"/api/designs", "/api/learn/courses", "/api/learn/courses/flags"} {
		req, _ := http.NewRequest("GET", a.url+path, nil)
		req.Header.Set("Cookie", trainee)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body any
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		if res.StatusCode != 200 || err != nil {
			t.Fatalf("%s: %d %v", path, res.StatusCode, err)
		}
		blueprints := 0
		var walk func(v any)
		walk = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if _, ok := v["slug"]; ok && v["vms"] != nil {
					blueprints++
				}
				for k, x := range v {
					if l, _ := x.([]any); k == "dependencies" && len(l) > 0 || k == "installed" || k == "installedAt" || x == "guildhall_xrdp" {
						t.Errorf("%s: a Trainee sees %s: %v", path, k, x)
					}
					walk(x)
				}
			case []any:
				for _, x := range v {
					walk(x)
				}
			}
		}
		walk(body)
		if path != "/api/learn/courses" && blueprints == 0 {
			t.Errorf("%s: no Range design in %v", path, body)
		}
	}
}
