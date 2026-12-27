package server_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bochlab/guildhall/internal/backup"
	"github.com/Bochlab/guildhall/internal/db"
)

func holds(s, part string) bool { return part != "" && strings.Contains(s, part) }

// While one write transaction stays open, what only reads still answers at once: a page, a Course, readiness and the
// checks a sign-in makes before its login is kept. A write waits, and one that waited too long says so and changes nothing.
func TestReadsDoNotWaitForAWrite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())

	open, letGo, saved := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	release := sync.OnceFunc(func() { close(letGo) })
	t.Cleanup(release)
	go func() {
		saved <- a.pool.Write(context.Background(), func(q *db.Queries) error {
			err := q.SetAvatar(context.Background(), db.SetAvatarParams{ID: 1, Avatar: "fox"})
			close(open)
			<-letGo
			return err
		})
	}()
	<-open
	began := time.Now()
	for _, path := range []string{"/api/ready", "/api/me", "/api/learn/courses", "/api/learn/courses/flags", "/api/ranges"} {
		if r := a.do("GET", path, nil, "Cookie", trainee); r.status != 200 {
			t.Errorf("%s: %d %v", path, r.status, r.body)
		}
	}
	if took := time.Since(began); took > time.Second {
		t.Errorf("the reads took %v beside a write", took)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := a.pool.Write(ctx, func(*db.Queries) error { return errors.New("it ran beside another") }); !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, db.ErrBusy) {
		t.Errorf("a second write: %v", err)
	}
	signedIn := make(chan resp, 1)
	go func() {
		signedIn <- a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass})
	}()
	a.waitForWriter() // the right password has been checked, and the login waits to be kept
	release()
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if r := <-signedIn; r.status != 200 {
		t.Fatalf("a sign-in that waited for the write: %d %v", r.status, r.body)
	}
}

// Two processes take turns to write, as Guildhall and its setup-token command do.
func TestTwoProcessesTakeTurnsToWrite(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	one, _ := a.openDB()
	two, _ := a.openDB()
	a.sql("INSERT INTO classes (name, key) VALUES ('0', '0')")
	errs := make(chan error, 2)
	for _, pool := range []*db.DB{one, two} {
		go func() {
			for range 50 {
				if err := pool.Tx(context.Background(), func(tx *db.Tx) error {
					var n int
					if err := tx.QueryRowContext(context.Background(), "SELECT CAST(name AS integer) FROM classes").Scan(&n); err != nil {
						return err
					}
					_, err := tx.ExecContext(context.Background(), "UPDATE classes SET name = $1", fmt.Sprint(n+1))
					return err
				}); err != nil {
					errs <- err
					return
				}
			}
			errs <- nil
		}()
	}
	if err := errors.Join(<-errs, <-errs); err != nil {
		t.Fatal(err)
	}
	if got := a.dbRows("SELECT name FROM classes"); !slices.Equal(got, []string{"100"}) {
		t.Fatalf("after 100 additions: %v", got)
	}
}

// twoSchemas is this Guildhall's schema and a later one, with step appended to the current files.
func twoSchemas(t *testing.T, step string) fstest.MapFS {
	t.Helper()
	dir := os.DirFS("../db/schema")
	files, err := fs.Glob(dir, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	schema := fstest.MapFS{}
	for _, file := range files {
		data, err := fs.ReadFile(dir, file)
		if err != nil {
			t.Fatal(err)
		}
		schema[file] = &fstest.MapFile{Data: data}
	}
	schema[fmt.Sprintf("%04d_next.sql", len(files)+1)] = &fstest.MapFile{Data: []byte(step)}
	return schema
}

// A later release's steps run at its first start, all of them or none, and only once.
func TestALaterSchemaIsReachedInOneStepOrNotAtAll(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.sql("INSERT INTO classes (name, key) VALUES ('SOC', 'soc')")
	broken := twoSchemas(t, "ALTER TABLE classes ADD COLUMN room text NOT NULL DEFAULT 'B12';\nINSERT INTO nowhere VALUES (1);")
	a.pool.UseSchema(broken)
	if err := a.pool.Migrate(t.Context()); err == nil {
		t.Fatal("a broken step passed")
	}
	if got := a.dbRows("SELECT * FROM schema_version"); !slices.Equal(got, []string{fmt.Sprint(len(broken) - 1)}) {
		t.Fatalf("the version after a broken step: %v", got)
	}
	a.pool.UseSchema(twoSchemas(t, "ALTER TABLE classes ADD COLUMN room text NOT NULL DEFAULT 'B12';"))
	for range 2 {
		if err := a.pool.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.dbRows("SELECT name, room FROM classes"); len(got) != 1 || !holds(got[0], "SOC") || !holds(got[0], "B12") {
		t.Fatalf("the rows after the step: %v", got)
	}
}

// A database with a table that is not this Guildhall's, such as one of 0.7.1 or another program's, is left as it is.
func TestADatabaseOfAnotherProgramIsLeftAlone(t *testing.T) {
	t.Parallel()
	for name, table := range map[string]string{"another program's": "notes", "release 0.7.1's": "goose_db_version"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newEmptyApp(t)
			a.open()
			a.sql("CREATE TABLE " + table + " (id integer)")
			if err := a.pool.Migrate(t.Context()); !errors.Is(err, db.ErrOtherSchema) {
				t.Fatalf("a database with only %s: %v", table, err)
			}
			if got, err := a.pool.Tables(t.Context(), a.pool); err != nil || !slices.Equal(got, []string{table}) {
				t.Fatalf("its tables now: %v %v", got, err)
			}
			a.sql("DROP TABLE " + table)
			if err := a.pool.Migrate(t.Context()); err != nil {
				t.Fatal(err)
			}
			a.sql("CREATE TABLE " + table + " (id integer)")
			if err := a.pool.Migrate(t.Context()); !errors.Is(err, db.ErrOtherSchema) || !holds(err.Error(), table) {
				t.Fatalf("Guildhall's database with %s beside its tables: %v", table, err)
			}
		})
	}
}

