package server_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/identity/fakeoidc"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/source"
	"github.com/Bochlab/guildhall/web"
)

// TestE2EServer serves Guildhall with the built UI against the fake Ludus, for the
// Playwright flows in web/e2e, one for each group of them (web/e2e/server.ts). It runs only when GUILDHALL_E2E_LISTEN is
// set, and serves until interrupted. Every deploy on the fake succeeds after a moment. GUILDHALL_E2E_VM_LISTEN serves the
// fake Range VM's files, so a flow can do a Trainee's work on it (see vmFiles). Port 0 is any free one, and stays
// bound from here on, so that servers started together never meet.
func TestE2EServer(t *testing.T) {
	if os.Getenv("GUILDHALL_E2E_LISTEN") == "" {
		t.Skip("set GUILDHALL_E2E_LISTEN to serve the UI for Playwright: scripts/test.sh e2e")
	}
	a := newUnstartedApp(t)
	if path := os.Getenv("GUILDHALL_E2E_LOG"); path != "" { // what the server logged, beside the traces of a failed flow
		t.Cleanup(func() {
			if err := os.WriteFile(path, []byte(a.logs.String()), 0o644); err != nil {
				t.Error(err)
			}
		})
	}
	a.ui = web.UI
	a.listener, a.listen = listenAt(t, os.Getenv("GUILDHALL_E2E_LISTEN"))
	at := map[string]string{"app": "http://" + a.listen, "content": a.content}
	// The publisher site on another port of the same host, as Guildhall serves it by default: the weakest separation it has.
	if dl := os.Getenv("GUILDHALL_E2E_DELIVERY_LISTEN"); dl != "" {
		ln, addr := listenAt(t, dl)
		a.deliveryListener, at["site"] = ln, "http://"+addr
		a.hosting = hosting.New(at["app"], at["site"])
		if !a.hosting.Ready() {
			t.Fatal(a.hosting.Reason())
		}
		at["fixtures"] = publisherFixtures(t)
	}
	// Single sign-on through a fake provider that signs in the first Admin's email, so a flow links it on purpose.
	idp := fakeoidc.New(t)
	idp.SignIn(map[string]any{"email": "admin@example.com", "email_verified": true})
	a.oidc = &identity.OIDCConfig{Issuer: idp.URL, ClientID: fakeoidc.ClientID, ClientSecret: fakeoidc.ClientSecret}
	// Ludus as an Admin entered it on the page, so a flow can enter it again.
	lc, err := ludus.New(t.Context(), ludus.Config{Secret: []byte(a.secret)}, a.pool, slog.Default())
	if err == nil {
		_, err = lc.Connect(t.Context(), a.ludus.URL, fakeludus.Key, a.ludus.Fingerprint(), nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	a.cfg = ludus.Config{}
	// launch.e2e.ts is another LMS, on this machine.
	a.dialLMS = func(bool) func(context.Context, string, string) (net.Conn, error) { return new(net.Dialer).DialContext }
	// A linked repository: https://git.example.com/courses/x.git holds the content folder's courses/x, and each change of a
	// file is a new commit. Reading a real one is tested in internal/source.
	a.git = func(_ context.Context, r source.Remote) (source.Commit, source.Files, error) {
		return folderAsRepository(a.content, r.URL)
	}
	a.start()
	// A Range a staff key made for no one, which only an Admin can remove.
	a.ludus.AddRange("cli-probe", 200, "")
	// The folder at["content"] is what a flow uploads from. broken-lab in it is a Range design Check refuses.
	broken := filepath.Join(a.content, "blueprints", "broken-lab")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	checkFixture(t, os.WriteFile(filepath.Join(broken, "blueprint.yml"), []byte("manifest_version: 1\nid: broken-lab\nname: Broken lab\nversion: 0.1.0\nconfig: range-config.yml\n"), 0o644))
	checkFixture(t, os.WriteFile(filepath.Join(broken, "range-config.yml"), []byte("ludus: [\n"), 0o644))
	// A CTF, so the flows see its Scoreboard.
	a.writeCourse("first-flag", map[string]string{
		"course.yml": "title: First flag\ndescription: A one-flag CTF.\nstyle: ctf\nunits:\n  - key: flag\n    title: Capture it\n    blueprint: kali-desktop\n    instructions: flag.md\n    checks:\n      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall}\n",
		"flag.md":    "Find the flag.\n",
	})
	// An Exam of two Range Units, so the flows see a sitting taken, received, and ended.
	a.writeCourse("final-exam", map[string]string{
		"course.yml": "title: Final exam\ndescription: Two flags, one Submit each.\nstyle: exam\nunits:\n  - key: first\n    title: First flag\n    blueprint: kali-desktop\n    instructions: flag.md\n    checks:\n      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall, hints: [It is the name of this app]}\n  - key: second\n    title: Second flag\n    blueprint: kali-desktop\n    instructions: flag.md\n    checks:\n      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall}\n",
		"flag.md":    "Find the flag.\n",
	})
	files := &vmFiles{t: t, advance: a.advance, ludus: a.ludus, vm: a.vm, flags: map[string]string{}}
	if l := os.Getenv("GUILDHALL_E2E_VM_LISTEN"); l != "" {
		ln, addr := listenAt(t, l)
		at["vm"] = "http://" + addr
		srv := &http.Server{Handler: files}
		go srv.Serve(ln)
		t.Cleanup(func() { srv.Close() })
	}
	// The demo Blueprints and Courses (test/demo/README.md), for a preview that looks like a full install.
	// They need a person to save them, so they become drafts in the Forge once the first Admin is there.
	demo := os.Getenv("GUILDHALL_E2E_DEMO") != ""
	if demo {
		a.loadDemo()
	}
	// web/e2e/server.ts waits for this line and reads the addresses, the setup token and the folders from it.
	at["token"] = a.setupToken()
	line, _ := json.Marshal(at)
	fmt.Printf("Guildhall e2e serving %s\n", line)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	// Whoever reads stdout may be gone by the time TestMain drops the databases; without this, the first write there
	// would kill the binary first.
	signal.Ignore(syscall.SIGPIPE)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return // cleanups remove the database and the fake
		case <-tick.C:
			if demo && a.importDemo() {
				demo = false
			}
			for id, r := range a.ludus.Ranges() {
				if r.RangeState == "DEPLOYING" {
					files.deployed(r.Config)
					if files.fail.CompareAndSwap(true, false) {
						a.ludus.AppendLog(id, "PLAY [Ensure all VM control interfaces are available] ***\n\nTASK [Wait for SSH] ***\nfatal: [kali]: UNREACHABLE! => {\"msg\": \"Failed to connect to the host via ssh: Connection timed out\"}\n")
						a.ludus.FinishDeploy(id, "ERROR")
						continue
					}
					a.ludus.FinishDeploy(id, "SUCCESS")
				}
			}
		}
	}
}

