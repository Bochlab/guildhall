package server_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A retired CTF version that is still the Course's latest reads the boards it kept
// when it was retired, to staff and Trainees alike, whether or not the version is named: moving a member out of the
// Class afterwards changes nothing on them.
func TestARetiredLatestVersionReadsItsKeptBoards(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	bob := a.addPerson("bob@example.com", false, false)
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
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "classIds": []any{red}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.deployUnit(alice, "guildhallp2", "capture")
	al := a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
	want := []string{fmt.Sprintf("1 alice@example.com 30 %s one#%v", a.attemptAt(alice, "capture", al["id"]), al["id"]), "2 bob@example.com 0 <nil>"}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v1), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire v1: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, aid, 0); r.status/100 != 2 {
		t.Fatalf("alice leaves: %d %v", r.status, r.body)
	}
	for name, id := range map[string]any{"named": v1, "unnamed": nil} {
		if got := a.ranked(admin, "capture", id, nil); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: the retired version's board after alice moved: %v, want %v", name, got, want)
		}
	}
	if _, b := a.boards(bob, "capture"); fmt.Sprint(b) != "[[Red]/30 alice@example.com:30 bob@example.com:0*]" {
		t.Errorf("the retired version's board to bob: %v", b)
	}
}

// The Range button launches the Blueprint the page previewed. A launch naming a
// Blueprint version the unit moved on from is refused as changed before any Range slot is
// used; one naming no Blueprint is refused.
func TestARangeLaunchOfAReplacedBlueprintIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.approvedKali(admin)
	a.approvedBox(admin)
	a.privateCourse(admin, "capture", carryCourse("Capture", "box"))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	seen := unitByKey(a.learn(alice, "capture").body, "one")["blueprint"].(map[string]any)["id"]
	// A compatible revision of the same Blueprint, with more RAM, is approved: the Course holds the one it has, and its
	// next version the revision.
	p := filepath.Join(a.content, "blueprints", "box")
	os.WriteFile(filepath.Join(p, "blueprint.yml"), []byte("id: box\nname: box\nversion: 1.1.0\nconfig: range-config.yml\ndescription: A test.\n"), 0o644)
	cfg, _ := os.ReadFile(filepath.Join(p, "range-config.yml"))
	os.WriteFile(filepath.Join(p, "range-config.yml"), []byte(strings.Replace(string(cfg), "ram_gb: 2", "ram_gb: 4", 1)), 0o644)
	if r := a.submit(admin, "box"); r.status != 200 {
		t.Fatalf("submit box 1.1.0: %d %v", r.status, r.body)
	}
	vs := a.blueprintVersions(admin, "box")
	next := vs[len(vs)-1]["id"]
	for id := range a.ranges(admin) { // the test Ranges before: nobody holds more than two
		a.destroyRange(admin, id)
		a.waitGone(admin, id)
	}
	a.testDeploy(admin, next)
	if r := a.approveBlueprint(admin, next, "E"); r.status != 200 {
		t.Fatalf("approve box 1.1.0: %d %v", r.status, r.body)
	}
	a.installAll(admin)
	if held := unitByKey(a.learn(alice, "capture").body, "one")["blueprint"].(map[string]any)["id"]; held != seen {
		t.Fatalf("the Course's unit launches Range design %v, not the %v it holds", held, seen)
	}
	v2 := a.newVersion(admin, "capture", carryCourse("Capture again", "box"))
	a.moved(admin, v2, 0, false)
	now := unitByKey(a.learn(alice, "capture").body, "one")["blueprint"].(map[string]any)["id"]
	if now != next {
		t.Fatalf("v2's unit launches Range design %v, not %v", now, next)
	}
	path := "/api/learn/courses/capture/units/one/launch"
	held := len(a.ludus.Ranges())
	var before int
	a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM ranges").Scan(&before)
	if r := a.do("POST", path, map[string]any{"version": v2, "blueprint": seen}, "Cookie", alice); r.status != 409 || r.body["code"] != "changed" {
		t.Fatalf("a launch of the replaced Range design: %d %v", r.status, r.body)
	}
	if r := a.do("POST", path, map[string]any{"version": v2}, "Cookie", alice); r.status != 400 {
		t.Fatalf("a launch naming no Range design: %d %v", r.status, r.body)
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(a.ludus.Ranges()); n != held {
		t.Fatalf("a refused launch asked Ludus for a Range: %d, was %d", n, held)
	}
	var rows int
	a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM ranges").Scan(&rows)
	if rows != before {
		t.Fatalf("a refused launch used a slot: %d ranges, was %d", rows, before)
	}
	if r := a.do("POST", path, map[string]any{"version": v2, "blueprint": now}, "Cookie", alice); r.status != 202 {
		t.Fatalf("a launch of the Range design shown: %d %v", r.status, r.body)
	}
}
