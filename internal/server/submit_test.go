package server_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// flagsRange is the Ludus Range of the flags Course's unit, deployed for its Trainee by flagsReady.
func (a *app) flagsRange() (string, string) {
	a.t.Helper()
	for _, r := range a.ludus.Ranges() {
		if strings.Contains(r.Config, "guildhall_grader") {
			return r.RangeID, r.Owner
		}
	}
	a.t.Fatal("no flags Range")
	return "", ""
}

// A retry of a graded ordinary action gets the Attempt as its Trainee sees it, never what staff see; a Submit
// names the unit and version of its page, and one that is not its launch's is refused with nothing made.
func TestASubmitAnswersTheLearnerViewAndItsBinding(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.flagsReady(admin, trainee)
	l := a.rangeLaunch(trainee, "flags", "one", "")
	version := a.learn(trainee, "flags").body["id"]
	for what, body := range map[string]map[string]any{
		"another unit":    {"action": newAction(), "unit": "two", "version": version, "answers": map[string]string{}},
		"another version": {"action": newAction(), "unit": "one", "version": version.(float64) + 1, "answers": map[string]string{}},
		"another sitting": {"action": newAction(), "unit": "one", "version": version, "assignmentId": 99, "answers": map[string]string{}},
	} {
		if r := a.do("POST", fmt.Sprintf("/api/learn/launches/%v/submit", l), body, "Cookie", trainee); r.status != 409 {
			t.Fatalf("%s: %d %v", what, r.status, r.body)
		}
	}
	if as, _ := a.unit(trainee, "flags")["attempts"].([]any); len(as) != 0 {
		t.Fatalf("a refused Submit made an Attempt: %v", as)
	}
	act := newAction()
	wrong := map[string]string{"fixed": "nope", "seeded": "nope"}
	if r := a.submitOn(trainee, l, act, wrong); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.delivered(trainee, l)
	again := a.submitOn(trainee, l, act, wrong)
	raw, _ := json.Marshal(again.body)
	for _, staff := range []string{"found", "expected", "interrupted"} {
		if strings.Contains(string(raw), "\""+staff+"\"") {
			t.Fatalf("the retry shows %s: %s", staff, raw)
		}
	}
	if again.status != 202 || again.body["gradedAt"] == nil {
		t.Fatalf("the retry: %d %v", again.status, again.body)
	}
	if r := a.traineeUnits(admin, a.learn(admin, "flags").body["id"], a.personID(admin, "trainee@example.com")); len(r) == 0 {
		t.Fatal("staff see no units")
	}
}

// waitedSubmit starts submit, holds it as it waits for its turn to write, runs meanwhile, then lets it go and returns
// its answer.
func (a *app) waitedSubmit(submit func() resp, meanwhile func()) resp {
	a.t.Helper()
	reached, release := a.holdQuery("turn")
	sub := make(chan resp, 1)
	go func() { sub <- submit() }()
	a.awaitHold(reached, sub)
	meanwhile()
	release()
	return <-sub
}

// Whatever changes while a Submit waits for its turn to write counts once it has it (acceptLocked): Ludus
// replacing the Range under its ID, the person's access ending, or a relaunch of the AU, for ordinary learning and
// an Exam alike. Each is refused with no Attempt, Submit used or XP.
func TestASubmitIsAcceptedOnlyAsThingsAreWhenItWrites(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"replaced Range", "access ended", "relaunched", "Exam relaunched"} {
		t.Run(c, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			slug, key, answers := "flags", "one", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "not-seeded": "other"}
			var courseID, tid any
			if c == "Exam relaunched" {
				tid = a.personID(admin, "trainee@example.com")
				courseID, _ = a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
				a.examUnitDeployed(trainee, "guildhallp2", "two")
				slug, key, answers = "exam", "two", map[string]string{"fixed": "abc"}
			} else {
				answers["seeded"] = a.flagsReady(admin, trainee)
			}
			l := a.rangeLaunch(trainee, slug, key, "")
			r := a.waitedSubmit(func() resp { return a.submitOn(trainee, l, newAction(), answers) }, func() {
				switch c {
				case "replaced Range":
					_, owner := a.flagsRange()
					a.replace(rangeOf(t, a.ludus, owner), owner)
				case "access ended":
					if r := a.setVisibility(admin, a.learn(admin, "flags").body["id"], false); r.status != 204 {
						t.Fatalf("make it private: %d %v", r.status, r.body)
					}
				default:
					a.rangeLaunch(trainee, slug, key, "")
				}
			})
			if r.status != 409 || (c == "replaced Range" && !strings.Contains(fmt.Sprint(r.body["error"]), "cannot be graded")) {
				t.Fatalf("the waited Submit: %d %v", r.status, r.body)
			}
			if at := a.launchRead(trainee, l).body["attempt"]; at != nil || a.xp(trainee) != 0 {
				t.Fatalf("Attempt %v, XP %v", at, a.xp(trainee))
			}
			if c == "Exam relaunched" {
				if as := a.traineeUnits(admin, courseID, tid)["two"]["attempts"]; as != nil && len(as.([]any)) != 0 {
					t.Fatalf("a Submit used: %v", as)
				}
			}
		})
	}
}

