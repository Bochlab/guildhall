package server_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// writeLab writes the folder Blueprint lab with this name, version and description.
func (a *app) writeLab(slug, name, version, description string) {
	a.t.Helper()
	a.writeBlueprint(slug, "debian-13-x64-server-template")
	p := filepath.Join(a.content, "blueprints", slug, "blueprint.yml")
	if err := os.WriteFile(p, []byte("id: "+slug+"\nname: "+name+"\nversion: "+version+"\nconfig: range-config.yml\ndescription: "+description+"\n"), 0o644); err != nil {
		a.t.Fatal(err)
	}
}

// Going back to the content of a replaced version makes a fresh Candidate, which
// replaces the newer one; the replaced original is kept as it was. Submitting it again records nothing.
func TestRevertingToAReplacedVersionMakesAFreshCandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeLab("lab", "lab", "1.0.0", "A.")
	first := a.submit(admin, "lab").body["blueprintId"]
	a.writeLab("lab", "lab", "1.0.1", "B.")
	second := a.submit(admin, "lab").body["blueprintId"]
	a.writeLab("lab", "lab", "1.0.0", "A.")
	r := a.submit(admin, "lab")
	third := r.body["blueprintId"]
	if r.status != 200 || r.body["state"] != "review" || third == first || third == second {
		t.Fatalf("submit A again: %d %v", r.status, r.body)
	}
	if got := statuses(a.blueprintVersions(admin, "lab")); !slices.Equal(got, []string{"replaced", "replaced", "candidate"}) {
		t.Fatalf("after going back: %v", got)
	}
	if r := a.submit(admin, "lab"); r.status != 200 || r.body["blueprintId"] != third {
		t.Fatalf("submit A once more: %d %v", r.status, r.body)
	}
	if got := statuses(a.blueprintVersions(admin, "lab")); !slices.Equal(got, []string{"replaced", "replaced", "candidate"}) {
		t.Fatalf("after submitting it once more: %v", got)
	}
}

