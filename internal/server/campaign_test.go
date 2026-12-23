package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// titledCourse is oneFlagCourse with another title and an image, so two Courses can be told apart.
func titledCourse(title string) map[string]string {
	f := oneFlagCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: One Flag", "title: "+title, 1)
	f["one.md"] = "Find it.\n\n![map](map.png)\n"
	f["map.png"] = testPNG
	return f
}

// styledCourse is oneFlagCourse as a CTF or an Exam.
func styledCourse(style string) map[string]string {
	f := oneFlagCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: One Flag\n", "title: Styled\nstyle: "+style+"\n", 1)
	return f
}

// campaignRow is the one Campaign on the person's Home, or nil.
func campaignRow(t *testing.T, home map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	for _, x := range home["assigned"].([]any) {
		if m := x.(map[string]any); m["kind"] == "campaign" {
			if out != nil {
				t.Fatalf("two Campaign rows on Home: %v", home["assigned"])
			}
			out = m
		}
	}
	return out
}

// steps is a Campaign's steps, in order.
func steps(c map[string]any) []map[string]any {
	var out []map[string]any
	for _, s := range c["steps"].([]any) {
		out = append(out, s.(map[string]any))
	}
	return out
}

// imageOf loads the Course version id's map.png as cookie, and returns the status.
func (a *app) imageOf(cookie string, id any) int {
	a.t.Helper()
	status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/map.png", id), cookie)
	return status
}

