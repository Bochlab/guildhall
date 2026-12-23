package server_test

import (
	"strings"
	"testing"
)

// A sitting signed off with no launch at all gets its registration with the sign-off, and no session in it: the signed
// results are facts there, once each, and a failed one waives nothing.
func TestASittingWithNoLaunchGetsARegistrationAndNoSession(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	_, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	if r := a.endExam(instructor, asg, tid); r.status != 204 {
		t.Fatalf("end: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "failed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	_, st := a.signed()
	if len(a.statements()) != 3 || len(st) != 2 || st[0].verb != "scored" || st[1].verb != "scored" || st[0].reg != st[1].reg ||
		get(st[0].body, "object", "id") == get(st[1].body, "object", "id") {
		t.Fatalf("the sign-off's statements: %v", st)
	}
	if n := a.registrations(); n != 1 || len(a.launches()) != 0 {
		t.Fatalf("%d registrations, launches %v", n, a.launches())
	}
}

// Two sign-offs at once: one is taken, the other refused, and one set of signed results goes out.
func TestRacingSignOffsSignOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examTaken(admin, trainee, courseID, tid)
	got := make(chan int, 2)
	for _, result := range []string{"passed", "failed"} {
		go func() { got <- a.signOff(instructor, asg, tid, result, "").status }()
	}
	x, y := <-got, <-got
	if min(x, y) != 204 || max(x, y) != 409 {
		t.Fatalf("the two sign-offs: %d %d", x, y)
	}
	if _, f := a.signed(); len(f) != 2 {
		t.Fatalf("%d signed results", len(f))
	}
}

// A CTF's Scoreboard ranks Attempts on the version its Assignment gives only: a move to a new one starts a fresh board.
func TestACTFBoardCountsItsCurrentVersionOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.approvedKali(admin)
	f := ctfCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "pass_mark: 0.3", "pass_mark: 1", 1) // she has not passed, so she can be moved
	v1 := a.privateCourse(admin, "capture", f)
	if r := a.setScoreboard(admin, v1, true); r.status != 204 {
		t.Fatalf("scoreboard on: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.deployUnit(alice, "guildhallp2", "capture")
	a.graded(alice, "capture", map[string]string{"big": "def"})
	if _, b := a.boards(alice, "capture"); len(b) != 1 || !strings.HasSuffix(b[0], "alice@example.com:20*") {
		t.Fatalf("the board on v1: %v", b)
	}
	f["one.md"] = "Find them, again.\n"
	a.moved(admin, a.newVersion(admin, "capture", f), 0, true)
	if _, b := a.boards(alice, "capture"); len(b) != 1 || !strings.HasSuffix(b[0], "alice@example.com:0*") {
		t.Fatalf("the board on v2 before any Attempt on it: %v", b)
	}
	a.graded(alice, "capture", map[string]string{"small": "abc"})
	if _, b := a.boards(alice, "capture"); len(b) != 1 || !strings.HasSuffix(b[0], "alice@example.com:10*") {
		t.Fatalf("the board on v2: %v", b)
	}
}
