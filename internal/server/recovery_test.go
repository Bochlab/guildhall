package server_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// A restore is checked on a fenced clone: Guildhall started on the restored database with GUILDHALL_FENCED calls no Ludus as
// it starts or runs, as it runs no job, while an Admin still reads every record and a person reopens the geology Course
// at the bookmark they left. A Range launch waits for a worker the clone never starts. A Preview from before is gone.
func TestAFencedCloneCallsNoOneOutside(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	carol := a.addPerson("carol@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "one-flag", carryCourse("One", "kali-desktop"))
	a.passOne(carol, "guildhallp2", "one-flag")
	a.geoAssigned(admin, "carol@example.com")
	l := a.started(carol, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("initialized: %d", r.status)
	}
	if r := a.xapi(l, "PUT", "activities/state", l.stateQuery("bookmark"), `{"page":3}`, "If-None-Match", "*"); r.status != 204 {
		t.Fatalf("bookmark: %d %q", r.status, r.body)
	}
	a.writeCourse("basics", basicsFiles())
	a.must(200, a.upload(admin, "courses/basics"))
	preview := a.pvStart(admin, "basics").body["id"].(string)
	if _, s := a.pvLaunch(admin, preview, 0, "Normal"); s.status != 200 {
		t.Fatalf("the Preview: %d %v", s.status, s.body)
	}
	_, records := a.resultRows(admin, map[string]any{}, 500)
	calls := len(a.ludus.Calls())

	a.fenced = true
	a.start()
	if _, got := a.resultRows(admin, map[string]any{}, 500); fmt.Sprint(got) != fmt.Sprint(records) {
		t.Fatalf("the records on the clone: %v\nbefore: %v", got, records)
	}
	if len(a.ludus.Calls()) != calls {
		t.Fatalf("the clone called Ludus as it started: %v", a.ludus.Calls()[calls:])
	}
	again := a.started(carol, 0)
	if bm := a.xapi(again, "GET", "activities/state", again.stateQuery("bookmark"), ""); bm.status != 200 || bm.body != `{"page":3}` {
		t.Fatalf("the bookmark on the clone: %d %q", bm.status, bm.body)
	}
	if _, s := a.pvLaunch(admin, preview, 0, "Normal"); s.status == 200 {
		t.Fatalf("a Preview from before the restore: %d %v", s.status, s.body)
	}
	if r := a.launchUnit(bob, "one-flag", "one"); r.status >= 500 {
		t.Fatalf("a Range launch on the clone: %d %v", r.status, r.body)
	}
	if r := a.submitUnit(carol, "one-flag", "one", map[string]string{"fixed": "abc"}); r.status >= 500 {
		t.Fatalf("a Submit on the clone: %d %v", r.status, r.body)
	}
	time.Sleep(time.Second) // what a worker would have done by now; a clone runs none, so nothing tells
	if got := a.ludus.Calls()[calls:]; len(got) != 0 {
		t.Fatalf("the clone called Ludus: %v", got)
	}
}

// A rollback never starts an older release on the database a newer one migrated: it refuses before changing
// anything, and the release that made the schema starts on it as before.
func TestAnOlderReleaseRefusesANewerDatabase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ctx := context.Background()
	// Setup: the schema a later release left, one migration past every one this release has.
	a.sql("UPDATE schema_version SET version = version + 1")
	if err := a.pool.Migrate(ctx); !errors.Is(err, db.ErrNewerSchema) {
		t.Fatalf("starting on a newer schema: %v", err)
	}
	a.sql("UPDATE schema_version SET version = version - 1")
	if err := a.pool.Migrate(ctx); err != nil {
		t.Fatalf("starting on its own schema: %v", err)
	}
	if len(a.people(admin)) == 0 {
		t.Fatal("no one after the refused start")
	}
}