// listenAt listens on addr and returns it with the port it got.
func listenAt(t *testing.T, addr string) (net.Listener, string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	host, _, _ := net.SplitHostPort(addr)
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return ln, net.JoinHostPort(host, port)
}

// vmFiles is the files on the fake Range VM, as a Trainee sees them from a shell there: GET /file?path= reads one
// (a seeded flag, or what a state Check's cat would print), PUT /file?path= writes one; POST /stop-auditd stops
// auditd, and POST /advance?by= moves Guildhall's clock on, but not that of logins. The VM is the last Range
// Unit deployed, which the grader role lets the grader's key into.
type vmFiles struct {
	t            *testing.T
	advance      func(time.Duration)
	ludus        *fakeludus.Server // the fake Ludus, which a flow makes fail once
	fail         atomic.Bool       // the next deploy to end fails
	vm           *fakevm.VM
	mu           sync.Mutex
	resumeDelete func()
	flags        map[string]string
}

// folderAsRepository answers for a linked repository with the project of the folder content that its URL names.
func folderAsRepository(content, at string) (source.Commit, source.Files, error) {
	u, err := url.Parse(at)
	if err != nil {
		return source.Commit{}, nil, err
	}
	files, sum := source.Files{}, sha256.New()
	err = fs.WalkDir(os.DirFS(content), strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[p], err = os.ReadFile(filepath.Join(content, p))
		fmt.Fprintf(sum, "%s %d %s", p, len(files[p]), files[p])
		return err
	})
	return source.Commit{ID: fmt.Sprintf("%x", sum.Sum(nil))[:40], Author: "Ann <ann@example.com>", Message: "Change the pages"}, files, err
}

