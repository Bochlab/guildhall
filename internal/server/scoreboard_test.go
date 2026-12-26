package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func ctfCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Capture
style: ctf
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    pass_mark: 0.3
    checks:
      - {key: small, kind: flag, description: The small flag, points: 10, answer: abc}
      - {key: big, kind: flag, description: The big flag, points: 20, answer: def}
`,
		"one.md": "Find them.\n",
	}
}

// deployUnit launches the Range Unit "one" of slug for the person and finishes its deploy.
func (a *app) deployUnit(cookie, ludusUser, slug string) {
	a.t.Helper()
	r := a.launchUnit(cookie, slug, "one")
	if r.status != 202 {
		a.t.Fatalf("launch the unit: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, ludusUser).RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
}

func (a *app) setScoreboard(cookie string, id any, on bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/courses/%v/scoreboard", id), map[string]any{"on": on}, "Cookie", cookie)
}

// boards is the scoreboards the person sees on a Course, each written as its ranking: name:points, best first.
func (a *app) boards(cookie, slug string) (int, []string) {
	a.t.Helper()
	status, list := a.list(cookie, "/api/learn/courses/"+slug+"/scoreboards")
	var out []string
	for _, b := range list {
		var rows []string
		for _, e := range b["entries"].([]any) {
			e := e.(map[string]any)
			row := fmt.Sprintf("%v:%v", e["name"], e["points"])
			if e["you"] == true {
				row += "*"
			}
			rows = append(rows, row)
		}
		out = append(out, fmt.Sprintf("%v/%v %s", b["classes"], b["total"], strings.Join(rows, " ")))
	}
	return status, out
}

func TestACTFAssignmentRanksItsPeopleByBestPointsThenWhoGotThereFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)     // guildhallp3
	erin := a.addPerson("erin@example.com", false, false)   // guildhallp4
	carol := a.addPerson("carol@example.com", false, false) // guildhallp5
	dave := a.addPerson("dave@example.com", false, false)   // guildhallp6
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	id := a.privateCourse(admin, "capture", ctfCourse())
	plain := a.privateCourse(admin, "one-flag", oneFlagCourse())
	red := a.newClass(admin, "Red").body["id"]
	for _, e := range []string{"alice@example.com", "bob@example.com", "erin@example.com"} {
		a.joinClass(admin, a.personID(admin, e), red)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "classIds": []any{red}})
	a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "carol@example.com")}})
	a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{a.personID(admin, "alice@example.com")}})

	// Off by default: no scoreboard.
	if c := a.learn(alice, "capture").body; c["scoreboard"] != false {
		t.Fatalf("the Course before the switch: %v", c)
	}
	if status, bs := a.boards(alice, "capture"); status != 200 || len(bs) != 0 {
		t.Fatalf("scoreboards before the switch: %d %v", status, bs)
	}
	courses := func() map[string]any {
		_, list := a.list(admin, "/api/courses")
		for _, c := range list {
			if c["id"] == id {
				return c
			}
		}
		return nil
	}
	if c := courses(); c["scoreboard"] != false {
		t.Fatalf("the managed Course before the switch: %v", c)
	}

	// Only staff switch it, and only for a CTF.
	if r := a.setScoreboard(alice, id, true); r.status != 403 {
		t.Fatalf("a Trainee switches the scoreboard: %d %v", r.status, r.body)
	}
	if r := a.setScoreboard(admin, plain, true); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "only a CTF has a Scoreboard") {
		t.Fatalf("a scoreboard for a Course that is no CTF: %d %v", r.status, r.body)
	}
	if r := a.setScoreboard(instructor, id, true); r.status != 204 {
		t.Fatalf("switch the scoreboard on: %d %v", r.status, r.body)
	}
	if c := courses(); c["scoreboard"] != true {
		t.Fatalf("the managed Course after the switch: %v", c)
	}
	if c := a.learn(alice, "capture").body; c["scoreboard"] != true {
		t.Fatalf("the Course after the switch: %v", c)
	}
	if acts := a.auditActions(); !slices.Contains(acts, "catalog.course_scoreboard") {
		t.Fatalf("no audit line for the switch: %v", acts)
	}

	// Bob gets every point first; Alice gets as many later, then does worse, which her best Attempt outlasts.
	a.deployUnit(alice, "guildhallp2", "capture")
	a.graded(alice, "capture", map[string]string{"small": "abc"})
	a.deployUnit(bob, "guildhallp3", "capture")
	a.graded(bob, "capture", map[string]string{"small": "abc", "big": "def"})
	a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
	a.graded(alice, "capture", map[string]string{"small": "nope"})

	want := "[[Red]/30 bob:30 alice:30* erin:0]"
	if _, bs := a.boards(alice, "capture"); fmt.Sprint(bs) != want {
		t.Fatalf("Alice's scoreboard:\n got %v\nwant %v", bs, want)
	}
	// A learner reads names and no address, not even their own; staff read whose each entry is.
	_, theirs := a.list(alice, "/api/learn/courses/capture/scoreboards")
	if strings.Contains(fmt.Sprint(theirs), "@") {
		t.Fatalf("a learner reads an address: %v", theirs)
	}
	_, staffs := a.list(instructor, "/api/learn/courses/capture/scoreboards")
	if !strings.Contains(fmt.Sprint(staffs), "email:bob@example.com") {
		t.Fatalf("staff read no address: %v", staffs)
	}
	// Carol is on another Assignment of the same CTF: her own board, nobody from Red on it.
	if _, bs := a.boards(carol, "capture"); fmt.Sprint(bs) != "[[]/30 carol:0*]" {
		t.Fatalf("Carol's scoreboard: %v", bs)
	}
	// A new Assignment is a new event: what Bob did before it was made does not count on it.
	a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "bob@example.com")}})
	if _, bs := a.boards(bob, "capture"); fmt.Sprint(bs) != "[[]/30 bob:0* [Red]/30 bob:30* alice:30 erin:0]" {
		t.Fatalf("Bob's scoreboards after a new Assignment: %v", bs)
	}
	// Staff see every Assignment's.
	if _, bs := a.boards(instructor, "capture"); len(bs) != 3 {
		t.Fatalf("staff see the scoreboards: %v", bs)
	}
	// Nobody outside an Assignment sees one, even of a Public CTF.
	if status, _ := a.boards(dave, "capture"); status != 404 {
		t.Fatalf("a Private CTF's scoreboards to someone not given it: %d", status)
	}
	a.setVisibility(admin, id, true)
	if status, bs := a.boards(dave, "capture"); status != 200 || len(bs) != 0 {
		t.Fatalf("a Public CTF's scoreboards to someone on no Assignment: %d %v", status, bs)
	}
	// Leaving the Class takes Erin off the board at once.
	a.leaveClass(admin, a.personID(admin, "erin@example.com"), red)
	if _, bs := a.boards(erin, "capture"); len(bs) != 0 {
		t.Fatalf("Erin's scoreboards after leaving the Class: %v", bs)
	}
	// No other Course has one.
	if status, bs := a.boards(alice, "one-flag"); status != 200 || len(bs) != 0 || a.learn(alice, "one-flag").body["scoreboard"] != false {
		t.Fatalf("a scoreboard on a Course that is no CTF: %d %v", status, bs)
	}

	// Switched off, it is gone.
	if r := a.setScoreboard(admin, id, false); r.status != 204 {
		t.Fatalf("switch the scoreboard off: %d %v", r.status, r.body)
	}
	if _, bs := a.boards(bob, "capture"); len(bs) != 0 {
		t.Fatalf("scoreboards once off: %v", bs)
	}
}