func TestACampaignGivesItsClassTheFirstCourseAndKeepsTheRestLocked(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // person 2
	alex := a.addPerson("alex@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	samID, alexID := a.personID(admin, "sam@example.com"), a.personID(admin, "alex@example.com")
	a.approvedKali(admin)
	first := a.privateCourse(admin, "file-basics", titledCourse("File basics"))
	second := a.privateCourse(admin, "shared-folders", titledCourse("Shared folders"))
	soc := a.newClass(admin, "SOC").body["id"] // empty when assigned

	req := map[string]any{"kind": "campaign", "title": "Windows shares", "goal": "Read and change who may open a shared folder.",
		"courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}, "dueOn": dayFrom(7)}
	if r := a.assign(sam, req); r.status != 403 {
		t.Fatalf("a Trainee makes a Campaign: %d %v", r.status, r.body)
	}
	r := a.assign(instructor, req)
	if r.status != 201 {
		t.Fatalf("an Instructor makes a Campaign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	if l := a.lastAudit(); l["action"] != "assignment.create" || l["actor"] != "instructor@example.com" || l["assignment"] != id || l["kind"] != "campaign" ||
		fmt.Sprint(l["courses"]) != "[file-basics shared-folders]" || fmt.Sprint(l["classes"]) != fmt.Sprint([]any{soc}) || l["title"] != nil || l["goal"] != nil {
		t.Fatalf("audit line: %v", l)
	}

	// Staff see the whole Campaign, every Course named, in its order.
	asg := a.assignments(admin)[id]
	if asg["kind"] != "campaign" || asg["slug"] != "" || asg["title"] != "Windows shares" || asg["goal"] != req["goal"] || classesOn(asg) != "SOC" || len(onIt(asg)) != 0 {
		t.Fatalf("the Campaign on the Assignments page: %v", asg)
	}
	if s := steps(asg); len(s) != 2 || s[0]["position"] != 1.0 || s[0]["slug"] != "file-basics" || s[0]["title"] != "File basics" ||
		s[1]["position"] != 2.0 || s[1]["slug"] != "shared-folders" || s[1]["title"] != "Shared folders" {
		t.Fatalf("the Campaign's Courses to staff: %v", asg["steps"])
	}

	// The empty Class gains a member: Sam sees one row, the goal, the first Course open and the second locked and unnamed.
	a.joinClass(admin, samID, soc)
	h := a.home(sam)
	c := campaignRow(t, h)
	if c == nil || c["id"] != id || c["title"] != "Windows shares" || c["goal"] != req["goal"] || c["dueOn"] != dayFrom(7) || c["open"] != true || len(h["assigned"].([]any)) != 1 {
		t.Fatalf("Sam's Home: %v", h)
	}
	if s := steps(c); len(s) != 2 || s[0]["position"] != 1.0 || s[0]["slug"] != "file-basics" || s[0]["title"] != "File basics" || s[0]["locked"] != false ||
		s[1]["position"] != 2.0 || s[1]["slug"] != nil || s[1]["title"] != nil || s[1]["locked"] != true {
		t.Fatalf("Sam's Campaign steps: %v", c["steps"])
	}
	if next, _ := h["continue"].(map[string]any); next == nil || next["course"] != "file-basics" {
		t.Fatalf("Sam's Continue: %v", h["continue"])
	}
	for what, body := range map[string]any{"Home": h, "Courses": a.do("GET", "/api/learn/courses", nil, "Cookie", sam).body} {
		if s := fmt.Sprint(body); strings.Contains(s, "shared-folders") || strings.Contains(s, "Shared folders") {
			t.Fatalf("Sam's %s names the locked Private Course: %s", what, s)
		}
	}
	if _, cs := a.list(sam, "/api/learn/courses"); len(cs) != 1 || cs[0]["slug"] != "file-basics" {
		t.Fatalf("Sam's Courses: %v", cs)
	}

	// Guessed links to the locked Course are refused on the server; the first opens through the normal outline.
	if r := a.learn(sam, "shared-folders"); r.status != 404 {
		t.Fatalf("Sam opens the locked Course: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(sam, "shared-folders", "one"); r.status != 404 {
		t.Fatalf("Sam launches the locked Course: %d %v", r.status, r.body)
	}
	if s := a.imageOf(sam, second); s != 404 {
		t.Fatalf("Sam loads an image of the locked Course: %d", s)
	}
	if s := a.imageOf(sam, first); s != 200 {
		t.Fatalf("Sam loads an image of the first Course: %d", s)
	}
	if r := a.learn(sam, "file-basics"); r.status != 200 {
		t.Fatalf("Sam opens the first Course: %d %v", r.status, r.body)
	}

	// Someone outside the Class sees nothing of it.
	if h := a.home(other); len(h["assigned"].([]any)) != 0 {
		t.Fatalf("a non-member's Home: %v", h)
	}
	if r := a.learn(other, "file-basics"); r.status != 404 {
		t.Fatalf("a non-member opens the first Course: %d %v", r.status, r.body)
	}
	if s := a.imageOf(other, first); s != 404 {
		t.Fatalf("a non-member loads an image of the first Course: %d", s)
	}

	// Alex also has the second Course directly: its title shows, still locked through the Campaign, and it opens through
	// the direct grant on its own terms.
	a.joinClass(admin, alexID, soc)
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "shared-folders", "personIds": []any{alexID}}); r.status != 201 {
		t.Fatalf("a direct Assignment: %d %v", r.status, r.body)
	}
	h = a.home(alex)
	if s := steps(campaignRow(t, h)); s[1]["slug"] != "shared-folders" || s[1]["title"] != "Shared folders" || s[1]["locked"] != true {
		t.Fatalf("Alex's Campaign steps: %v", s)
	}
	if len(h["assigned"].([]any)) != 2 {
		t.Fatalf("Alex's Home rows: %v", h["assigned"])
	}
	if r := a.learn(alex, "shared-folders"); r.status != 200 {
		t.Fatalf("Alex opens the directly assigned Course: %d %v", r.status, r.body)
	}
	if s := fmt.Sprint(a.home(sam)); strings.Contains(s, "Shared folders") {
		t.Fatalf("Alex's direct grant shows the locked title to Sam: %s", s)
	}
	// Sam passes the first Course: the Campaign opens the second.
	rangeID := a.passOne(sam, "guildhallp2", "file-basics")
	eventually(t, "Sam's second Course open", func() bool { return steps(campaignRow(t, a.home(sam)))[1]["locked"] == false })

	// A Campaign's Courses and order are fixed: a change is refused, and staff remove and replace it.
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), req, "Cookie", instructor); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "remove it") {
		t.Fatalf("change a Campaign: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "course", "slug": "file-basics", "classIds": []any{soc}}, "Cookie", instructor); r.status != 409 {
		t.Fatalf("turn a Campaign into an Assignment of a Course: %d %v", r.status, r.body)
	}

	// Removal ends the grant and keeps the work.
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", sam); r.status != 403 {
		t.Fatalf("a Trainee removes it: %d %v", r.status, r.body)
	}
	// Removing the Campaign between Home's membership and Course reads must not leave an empty row.
	reached, release := a.holdQuery("CampaignCoursesOf")
	defer release()
	home := make(chan map[string]any, 1)
	go func() { home <- a.home(sam) }()
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("Home did not read the Campaign's Courses")
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", instructor); r.status != 204 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	release()
	if c := campaignRow(t, <-home); c != nil {
		t.Fatalf("removed Campaign on Home: %v", c)
	}
	if l := a.lastAudit(); l["action"] != "assignment.remove" || l["assignment"] != id || l["kind"] != "campaign" {
		t.Fatalf("audit line: %v", l)
	}
	if r := a.learn(sam, "file-basics"); r.status != 404 {
		t.Fatalf("after removal Sam opens the first Course: %d %v", r.status, r.body)
	}
	if s := a.imageOf(sam, first); s != 404 {
		t.Fatalf("after removal Sam loads the first Course's image: %d", s)
	}
	if r := a.launchUnit(sam, "file-basics", "one"); r.status != 404 {
		t.Fatalf("after removal Sam launches the first Course: %d %v", r.status, r.body)
	}
	if h := a.home(sam); len(h["assigned"].([]any)) != 0 {
		t.Fatalf("Sam's Home after removal: %v", h)
	}
	if a.ranges(sam)[rangeID] == nil {
		t.Fatal("removing the Campaign took the Range")
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "file-basics", "personIds": []any{samID}}); r.status != 201 {
		t.Fatalf("assign again: %d %v", r.status, r.body)
	}
	if u := a.unit(sam, "file-basics"); u["passedAt"] == nil {
		t.Fatalf("Sam's pass after the Campaign went: %v", u)
	}
}

