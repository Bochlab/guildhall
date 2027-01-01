package server_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/backup"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// backupCmd runs guildhall backup or restore as the operator does, and returns its exit status, stdout and stderr.
func (a *app) backupCmd(stdin []byte, args ...string) (int, []byte, string) {
	a.t.Helper()
	var out, errs bytes.Buffer
	code := backup.Main(context.Background(), args, a.dataDir, a.dbURL, bytes.NewReader(stdin), &out, &errs)
	return code, out.Bytes(), errs.String()
}

// newEmptyApp is an installation that never started: no table and empty directories. Its pool is closed until open.
func newEmptyApp(t *testing.T) *app {
	t.Helper()
	a := newUnstartedApp(t)
	if a.pool.Postgres() {
		a.sql("DROP SCHEMA public CASCADE; CREATE SCHEMA public")
	}
	a.pool.Close()
	left, err := filepath.Glob(filepath.Join(a.dataDir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range left {
		os.Remove(f)
	}
	a.cfg = ludus.Config{}
	return a
}

// open opens the database of newEmptyApp, once something is restored into it.
func (a *app) open() { a.pool, _ = a.openDB() }

// everyRow is every row of every table by the table's name, but the logins, which a backup leaves out.
func (a *app) everyRow() map[string][]string {
	a.t.Helper()
	tables, err := a.pool.Tables(a.t.Context(), a.pool)
	if err != nil {
		a.t.Fatal(err)
	}
	out := map[string][]string{}
	for _, name := range tables {
		if name != "sessions" {
			out[name] = slices.Sorted(slices.Values(a.dbRows("SELECT * FROM " + name)))
		}
	}
	return out
}

// rewrite packs the backup again with change applied to each entry; one it returns no name for goes.
func rewrite(t *testing.T, file []byte, change func(name string, body []byte) (string, []byte)) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	tr, tw := tar.NewReader(gz), tar.NewWriter(zw)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if h.Name, body = change(h.Name, body); h.Name == "" {
			continue
		}
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// A backup made while Guildhall runs brings a whole installation back in an empty one: accounts, Ranges, Courses with
// their frozen files, the drafts of the Forge, and the Ludus connection with the key file that opens its API key.
func TestABackupRestoresIntoAnEmptyInstallation(t *testing.T) {
	t.Parallel()
	a, admin := newUnconnectedApp(t)
	key := filepath.Join(a.dataDir, "secret.key")
	if err := os.WriteFile(key, []byte(a.secret), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	a.approvedCourse(admin) // with kali-desktop's test deploy
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin)
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	lease, entry, _ := a.handedOver(trainee, 0)
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("the publisher's page before: %d", r.status)
	}
	if r := a.do("POST", "/api/me/keys", map[string]any{"name": "ci", "days": 30}, "Cookie", admin); r.status != 201 {
		t.Fatalf("an API key: %d %v", r.status, r.body)
	}
	a.sql("INSERT INTO sources (url, ref, private, credential, commit_id, linked_by, created_by) VALUES ('https://git.example/x', 'main', false, $1, 'abc', 1, 'admin@example.com')", []byte{1, 2})
	a.sql("INSERT INTO test_runs (release_id, unit, person, email, range_id, state, answers, untouched, solved) SELECT id, 'one', 1, 'admin@example.com', 1, 'passed', '{}', '[]', '[]' FROM releases LIMIT 1")
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst := soc.role("Analyst")
	_, tom := soc.trainer("tom@example.com", analyst)
	a.publish(tom, soc.owner, analyst, items(2, "Basics")...)
	a.must(204, a.suggest(tom, analyst, showing(a.book(tom, analyst)), items(1, "More")...))
	a.must(204, a.do("POST", soc.at("/targets"), map[string]any{"roleId": analyst, "needs": 2}, "Cookie", soc.owner))
	_, starts := a.list(admin, "/api/forge/scenarios/choices")
	starts[0]["name"], starts[0]["description"] = "Practice", "Look around."
	a.sql("INSERT INTO work_role_scenarios (work_role_id, scenario_id) VALUES ($1, $2)", analyst, a.must(200, a.do("POST", "/api/forge/scenarios", starts[0], "Cookie", admin))["id"])
	a.must(201, a.do("POST", soc.at("/teams"), map[string]any{"name": "Night shift"}, "Cookie", soc.owner))
	a.sql("INSERT INTO work_role_people (work_role_id, person_id, state) SELECT id, 1, 'active' FROM work_roles")
	a.sql("INSERT INTO work_role_events (role_person_id, kind, by_id) SELECT id, 'assigned', 1 FROM work_role_people")
	a.sql("INSERT INTO skillbook_signatures (role_person_id, item_id, meaning, signed_by) SELECT p.id, i.id, 1, 1 FROM work_role_people p CROSS JOIN skillbook_items i")
	a.rg.Stop(t.Context()) // nothing writes between the backup and the comparison
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 || !strings.Contains(errs, "keep it private") {
		t.Fatalf("backup: %d %s", code, errs)
	}
	// It names what it read: a command that opened another database than the server's would show here.
	where := "the SQLite file " + filepath.Join(a.dataDir, "guildhall.db")
	if u, err := url.Parse(a.dbURL); err == nil && a.pool.Postgres() {
		where = "the Postgres database " + strings.Trim(u.Path, "/") + " on " + u.Host
	}
	if want := fmt.Sprintf("Backup complete: %s, accounts: %d. ", where, len(a.dbRows("SELECT id FROM people"))); !strings.HasPrefix(errs, want) {
		t.Errorf("the backup says %q, want %q", errs, want)
	}
	rewrite(t, file, func(name string, body []byte) (string, []byte) {
		if strings.Contains(name, "setup-token") || bytes.Contains(body, []byte(fakeludus.Key)) {
			t.Errorf("%s holds a setup token or the plain API key", name)
		}
		return name, body
	})

	b := newEmptyApp(t)
	if code, _, errs := b.backupCmd(file, "restore"); code != 0 || !strings.Contains(errs, "must stay stopped") {
		t.Fatalf("restore: %d %s", code, errs)
	}
	b.open()
	was, is := a.everyRow(), b.everyRow()
	if len(was["api_keys"]) == 0 || len(is["api_keys"]) != 0 {
		t.Errorf("API keys: %d before, %d restored: one deleted since the backup would work again", len(was["api_keys"]), len(is["api_keys"]))
	}
	delete(was, "api_keys")
	delete(is, "api_keys")
	if len(was) < 40 || !slices.Equal(slices.Sorted(maps.Keys(was)), slices.Sorted(maps.Keys(is))) {
		t.Fatalf("the tables: %v\nrestored: %v", slices.Sorted(maps.Keys(was)), slices.Sorted(maps.Keys(is)))
	}
	for name, rows := range was {
		if len(rows) == 0 && slices.Contains([]string{"course_people", "course_designs", "sources", "projects", "project_files", "revisions", "revision_files", "releases", "test_runs", "organizations", "organization_people", "proficiency_levels", "work_roles", "work_role_trainers", "work_role_people", "work_role_events",
			"work_role_scenarios", "skillbook_versions", "skillbook_editors", "skillbook_items", "skillbook_lines", "skillbook_signatures", "readiness_targets"}, name) {
			t.Errorf("%s has no row to restore", name)
		}
		if !slices.Equal(rows, is[name]) && name != "launches" && name != "deliveries" { // a restore ends launches
			t.Errorf("%s: %d rows, restored %d:\n%s\n%s", name, len(rows), len(is[name]), strings.Join(rows, "\n"), strings.Join(is[name], "\n"))
		}
		if len(rows) != len(is[name]) {
			t.Errorf("%s: %d rows, restored %d", name, len(rows), len(is[name]))
		}
	}
	if len(b.dbRows("SELECT * FROM sessions")) != 0 {
		t.Error("a login was restored")
	}
	if fi, err := os.Stat(filepath.Join(b.dataDir, "secret.key")); err != nil || fi.Mode() != 0o600 {
		t.Fatalf("the key file: %v %v", fi, err)
	}
	if left, _ := filepath.Glob(filepath.Join(b.dataDir, ".restore-*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	b.ludus = a.ludus
	b.start()
	// No login or launch of the backup opens anything: it may have ended since.
	for _, old := range []string{admin, trainee} {
		if r := b.do("GET", "/api/me", nil, "Cookie", old); r.status != 401 {
			t.Fatalf("a login of the backup: %d %v", r.status, r.body)
		}
	}
	if r := b.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("a launch of the backup: %d", r.status)
	}
	r := b.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		t.Fatalf("the Admin cannot sign in: %d %v", r.status, r.body)
	}
	cookie := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	if _, states := b.link(cookie); !allOK(states) {
		t.Fatalf("the Ludus connection: %v", states)
	}
	if len(b.ranges(cookie)) != 1 {
		t.Fatalf("Ranges: %v", b.ranges(cookie))
	}
	b.addPerson("later@example.com", false, false) // the ID sequences go on after the restored rows

	// It holds accounts now, so nothing is restored over it.
	if code, _, errs := b.backupCmd(file, "restore"); code != 1 || !strings.Contains(errs, "Nothing was changed") {
		t.Fatalf("over a used installation: %d %s", code, errs)
	}
}

// files are the files under dir and what they hold, and its directories, but the database's.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(dir, func(at string, d os.DirEntry, err error) error {
		if err != nil || db.IsFile(d.Name()) {
			return err
		}
		var b []byte
		if !d.IsDir() {
			b, err = os.ReadFile(at)
		}
		out[strings.TrimPrefix(at, dir)] = string(b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// Rows that do not load, or a file that cannot be put in its place, leave everything here as it was: the files too.
func TestARestoreThatFailsChangesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	checkFixture(t, os.WriteFile(filepath.Join(a.dataDir, "session.key"), []byte("the backup's"), 0o600))
	checkFixture(t, os.WriteFile(filepath.Join(a.dataDir, "zz-last"), []byte("another file"), 0o600))
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup: %d %s", code, errs)
	}
	b := newEmptyApp(t)
	key := filepath.Join(b.dataDir, "session.key")
	checkFixture(t, os.WriteFile(key, []byte("mine"), 0o600))
	fails := func(what string, file []byte) {
		t.Helper()
		data := files(t, b.dataDir)
		if code, _, errs := b.backupCmd(file, "restore"); code != 1 || !strings.Contains(errs, "Nothing was changed") {
			t.Errorf("%s: %d %s", what, code, errs)
		}
		if now := files(t, b.dataDir); !maps.Equal(now, data) {
			t.Errorf("%s: the data directory was %v and is %v", what, data, now)
		}
	}
	fails("a row that does not load", rewrite(t, file, func(name string, body []byte) (string, []byte) {
		if strings.HasPrefix(name, "db/people/") {
			body = append(body, "[1]\n"...)
		}
		return name, body
	}))
	// The second of two files has a folder's place under a file: the first, in its place already, goes back.
	checkFixture(t, os.WriteFile(filepath.Join(b.dataDir, "zz"), []byte("a file where a folder goes"), 0o600))
	fails("a folder that cannot be made", rewrite(t, file, func(name string, body []byte) (string, []byte) {
		if name == "data/zz-last" {
			name = "data/zz/last"
		}
		return name, body
	}))
	os.Remove(filepath.Join(b.dataDir, "zz"))
	if code, _, errs := b.backupCmd(file, "restore"); code != 0 {
		t.Fatalf("the same backup after that: %d %s", code, errs)
	}
	if s, _ := os.ReadFile(key); string(s) != "the backup's" {
		t.Errorf("the key is %q", s)
	}
}

