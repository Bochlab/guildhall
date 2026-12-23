package server_test

import (
	"strings"
	"testing"
)

// twoDCUnits is a Course of style with two Range Units on the AD Blueprint, each with a state Check on the DC.
func twoDCUnits(style string) map[string]string {
	unit := func(key string) string {
		return "  - key: " + key + "\n    title: " + key + "\n    blueprint: ad-basic\n    instructions: one.md\n    checks:\n" + dcState
	}
	return map[string]string{
		"course.yml": "title: Two\nstyle: " + style + "\nunits:\n" + unit("one") + unit("two"),
		"one.md":     "Look around.\n",
	}
}

// A receipt read the database did not keep, because a newer one came first, never lets a launch go on: the launch
// reads again, and the newer answer, a changed copy or an unverifiable one in an Exam, stops it before Ludus makes
// anything.
func TestALaunchNeverGoesOnAReceiptANewerOneReplaced(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, style, version, want string }{
		{"changed", "course", "2.8.0", "ansible.windows 2.8.0"},
		{"an Exam's copy unknown", "exam", "", "could not verify"},
	} {
		a := newApp(t)
		admin := a.adminCookie()
		trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
		tid := a.personID(admin, "trainee@example.com")
		a.approvedAD(admin)
		a.approvedKali(admin)
		_, bs := a.blueprints(admin)
		if c.style == "exam" {
			a.privateCourse(admin, "two", twoDCUnits("exam"))
			if r := a.assign(admin, map[string]any{"kind": "course", "slug": "two", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
				t.Fatalf("%s: assign: %d %v", c.name, r.status, r.body)
			}
		} else {
			a.publicCourse(admin, "two", twoDCUnits("course"))
		}
		// guildhallp2 exists, with a stock receipt.
		k := a.launch(trainee, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
		a.waitState(trainee, k, "deploying")
		a.destroyed(trainee, k)
		if r := a.setSettings(admin, limitsOn(10, 1000, 1)); r.status != 204 {
			t.Fatalf("%s: settings: %d %v", c.name, r.status, r.body)
		}
		first := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
		a.waitState(admin, first, "deploying")
		busy := a.deployingRange()
		one := a.launchUnit(trainee, "two", "one")
		if one.status != 202 || one.body["state"] != "queued" {
			t.Fatalf("%s: the first launch: %d %v", c.name, one.status, one.body)
		}
		// Leaving the queue, its look-up has its stock answer and waits on the Ludus version.
		reached, release := a.ludus.HoldRequest("GET", "/api/v2/")
		t.Cleanup(release)
		a.ludus.FinishDeploy(busy, "SUCCESS")
		<-reached
		// Meanwhile the copy changes, and a second launch reads it, is refused, and People says so.
		a.ludus.SetUserCollection("guildhallp2", "ansible.windows", c.version)
		if r := a.launchUnit(trainee, "two", "two"); r.status != 409 || !strings.Contains(r.body["error"].(string), c.want) {
			t.Fatalf("%s: the second launch: %d %v", c.name, r.status, r.body)
		}
		from := len(a.ludus.Calls())
		release()
		if got := a.waitState(trainee, one.body["id"].(float64), "failed"); !strings.Contains(got["error"].(string), c.want) {
			t.Fatalf("%s: the first launch went on an older receipt: %v", c.name, got)
		}
		for _, x := range a.ludus.Calls()[from:] {
			if x.Query.Get("userID") == "guildhallp2" && (x.Path == "/api/v2/ranges/create" || x.Path == "/api/v2/range/config" || x.Path == "/api/v2/range/deploy") {
				t.Fatalf("%s: %s %s after a newer receipt refused it", c.name, x.Method, x.Path)
			}
		}
	}
}

// An Exam that holds no Blueprint for its Range Unit, or one that lacks a VM the Exam grades, has nothing
// a relaunch could run: the Submit keeps the Range, uses no Submit and asks staff to restore a Blueprint.
func TestAnExamSubmitWithNoBlueprintToRelaunchAsksStaff(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"renamed DC", "none"} {
		a := newApp(t)
		admin := a.adminCookie()
		trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
		tid := a.personID(admin, "trainee@example.com")
		a.approvedAD(admin)
		a.privateCourse(admin, "exam", winStateCourse("exam"))
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
			t.Fatalf("%s: assign: %d %v", c, r.status, r.body)
		}
		id := a.launchWin(trainee, "exam").body["id"].(float64)
		a.waitState(trainee, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")
		l := a.rangeLaunch(trainee, "exam", "one", "") // the Range Unit's page is open before the change
		if c == "none" {
			a.sql("DELETE FROM course_designs")
		} else {
			a.editContent(map[string]func(string) string{"blueprints/ad-basic/range-config.yml": func(s string) string {
				return strings.ReplaceAll(s, "-dc\"", "-dc2\"")
			}})
			v2 := a.bumpBlueprint(admin, "ad-basic", "2.0.0", "The DC renamed.")
			a.testDeploy(admin, v2)
			if r := a.approveBlueprint(admin, v2, "B"); r.status != 200 {
				t.Fatalf("approve v2: %d %v", r.status, r.body)
			}
			a.holdsDesign(v2)
		}
		r := a.submitOn(trainee, l, newAction(), nil)
		// Refused on the launch whose access the change ended (no Blueprint), or by the grader asking staff
		// (a renamed DC): never sent to relaunch a Range nothing could run.
		if msg, _ := r.body["error"].(string); r.status != 409 || (c != "none" && !strings.Contains(msg, "ask staff")) || strings.Contains(msg, "launch the Range Unit again") {
			t.Fatalf("%s: the Submit: %d %v", c, r.status, r.body)
		}
		if u := a.examUnit(trainee, "one"); u["attempts"] != nil && len(u["attempts"].([]any)) != 0 || u["range"] == nil {
			t.Fatalf("%s: the refused Submit made an Attempt or lost the Range: %v", c, u)
		}
	}
}
