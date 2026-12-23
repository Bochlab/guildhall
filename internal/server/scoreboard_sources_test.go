package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// deployKey launches Range Unit key of slug for the person and finishes its deploy.
func (a *app) deployKey(cookie, ludusUser, slug, key string) {
	a.t.Helper()
	r := a.launchUnit(cookie, slug, key)
	if r.status != 202 {
		a.t.Fatalf("launch %s: %d %v", key, r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, ludusUser).RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
}

// attemptSettled waits until the person's Attempt id at unit key is graded. A pass graded late ends the person's newer
// open session of the unit, so a launch made before then could be refused.
func (a *app) attemptSettled(cookie, slug, key string, id any) {
	a.t.Helper()
	eventually(a.t, "the Attempt graded", func() bool {
		for _, x := range sliceOf(unitByKey(a.learn(cookie, slug).body, key)["attempts"]) {
			if x := x.(map[string]any); x["id"] == id && x["gradedAt"] != nil {
				return true
			}
		}
		return false
	})
}

// A CTF ranks the same way whether its Course is generated or composed from a publisher's ZIP: best points per
// unit capped at the unit's worth, a tie to who got there first, and a fresh board once the Assignment gives a new version. A self-reported
// grade is refused and changes nothing.
func TestACTFRanksTheSameForBothSources(t *testing.T) {
	t.Parallel()
	for _, src := range []struct {
		name, key    string
		files        func(t *testing.T, points int) map[string]string
		full         map[string]string
		worth, lower int
	}{
		{"generated", "one", func(t *testing.T, big int) map[string]string {
			f := ctfCourse()
			f["course.yml"] = strings.Replace(f["course.yml"], "points: 20", fmt.Sprintf("points: %d", big), 1)
			return f
		}, map[string]string{"small": "abc", "big": "def"}, 30, 5},
		{"composed", "flag", func(t *testing.T, points int) map[string]string {
			return map[string]string{"cmi5.zip": publisherZip(t), "flag.md": "Find it.\n",
				"course.yml": strings.Replace(sidecar, "points: 5", fmt.Sprintf("points: %d", points), 1)}
		}, map[string]string{"f": "secret-canary"}, 5, 3},
	} {
		t.Run(src.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			alice := a.addPerson("alice@example.com", false, false) // guildhallp2
			bob := a.addPerson("bob@example.com", false, false)     // guildhallp3
			a.approvedKali(admin)
			start := 20
			if src.name == "composed" {
				start = 5
			}
			a.writeCourse("capture", src.files(t, start))
			v1 := a.submitFolder(admin, "capture")
			if r := a.approveCourse(admin, v1); r.status != 200 {
				t.Fatalf("approve v1: %d %v", r.status, r.body)
			}
			if r := a.setScoreboard(admin, v1, true); r.status != 204 {
				t.Fatalf("scoreboard on: %d %v", r.status, r.body)
			}
			r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture",
				"personIds": []any{a.personID(admin, "alice@example.com"), a.personID(admin, "bob@example.com")}})
			if r.status != 201 {
				t.Fatalf("assign: %d %v", r.status, r.body)
			}
			board := func(want string) {
				t.Helper()
				eventually(t, "the board "+want, func() bool {
					_, b := a.boards(alice, "capture")
					return len(b) == 1 && strings.HasSuffix(b[0], want)
				})
			}
			a.deployKey(alice, "guildhallp2", "capture", src.key)
			a.deployKey(bob, "guildhallp3", "capture", src.key)
			for _, who := range []string{alice, bob} { // equal points: the first to get there ranks first
				s := a.submitUnit(who, "capture", src.key, src.full)
				if s.status != 202 {
					t.Fatalf("submit: %d %v", s.status, s.body)
				}
				eventually(t, "graded", func() bool {
					_, b := a.boards(alice, "capture")
					return len(b) == 1 && strings.Contains(b[0], fmt.Sprintf(" alice@example.com:%d*", src.worth))
				})
				a.attemptSettled(who, "capture", src.key, s.body["id"])
			}
			board(fmt.Sprintf(" alice@example.com:%d* bob@example.com:%d", src.worth, src.worth))
			xp := [2]float64{a.xp(alice), a.xp(bob)}

			// A self-reported grade is refused; the board and XP stay.
			l := a.rangeLaunch(alice, "capture", src.key, "")
			if f := a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), map[string]any{"action": newAction(), "answers": src.full,
				"passed": true, "points": 999}, "Cookie", alice); f.status != 400 {
				t.Fatalf("a self-reported grade: %d %v", f.status, f.body)
			}

			// A move to a new version starts a fresh board, and takes no XP back.
			a.writeCourse("capture", src.files(t, src.lower))
			v2 := a.submitFolder(admin, "capture")
			if r := a.approveCourse(admin, v2); r.status != 200 {
				t.Fatalf("approve v2: %d %v", r.status, r.body)
			}
			a.moved(admin, v2, r.body["id"], false)
			if _, b := a.boards(admin, "capture"); len(b) != 1 || strings.Contains(b[0], "@") {
				t.Fatalf("the Assignment's board on the new version, which nobody is on: %q", b)
			}
			board(fmt.Sprintf(" alice@example.com:%d* bob@example.com:%d", src.worth, src.worth)) // who passed stays, and keeps their board
			if got := [2]float64{a.xp(alice), a.xp(bob)}; got != xp {
				t.Fatalf("XP %v, was %v", got, xp)
			}
		})
	}
}
