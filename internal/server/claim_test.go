package server_test

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// One worker holds a name at a time, and one that waits for several takes all of them together, or none.
func TestAClaimHoldsItsNamesUntilItIsReleased(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	one := a.pool.TryClaim("range 1")
	if one == nil || a.pool.TryClaim("range 1") != nil {
		t.Fatal("a name is not held by exactly one")
	}
	other := a.pool.TryClaim("range 2")
	if other == nil {
		t.Fatal("a claim on one Range holds another")
	}
	other.Release()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := a.pool.Claim(ctx, "a free one", "range 1"); err == nil {
		t.Fatal("a held name was taken")
	}
	if c := a.pool.TryClaim("a free one"); c == nil {
		t.Fatal("a wait that took nothing kept a name")
	} else {
		c.Release()
	}
	waited := make(chan *db.Claim, 1)
	go func() {
		c, _ := a.pool.Claim(context.Background(), "a free one", "range 1", "a free one")
		waited <- c
	}()
	time.Sleep(50 * time.Millisecond) // that it takes nothing meanwhile, only time shows
	if len(waited) != 0 {
		t.Fatal("it did not wait for the name held")
	}
	one.Release()
	both := <-waited
	if both == nil || a.pool.TryClaim("range 1") != nil || a.pool.TryClaim("a free one") != nil {
		t.Fatal("the one that waited does not hold both")
	}
	both.Release()
}

