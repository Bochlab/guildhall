package server_test

import (
	"fmt"
	"maps"
	"net/url"
	"strings"
	"testing"
)

// lastChange is what the audit keeps of the newest change of an Assignment.
func (a *app) lastChange(admin string) string {
	a.t.Helper()
	ev := a.auditEvents(admin, url.Values{"action": {"assignment.change"}})
	if len(ev) == 0 {
		a.t.Fatal("the audit has no change of an Assignment")
	}
	return fmt.Sprint(ev[0]["target"], ": ", ev[0]["reason"])
}

// Staff correct a Campaign that runs: its title, goal and days, and a Course after the last while nobody has completed
// it. Its Class, its Courses and their order stay, so what is open to a member stays open, and a completion receipt
// never changes. The audit says what was changed, without the title or the goal.
func TestACampaignIsCorrectedWhileItRuns(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	sam := a.addPerson("sam@example.com", false, false)
	samID := a.personID(admin, "sam@example.com")
	ids := map[string]any{}
	for _, slug := range []string{"first", "second", "third", "fourth"} {
		ids[slug] = a.privateCourse(admin, slug, quizCourse(slug))
	}
	a.approvedKali(admin)
	a.privateCourse(admin, "final", styledCourse("exam"))
	soc, red := a.newClass(admin, "SOC").body["id"], a.newClass(admin, "Red").body["id"]
	a.joinClass(admin, samID, soc)
	req := map[string]any{"kind": "campaign", "title": "Cheks", "goal": "Practice.", "courses": []any{"first", "second"}, "classIds": []any{soc}}
	made := a.assign(instructor, req)
	if made.status != 201 {
		t.Fatalf("a Campaign: %d %v", made.status, made.body)
	}
	id := made.body["id"].(float64)
	change := func(cookie string, with map[string]any) resp {
		body := maps.Clone(req)
		maps.Copy(body, with)
		return a.do("POST", fmt.Sprintf("/api/assignments/%v", id), body, "Cookie", cookie)
	}
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	if s := steps(campaignRow(t, a.home(sam))); s[1]["locked"] != false {
		t.Fatalf("the second Course after the first: %v", s)
	}

	for what, x := range map[string]struct {
		with   map[string]any
		status int
		says   string
	}{
		"another order":        {map[string]any{"courses": []any{"second", "first"}}, 409, "order stay"},
		"a Course less":        {map[string]any{"courses": []any{"first"}}, 409, "order stay"},
		"a Course between":     {map[string]any{"courses": []any{"first", "third", "second"}}, 409, "order stay"},
		"another Class":        {map[string]any{"classIds": []any{red}}, 409, "its Class"},
		"no Class":             {map[string]any{"classIds": []any{}}, 409, "its Class"},
		"two Classes":          {map[string]any{"classIds": []any{soc, red}}, 409, "its Class"},
		"a person by name":     {map[string]any{"personIds": []any{samID}}, 409, "its Class"},
		"a Course twice":       {map[string]any{"courses": []any{"first", "second", "first"}}, 400, "twice"},
		"an Exam":              {map[string]any{"courses": []any{"first", "second", "final"}}, 400, "is an Exam"},
		"a Course not there":   {map[string]any{"courses": []any{"first", "second", "none"}}, 400, "no live Course"},
		"no title":             {map[string]any{"title": " "}, 400, "a title"},
		"no goal":              {map[string]any{"goal": ""}, 400, "a goal"},
		"closed before opened": {map[string]any{"opensOn": dayFrom(3), "closesOn": dayFrom(1)}, 400, "before it opens"},
		"another kind":         {map[string]any{"kind": "course", "slug": "first"}, 409, "stays a Campaign"},
	} {
		if r := change(instructor, x.with); r.status != x.status || !strings.Contains(fmt.Sprint(r.body["error"]), x.says) {
			t.Errorf("%s: %d %v", what, r.status, r.body)
		}
	}
	if r := change(sam, nil); r.status != 403 {
		t.Errorf("a Trainee changes it: %d %v", r.status, r.body)
	}
	if asg := a.assignments(admin)[id]; asg["title"] != "Cheks" || len(steps(asg)) != 2 {
		t.Fatalf("after what was refused: %v", asg)
	}

	// The title, the goal, a later close and a third Course at once.
	req["title"], req["goal"], req["closesOn"], req["dueOn"] = "Checks", "Practice twice.", dayFrom(9), dayFrom(7)
	req["courses"] = []any{"first", "second", "third"}
	if r := change(instructor, nil); r.status != 204 {
		t.Fatalf("correct it: %d %v", r.status, r.body)
	}
	if got, want := a.lastChange(admin), fmt.Sprintf("assignment:%v: title, goal, closes none to %s, due none to %s, added third", id, dayFrom(9), dayFrom(7)); got != want {
		t.Errorf("the audit: %s, want %s", got, want)
	}
	c := campaignRow(t, a.home(sam))
	if s := steps(c); c["title"] != "Checks" || c["goal"] != "Practice twice." || c["dueOn"] != dayFrom(7) || len(s) != 3 || s[0]["locked"] != false || s[1]["locked"] != false || s[2]["locked"] != true {
		t.Fatalf("Sam's Campaign: %v", c)
	}
	if r := a.learn(sam, "second"); r.status != 200 {
		t.Fatalf("the Course that was open: %d %v", r.status, r.body)
	}
	if r := change(instructor, nil); r.status != 204 || a.lastChange(admin) != fmt.Sprintf("assignment:%v: nothing", id) {
		t.Errorf("the same again: %d %s", r.status, a.lastChange(admin))
	}

	// Completed, it takes no more Courses; its title still changes, and the receipt keeps the one it was earned under.
	for _, slug := range []string{"second", "third"} {
		a.answerAU(sam, slug, "practice", "x")
		a.verifiedPassed(sam, slug)
	}
	want := fmt.Sprintf("{%v,%v,%v}", ids["first"], ids["second"], ids["third"])
	eventually(t, "Sam's receipt", func() bool { return a.receiptsOf(samID)[id].versions == want })
	kept := a.receiptsOf(samID)[id]
	if asg := a.assignments(admin)[id]; asg["completed"] != true {
		t.Errorf("staff are not told that someone completed it: %v", asg)
	}
	if r := change(instructor, map[string]any{"courses": []any{"first", "second", "third", "fourth"}}); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "completed") {
		t.Fatalf("a Course more after a completion: %d %v", r.status, r.body)
	}
	if r := change(instructor, map[string]any{"title": "Later", "closesOn": ""}); r.status != 204 {
		t.Fatalf("its title after a completion: %d %v", r.status, r.body)
	}
	if got := a.receiptsOf(samID)[id]; got != kept || a.count("SELECT count(*) FROM campaign_receipts WHERE title = 'Checks'") != 1 {
		t.Errorf("the receipt changed: %v, was %v", got, kept)
	}

	// The same Courses for another Class are a Campaign of their own.
	if r := a.assign(instructor, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.", "courses": req["courses"], "classIds": []any{red}}); r.status != 201 {
		t.Fatalf("for another Class: %d %v", r.status, r.body)
	}

	// Its Class deleted, its days can still be set.
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v/delete", soc), nil, "Cookie", admin); r.status >= 300 {
		t.Fatalf("delete the Class: %d %v", r.status, r.body)
	}
	if r := change(instructor, map[string]any{"classIds": []any{}}); r.status != 204 {
		t.Errorf("change it without a Class: %d %v", r.status, r.body)
	}
}