// A backup of this release goes into a later one, whose steps then run on what it held.
func TestABackupRestoresIntoALaterSchema(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.newClass(admin, "SOC")
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup: %s", errs)
	}
	b := newEmptyApp(t)
	b.open()
	next := twoSchemas(t, "ALTER TABLE classes ADD COLUMN room text NOT NULL DEFAULT '';\nUPDATE classes SET room = name || ' room';")
	b.pool.UseSchema(next)
	if _, err := backup.Restore(t.Context(), b.pool, b.dataDir, bytes.NewReader(file)); err != nil {
		t.Fatal(err)
	}
	if got := b.dbRows("SELECT room FROM classes"); len(got) != 1 || !holds(got[0], "SOC room") {
		t.Fatalf("the Classes: %v", got)
	}
	if got := b.dbRows("SELECT * FROM schema_version"); !slices.Equal(got, []string{fmt.Sprint(len(next))}) {
		t.Fatalf("the version: %v", got)
	}
}

// A backup holds no word of its engine: one of Postgres goes into SQLite and back, with every row as it was.
func TestABackupMovesBetweenEngines(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "one-flag", carryCourse("One", "kali-desktop"))
	a.passOne(trainee, "guildhallp2", "one-flag")
	a.rg.Stop(t.Context())
	code, file, errs := a.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup: %s", errs)
	}

	lite := newEmptyApp(t)
	lite.dbURL = "" // on either engine's run
	if code, _, errs := lite.backupCmd(file, "restore"); code != 0 {
		t.Fatalf("restore into SQLite: %s", errs)
	}
	code, again, errs := lite.backupCmd(nil, "backup")
	if code != 0 {
		t.Fatalf("backup of SQLite: %s", errs)
	}
	b := newEmptyApp(t)
	if code, _, errs := b.backupCmd(again, "restore"); code != 0 {
		t.Fatalf("restore: %s", errs)
	}
	b.open()
	was, is := a.everyRow(), b.everyRow()
	for _, name := range []string{"people", "attempts", "cmi5_statements", "registrations", "course_files", "audit_events", "ranges"} {
		if len(was[name]) == 0 || !slices.Equal(was[name], is[name]) {
			t.Errorf("%s:\n%s\n%s", name, strings.Join(was[name], "\n"), strings.Join(is[name], "\n"))
		}
	}
	// New rows get numbers no row had.
	b.start()
	if id := b.personID(b.mustLogin(adminEmail, adminPass), "trainee@example.com"); id == nil {
		t.Fatal("the Trainee is gone")
	}
	b.addPerson("later@example.com", false, false)
}

// A Submit sent as an Instructor ends the Exam and signs it off: the sign-off counts the Attempt or refuses until it is graded, or
// the Submit is refused; never an Attempt that came after the result.
func TestASubmitAndASignOffAtOnceAreOrdered(t *testing.T) {
	t.Parallel()
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			instructor := a.addPerson("instructor@example.com", false, true)
			tid := a.personID(admin, "trainee@example.com")
			_, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
			a.examUnitDeployed(trainee, "guildhallp2", "one")
			l := a.rangeLaunch(trainee, "exam", "one", "")
			a.holdGrades()
			go1 := make(chan struct{})
			sub, sign := make(chan resp, 1), make(chan resp, 1)
			go func() { <-go1; sub <- a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "abc"}) }()
			go func() {
				<-go1
				if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/people/%v/end", asg, tid), nil, "Cookie", instructor); r.status/100 != 2 {
					t.Errorf("end the Exam: %d %v", r.status, r.body)
				}
				sign <- a.signOff(instructor, asg, tid, "failed", "")
			}()
			close(go1)
			s, o := <-sub, <-sign
			if s.status == 202 && o.status == 204 {
				t.Fatalf("an ungraded Submit and a sign-off both went through: %v %v", s.body, o.body)
			}
			if s.status != 202 && o.status != 204 {
				t.Fatalf("neither went through: %d %v, %d %v", s.status, s.body, o.status, o.body)
			}
		})
	}
}

// A Course retired while an Assignment of it waits for its turn to write is not assigned.
func TestARetirementBeforeAnAssignmentThatWaitedRefusesIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	id := a.privateCourse(admin, "flags", flagCourse())
	reached, release := a.holdQuery("turn")
	got := make(chan resp, 1)
	go func() {
		got <- a.assign(admin, map[string]any{"kind": "course", "slug": "flags", "personIds": []any{tid}})
	}()
	a.awaitHold(reached, got)
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", id), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	release()
	if r := <-got; r.status/100 != 4 || a.count("SELECT count(*) FROM assignments") != 0 {
		t.Fatalf("an Assignment of a Course retired before it was written: %d %v", r.status, r.body)
	}
}