// A retired version of a Blueprint is never taken for the active Approved one, however late it was approved:
// one version is launchable and offered.
func TestTheActiveApprovedVersionIsUsedWhateverWasApprovedLast(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeLab("lab", "Lab A", "1.0.0", "A.")
	first := a.submit(admin, "lab").body["blueprintId"]
	a.approveBlueprint(admin, first, "E")
	a.writeLab("lab", "Lab B", "1.0.1", "B.")
	if r := a.approveBlueprint(admin, a.submit(admin, "lab").body["blueprintId"], "C"); r.status != 200 {
		t.Fatalf("approve B: %d %v", r.status, r.body)
	}
	asg := a.assign(admin, map[string]any{"kind": "blueprint", "slug": "lab", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	if asg.status != 201 {
		t.Fatalf("assign: %d %v", asg.status, asg.body)
	}
	a.sql("UPDATE blueprints SET approved_at = $2 WHERE id = $1", first, db.At(time.Now().Add(time.Minute)))
	if got := statuses(a.blueprintVersions(admin, "lab")); !slices.Equal(got, []string{"replaced", "approved"}) {
		t.Fatalf("the versions: %v", got)
	}
	if _, pg := a.bySlug(admin, "/api/designs"); pg["lab"]["version"] != "1.0.1" { // bySlug fails on two of one slug
		t.Fatalf("the Ranges page: %v", pg["lab"])
	}
	// The Assignment shows the active Approved version, B, by the same rule.
	if got := a.home(trainee)["assigned"].([]any); len(got) != 1 || got[0].(map[string]any)["slug"] != "lab" {
		t.Fatalf("the Trainee's Home: %v", got)
	}
	if x := a.assignments(admin)[asg.body["id"].(float64)]; x["title"] != "Lab B" || x["units"].([]any)[0].(map[string]any)["rank"] != "C" {
		t.Fatalf("the Assignment for staff: %v %v", x["title"], x["units"])
	}
	// A release of the older content goes live over B, the live one.
	a.writeLab("lab", "Lab A", "1.0.0", "A.")
	if r := a.approve(admin, a.submit(admin, "lab").body["id"], "E"); r.status != 200 {
		t.Fatalf("approve A again: %d %v", r.status, r.body)
	}
	if got := statuses(a.blueprintVersions(admin, "lab")); !slices.Equal(got, []string{"replaced", "replaced", "approved"}) {
		t.Fatalf("the versions after going back: %v", got)
	}
}

// A test deploy of a Candidate a newer Submit replaced while the launch was being checked is refused, and
// leaves no Range behind.
func TestATestDeployOfACandidateReplacedMeanwhileLeavesNoRange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	first := a.launch(admin, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64) // makes the person's Ludus user
	a.waitState(admin, first, "deploying")
	before := len(a.ranges(admin))
	kali := a.releaseOf("blueprint_id", bs["kali-desktop"]["id"])
	a.must(200, a.step(admin, kali, "code", map[string]any{"digest": a.release(admin, kali)["digest"]}))
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/ansible")
	done := make(chan resp, 1)
	go func() {
		done <- a.do("POST", fmt.Sprintf("/api/forge/releases/%d/test", kali), map[string]any{"unit": ""}, "Cookie", admin)
	}()
	<-reached
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": func(s string) string { return s + "\n# newer\n" }})
	if r := a.submit(admin, "kali-desktop"); r.body["state"] != "review" {
		t.Fatalf("submit a newer version: %d %v", r.status, r.body)
	}
	release()
	if r := <-done; r.status != 409 || !strings.Contains(r.body["error"].(string), "replaced") {
		t.Fatalf("the launch: %d %v", r.status, r.body)
	}
	if n := len(a.ranges(admin)); n != before {
		t.Fatalf("Ranges after the refused launch: %d, before %d", n, before)
	}
}

// A Submit of a newer version and the Approval of the Candidate it replaces, at the same time, end in
// a success or a clean conflict each, never a deadlock.
func TestSubmitAndApprovalAtOnceEndCleanly(t *testing.T) {
	t.Parallel()
	for i := range 4 {
		a := newApp(t)
		admin := a.adminCookie()
		a.editContent(map[string]func(string) string{"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + fmt.Sprintf("\n# %d\n", i) }})
		kali := a.submitted(admin)["kali-desktop"]
		a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": func(s string) string { return s + "\n# newer\n" }})
		var wg sync.WaitGroup
		var approve, submit resp
		wg.Add(2)
		go func() { defer wg.Done(); approve = a.approveBlueprint(admin, kali["id"], "E") }()
		go func() { defer wg.Done(); submit = a.submit(admin, "kali-desktop") }()
		wg.Wait()
		// A release approved and not live yet is finished first: the newer one is told so, and goes once it is live.
		if submit.status == 409 && strings.Contains(errText(submit), "is approved and not live yet") {
			submit = a.submit(admin, "kali-desktop")
		}
		if (approve.status != 200 && approve.status != 409) || submit.status != 200 {
			t.Fatalf("run %d: approve %d %v, submit %d %v", i, approve.status, approve.body["error"], submit.status, submit.body["error"])
		}
	}
}

// Each revision of a Dependency opens read-only, with its files as stored and who brought it when.
func TestEachDependencyRevisionOpensWithItsFilesAndProvenance(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.submitted(admin)
	a.newXrdpVersionElsewhere(admin, "Two")
	rows := a.dependencyRows(admin, "role", "guildhall_xrdp")
	if len(rows) != 2 {
		t.Fatalf("revisions: %v", rows)
	}
	for i, d := range rows {
		if d["submittedBy"] != adminEmail || d["submittedAt"] == nil {
			t.Fatalf("revision %d provenance: %v", i, d)
		}
		r := a.do("GET", fmt.Sprintf("/api/dependencies/%v/files", d["id"]), nil, "Cookie", admin)
		var tasks string
		for _, f := range r.body["files"].([]any) {
			if f := f.(map[string]any); f["path"] == "tasks/main.yml" {
				tasks = f["text"].(string)
			}
		}
		if r.status != 200 || tasks == "" || strings.Contains(tasks, "- name: Two") != (i == 1) {
			t.Fatalf("revision %d files: %d %q", i, r.status, tasks)
		}
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	if r := a.do("GET", fmt.Sprintf("/api/dependencies/%v/files", rows[0]["id"]), nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee reads the files: %d", r.status)
	}
}

// Used by names each Blueprint by its slug, so a renamed Blueprint stays one and two of one name stay two.
func TestUsedByNamesBlueprintsBySlug(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeLab("lab", "Lab one", "1.0.0", "A.")
	a.approveBlueprint(admin, a.submit(admin, "lab").body["blueprintId"], "E")
	a.writeLab("lab", "Lab two", "1.0.0", "Renamed.")
	a.submit(admin, "lab")
	a.writeLab("other", "Lab two", "1.0.0", "Same name.")
	a.submit(admin, "other")
	_, ds := a.dependencies(admin)
	var got []string
	for _, u := range ds["template debian-13-x64-server-template"]["usedBy"].([]any) {
		u := u.(map[string]any)
		got = append(got, fmt.Sprintf("%v %v %v %v", u["slug"], u["name"], u["version"], u["status"]))
	}
	slices.Sort(got)
	want := []string{"lab Lab one 1.0.0 approved", "lab Lab two 1.0.0 candidate", "other Lab two 1.0.0 candidate"}
	if !slices.Equal(got, want) {
		t.Fatalf("used by: %q", got)
	}
}

// A settings write through a version kept as history is refused, and changes nothing on
// the live Blueprint or Course.
func TestSettingsThroughAVersionKeptAsHistoryAreRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeLab("lab", "lab", "1.0.0", "A.")
	old := a.submit(admin, "lab").body["blueprintId"]
	a.writeLab("lab", "lab", "1.0.1", "B.")
	live := a.submit(admin, "lab").body["blueprintId"]
	if r := a.do("POST", fmt.Sprintf("/api/blueprints/%v/visibility", old), map[string]any{"public": false}, "Cookie", admin); r.status != 409 {
		t.Fatalf("visibility through a replaced version: %d %v", r.status, r.body)
	}
	if a.blueprintByID(admin, live)["public"] != true {
		t.Fatalf("the live version changed: %v", a.blueprintByID(admin, live)["public"])
	}
	if r := a.do("POST", fmt.Sprintf("/api/blueprints/%v/visibility", live), map[string]any{"public": false}, "Cookie", admin); r.status != 204 {
		t.Fatalf("visibility through the live version: %d %v", r.status, r.body)
	}

	ctf := func(title string) map[string]string {
		return map[string]string{
			"course.yml": "title: " + title + "\ndescription: A CTF.\nstyle: ctf\nunits:\n  - key: flag\n    title: Capture it\n    blueprint: kali-desktop\n    instructions: flag.md\n    checks:\n      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall}\n",
			"flag.md":    "Find the flag.\n",
		}
	}
	a.writeCourse("ctf", ctf("One"))
	v1 := a.submitCourse(admin, "ctf").body["courseId"]
	a.approveCourse(admin, v1)
	a.writeCourse("ctf", ctf("Two"))
	v2 := a.submitCourse(admin, "ctf").body["courseId"]
	a.approveCourse(admin, v2) // v1 is retired
	for _, path := range []string{"visibility", "scoreboard"} {
		body := map[string]any{"public": true, "on": true}
		if r := a.do("POST", fmt.Sprintf("/api/courses/%v/%s", v1, path), body, "Cookie", admin); r.status != 409 {
			t.Fatalf("%s through a retired version: %d %v", path, r.status, r.body)
		}
	}
	if c := a.courseVersions(admin, "ctf")[1]; c["public"] != false || c["scoreboard"] != false {
		t.Fatalf("the live Course changed: %v %v", c["public"], c["scoreboard"])
	}
}

// With two approvals at the same time, Learn picks the active Approved version as Home
// does, by the one rule (latestApproved).
func TestLearnAndHomeAgreeOnACourseWithTiedApprovals(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	v1 := a.submitCourse(admin, "good").body["courseId"]
	a.approveCourse(admin, v1)
	f := goodCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: Good", "title: Better", 1)
	a.writeCourse("good", f)
	v2 := a.submitCourse(admin, "good").body["courseId"]
	a.approveCourse(admin, v2) // v1 is retired
	if _, err := a.pool.ExecContext(context.Background(), "UPDATE courses SET approved_at = (SELECT approved_at FROM courses WHERE id = $2) WHERE id = $1", v1, v2); err != nil {
		t.Fatal(err)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "good", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	home := a.home(trainee)["assigned"].([]any)
	if len(home) != 1 || home[0].(map[string]any)["title"] != "Better" {
		t.Fatalf("Home: %v", home)
	}
	_, learn := a.list(trainee, "/api/learn/courses")
	if len(learn) != 1 || learn[0]["title"] != "Better" || learn[0]["id"] != v2 {
		t.Fatalf("Learn: %v", learn)
	}
}