// The audit says what a change of an ordinary Assignment was, too.
func TestTheAuditSaysWhatAnAssignmentChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("sam@example.com", false, false)
	a.addPerson("ann@example.com", false, false)
	sam, ann := a.personID(admin, "sam@example.com"), a.personID(admin, "ann@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	a.privateCourse(admin, "second", quizCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	id := a.assign(admin, map[string]any{"kind": "course", "slug": "first", "personIds": []any{sam}, "closesOn": dayFrom(3)}).body["id"]
	for _, x := range []struct {
		req  map[string]any
		says string
	}{
		{map[string]any{"kind": "course", "slug": "first", "personIds": []any{ann, sam}, "closesOn": dayFrom(5)}, "closes " + dayFrom(3) + " to " + dayFrom(5) + ", people"},
		{map[string]any{"kind": "course", "slug": "first", "personIds": []any{sam, ann}, "classIds": []any{soc}, "closesOn": dayFrom(5)}, "Classes"},
		{map[string]any{"kind": "course", "slug": "second", "personIds": []any{sam, ann}, "classIds": []any{soc}}, "first to second, closes " + dayFrom(5) + " to none"},
		{map[string]any{"kind": "course", "slug": "second", "personIds": []any{sam, ann}, "classIds": []any{soc}}, "nothing"},
	} {
		if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), x.req, "Cookie", admin); r.status != 204 {
			t.Fatalf("%v: %d %v", x.req, r.status, r.body)
		}
		if got := a.lastChange(admin); got != fmt.Sprintf("assignment:%v: %s", id, x.says) {
			t.Errorf("the audit says %q, want %q", got, x.says)
		}
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "campaign", "title": "T", "goal": "G", "courses": []any{"first", "second"}, "classIds": []any{soc}}, "Cookie", admin); r.status != 409 {
		t.Errorf("an Assignment into a Campaign: %d %v", r.status, r.body)
	}
}
