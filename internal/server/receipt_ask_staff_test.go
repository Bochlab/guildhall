package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// noSubmitUsed fails unless the Exam's unit one has no Attempt and still has its Range.
func (a *app) noSubmitUsed(cookie, what string) {
	a.t.Helper()
	if u := a.examUnit(cookie, "one"); u["attempts"] != nil && len(u["attempts"].([]any)) != 0 || u["range"] == nil {
		a.t.Fatalf("%s: the refused Submit made an Attempt or lost the Range: %v", what, u)
	}
}

// A Blueprint version whose VM of a graded name can no longer give what the Check reads (here Kali takes the DC's
// name, and a Security log Check cannot run on Linux) is no Blueprint to relaunch on: the held Range is kept and
// staff are asked, and a fresh launch is refused the same way, before anything is made.
func TestAnExamWhoseBlueprintCannotRunItsChecksAsksStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.adDeployed(admin, trainee, "trainee@example.com", "guildhallp2", "exam", true)
	a.editContent(map[string]func(string) string{"blueprints/ad-basic/range-config.yml": func(s string) string {
		s = strings.ReplaceAll(s, "-dc\"", "-dc2\"")
		return strings.Replace(s, "vm_name: \"{{ range_id }}-attack\"", "vm_name: \"{{ range_id }}-dc\"", 1)
	}})
	v2 := a.bumpBlueprint(admin, "ad-basic", "2.0.0", "Kali under the DC's name.")
	a.testDeploy(admin, v2)
	if r := a.approveBlueprint(admin, v2, "B"); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.holdsDesign(v2)
	r := a.submitUnit(trainee, "exam", "one", nil)
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "launch the Range Unit again") {
		t.Fatalf("the Submit: %d %v", r.status, r.body)
	}
	a.noSubmitUsed(trainee, "the held Range")

	id := a.examUnit(trainee, "one")["range"].(map[string]any)["id"].(float64)
	a.destroyed(trainee, id)
	ranges := len(a.ludus.Ranges())
	r = a.launchUnit(trainee, "exam", "one")
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "security") || strings.Contains(msg, "range_id") {
		t.Fatalf("a fresh launch on the Range design that cannot run its Checks, as the Trainee sees it: %d %v", r.status, r.body)
	}
	// Staff see why, to put it right.
	if r := a.launchUnit(admin, "exam", "one"); r.status != 409 || !strings.Contains(r.body["error"].(string), "source security") {
		t.Fatalf("the same launch, as staff see it: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Ranges()); n != ranges {
		t.Fatalf("a refused launch made a Range in Ludus: %d, was %d", n, ranges)
	}
}

// An account that cannot launch a Windows Exam (a linked Ludus user, or one whose key was shown) is never told to
// destroy its Range and relaunch: the Range is kept, no Submit is used, and staff are asked for a fresh account.
func TestAnExamSubmitOnAnAccountThatCannotRelaunchAsksStaff(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"linked", "key shown"} {
		a := newApp(t)
		a.instructorKeys(true)
		admin := a.adminCookie()
		var cookie, user string
		if c == "linked" {
			cookie, user = a.addPerson("person@example.com", false, false), "jdoe"
			a.ludus.AddUser("jdoe", false)
			if r := a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", a.personID(admin, "person@example.com")), map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status/100 != 2 {
				t.Fatalf("link jdoe: %d %v", r.status, r.body)
			}
		} else {
			cookie, user = a.addPerson("person@example.com", false, true), "guildhallp2"
			if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", cookie); r.status != 200 {
				t.Fatalf("show the key: %d %v", r.status, r.body)
			}
		}
		pid := a.personID(admin, "person@example.com")
		a.approvedAD(admin)
		a.publicCourse(admin, "before", winStateCourse("course"))
		id := a.launchWin(cookie, "before").body["id"].(float64)
		a.waitState(cookie, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, user).RangeID, "SUCCESS")
		a.waitState(cookie, id, "deployed")
		if c == "key shown" {
			if r := a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAdmin": false, "isInstructor": false}, "Cookie", admin); r.status != 200 {
				t.Fatalf("demote: %d %v", r.status, r.body)
			}
		}
		a.examAfter(admin, "person@example.com", "before", winStateCourse("exam"))
		r := a.submitUnit(cookie, "exam", "one", nil)
		if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "launch the Range Unit again") {
			t.Fatalf("%s: the Submit: %d %v", c, r.status, r.body)
		}
		a.noSubmitUsed(cookie, c)
	}
}