// deployed does what the grader role does on a Range Unit's VM: lets the grader's key in and writes the seeded flags.
func (f *vmFiles) deployed(config string) {
	var cfg struct {
		Ludus []struct {
			RoleVars struct {
				Key   string                         `yaml:"guildhall_grader_key"`
				Flags []struct{ Path, Value string } `yaml:"guildhall_grader_flags"`
			} `yaml:"role_vars"`
		}
	}
	if yaml.Unmarshal([]byte(config), &cfg) != nil {
		return
	}
	for _, v := range cfg.Ludus {
		if v.RoleVars.Key == "" {
			continue
		}
		f.vm.Set(func(vm *fakevm.VM) {
			vm.Key, vm.Answers = v.RoleVars.Key, map[string]fakevm.Answer{}
			// The logs reach back before the deploy, as on a real VM.
			old := time.Now().Add(-time.Hour)
			vm.Logs = map[string][]fakevm.Event{"auditd": {auditRecord(old, "DAEMON_START", "op=start ver=4.0.2 auid=4294967295 pid=400 uid=0 ses=4294967295 res=success")},
				"journal": {journalEntry(old, "systemd", "", "Started systemd-journald.service - Journal Service.")}}
		})
		f.mu.Lock()
		f.flags = map[string]string{}
		for _, fl := range v.RoleVars.Flags {
			f.flags[fl.Path] = fl.Value
		}
		f.mu.Unlock()
	}
}

