package server_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/check"
)

// guildhall check against a real Guildhall: the starter content is clean once its Range designs are published, a broken Course
// is said to be, and neither the text nor --json shows an answer, a command, a flag's path or the key.
func TestTheCheckCommandSavesDraftsAndShowsNoSecret(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop", "ad-basic")
	key := a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 1}, "Cookie", a.author("author@example.com")))["key"].(string)
	files := goodCourse()
	files["course.yml"] = strings.NewReplacer("answer: abc", "answer: canary-answer", "/root/flag.txt", "/root/canary-path", `command: "true"`, "command: canary-command, output: canary-output").Replace(files["course.yml"])
	a.writeCourse("good", files)
	home := t.TempDir()
	run := func(want int, args ...string) string {
		t.Helper()
		var out, errs bytes.Buffer
		env := map[string]string{"GUILDHALL_URL": a.url, "GUILDHALL_API_KEY": key, "HOME": home}
		if code := check.Main(t.Context(), append(args, a.content), func(k string) string { return env[k] }, &out, &errs); code != want {
			t.Fatalf("guildhall check %v: %d, want %d: %s%s", args, code, want, &out, &errs)
		}
		for _, secret := range []string{key, "canary"} {
			if strings.Contains(out.String()+errs.String(), secret) || strings.Contains(a.logs.String(), secret) {
				t.Fatalf("guildhall check %v shows %q: %s%s", args, secret, &out, &errs)
			}
		}
		return out.String()
	}
	if out := run(check.ExitClean); !strings.Contains(out, "course good: saved, revision 1, ") || !strings.Contains(out, "design kali-desktop: nothing changed, revision 1, ") {
		t.Fatalf("the first check: %s", out)
	}
	// What is wrong beside the secrets is named without them.
	files["course.yml"] = strings.Replace(files["course.yml"], "instructions: one.md", "instructions: two.md", 1)
	a.writeCourse("good", files)
	if out := run(check.ExitProblems); !strings.Contains(out, "course good: saved, revision 2, ") || !strings.Contains(out, "two.md") {
		t.Fatalf("a missing page: %s", out)
	}
	var found []check.Result
	if err := json.Unmarshal([]byte(run(check.ExitProblems, "--json")), &found); err != nil || len(found) != 4 {
		t.Fatalf("--json: %v %v", found, err)
	}
	for _, r := range found {
		if (len(r.Problems) > 0) != (r.Slug == "good") {
			t.Errorf("%s: %v", r.Slug, r.Problems)
		}
	}
	os.RemoveAll(filepath.Join(a.content, "courses", "good"))
	run(check.ExitClean)
	if n := len(a.ranges(admin)); n != 0 {
		t.Fatalf("a check made %d Ranges", n)
	}
	if l := a.auditOf("forge.release"); len(l) != 2 {
		t.Fatalf("a check made a release: %v", l)
	}
}

// On a fresh install guildhall check on the starter content says which Range design comes first, with an exit code of its
// own, and is clean once that is published. The Course the skill copies as its example is one Check finds nothing in.
func TestTheStarterContentChecksOnAFreshInstall(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	key := a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 1}, "Cookie", a.author("author@example.com")))["key"].(string)
	home := t.TempDir()
	run := func() (int, string) {
		var out, errs bytes.Buffer
		env := map[string]string{"GUILDHALL_URL": a.url, "GUILDHALL_API_KEY": key, "HOME": home}
		return check.Main(t.Context(), []string{a.content}, func(k string) string { return env[k] }, &out, &errs), errs.String()
	}
	if code, errs := run(); code != check.ExitFirst || !strings.Contains(errs, "publish kali-desktop first") {
		t.Fatalf("on a fresh install: %d %s", code, errs)
	}
	a.published(admin, "kali-desktop")
	example := filepath.Join("..", "..", "starter", ".agents", "skills", "guildhall-course-authoring", "example")
	if err := os.CopyFS(filepath.Join(a.content, "courses", "file-permissions"), os.DirFS(example)); err != nil {
		t.Fatal(err)
	}
	if code, errs := run(); code != check.ExitClean {
		t.Fatalf("with kali-desktop published: %d %s", code, errs)
	}
	if r := a.submitCourse(admin, "file-permissions"); r.status != 200 {
		t.Fatalf("the skill's example: %d %v", r.status, r.body)
	}
}