// An Exam's work counts nowhere before its Review: a unit's last Submit in a sitting ends its work session with no
// outcome, and no statement of a result exists until the sign-off.
func TestExamWorkCountsNowhereUntilSignedOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examUnitDeployed(trainee, "guildhallp2", "two")
	l := a.rangeLaunch(trainee, "exam", "two", "")
	s := a.openLaunches()[0].session
	for _, answer := range []string{"nope", "abc"} {
		if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": answer}); r.status != 202 {
			t.Fatalf("submit two: %d %v", r.status, r.body)
		}
	}
	eventually(t, "the spent launch ended", func() bool { return a.launchRead(trainee, l).body["state"] == "ended" })
	var v []string
	for _, st := range a.statements() {
		if st.session == s && !st.lms {
			v = append(v, st.verb)
		}
	}
	if !slices.Equal(v, []string{"initialized", "terminated"}) {
		t.Fatalf("the spent session's statements: %v", v)
	}
	eventually(t, "every Exam Attempt graded", func() bool {
		for _, at := range a.traineeUnits(admin, courseID, tid)["two"]["attempts"].([]any) {
			if at.(map[string]any)["gradedAt"] == nil {
				return false
			}
		}
		return true
	})
	for _, verb := range []string{"passed", "failed", "scored", "waived", "satisfied"} {
		if st := a.statementsOf(verb); len(st) != 0 {
			t.Fatalf("an outcome before the Review: %v", st)
		}
	}
	if r := a.endExam(instructor, asg, tid); r.status != 204 {
		t.Fatalf("end: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "failed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	if st := a.statementsOf("scored"); len(st) == 0 {
		t.Fatal("no signed result once signed off")
	}
}

// An Assignment moved to a new version starts its board fresh: an Attempt of the one before counts for nothing on it, and work done
// again earns no XP twice.
func TestANewVersionsBoardStartsFresh(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false)
	a.approvedKali(admin)
	f := ctfCourse() // its second unit is not passed, so she can be moved
	f["course.yml"] += "  - key: two\n    title: Two\n    blueprint: kali-desktop\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}\n"
	v1 := a.privateCourse(admin, "capture", f)
	if r := a.setScoreboard(admin, v1, true); r.status != 204 {
		t.Fatalf("scoreboard on: %d %v", r.status, r.body)
	}
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.deployUnit(alice, "guildhallp2", "capture")
	a.graded(alice, "capture", map[string]string{"small": "abc"})
	xp := a.xp(alice)
	if xp != 10 {
		t.Fatalf("XP on v1: %v", xp)
	}
	f["one.md"] = "Find them, again.\n"
	a.writeCourse("capture", f)
	v2 := a.submitFolder(admin, "capture")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.moved(admin, v2, 0, true)
	if _, b := a.boards(alice, "capture"); len(b) != 1 || !strings.HasSuffix(b[0], "alice@example.com:0*") {
		t.Fatalf("the board on v2: %v", b)
	}
	if u := a.unit(alice, "capture"); u["passedAt"] != nil || u["xp"] != nil {
		t.Fatalf("v2 counts v1's pass, or offers its XP again: %v", u)
	}
	a.graded(alice, "capture", map[string]string{"small": "abc", "big": "def"})
	if _, b := a.boards(alice, "capture"); len(b) != 1 || !strings.HasSuffix(b[0], "alice@example.com:30*") {
		t.Fatalf("the board once worked on again: %v", b)
	}
	if a.xp(alice) != xp {
		t.Fatalf("XP again: %v, was %v", a.xp(alice), xp)
	}
}
