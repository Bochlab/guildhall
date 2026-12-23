package server_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// holdGrades keeps every Attempt submitted from now on grading (its grade fails and is retried) until releaseGrades.
func (a *app) holdGrades() {
	a.t.Helper()
	a.letGrades = a.failQuery("GradeAttempt", "grading held")
}

// releaseGrades lets the held grades through and waits until person's Attempts are all graded.
func (a *app) releaseGrades(person any) {
	a.t.Helper()
	a.letGrades()
	a.sql("UPDATE jobs SET run_at = $1 WHERE kind = 'grade'", db.At(time.Now()))
	a.waitGraded(person)
}

// waitGraded waits until person's Attempts are all graded.
func (a *app) waitGraded(person any) {
	a.t.Helper()
	eventually(a.t, "the held grades", func() bool {
		var n int
		a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM attempts WHERE person_id = $1 AND graded_at IS NULL", person).Scan(&n)
		return n == 0
	})
}

// lastAttempt is person's newest Attempt.
func (a *app) lastAttempt(person any) int64 {
	a.t.Helper()
	var id int64
	if err := a.pool.QueryRowContext(context.Background(), "SELECT max(id) FROM attempts WHERE person_id = $1", person).Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return id
}

// bobsTen checks that a board's rows are alice's want row and then bob with 10 points from Attempt id at some time.
func bobsTen(t *testing.T, what string, got []string, alice string, id int64) {
	t.Helper()
	if len(got) != 2 || got[0] != alice || !strings.HasPrefix(got[1], "2 bob@example.com 10 ") || strings.Contains(got[1], "<nil>") ||
		!strings.HasSuffix(got[1], fmt.Sprintf(" one#%d", id)) {
		t.Fatalf("%s: %v, want %q then bob's 10 from Attempt %d", what, got, alice, id)
	}
}

// A CTF version's board, once the version is retired or its Assignment moved to the next, is made from what it kept, whatever later
// happens to its Assignment: once the Assignment is removed alice keeps her score with its source and time, and bob's
// Attempt graded late still counts on it, also after a restart.
func TestAnArchivedBoardOutlivesItsAssignment(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"retire", "replace"} {
		t.Run(shape, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			alice := a.addPerson("alice@example.com", false, false)
			bob := a.addPerson("bob@example.com", false, false)
			aid, bid := a.personID(admin, "alice@example.com"), a.personID(admin, "bob@example.com")
			a.approvedKali(admin)
			v1 := a.privateCourse(admin, "capture", ctfCourse())
			a.setScoreboard(admin, v1, true)
			asg := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{aid, bid}})
			if asg.status != 201 {
				t.Fatalf("assign: %d %v", asg.status, asg.body)
			}
			a.deployUnit(alice, "guildhallp2", "capture")
			a.deployUnit(bob, "guildhallp3", "capture")
			al := a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
			want := fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", al["id"]), al["id"])
			a.holdGrades()
			if r := a.submitUnit(bob, "capture", "one", map[string]string{"small": "abc"}); r.status != 202 {
				t.Fatalf("bob's submit: %d %v", r.status, r.body)
			}
			b := a.lastAttempt(bid)
			if shape == "retire" {
				if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin); r.status != 204 {
					t.Fatalf("retire v1: %d %v", r.status, r.body)
				}
			} else {
				a.moved(admin, a.newVersion(admin, "capture", func() map[string]string { f := ctfCourse(); f["one.md"] = "Find them again.\n"; return f }()), asg.body["id"], false)
			}
			if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg.body["id"]), nil, "Cookie", admin); r.status/100 != 2 {
				t.Fatalf("remove the Assignment: %d %v", r.status, r.body)
			}
			if got := a.ranked(admin, "capture", v1, asg.body["id"]); fmt.Sprint(got) != fmt.Sprint([]string{want, "2 bob@example.com 0 <nil>"}) {
				t.Fatalf("v1's board once its Assignment went: %v", got)
			}
			a.releaseGrades(bid)
			for range 2 {
				bobsTen(t, "v1's board after bob's late grade", a.ranked(admin, "capture", v1, asg.body["id"]), want, b)
				a.start()
			}
		})
	}
}

// A retirement or a move to the next version whose archive commits after an Attempt's late grade still counts that grade on the
// version's kept board, also after a restart.
func TestARetirementBesideALateGradeKeepsIt(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"retire", "replace"} {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			alice := a.addPerson("alice@example.com", false, false)
			bob := a.addPerson("bob@example.com", false, false)
			aid, bid := a.personID(admin, "alice@example.com"), a.personID(admin, "bob@example.com")
			a.approvedKali(admin)
			v1 := a.privateCourse(admin, "capture", ctfCourse())
			a.setScoreboard(admin, v1, true)
			asg := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{aid, bid}})
			if asg.status != 201 {
				t.Fatalf("assign: %d %v", asg.status, asg.body)
			}
			a.deployUnit(alice, "guildhallp2", "capture")
			a.deployUnit(bob, "guildhallp3", "capture")
			al := a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
			want := fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", al["id"]), al["id"])
			grading, grade := a.holdQuery("GetAttempt") // the first read of the job that grades
			if r := a.submitUnit(bob, "capture", "one", map[string]string{"small": "abc"}); r.status != 202 {
				t.Fatalf("bob's submit: %d %v", r.status, r.body)
			}
			<-grading
			b := a.lastAttempt(bid)
			var v2 int64
			if shape == "replace" {
				f := ctfCourse()
				f["one.md"] = "Find them again.\n"
				a.writeCourse("capture", f)
				v2 = a.submitFolder(admin, "capture")
				if r := a.approveCourse(admin, v2); r.status != 200 {
					t.Fatalf("approve v2: %d %v", r.status, r.body)
				}
			}
			// The archive is taken; bob's grade waits for its commit.
			reached, release := a.holdQuery("commit after AddBoardArchive")
			done := make(chan resp, 1)
			go func() {
				if shape == "retire" {
					done <- a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin)
				} else {
					done <- a.moveTo(admin, v2, asg.body["id"], false)
				}
			}()
			<-reached
			grade()
			a.waitForWriter()
			release()
			a.waitGraded(bid)
			if r := <-done; r.status/100 != 2 {
				t.Fatalf("%s: %d %v", shape, r.status, r.body)
			}
			for range 2 {
				bobsTen(t, "v1's kept board", a.ranked(admin, "capture", v1, asg.body["id"]), want, b)
				a.start()
			}
		})
	}
}
