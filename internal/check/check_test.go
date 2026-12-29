package check

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const key = "guildhall_canary-api-key"

// fake answers as Guildhall does for a folder of one Course and one Range design, and keeps what it was sent.
type fake struct {
	*httptest.Server
	problems string // the Course's
	newest   int    // the Course's revision, when someone else saved it: an upload made from another is refused
	bases    []string

	mu    sync.Mutex
	files map[string]string // of the last archive that arrived whole
	keys  []string
}

func newFake(t *testing.T) *fake {
	f := &fake{problems: "[]"}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.keys = append(f.keys, r.Header.Get("Authorization"))
		switch r.Method + " " + r.URL.Path {
		case "POST /api/forge/archives":
			files, err := untar(r.Body)
			if err != nil {
				http.Error(w, `{"error": "the archive cannot be read"}`, http.StatusUnprocessableEntity)
				return
			}
			f.files = files
			base := r.URL.Query()["base"]
			f.bases = append(f.bases, strings.Join(base, " "))
			if f.newest != 0 && !slices.Contains(base, fmt.Sprintf("courses/one@%d", f.newest)) {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprintf(w, `{"error": "newer revisions", "code": "moved", "moved": [{"project": "courses/one", "revision": %d, "by": "ann@example.com"}]}`, f.newest)
				return
			}
			fmt.Fprint(w, `[{"projectId": 1, "kind": "course", "slug": "one", "revision": 2, "new": true}, {"projectId": 2, "kind": "design", "slug": "lab", "revision": 1, "new": false}]`)
		case "GET /api/forge/projects/1":
			fmt.Fprintf(w, `{"problems": %s}`, f.problems)
		case "GET /api/forge/projects/2":
			fmt.Fprint(w, `{"problems": [], "warnings": ["An earlier release had a key."]}`)
		default:
			http.Error(w, `{"error": "not found"}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func untar(r io.Reader) (map[string]string, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for tr := tar.NewReader(zr); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		out[h.Name] = string(b)
	}
}

// folder is a content folder with files.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, s := range files {
		f := filepath.Join(dir, filepath.FromSlash(p))
		if err := errors.Join(os.MkdirAll(filepath.Dir(f), 0o755), os.WriteFile(f, []byte(s), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func content() map[string]string {
	return map[string]string{"courses/one/course.yml": "title: One\n", "blueprints/lab/blueprint.yml": "id: lab\n",
		"ansible/roles/r/meta/main.yml": "{}\n", "templates/t/t.pkr.hcl": "\n"}
}

// command runs guildhall check. Whatever it did, the key is in none of its output.
func command(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := Main(t.Context(), args, func(k string) string { return env[k] }, &out, &errs)
	if strings.Contains(out.String()+errs.String(), "canary") {
		t.Errorf("guildhall check %v shows the key: %s%s", args, &out, &errs)
	}
	return code, out.String(), errs.String()
}

// The key goes out only where nobody on the way reads it: over HTTPS, or to this machine, unless the person says so.
func TestCheckSendsTheKeyInTheClearOnlyWhenTold(t *testing.T) {
	dir := folder(t, content())
	for _, at := range []string{"http://guildhall.lan:8080", "http://192.0.2.1", "http://localhost.example.com", "http://127.0.0.1.example.com", "ftp://127.0.0.1"} {
		code, _, errs := command(t, map[string]string{"GUILDHALL_URL": at, "GUILDHALL_API_KEY": key}, dir)
		if code != ExitUsage || !strings.Contains(errs, "https") {
			t.Errorf("%s: %d %q", at, code, errs)
		}
	}
	f := newFake(t)
	if code, _, errs := command(t, map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY": key}, dir); code != ExitClean {
		t.Fatalf("to this machine: %d %q", code, errs)
	}
	// Told, it goes on: here to an address nobody answers at.
	if code, _, errs := command(t, map[string]string{"GUILDHALL_URL": "http://guildhall.invalid", "GUILDHALL_API_KEY": key}, "--insecure-http", "--json", dir); code != ExitFailed {
		t.Fatalf("with --insecure-http: %d %q", code, errs)
	}
}

// A folder is uploaded as made from the revisions Guildhall gave it last, so a colleague's or one's own work on the page is
// never run over unseen; --latest puts it on top of whatever is newest, as CI wants it.
func TestCheckDoesNotRunOverANewerRevision(t *testing.T) {
	dir, home := folder(t, content()), t.TempDir()
	f := newFake(t)
	env := map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY": key, "HOME": home}
	run := func(want int, args ...string) string {
		t.Helper()
		code, _, errs := command(t, env, append(args, dir)...)
		if code != want {
			t.Fatalf("%v: %d %q", args, code, errs)
		}
		return errs
	}
	run(ExitClean)
	f.newest = 2 // its own
	run(ExitClean)
	f.newest = 7
	if errs := run(ExitFailed); !strings.Contains(errs, "newer revisions") || !strings.Contains(errs, "--latest") {
		t.Fatalf("over Ann's work: %q", errs)
	}
	run(ExitFailed) // and stays so
	run(ExitClean, "--latest")
	if want := []string{"", "blueprints/lab@1 courses/one@2", "blueprints/lab@1 courses/one@2", "blueprints/lab@1 courses/one@2",
		"blueprints/lab@1 courses/one@2", "blueprints/lab@1 courses/one@7"}; !slices.Equal(f.bases, want) {
		t.Fatalf("made from %q, want %q", f.bases, want)
	}
	kept := ""
	filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			kept += p + string(b)
		}
		return nil
	})
	if kept == "" || strings.Contains(kept, "canary") {
		t.Fatalf("what it keeps: %q", kept)
	}
}

func TestCheckSavesTheFolderAndSaysWhatIsWrong(t *testing.T) {
	f := newFake(t)
	files := content()
	files["README.md"], files[".env"], files["notes/draft.md"] = "mine", "SECRET=canary", "mine"
	dir, env := folder(t, files), map[string]string{"GUILDHALL_URL": f.URL + "/", "GUILDHALL_API_KEY": key}

	code, out, errs := command(t, env, dir)
	want := "course one: saved, revision 2, " + f.URL + "/forge/projects/1\ndesign lab: nothing changed, revision 1, " + f.URL + "/forge/projects/2\n  good to know: An earlier release had a key.\n"
	if code != ExitClean || out != want || errs != "" {
		t.Fatalf("a clean folder: %d %q %q", code, out, errs)
	}
	if !maps.Equal(f.files, content()) { // the content and nothing else of the folder
		t.Fatalf("sent: %v", f.files)
	}

	f.problems = `[{"path": "courses/one/course.yml", "line": 3, "message": "it has no units"}, {"path": "courses/one", "line": 0, "message": "too big"}, {"path": "", "line": 0, "message": "odd"}]`
	code, out, errs = command(t, env, dir)
	if code != ExitProblems || errs != "" || !strings.Contains(out, "/forge/projects/1\n  courses/one/course.yml:3: it has no units\n  courses/one: too big\n  odd\ndesign lab") {
		t.Fatalf("a folder with problems: %d %q %q", code, out, errs)
	}

	// The key also comes from a file, and --json gives the same as data.
	at := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(at, []byte(key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs = command(t, map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY_FILE": at}, "--json", dir)
	var found []Result
	if err := json.Unmarshal([]byte(out), &found); err != nil || code != ExitProblems || errs != "" {
		t.Fatalf("--json: %d %q %q %v", code, out, errs, err)
	}
	if len(found) != 2 || found[0].Slug != "one" || !found[0].New || found[0].URL != f.URL+"/forge/projects/1" || len(found[0].Problems) != 3 || found[0].Problems[0].Line != 3 ||
		found[1].Problems == nil || len(found[1].Problems) != 0 || len(found[1].Warnings) != 1 {
		t.Fatalf("--json: %s", out)
	}
	f.problems = "[]"
	if code, _, _ := command(t, map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY_FILE": at}, "--json", dir); code != ExitClean {
		t.Fatalf("--json on a clean folder: %d", code)
	}
	if got := slices.Compact(f.keys); !slices.Equal(got, []string{"Bearer " + key}) {
		t.Fatalf("the keys Guildhall got: %q", got)
	}
}

func TestCheckRefusesAWrongCommandBeforeItCallsAnyone(t *testing.T) {
	f := newFake(t)
	dir := folder(t, content())
	good := func(k, v string) map[string]string {
		env := map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY": key}
		env[k] = v
		return env
	}
	for name, c := range map[string]struct {
		env  map[string]string
		args []string
	}{
		"no address":        {good("GUILDHALL_URL", ""), []string{dir}},
		"no host":           {good("GUILDHALL_URL", "guildhall.example"), []string{dir}},
		"no key":            {good("GUILDHALL_API_KEY", ""), []string{dir}},
		"a missing file":    {map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY_FILE": filepath.Join(dir, "none")}, []string{dir}},
		"two folders":       {good("", ""), []string{dir, dir}},
		"an unknown option": {good("", ""), []string{"--yaml"}},
		"json last":         {good("", ""), []string{dir, "--json"}},
	} {
		if code, out, errs := command(t, c.env, c.args...); code != ExitUsage || out != "" || errs == "" {
			t.Errorf("%s: %d %q %q", name, code, out, errs)
		}
	}
	if len(f.keys) != 0 {
		t.Fatalf("called Guildhall %d times", len(f.keys))
	}
}

func TestCheckSaysWhyItFailed(t *testing.T) {
	dir := folder(t, content())
	answer := func(status int, body string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(status)
			fmt.Fprint(w, body)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	// Nobody is on port 1. The port of a server just closed is free, and one of these could get it.
	for name, c := range map[string]struct{ at, key, dir, want string }{
		"refused":          {answer(401, `{"error": "sign in first"}`), key, dir, "Guildhall answered 401: sign in first"},
		"not Guildhall":    {answer(404, "<html>nothing here</html>"), key, dir, "Guildhall answered 404: is GUILDHALL_URL its address?"},
		"not JSON":         {answer(200, "<html>welcome</html>"), key, dir, "invalid character"},
		"nobody there":     {"http://127.0.0.1:1", key, dir, "connect"},
		"no such folder":   {answer(200, "[]"), key, filepath.Join(dir, "none"), "none"},
		"a key of 2 lines": {answer(200, "[]"), key + "\nX-Other: 1", dir, "header"},
	} {
		for _, args := range [][]string{{c.dir}, {"--json", c.dir}} {
			code, out, errs := command(t, map[string]string{"GUILDHALL_URL": c.at, "GUILDHALL_API_KEY": c.key}, args...)
			if code != ExitFailed || out != "" || !strings.Contains(errs, c.want) {
				t.Errorf("%s: %d %q %q, want %q", name, code, out, errs, c.want)
			}
		}
	}
}

// The key goes to the address given and nowhere else.
func TestCheckTakesTheKeyNowhereElse(t *testing.T) {
	other := newFake(t)
	for _, status := range []int{301, 302, 307, 308} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			http.Redirect(w, r, other.URL+r.URL.Path, status)
		}))
		code, _, errs := command(t, map[string]string{"GUILDHALL_URL": s.URL, "GUILDHALL_API_KEY": key}, folder(t, content()))
		s.Close()
		if code != ExitFailed || !strings.Contains(errs, fmt.Sprint("Guildhall answered ", status)) {
			t.Errorf("a redirect: %d %q", code, errs)
		}
	}
	if len(other.keys) != 0 {
		t.Fatalf("followed a redirect with the key: %q", other.keys)
	}
}

// A link could name any file of the author's machine, and a named pipe would wait forever: each is refused at once, by
// name, and Guildhall gets no archive.
func TestCheckRefusesLinksAndPipesAtOnce(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("a canary"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, make := range map[string]func(string) error{
		"link":        func(at string) error { return os.Symlink(outside, at) },
		"folder link": func(at string) error { return os.Symlink(filepath.Dir(outside), at) },
		"named pipe":  func(at string) error { return syscall.Mkfifo(at, 0o600) },
	} {
		for _, at := range []string{"courses/one/cmi5.zip", "ansible/roles/r/more", "blueprints/other"} {
			f := newFake(t)
			dir := folder(t, content())
			if err := make(filepath.Join(dir, filepath.FromSlash(at))); err != nil {
				t.Fatal(err)
			}
			done := time.AfterFunc(10*time.Second, func() { panic("guildhall check waited on a " + name) })
			code, out, errs := command(t, map[string]string{"GUILDHALL_URL": f.URL, "GUILDHALL_API_KEY": key}, dir)
			done.Stop()
			if code != ExitFailed || out != "" || !strings.Contains(errs, at+" is not a file") {
				t.Errorf("a %s at %s: %d %q %q", name, at, code, out, errs)
			}
			f.mu.Lock()
			if f.files != nil {
				t.Errorf("a %s at %s: Guildhall got %v", name, at, f.files)
			}
			f.mu.Unlock()
		}
	}
}
