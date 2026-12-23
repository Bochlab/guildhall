package server_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Bochlab/guildhall"
)

// olderGrader is the grader role as an earlier release shipped it.
func olderGrader(t *testing.T) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(guildhall.Role, "ansible/roles/guildhall_grader", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(guildhall.Role, p)
		out[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	out["ansible/roles/guildhall_grader/tasks/main.yml"].Data = append(out["ansible/roles/guildhall_grader/tasks/main.yml"].Data, "# an earlier release\n"...)
	return out
}

// graderInstalls returns the tasks/main.yml of each grader role install Ludus received, in order.
func (a *app) graderInstalls() []string {
	var out []string
	for _, in := range a.ludus.Installs() {
		if in.Name == "guildhall_grader" {
			out = append(out, in.Files["tasks/main.yml"])
		}
	}
	return out
}

// An upgrade installs the new grader role at the first Range Unit deploy, before Ludus
// is sent that Range's config, which Ludus checks against the installed roles; nothing is installed at start.
func TestAnUpgradeInstallsTheNewGraderAtTheFirstRangeUnitDeploy(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.graderFS = olderGrader(t)
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	a.waitState(trainee, a.launchUnit(trainee, "flags", "one").body["id"].(float64), "deploying")
	if got := a.graderInstalls(); len(got) != 1 || !strings.HasSuffix(got[0], "# an earlier release\n") {
		t.Fatalf("the earlier release's grader installs: %d", len(got))
	}

	a.graderFS = nil // the upgrade
	a.start()
	if got := a.graderInstalls(); len(got) != 1 {
		t.Fatalf("grader installs at start: %d", len(got))
	}
	before := len(a.ludus.Calls())
	a.waitState(other, a.launchUnit(other, "flags", "one").body["id"].(float64), "deploying")
	got := a.graderInstalls()
	if len(got) != 2 || strings.Contains(got[1], "an earlier release") {
		t.Fatalf("grader installs after the first deploy: %d", len(got))
	}
	calls := changes(a.ludus.Calls()[before:])
	install := slices.IndexFunc(calls, func(c string) bool { return strings.Contains(c, "role") })
	config := slices.Index(calls, "PUT /range/config")
	if install < 0 || config < 0 || install > config {
		t.Fatalf("Ludus calls of the first deploy: %v", calls)
	}
}