func (f *vmFiles) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/ludus-pause-delete" {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Query().Get("pause") == "yes" {
			_, f.resumeDelete = f.ludus.HoldRequest("DELETE", "/api/v2/range")
		} else if f.resumeDelete != nil {
			f.resumeDelete()
			f.resumeDelete = nil
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/ludus-fail-once" { // the next Ludus call of method to path fails, as when Ludus breaks mid-install
		f.ludus.FailOnce(r.URL.Query().Get("method"), r.URL.Query().Get("path"), "")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/ludus-fail-deploy" {
		f.fail.Store(true)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/ludus-new-certificate" { // Ludus shows another certificate, as after a reinstall
		f.ludus.RotateCertificate(f.t)
		fmt.Fprint(w, f.ludus.Fingerprint())
		return
	}
	if r.URL.Path == "/ludus-another" { // a second Ludus server, beside the one the Ranges are on
		fmt.Fprint(w, anotherLudus(f.t).URL)
		return
	}
	if r.URL.Path == "/ludus-reinstalled" { // the same address, with a new certificate and WireGuard key and no Range
		for id := range f.ludus.Ranges() {
			f.ludus.RemoveRange(id)
		}
		f.ludus.SetWireGuard(anotherServer)
		f.ludus.RotateCertificate(f.t)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/ludus-finish-build" { // a template build Ludus started ends, as it does after a while
		f.ludus.FinishBuild(r.URL.Query().Get("name"))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/advance" {
		by, err := time.ParseDuration(r.URL.Query().Get("by"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.advance(by)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/stop-auditd" { // a Trainee stops auditd on the VM, which leaves its DAEMON_END record
		f.vm.Set(func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(time.Now(), "DAEMON_END", "op=terminate auid=0 uid=0 ses=4294967295 pid=1 res=success"))
		})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	path := r.URL.Query().Get("path")
	switch r.Method {
	case "GET":
		f.mu.Lock()
		flag, ok := f.flags[path]
		f.mu.Unlock()
		if ok {
			// Reading the flag on the VM lands in its audit log, as on a real one.
			f.vm.Set(func(vm *fakevm.VM) {
				vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(time.Now(), "kali", "cat", path))
			})
			fmt.Fprint(w, flag)
			return
		}
		f.vm.Set(func(vm *fakevm.VM) {
			if a, ok := vm.Answers["cat "+path]; ok {
				fmt.Fprint(w, a.Out)
			} else {
				http.NotFound(w, r)
			}
		})
	case "PUT":
		b, _ := io.ReadAll(r.Body)
		f.vm.Set(func(vm *fakevm.VM) { vm.Answers["cat "+path] = fakevm.Answer{Out: string(b), Exit: 0} })
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// loadDemo copies test/demo/ into the content folder, and builds the templates it uses, as a real Ludus has them.
func (a *app) loadDemo() {
	a.t.Helper()
	for _, tpl := range []string{"ubuntu-24.04-x64-desktop-template", "ubuntu-24.04-x64-server-template", "ubuntu-22.04-x64-server-template",
		"debian-12-x64-server-template", "rocky-9-x64-server-template", "remnux-template", "commando-vm-template", "win2019-server-x64-template"} {
		a.ludus.FinishBuild(tpl)
	}
	for _, dir := range []string{"blueprints", "courses"} {
		if err := os.CopyFS(filepath.Join(a.content, dir), os.DirFS(filepath.Join("..", "..", "test", "demo", dir))); err != nil {
			a.t.Fatal(err)
		}
	}
}

// importDemo saves the content folder as the first Admin's drafts, once there is one.
func (a *app) importDemo() bool {
	a.t.Helper()
	ctx := a.t.Context()
	var id int64
	if err := a.pool.QueryRowContext(ctx, "SELECT id FROM people WHERE is_admin ORDER BY id LIMIT 1").Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return false
	} else if err != nil {
		a.t.Fatal(err)
	}
	p, err := db.New(a.pool).GetPerson(ctx, id)
	if err != nil {
		a.t.Fatal(err)
	}
	files := source.Files{}
	for _, top := range []string{"blueprints", "courses", "ansible"} {
		if err := fs.WalkDir(os.DirFS(a.content), top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			files[p], err = os.ReadFile(filepath.Join(a.content, p))
			return err
		}); err != nil {
			a.t.Fatal(err)
		}
	}
	if _, err := catalog.New(a.pool, nil, nil).Import(ctx, p, files, "The demo", nil, nil, false); err != nil {
		a.t.Fatal(err)
	}
	return true
}

// Every Range design and Course in starter/ and test/demo/ can be published, and imported at once as the demo is.
func TestTheStarterAndDemoContentCanAllBePublished(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.loadDemo()
	a.start()
	admin := a.adminCookie()
	if !a.importDemo() {
		t.Fatal("the demo was not imported")
	}
	n := 0
	for _, dir := range []string{"blueprints", "courses"} { // a Course is released once its Range designs are published
		ds, err := os.ReadDir(filepath.Join(a.content, dir))
		if err != nil || len(ds) < 3 {
			t.Fatalf("%s: %v, %d folders", dir, err, len(ds))
		}
		for _, d := range ds {
			n++
			r := a.inReview(admin, dir+"/"+d.Name())
			if r.status == 200 {
				r = a.approve(admin, r.body["id"], "E")
			}
			if r.status != 200 || r.body["state"] != "published" {
				t.Errorf("%s/%s: %d %v", dir, d.Name(), r.status, r.body)
			}
		}
	}
	for _, x := range sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))["projects"]) {
		if p := x.(map[string]any); p["revision"] != 1.0 || p["live"] != 1.0 {
			t.Errorf("the project %v: %v", p["slug"], p)
		}
		n--
	}
	if n != 0 {
		t.Errorf("the Forge lists %d projects fewer than the folders hold", n)
	}
}

