package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/identity"
)

// The first-Admin setup token lives only in a local one-use file in the data dir (0600), never in the server log,
// whose start announcement names the command instead. Setup with it creates the Admin and removes the file; a
// restart before setup keeps the token; a restart after setup removes a leftover file.
func TestFirstSetupTakesTheTokenFromALocalOneUseFile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	fi, err := os.Stat(a.setupFile())
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("setup file: %v %v", fi, err)
	}
	token := a.setupToken()
	if l := a.logLines("no accounts yet: open the setup page; show its one-time setup token on this host (or in this container) with: " + identity.SetupCommand); len(l) != 1 {
		t.Fatalf("the start announcement: %v", l)
	}
	if strings.Contains(a.logs.String(), token) {
		t.Fatal("the setup token is in the server log")
	}
	a.start() // a restart before setup keeps the token
	if again := a.setupToken(); again != token || strings.Contains(a.logs.String(), token) {
		t.Fatalf("restart changed or logged the token: %q then %q", token, again)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": "WRONGWRONGWRONGWRONGWRONGW", "email": adminEmail, "password": adminPass}); r.status != 403 {
		t.Fatalf("wrong token: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": adminEmail, "password": "short"}); r.status != 400 {
		t.Fatalf("short password: %d", r.status)
	}
	if a.setupToken() != token {
		t.Fatal("a refused setup changed the file")
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": adminEmail, "password": adminPass}); r.status != 201 {
		t.Fatalf("setup: %d %v", r.status, r.body)
	}
	if _, err := os.Stat(a.setupFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the setup file is still there after setup: %v", err)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": "second@example.com", "password": adminPass}); r.status != 410 {
		t.Fatalf("second setup: %d", r.status)
	}
	// A leftover file, as a crash between the Admin and the removal leaves, is removed at the next start.
	if err := os.WriteFile(a.setupFile(), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.start()
	if _, err := os.Stat(a.setupFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a restart after setup kept the file: %v", err)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": "second@example.com", "password": adminPass}); r.status != 410 {
		t.Fatalf("second setup after the restart: %d", r.status)
	}
	a.start() // and the start after that is clean
	if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass}); r.status != 200 {
		t.Fatalf("the first Admin cannot sign in with the password: %d", r.status)
	}
}

// setupCmd runs guildhall setup-token as the operator does, against the app's database, and returns its exit status,
// stdout and stderr.
func (a *app) setupCmd(args ...string) (int, string, string) {
	a.t.Helper()
	var out, errs bytes.Buffer
	code := identity.SetupTokenCommand(context.Background(), args, a.dbURL, a.setupFile(), &out, &errs)
	return code, out.String(), errs.String()
}

// guildhall setup-token prints the waiting token, and --rotate replaces it: the old one is refused at once and the new one
// works without a restart. A deleted file is refused with the command to run, which makes a new one. Once an Admin
// exists, the command says setup is done, prints no token and leaves no file.
func TestTheSetupTokenCommandRotatesAndRecovers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	old := a.setupToken()
	if code, out, errs := a.setupCmd(); code != 0 || strings.TrimSpace(out) != old || errs != "" {
		t.Fatalf("print: %d %q %q", code, out, errs)
	}
	code, out, _ := a.setupCmd("--rotate")
	rotated := strings.TrimSpace(out)
	if code != 0 || rotated == old || rotated != a.setupToken() {
		t.Fatalf("rotate: %d %q (old %q, file %q)", code, rotated, old, a.setupToken())
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": old, "email": adminEmail, "password": adminPass}); r.status != 403 {
		t.Fatalf("old token after rotation: %d", r.status)
	}
	os.Remove(a.setupFile())
	r := a.do("POST", "/api/setup", map[string]string{"token": rotated, "email": adminEmail, "password": adminPass})
	if msg, _ := r.body["error"].(string); r.status != 403 || !strings.Contains(msg, identity.SetupCommand) {
		t.Fatalf("no file: %d %v", r.status, r.body)
	}
	code, out, _ = a.setupCmd()
	fresh := strings.TrimSpace(out)
	if code != 0 || fresh == "" || fresh == rotated {
		t.Fatalf("recover: %d %q", code, fresh)
	}
	if r := a.do("POST", "/api/setup", map[string]string{"token": fresh, "email": adminEmail, "password": adminPass}); r.status != 201 {
		t.Fatalf("setup with the recovered token: %d %v", r.status, r.body)
	}
	for _, args := range [][]string{nil, {"--rotate"}} {
		if code, out, errs := a.setupCmd(args...); code != 1 || out != "" || !strings.Contains(errs, "setup is done") {
			t.Fatalf("%v after setup: %d %q %q", args, code, out, errs)
		}
	}
	if _, err := os.Stat(a.setupFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file is there after setup: %v", err)
	}
}