func TestAClosedCampaignBlocksOnlyItsOwnLaunches(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // person 2
	samID := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "file-basics", titledCourse("File basics"))
	a.privateCourse(admin, "shared-folders", titledCourse("Shared folders"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, samID, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Shares", "goal": "Shares.", "courses": []any{"file-basics", "shared-folders"},
		"classIds": []any{soc}, "opensOn": dayFrom(-3), "closesOn": dayFrom(-1)})
	if r.status != 201 {
		t.Fatalf("a Campaign that closed yesterday: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	if a.assignments(admin)[id]["open"] != false {
		t.Fatal("the closed Campaign shows open")
	}
	c := campaignRow(t, a.home(sam))
	if c["open"] != false || c["closesOn"] != dayFrom(-1) {
		t.Fatalf("Sam's closed Campaign: %v", c)
	}
	// Still seen, its launch refused with the reason.
	if u := a.unit(sam, "file-basics"); !strings.Contains(fmt.Sprint(u["blocked"]), "closed on "+dayFrom(-1)) {
		t.Fatalf("the unit after the Campaign closed: %v", u)
	}
	if r := a.launchUnit(sam, "file-basics", "one"); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "closed on") {
		t.Fatalf("launch through a closed Campaign: %d %v", r.status, r.body)
	}
	// An open grant of the same Course from elsewhere still launches it.
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "file-basics", "personIds": []any{samID}}); r.status != 201 {
		t.Fatalf("a direct Assignment: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(sam, "file-basics", "one"); r.status != 202 {
		t.Fatalf("launch through the open direct Assignment: %d %v", r.status, r.body)
	}
	// It opens again once its window holds.
	a.offset.Store(int64(-2 * 24 * time.Hour))
	if c := campaignRow(t, a.home(sam)); c["open"] != true {
		t.Fatalf("the Campaign inside its window: %v", c)
	}
}