// Claims and the jobs under way are known to one process only, so a database has one server: a second is refused, or
// waits and says so, while the first runs, and starts as soon as it is gone.
func TestADatabaseHasOneServer(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	first, _ := a.openDB()
	second, _ := a.openDB()
	lost := func(err error) { t.Errorf("lost: %v", err) }
	release, err := first.Serve(t.Context(), nil, lost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Serve(t.Context(), nil, lost); !errors.Is(err, db.ErrInUse) {
		t.Fatalf("a second server on one database: %v", err)
	}
	waits, serves := make(chan struct{}, 8), make(chan func(), 1)
	go func() {
		release, err := second.Serve(t.Context(), func() { waits <- struct{}{} }, lost)
		if err != nil {
			t.Errorf("the one that waited: %v", err)
		}
		serves <- release
	}()
	<-waits
	time.Sleep(1500 * time.Millisecond) // past its next try, which comes each second and says nothing
	if len(serves) != 0 {
		t.Fatal("two serve from one database")
	}
	release()
	select {
	case release := <-serves:
		release()
	case <-time.After(5 * time.Second):
		t.Fatal("it still waits though the first is gone")
	}
}

// endHold ends the connection that has the hold on a Postgres database.
const endHold = "SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory' AND classid = 7483 AND objid = 1 AND database = (SELECT oid FROM pg_database WHERE datname = current_database())"

// On Postgres the hold is on the connection that writes. Once it is gone, as after a restart or a failover, that process
// commits nothing more, a request under way included, and is told to end; the one that waited takes over.
func TestAServerThatLostItsDatabaseWritesNothingMore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if !a.pool.Postgres() {
		t.Skip("the hold on a SQLite file ends only with its process")
	}
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	person := a.personID(admin, "trainee@example.com")
	lost := make(chan error, 8)
	if _, err := a.pool.Serve(t.Context(), nil, func(err error) { lost <- err }); err != nil {
		t.Fatal(err)
	}
	second, _ := a.openDB()
	serves := make(chan func(), 1)
	go func() {
		release, err := second.Serve(t.Context(), func() {}, func(err error) { t.Errorf("the second lost it: %v", err) })
		if err != nil {
			t.Errorf("the second: %v", err)
		}
		serves <- release
	}()

	// A browser that goes away in the middle of a write costs the hold nothing.
	gone, leave := context.WithCancel(t.Context())
	if err := a.pool.Write(gone, func(q *db.Queries) error {
		leave()
		_, err := q.CreateClass(gone, db.CreateClassParams{Name: "gone", Key: "gone"})
		return err
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a write whose request is gone: %v", err)
	}
	before := a.newClass(admin, "before")
	if before.status != 201 {
		t.Fatalf("the write after it: %d %v", before.status, before.body)
	}

	held, release := a.holdQuery("commit after SetPersonClass")
	underWay := make(chan int, 1)
	go func() { underWay <- a.joinClass(admin, person, before.body["id"]).status }()
	<-held
	if _, err := second.ExecContext(t.Context(), endHold); err != nil {
		t.Fatal(err)
	}
	release()
	if s := <-underWay; s < 500 {
		t.Errorf("the write under way was answered %d", s)
	}
	var next func()
	for i := 0; next == nil; i++ {
		if r := a.newClass(admin, fmt.Sprintf("after %d", i)); r.status < 500 {
			t.Fatalf("a write after the hold was lost: %d %v", r.status, r.body)
		}
		select {
		case next = <-serves:
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer next()
	if r := a.newClass(admin, "beside the second"); r.status < 500 {
		t.Fatalf("a write beside the second server: %d %v", r.status, r.body)
	}
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Error("the first was not told to end")
	}
	if left := a.classes(admin); len(left) != 1 || left["before"] == nil {
		t.Fatalf("the Classes: %v", left)
	} else if m := left["before"]["members"].([]any); len(m) != 0 {
		t.Fatalf("the join under way was kept: %v", m)
	}
}

// A write stuck in Postgres, here behind another program's lock, ends by itself and costs the server neither its connection
// nor its hold. One statement may take 30 seconds; bringing the schema up to date and a restore have longer.
func TestAStuckWriteEndsAndTheServerGoesOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if !a.pool.Postgres() {
		t.Skip("nothing holds up a statement on a SQLite file")
	}
	release, err := a.pool.Serve(t.Context(), nil, func(err error) { t.Errorf("lost: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	a.pool.UseSchema(twoSchemas(t, "CREATE TABLE limits AS SELECT current_setting('lock_timeout') AS a, current_setting('statement_timeout') AS b;"))
	if err := a.pool.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	limits := func(query string) (out [2]string) {
		t.Helper()
		if err := a.pool.Tx(t.Context(), func(tx *db.Tx) error { return tx.QueryRowContext(t.Context(), query).Scan(&out[0], &out[1]) }); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if l := limits("SELECT a, b FROM limits"); l != [2]string{"10min", "1h"} {
		t.Errorf("a schema step may take %v", l)
	}
	if l := limits("SELECT current_setting('lock_timeout'), current_setting('statement_timeout')"); l != [2]string{"10s", "30s"} {
		t.Errorf("any other statement may take %v", l)
	}

	admin := a.adminCookie()
	theirs, err := sql.Open("pgx", a.dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer theirs.Close()
	lock, err := theirs.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.Exec("LOCK TABLE classes IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	a.queries.mu.Lock()
	a.queries.stuck = true
	a.queries.mu.Unlock()
	began := time.Now()
	if r := a.newClass(admin, "stuck"); r.status != 503 {
		t.Errorf("the stuck write: %d %v", r.status, r.body)
	}
	if took := time.Since(began); took > 15*time.Second {
		t.Errorf("it took %v", took)
	}
	if err := a.pool.Write(t.Context(), func(q *db.Queries) error { return q.DeleteEveryOtherSession(t.Context(), nil) }); err != nil {
		t.Errorf("the next write: %v", err)
	}
	other, _ := a.openDB()
	if _, err := other.Serve(t.Context(), nil, nil); !errors.Is(err, db.ErrInUse) {
		t.Errorf("a second server: %v", err)
	}
}

// A server killed with SIGKILL holds its database no more, so the next one starts at once.
func TestAKilledServerLetsGoOfItsDatabase(t *testing.T) {
	if dir := os.Getenv("GUILDHALL_TEST_SERVE_DIR"); dir != "" { // the server to kill
		d, err := db.Open(t.Context(), os.Getenv("GUILDHALL_TEST_SERVE_URL"), dir)
		if err == nil {
			_, err = d.Serve(t.Context(), nil, func(error) {})
		}
		fmt.Println("serves:", err)
		time.Sleep(time.Minute)
		return
	}
	t.Parallel()
	a := newUnstartedApp(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestAKilledServerLetsGoOfItsDatabase$")
	cmd.Env = append(os.Environ(), "GUILDHALL_TEST_SERVE_DIR="+a.dataDir, "GUILDHALL_TEST_SERVE_URL="+a.dbURL)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	for s := bufio.NewScanner(out); s.Scan(); {
		if line, ok := strings.CutPrefix(s.Text(), "serves: "); ok {
			if line != "<nil>" {
				t.Fatal(line)
			}
			break
		}
	}
	if _, err := a.pool.Serve(t.Context(), nil, nil); !errors.Is(err, db.ErrInUse) {
		t.Fatalf("beside the running one: %v", err)
	}
	cmd.Process.Kill()
	cmd.Wait()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	release, err := a.pool.Serve(ctx, func() {}, func(error) {})
	if err != nil {
		t.Fatalf("after the kill: %v", err)
	}
	release()
}
