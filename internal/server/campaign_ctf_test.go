package server_test

import (
	"fmt"
	"testing"
)

// A Campaign holds a CTF as a step like any other: locked and unnamed until the Course before it is passed, then in the
// Arena, and counted by its own standing. Each Course's page names the Campaigns that open it, to who is in them.
func TestACampaignHoldsACTF(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam, eve := a.addPerson("sam@example.com", false, false), a.addPerson("eve@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "first", quizCourse("first"))
	a.privateCourse(admin, "capture", styledCourse("ctf"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, a.personID(admin, "sam@example.com"), soc)
	id := a.must(201, a.assign(admin, map[string]any{"kind": "campaign", "title": "Flags", "goal": "Capture one.", "courses": []any{"first", "capture"}, "classIds": []any{soc}}))["id"]

	arena := func() int { _, l := a.list(sam, "/api/learn/courses?style=ctf"); return len(l) }
	if s := steps(campaignRow(t, a.home(sam))); s[0]["style"] != "course" || s[1]["locked"] != true || s[1]["title"] != nil || s[1]["style"] != nil || arena() != 0 {
		t.Fatalf("before the first Course is passed: %v", s)
	}
	if got := fmt.Sprint(a.learn(sam, "first").body["campaigns"]); got != fmt.Sprintf("[map[courses:2 id:%v position:1 title:Flags]]", id) {
		t.Fatalf("the Campaigns of the first Course: %s", got)
	}
	if got := a.learn(eve, "first").body; got["slug"] != "first" || got["campaigns"] != nil {
		t.Fatalf("a Public Course names another's Campaign: %v", got["campaigns"])
	}

	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	if s := steps(campaignRow(t, a.home(sam))); s[1]["locked"] != false || s[1]["style"] != "ctf" || s[1]["slug"] != "capture" || arena() != 1 {
		t.Fatalf("once it is passed: %v", s)
	}
	a.deployUnit(sam, "guildhallp2", "capture")
	if at := a.graded(sam, "capture", map[string]string{"fixed": "abc"}); at["passed"] != true {
		t.Fatalf("the CTF: %v", at)
	}
	if c := campaignRow(t, a.home(sam)); c["stepsDone"] != 2.0 || c["receipt"] == nil {
		t.Fatalf("with the CTF passed: %v", c)
	}
}