// The last step can fail after it was done: the answer to the commit is lost. The files go with the rows, whichever way
// that went, and while nobody can say, or when they cannot be put back, no file that was here is deleted.
func TestARestoreKeepsTheFilesThatGoWithTheRows(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	checkFixture(t, os.WriteFile(filepath.Join(a.dataDir, "session.key"), []byte("the backup's"), 0o600))
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup: %d %s", code, errs)
	}
	lost := errors.New("the connection broke")
	for name, tc := range map[string]struct {
		at          string // the step that fails
		silent      bool   // nothing after it is answered
		block       bool   // the key cannot be put back
		key, says   string
		kept, holds bool // the key that was here is kept beside it; the accounts are there
	}{
		"committed, and the answer lost": {at: "committed", key: "the backup's", holds: true},
		"not committed":                  {at: "commit", key: "mine", says: "Nothing was changed"},
		"committed, and nobody can say":  {at: "committed", silent: true, key: "the backup's", says: "not known", kept: true, holds: true},
		"not committed, no way back":     {at: "commit", block: true, says: "not every file", kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newEmptyApp(t)
			key := filepath.Join(b.dataDir, "session.key")
			checkFixture(t, os.WriteFile(key, []byte("mine"), 0o600))
			b.open()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			silent := false
			b.pool.Hook = func(_ context.Context, query string) error {
				if silent {
					return lost
				} else if query != tc.at {
					return nil
				}
				if tc.block {
					os.Remove(key)
					checkFixture(t, os.MkdirAll(filepath.Join(key, "in the way"), 0o700))
				}
				if tc.at == "committed" && b.pool.Postgres() { // the connection is gone too
					other, _ := b.openDB()
					if _, err := other.ExecContext(ctx, endHold); err != nil {
						t.Error(err)
					}
					other.Close()
				}
				if silent = tc.silent; silent {
					cancel() // the operator does not wait for an answer
				}
				return lost
			}
			_, err := backup.Restore(ctx, b.pool, b.dataDir, bytes.NewReader(file))
			if (err == nil) != (tc.says == "") || err != nil && !strings.Contains(err.Error(), tc.says) {
				t.Errorf("it says: %v", err)
			}
			if s, _ := os.ReadFile(key); string(s) != tc.key {
				t.Errorf("the key is %q", s)
			}
			was, _ := filepath.Glob(filepath.Join(b.dataDir, ".restore-*", "*.was"))
			if left, _ := filepath.Glob(filepath.Join(b.dataDir, ".restore-*")); len(left) != len(was) || len(was) > 0 != tc.kept {
				t.Errorf("left: %v", left)
			}
			for _, f := range was {
				if s, _ := os.ReadFile(f); string(s) != "mine" || !strings.Contains(err.Error(), f) {
					t.Errorf("%s holds %q, and it says: %v", f, s, err)
				}
			}
			b.pool.Close()
			if tc.block {
				return
			}
			// The same restore again says which it was.
			code, _, errs := b.backupCmd(file, "restore")
			if tc.holds != (code == 1 && strings.Contains(errs, "this installation has accounts")) {
				t.Errorf("again: %d %s", code, errs)
			}
		})
	}
}

