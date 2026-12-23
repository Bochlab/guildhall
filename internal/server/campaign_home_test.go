package server_test

import (
	"testing"
)

func TestCampaignContinueKeepsAVerifiedUnlockAndStopsAtCompletion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", titledCourse("Second"))
	class := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, class)
	if r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []string{"first", "second"}, "classIds": []any{class}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	if to, _ := continueTo(a.home(sam)); to != "second/one" {
		t.Fatalf("after passing the first Course: %s", to)
	}
	if a.imageOf(sam, second) != 200 {
		t.Fatal("the unlocked Course's image is unavailable")
	}
	a.deployUnit(sam, "guildhallp2", "second")
	launch := a.rangeLaunch(sam, "second", "one", "")
	if r := a.submitOn(sam, launch, newAction(), map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("Submit: %d %v", r.status, r.body)
	}
	eventually(t, "the local pass earns XP", func() bool { return a.xp(sam) == 10 })
	if a.xp(sam) != 10 || len(a.ranges(sam)) != 1 || len(a.unit(sam, "second")["attempts"].([]any)) != 1 {
		t.Fatal("finishing the second Course made more than one Attempt or Range")
	}
	h := a.home(sam)
	if c := campaignRow(t, h); c["stepsDone"] != 2.0 || c["status"] != "passed" || h["continue"] != nil {
		t.Errorf("finished Campaign still outstanding: %v", h)
	}
	c := campaignRow(t, h)
	id := c["id"].(float64)
	for _, view := range []map[string]map[string]any{a.rosterOf(admin, id), a.gridOf(admin, class, id)} {
		if got := progressView(view["sam@example.com"]); got != progressView(c) {
			t.Errorf("finished Campaign on staff read: %s, Home: %s", got, progressView(c))
		}
	}
}