// Setup and the setup-token command take turns across processes. Setup first (held before it makes the Admin): a
// rotation waits, then finds the Admin, prints nothing and leaves no file. Rotation first (held once it holds the
// turn): the setup with the old token waits, then is refused with no account, and the new token works at once.
func TestSetupAndRotationTakeTurns(t *testing.T) {
	t.Parallel()
	t.Run("setup first", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		token := a.setupToken()
		reached, release := a.holdQuery("CreatePerson")
		setup := make(chan resp, 1)
		go func() {
			setup <- a.do("POST", "/api/setup", map[string]string{"token": token, "email": adminEmail, "password": adminPass})
		}()
		<-reached
		type result struct {
			code      int
			out, errs string
		}
		rotated := make(chan result, 1)
		go func() {
			code, out, errs := a.setupCmd("--rotate")
			rotated <- result{code, out, errs}
		}()
		select {
		case r := <-rotated:
			t.Fatalf("the rotation did not wait for setup: %v", r)
		case <-time.After(300 * time.Millisecond): // it waits for a file's lock, which tells the test nothing
		}
		release()
		if r := <-setup; r.status != 201 {
			t.Fatalf("setup: %d %v", r.status, r.body)
		}
		if r := <-rotated; r.code != 1 || r.out != "" || !strings.Contains(r.errs, "setup is done") {
			t.Fatalf("the rotation after setup: %v", r)
		}
		if _, err := os.Stat(a.setupFile()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a file is there after setup: %v", err)
		}
	})
	t.Run("rotation first", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		old := a.setupToken()
		reached, release := a.holdQuery("CountPeople")
		rotated := make(chan string, 1)
		go func() { // through the app's pool, whose queries the hold sees; the command is the same call
			token, err := identity.SetupToken(context.Background(), a.pool, a.setupFile(), true)
			if err != nil {
				t.Error(err)
			}
			rotated <- token
		}()
		<-reached
		setup := make(chan resp, 1)
		go func() {
			setup <- a.do("POST", "/api/setup", map[string]string{"token": old, "email": adminEmail, "password": adminPass})
		}()
		select {
		case r := <-setup:
			t.Fatalf("setup did not wait for the rotation: %d %v", r.status, r.body)
		case <-time.After(500 * time.Millisecond): // it waits for a file's lock, which tells the test nothing
		}
		release()
		fresh := <-rotated
		if r := <-setup; r.status != 403 {
			t.Fatalf("setup with the superseded token: %d %v", r.status, r.body)
		}
		if r := a.do("GET", "/api/setup", nil); r.body["needed"] != true {
			t.Fatalf("an account was made: %v", r.body)
		}
		if r := a.do("POST", "/api/setup", map[string]string{"token": fresh, "email": adminEmail, "password": adminPass}); r.status != 201 {
			t.Fatalf("setup with the new token: %d %v", r.status, r.body)
		}
	})
}

