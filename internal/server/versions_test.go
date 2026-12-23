package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// auditOf returns the audit lines of one action, in order.
func (a *app) auditOf(action string) []map[string]any {
	var out []map[string]any
	for _, l := range a.logLines("audit") {
		if l["action"] == action {
			out = append(out, l)
		}
	}
	return out
}

// usedByLabels is a Dependency's usedBy as "<name> v<version>" labels.
func usedByLabels(v any) []string {
	var out []string
	for _, u := range v.([]any) {
		u := u.(map[string]any)
		out = append(out, fmt.Sprintf("%v v%v", u["name"], u["version"]))
	}
	return out
}

// statuses is the status of each version, oldest first.
func statuses(vs []map[string]any) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v["status"].(string))
	}
	return out
}

// A newer Submit of a Course replaces every older Candidate of it, which is kept; the Approved version stays.
func TestANewerCourseSubmitReplacesTheOlderCandidates(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	v1 := a.submitCourse(admin, "good").body["courseId"]
	retitle := func(title string) {
		f := goodCourse()
		f["course.yml"] = strings.Replace(f["course.yml"], "title: Good", "title: "+title, 1)
		a.writeCourse("good", f)
	}
	retitle("Better")
	v2 := a.submitCourse(admin, "good").body["courseId"]
	cs := a.courseVersions(admin, "good")
	if got := statuses(cs); !slices.Equal(got, []string{"replaced", "candidate"}) {
		t.Fatalf("after the second Submit: %v", got)
	}
	if at, _ := cs[0]["submittedAt"].(string); at == "" {
		t.Fatalf("submitted at: %v", cs[0])
	}
	// Each release's own line names it: number 1 both, as neither went live yet.
	l := a.auditOf("forge.release")
	if n := len(l); n < 2 || l[n-2]["release"] != float64(a.releaseOf("course_id", v1)) || l[n-1]["release"] != float64(a.releaseOf("course_id", v2)) ||
		l[n-2]["project"] != l[n-1]["project"] || l[n-1]["number"] != 1.0 || l[n-1]["actor"] != adminEmail {
		t.Fatalf("audit: %v", l)
	}
	if r := a.approveCourse(admin, v1); r.status != 409 || !strings.Contains(r.body["error"].(string), "is replaced") {
		t.Fatalf("approve a replaced version: %d %v", r.status, r.body)
	}
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	retitle("Best")
	a.submitCourse(admin, "good")
	retitle("Bestest")
	a.submitCourse(admin, "good")
	if got := statuses(a.courseVersions(admin, "good")); !slices.Equal(got, []string{"replaced", "approved", "replaced", "candidate"}) {
		t.Fatalf("after two more Submits: %v", got)
	}
}

// bumpBlueprint sets the version of the folder Blueprint written by writeBlueprint, and its description, then submits it.
func (a *app) bumpBlueprint(cookie, id, version, description string) any {
	a.t.Helper()
	p := filepath.Join(a.content, "blueprints", id, "blueprint.yml")
	if err := os.WriteFile(p, []byte("id: "+id+"\nname: "+id+"\nversion: "+version+"\nconfig: range-config.yml\ndescription: "+description+"\n"), 0o644); err != nil {
		a.t.Fatal(err)
	}
	r := a.submit(cookie, id)
	if r.status != 200 || r.body["state"] != "review" {
		a.t.Fatalf("submit %s %s: %d %v", id, version, r.status, r.body)
	}
	return r.body["blueprintId"]
}

// A newer Submit of a Blueprint replaces every older Candidate of it, which is kept, not deleted; the Approved
// version beside it stays.
func TestANewerBlueprintSubmitReplacesTheOlderCandidates(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeBlueprint("lab", "debian-13-x64-server-template")
	first := a.submit(admin, "lab").body["blueprintId"]
	a.editContent(map[string]func(string) string{"blueprints/lab/blueprint.yml": func(s string) string { return strings.Replace(s, "1.0.0", "1.0.1", 1) }})
	second := a.submit(admin, "lab").body["blueprintId"]
	vs := a.blueprintVersions(admin, "lab")
	if got := statuses(vs); !slices.Equal(got, []string{"replaced", "candidate"}) {
		t.Fatalf("after the second Submit: %v", got)
	}
	// Each version says when it was submitted, for the history in its entry.
	if at, _ := vs[0]["submittedAt"].(string); at == "" || at > vs[1]["submittedAt"].(string) {
		t.Fatalf("submitted at: %v %v", vs[0]["submittedAt"], vs[1]["submittedAt"])
	}
	l := a.auditOf("forge.release")
	if len(l) != 2 || l[0]["release"] != float64(a.releaseOf("blueprint_id", first)) || l[1]["release"] != float64(a.releaseOf("blueprint_id", second)) ||
		l[0]["project"] != l[1]["project"] || l[1]["actor"] != adminEmail {
		t.Fatalf("audit: %v", l)
	}
	// A replaced version is no Candidate: it cannot be approved or test deployed.
	if r := a.approveBlueprint(admin, first, "E"); r.status != 409 || !strings.Contains(r.body["error"].(string), "is replaced") {
		t.Fatalf("approve a replaced version: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": first}, "Cookie", admin); r.status == 202 {
		t.Fatalf("test deploy a replaced version: %d %v", r.status, r.body)
	}

	// A replaced version is not counted as using its Dependencies.
	if _, ds := a.dependencies(admin); slices.Contains(usedByLabels(ds["template debian-13-x64-server-template"]["usedBy"]), "lab v1.0.0") {
		t.Fatalf("used by: %v", ds["template debian-13-x64-server-template"]["usedBy"])
	}

	// Approved, then a newer Candidate beside it: the Approved version stays.
	if r := a.approveBlueprint(admin, second, "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.editContent(map[string]func(string) string{"blueprints/lab/blueprint.yml": func(s string) string { return strings.Replace(s, "1.0.1", "1.0.2", 1) }})
	a.submit(admin, "lab")
	a.editContent(map[string]func(string) string{"blueprints/lab/blueprint.yml": func(s string) string { return strings.Replace(s, "1.0.2", "1.0.3", 1) }})
	a.submit(admin, "lab")
	if got := statuses(a.blueprintVersions(admin, "lab")); !slices.Equal(got, []string{"replaced", "approved", "replaced", "candidate"}) {
		t.Fatalf("after two more Submits: %v", got)
	}
}