func TestARestoreRefusesWhatItCannotRestore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	key := make([]byte, 64<<10) // big enough that half of the backup ends inside it
	rand.Read(key)
	checkFixture(t, os.WriteFile(filepath.Join(a.dataDir, "session.key"), key, 0o600))
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup: %d %s", code, errs)
	}
	b := newEmptyApp(t)
	same := func(name string, body []byte) (string, []byte) { return name, body }
	replace := func(old, next string) func(string, []byte) (string, []byte) {
		return func(name string, body []byte) (string, []byte) {
			if name == "manifest.json" {
				body = bytes.Replace(body, []byte(old), []byte(next), 1)
			}
			return name, body
		}
	}
	refused := func(what string, file []byte, want string) {
		t.Helper()
		if code, _, errs := b.backupCmd(file, "restore"); code != 1 || !strings.Contains(errs, want) || !strings.Contains(errs, "Nothing was changed") {
			t.Errorf("%s: %d %s", what, code, errs)
		}
		left, _ := os.ReadDir(b.dataDir)
		left = slices.DeleteFunc(left, func(f os.DirEntry) bool { return db.IsFile(f.Name()) }) // the empty database
		if len(left) != 0 {
			t.Errorf("%s: left %v", what, left)
		}
	}
	refused("no backup", []byte("hello"), "not a backup of Guildhall")
	refused("half of it", file[:len(file)/2], "damaged")
	refused("without its end", rewrite(t, file, func(name string, body []byte) (string, []byte) {
		return strings.TrimSuffix(name, "end"), body
	}), "not complete")
	refused("a newer Guildhall", rewrite(t, file, replace(`"schema":`, `"schema":9`)), "newer Guildhall")
	refused("a path outside", rewrite(t, file, func(name string, body []byte) (string, []byte) {
		return strings.Replace(name, "data/", "data/../../", 1), body
	}), "holds the name")
	for _, name := range []string{"guildhall.db", "guildhall.db-wal", "guildhall.lock", "setup-token", ".hidden"} {
		refused("a file no backup holds: "+name, rewrite(t, file, func(at string, body []byte) (string, []byte) {
			if strings.HasPrefix(at, "data/") {
				at = "data/" + name
			}
			return at, body
		}), "holds the name data/"+name)
	}
	refused("an entry of no known kind", rewrite(t, file, func(at string, body []byte) (string, []byte) {
		return strings.Replace(at, "data/", "other/", 1), body
	}), "holds the name other/")

	b.open()
	release, err := b.pool.Serve(t.Context(), nil, nil) // as a running Guildhall does
	if err != nil {
		t.Fatal(err)
	}
	refused("while Guildhall runs", file, "stop Guildhall first")
	release()
	b.sql("CREATE TABLE theirs (id integer)")
	refused("a database with another program's table", file, "holds other tables")
	b.sql("DROP TABLE theirs")
	if code, _, errs := b.backupCmd(rewrite(t, file, same), "restore"); code != 0 {
		t.Errorf("and after all: %d %s", code, errs)
	}
	if code, _, errs := b.backupCmd(nil, "backup", "now"); code != 2 || !strings.Contains(errs, "usage") {
		t.Errorf("usage: %d %s", code, errs)
	}
}