func TestACampaignIsRefusedWithTheReasonAndMakesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("sam@example.com", false, false)
	samID := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "file-basics", titledCourse("File basics"))
	a.privateCourse(admin, "shared-folders", titledCourse("Shared folders"))
	a.privateCourse(admin, "flags", styledCourse("ctf"))
	a.privateCourse(admin, "final", styledCourse("exam"))
	gone := a.privateCourse(admin, "gone", titledCourse("Gone"))
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", gone), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	a.writeCourse("cand", titledCourse("Candidate"))
	a.submitCourse(admin, "cand")
	soc := a.newClass(admin, "SOC").body["id"]
	red := a.newClass(admin, "Red").body["id"]
	ok := func() map[string]any {
		return map[string]any{"kind": "campaign", "title": "Shares", "goal": "Shares.", "courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}}
	}
	with := func(k string, v any) map[string]any { m := ok(); m[k] = v; return m }
	for _, c := range []struct {
		req  map[string]any
		want string
	}{
		{with("title", " "), "title"},
		{with("slug", "arbitrary free text"), "slug"},
		{with("goal", ""), "goal"},
		{with("title", strings.Repeat("x", 201)), "title"},
		{with("courses", []any{"file-basics"}), "at least two"},
		{with("courses", []any{"file-basics", "file-basics"}), "twice"},
		{with("courses", []any{"file-basics", "nope"}), "no live Course"},
		{with("courses", []any{"file-basics", "cand"}), "no live Course"},
		{with("courses", []any{"file-basics", "gone"}), "retired"},
		{with("courses", []any{"file-basics", "flags"}), "CTF"},
		{with("courses", []any{"final", "file-basics"}), "Exam"},
		{with("personIds", []any{samID}), "one Class"},
		{with("classIds", []any{}), "one Class"},
		{with("classIds", []any{soc, red}), "one Class"},
		{with("classIds", []any{999999}), "no such Class"},
		{map[string]any{"kind": "campaign", "title": "Shares", "goal": "Shares.", "courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}, "opensOn": dayFrom(3), "closesOn": dayFrom(2)}, "before it opens"},
	} {
		if r := a.assign(admin, c.req); r.status != 400 || !strings.Contains(fmt.Sprint(r.body["error"]), c.want) {
			t.Errorf("%v: %d %v, want %q", c.req, r.status, r.body, c.want)
		}
	}
	if len(a.assignments(admin)) != 0 {
		t.Fatal("a refused Campaign was made")
	}
	// An ordinary Assignment ignores the Campaign's fields, as before.
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "file-basics", "personIds": []any{samID}, "courses": []any{"flags"}}); r.status != 201 {
		t.Fatalf("an ordinary Assignment: %d %v", r.status, r.body)
	}
}

func TestACampaignLeaseSurvivesAnotherMemberJoiningButNotLeavingAndRejoining(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	a.addPerson("alex@example.com", false, false)
	a.geoAssigned(admin)
	a.privateCourse(admin, "next", quizCourse("Next"))
	soc := a.newClass(admin, "SOC").body["id"]
	move := func(email string, class any) {
		t.Helper()
		if r := a.joinClass(admin, a.personID(admin, email), class); r.status != 204 {
			t.Fatalf("move %s: %d %v", email, r.status, r.body)
		}
	}
	move("sam@example.com", soc)
	if r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Geology", "goal": "Read maps.",
		"courses": []string{"geo", "next"}, "classIds": []any{soc}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	lease, entry, _ := a.handedOver(sam, 0)
	move("alex@example.com", soc)
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("Sam's lease after Alex joined: %d", r.status)
	}
	move("sam@example.com", 0)
	move("sam@example.com", soc)
	if r := a.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("old lease after Sam rejoined: %d", r.status)
	}
}

func TestCampaignSaveHoldsBothApprovedCoursesAgainstRetirement(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	ids := []any{a.privateCourse(admin, "first", quizCourse("First")), a.privateCourse(admin, "second", quizCourse("Second"))}
	soc := a.newClass(admin, "SOC").body["id"]
	reached, release := a.holdQuery("CreateCampaign")
	defer release()
	saved := make(chan resp, 1)
	go func() {
		saved <- a.assign(admin, map[string]any{"kind": "campaign", "title": "Both", "goal": "Finish both.",
			"courses": []string{"second", "first"}, "classIds": []any{soc}})
	}()
	select {
	case <-reached:
	case r := <-saved:
		t.Fatalf("did not reach save: %d %v", r.status, r.body)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for save")
	}
	// Neither can be retired between validation and commit.
	retired := make(chan resp, 2)
	for _, id := range ids {
		go func() { retired <- a.do("POST", fmt.Sprintf("/api/courses/%v/retire", id), nil, "Cookie", admin) }()
	}
	eventually(t, "both retirements wait", func() bool { return a.waiting() == 2 })
	if len(retired) != 0 {
		t.Fatal("a Course was retired during the save")
	}
	release()
	if r := <-saved; r.status != 201 {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	for range ids {
		if r := <-retired; r.status != 204 {
			t.Fatalf("retire after the save: %d %v", r.status, r.body)
		}
	}
}