// A start with no account refuses a setup file it cannot protect, naming the path and never the token: a directory
// Guildhall cannot write (so setup could not remove the spent file), empty or holding a valid token, and a token file
// others may read. A private file in a writable directory is kept as it is.
func TestAStartRefusesASetupFileItCannotProtect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	const token = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	use := func(dir string) error {
		id, err := identity.New(context.Background(), a.pool, []byte(strings.Repeat("k", 32)))
		if err != nil {
			t.Fatal(err)
		}
		var log bytes.Buffer
		needed, err := id.UseSetupFile(context.Background(), filepath.Join(dir, "setup-token"), slog.New(slog.NewJSONHandler(&log, nil)))
		if err != nil && (needed || strings.Contains(err.Error(), token) || strings.Contains(log.String(), token)) {
			t.Fatalf("a refused start: needed %v, err %v, log %s", needed, err, log.String())
		}
		return err
	}
	writeToken := func(dir string, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(dir, "setup-token")
		checkFixture(t, os.WriteFile(path, []byte(token+"\n"), 0o600))
		// Exercise the requested exposure even under a restrictive umask.
		checkFixture(t, os.Chmod(path, mode))
	}
	for name, prepare := range map[string]func(dir string){
		"read-only, empty": func(dir string) { checkFixture(t, os.Chmod(dir, 0o500)) },
		"read-only, with token": func(dir string) {
			writeToken(dir, 0o600)
			checkFixture(t, os.Chmod(dir, 0o500))
		},
		"token readable by all":   func(dir string) { writeToken(dir, 0o644) },
		"token readable by group": func(dir string) { writeToken(dir, 0o640) },
	} {
		dir := t.TempDir()
		prepare(dir)
		t.Cleanup(func() { checkFixture(t, os.Chmod(dir, 0o700)) })
		if err := use(dir); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "setup-token")) {
			t.Errorf("%s: %v", name, err)
		}
	}
	dir := t.TempDir()
	writeToken(dir, 0o600)
	if err := use(dir); err != nil {
		t.Fatalf("a private token: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "setup-token"))
	checkFixture(t, err)
	if strings.TrimSpace(string(b)) != token {
		t.Fatalf("the private token was replaced: %q", b)
	}

	// An exposed token: the start names the recovery, and following it (the command with --rotate, as the image's
	// entrypoint runs it) writes a new private token, and the next start takes it.
	dir = t.TempDir()
	writeToken(dir, 0o644)
	err = use(dir)
	if err == nil || !strings.Contains(err.Error(), identity.SetupCommand+" --rotate") {
		t.Fatalf("the exposed file's recovery: %v", err)
	}
	fresh, err := identity.SetupToken(context.Background(), a.pool, filepath.Join(dir, "setup-token"), true)
	if err != nil || fresh == token {
		t.Fatalf("rotate: %q %v", fresh, err)
	}
	fi, err := os.Stat(filepath.Join(dir, "setup-token"))
	checkFixture(t, err)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("the replacement's mode: %v", fi.Mode())
	}
	if err := use(dir); err != nil {
		t.Fatalf("the start after the recovery: %v", err)
	}
}

// A setup whose request goes away is seen through: cut off before it writes its Admin, it keeps nothing and the same
// token works on retry; cut off at its commit, the Admin is kept and the token is spent. The file goes only once the
// Admin is kept.
func TestAnInterruptedSetupNeverSpendsTheTokenWithoutAnAdmin(t *testing.T) {
	t.Parallel()
	cut := func(a *app, hold string) {
		a.t.Helper()
		reached, release := a.holdQuery(hold)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			b, _ := json.Marshal(map[string]string{"token": a.setupToken(), "email": adminEmail, "password": adminPass})
			req, _ := http.NewRequestWithContext(ctx, "POST", a.url+"/api/setup", bytes.NewReader(b))
			if res, err := http.DefaultClient.Do(req); err == nil {
				res.Body.Close()
			}
		}()
		<-reached
		cancel()
		<-done
		time.Sleep(100 * time.Millisecond) // the server sees the connection close, which nothing says
		release()
	}
	t.Run("before the Admin", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		token := a.setupToken()
		cut(a, "CountPeople")
		if r := a.do("POST", "/api/setup", map[string]string{"token": token, "email": adminEmail, "password": adminPass}); r.status != 201 {
			t.Fatalf("the retry with the same token: %d %v", r.status, r.body)
		}
	})
	t.Run("at the commit", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		cut(a, "commit after CreatePerson")
		eventually(t, "the setup committed and its file gone", func() bool {
			_, err := os.Stat(a.setupFile())
			return a.do("GET", "/api/setup", nil).body["needed"] == false && errors.Is(err, os.ErrNotExist)
		})
		if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass}); r.status != 200 {
			t.Fatalf("the Admin made by the cut-off setup: %d", r.status)
		}
	})
}
