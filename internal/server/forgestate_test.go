package server_test

import (
	"fmt"
	"path"
	"strings"
	"testing"
)

// The Forge lists each project once with where it stands: its newest revision, the release open on it and the revision
// that holds, and the number that is live. A draft Check refuses still says all of it.
func TestTheForgeSaysWhereEachProjectStands(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	stands := func(project string) string {
		t.Helper()
		id, found := a.projectID(project), ""
		for _, x := range sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))["projects"]) {
			if p := x.(map[string]any); p["id"] == float64(id) {
				if found != "" {
					t.Fatalf("%s is listed twice", project)
				}
				found = fmt.Sprintf("revision %v, %v of revision %v, live %v", p["revision"], p["state"], p["releaseRevision"], p["live"])
			}
		}
		return found
	}
	for _, x := range []struct{ project, file, broken string }{
		{"blueprints/kali-desktop", "ansible/roles/guildhall_xrdp/tasks/main.yml", "blueprints/kali-desktop/range-config.yml"}, // only its role changes
		{"courses/linux-first-steps", "courses/linux-first-steps/intro.md", "courses/linux-first-steps/course.yml"},
	} {
		is := func(when, want string) {
			t.Helper()
			if got := stands(x.project); got != want {
				t.Fatalf("%s %s: %s, want %s", x.project, when, got, want)
			}
		}
		a.must(200, a.upload(admin, x.project))
		is("before a release", "revision 1,  of revision 0, live 0")
		first := a.must(200, a.inReview(admin, x.project))
		is("in review", "revision 1, review of revision 1, live 0")
		a.must(200, a.approve(admin, first["id"], "E"))
		is("published", "revision 1, published of revision 1, live 1")
		a.editContent(map[string]func(string) string{x.file: func(s string) string { return s + "\n# One more line.\n" }})
		a.must(200, a.upload(admin, x.project))
		is("after a change", "revision 2, published of revision 1, live 1")
		a.must(200, a.freeze(admin, x.project))
		is("with an open release", "revision 2, testing of revision 2, live 1")
		a.editContent(map[string]func(string) string{x.broken: func(s string) string { return s + "\n: not yaml [\n" }})
		if msg := a.problemOf(admin, x.project); !strings.Contains(msg, "yaml: line") || !strings.Contains(msg, path.Base(x.broken)) {
			t.Fatalf("Check of a broken %s: %q", x.project, msg)
		}
		is("broken", "revision 3, testing of revision 2, live 1")
	}
}
