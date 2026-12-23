package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// An earlier CTF version's boards keep the roster, window and evidence they had when their Assignment moved on:
// moving a member out of the Class, or removing the Assignment, changes only the current boards.
func TestAnEarlierVersionsBoardKeepsItsRoster(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.addPerson("bob@example.com", false, false)
	aid, bid := a.personID(admin, "alice@example.com"), a.personID(admin, "bob@example.com")
	r := a.newClass(admin, "Red")
	if r.status != 201 {
		t.Fatalf("the Class: %d %v", r.status, r.body)
	}
	red := r.body["id"]
	for _, p := range []any{aid, bid} {
		if r := a.joinClass(admin, p, red); r.status/100 != 2 {
			t.Fatalf("join: %d %v", r.status, r.body)
		}
	}
	a.approvedKali(admin)
	v1 := a.privateCourse(admin, "capture", ctfCourse())
	a.setScoreboard(admin, v1, true)
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "classIds": []any{red}})
	if asg.status != 201 {
		t.Fatalf("assign: %d %v", asg.status, asg.body)
	}
	a.deployUnit(alice, "guildhallp2", "capture")
	al := a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
	want := []string{fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", al["id"]), al["id"]), "2 bob@example.com 0 <nil>"}
	if got := a.ranked(admin, "capture", nil, nil); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("v1's board: %v, want %v", got, want)
	}
	v2 := a.newVersion(admin, "capture", func() map[string]string { f := ctfCourse(); f["one.md"] = "Find them again.\n"; return f }())
	a.moved(admin, v2, asg.body["id"], false)
	if r := a.joinClass(admin, aid, 0); r.status/100 != 2 {
		t.Fatalf("alice leaves: %d %v", r.status, r.body)
	}
	if got := a.ranked(admin, "capture", v1, nil); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("v1's board after alice moved: %v, want %v", got, want)
	}
	if got := a.ranked(admin, "capture", nil, nil); fmt.Sprint(got) != "[1 bob@example.com 0 <nil>]" {
		t.Fatalf("the current board: %v", got)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg.body["id"]), nil, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("remove the Assignment: %d %v", r.status, r.body)
	}
	if got := a.ranked(admin, "capture", v1, asg.body["id"]); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("v1's board after its Assignment went: %v, want %v", got, want)
	}
}

// A new version reusing the unit and Check keys starts not started for who is moved to it: its Checks, marks and Submit follow its own
// Attempts, and the earlier version's are kept apart as history.
func TestANewVersionShowsOnlyItsOwnAttempts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.approvedKali(admin)
	a.privateCourse(admin, "capture", ctfCourse())
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.deployUnit(alice, "guildhallp2", "capture")
	first := a.graded(alice, "capture", map[string]string{"small": "nope"})
	v2 := a.newVersion(admin, "capture", func() map[string]string { f := ctfCourse(); f["one.md"] = "Find them again.\n"; return f }())
	a.moved(admin, v2, 0, true)
	c := a.learn(alice, "capture").body
	if fmt.Sprint(c["id"]) != fmt.Sprint(v2) {
		t.Fatalf("alice reads %v, not v2 %v", c["id"], v2)
	}
	u := a.unit(alice, "capture")
	if as, _ := u["attempts"].([]any); len(as) != 0 {
		t.Fatalf("v2 shows another version's Attempts as its own: %v", as)
	}
	ea, _ := u["earlierAttempts"].([]any)
	if len(ea) != 1 || ea[0].(map[string]any)["id"] != first["id"] {
		t.Fatalf("the earlier version's Attempts: %v", ea)
	}
}

// The Range button launches the version the page previewed: a launch naming a version the Course moved on from
// is refused before any Range is asked for, and one naming no version is refused.
func TestARangeLaunchOfAReplacedPreviewIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.approvedKali(admin)
	a.approvedBox(admin)
	v1 := a.privateCourse(admin, "capture", ctfCourse())
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	if a.learn(alice, "capture").body["id"] != v1 {
		t.Fatal("alice does not preview v1")
	}
	v2 := a.newVersion(admin, "capture", func() map[string]string {
		f := ctfCourse()
		f["course.yml"] = strings.Replace(f["course.yml"], "blueprint: kali-desktop", "blueprint: box", 1)
		return f
	}())
	a.moved(admin, v2, 0, false)
	held := len(a.ludus.Ranges())
	_, bs := a.blueprints(admin)
	kali, box := bs["kali-desktop"]["id"], bs["box"]["id"]
	if r := a.do("POST", "/api/learn/courses/capture/units/one/launch", map[string]any{"version": v1, "blueprint": kali}, "Cookie", alice); r.status != 409 || r.body["code"] != "changed" {
		t.Fatalf("a launch of the replaced preview: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/learn/courses/capture/units/one/launch", map[string]any{"blueprint": box}, "Cookie", alice); r.status != 400 {
		t.Fatalf("a launch naming no version: %d %v", r.status, r.body)
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(a.ludus.Ranges()); n != held {
		t.Fatalf("a refused launch asked Ludus for a Range: %d, was %d", n, held)
	}
	if r := a.do("POST", "/api/learn/courses/capture/units/one/launch", map[string]any{"version": v2, "blueprint": box}, "Cookie", alice); r.status != 202 || r.body["blueprint"] != "box" {
		t.Fatalf("a launch of the version shown: %d %v", r.status, r.body)
	}
}

// A page whose items went (the export expired and another export's start deleted it between reading the export
// and its items) is never complete: it is refused as an export Guildhall no longer keeps.
func TestAShortExportPageIsNeverComplete(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.publicCourse(admin, "qz", quizCourse("Quiz"))
	a.answerAU(trainee, "qz", "practice", "x")
	st, x, b := a.startExport(admin, "results", map[string]any{})
	if st/100 != 2 || x.Total == 0 {
		t.Fatalf("the export: %d %s", st, b)
	}
	// Setup: between the export's read and its items' read, another export's start deleted the expired items.
	a.sql("DELETE FROM record_export_items WHERE export_id = $1", x.ID)
	st, body := a.rawGet(fmt.Sprintf("/api/records/exports/%d?limit=10&after=0", x.ID), admin)
	if st != 404 || strings.Contains(string(body), `"complete":true`) {
		t.Fatalf("a page with its items gone: %d %s", st, body)
	}
}