// publisherFixtures writes two versions of a publisher's cmi5 ZIP for web/e2e/publisher.e2e.ts and returns their
// folder. Its first AU's page says which version it is; the package also holds a media file and a service worker's
// script, which the site must never serve as one.
func publisherFixtures(t *testing.T) string {
	dir := t.TempDir()
	for _, v := range []string{"v1", "v2"} {
		z := zipOf(t, map[string]string{"cmi5.xml": geologyXML,
			"lesson one/index.html": "<!doctype html><html lang=en><title>Lesson one</title><h1>Lesson one " + v + "</h1>",
			"quiz two/index.html":   "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "self.addEventListener('fetch', () => {})",
			"lesson one/media.bin": "0123456789"})
		if err := os.WriteFile(filepath.Join(dir, v+".zip"), []byte(z), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// web/e2e/learn.e2e.ts: v3 puts another AU first, for a page left open on v2.
	v3 := strings.ReplaceAll(strings.Replace(geologyXML, "How rocks form", "Where rocks come from", 1), "/au/how", "/au/origin")
	if err := os.WriteFile(filepath.Join(dir, "v3.zip"), []byte(zipOf(t, map[string]string{"cmi5.xml": v3,
		"lesson one/index.html": "<!doctype html><html lang=en><title>Lesson one</title><h1>Lesson one v3</h1>",
		"quiz two/index.html":   "<p>quiz</p>", "wrap.html": "<p>bye</p>"})), 0o644); err != nil {
		t.Fatal(err)
	}
	// web/e2e/learn.e2e.ts: v4 puts How rocks form first again, for results read on v3 while v4 is approved.
	if err := os.WriteFile(filepath.Join(dir, "v4.zip"), []byte(zipOf(t, map[string]string{"cmi5.xml": geologyXML,
		"lesson one/index.html": "<!doctype html><html lang=en><title>Lesson one</title><h1>Lesson one v4</h1>",
		"quiz two/index.html":   "<p>quiz</p>", "wrap.html": "<p>bye</p>"})), 0o644); err != nil {
		t.Fatal(err)
	}
	// web/e2e/recovery.e2e.ts: a publisher's Course with two AUs of one title, which staff must read apart.
	dup := strings.ReplaceAll(strings.Replace(geologyXML, "Wrap up", "How rocks form", 1), "https://publisher.example/geology", "https://publisher.example/dup")
	dup = strings.ReplaceAll(dup, "Introduction to Geology", "Rocks twice")
	if err := os.WriteFile(filepath.Join(dir, "dup.zip"), []byte(zipOf(t, map[string]string{"cmi5.xml": dup, "lesson one/index.html": "<p>1</p>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})), 0o644); err != nil {
		t.Fatal(err)
	}
	// web/e2e/review.e2e.ts: a publisher's Course of its own, with markup in an AU title the review must show as text,
	// and a second version that renames that AU and makes the last one Completed.
	review := strings.ReplaceAll(hostileXML, "https://publisher.example/geology", "https://publisher.example/review")
	for v, x := range map[string]string{"review-v1": review, "review-v2": strings.Replace(strings.Replace(review, "&lt;img src=x onerror=alert(1)&gt; Quiz", "Final quiz", 1),
		`<au id="https://publisher.example/review/au/wrap">`, `<au id="https://publisher.example/review/au/wrap" moveOn="Completed">`, 1)} {
		z := zipOf(t, map[string]string{"cmi5.xml": x, "lesson one/index.html": "<p>1</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>"})
		if err := os.WriteFile(filepath.Join(dir, v+".zip"), []byte(z), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
