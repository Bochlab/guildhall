package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// progressView is a person's Campaign progress, from Home's row or staff's roster alike: "done: position state ...
// | waiting", a state L when locked, else its status.
func progressView(c map[string]any) string {
	done, _ := c["stepsDone"].(float64) // absent on Home when none
	out := fmt.Sprintf("%v:", done)
	for _, s := range steps(c) {
		state := fmt.Sprint(s["status"])
		if s["locked"] == true {
			state = "L"
		}
		out += fmt.Sprintf(" %v %s", s["position"], state)
	}
	return out + fmt.Sprintf(" | %v %v", c["status"], c["waiting"])
}

func TestCampaignRosterWhileTheCampaignIsRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.privateCourse(admin, "first", quizCourse("First"))
	a.approvedKali(admin)
	a.privateCourse(admin, "second", titledCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.addPerson("jo@example.com", false, false)
	a.joinClass(admin, a.personID(admin, "jo@example.com"), soc)
	for _, grid := range []bool{false, true} {
		r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
			"courses": []string{"first", "second"}, "classIds": []any{soc}, "opensOn": dayFrom(1)})
		if r.status != 201 {
			t.Fatalf("assign: %d %v", r.status, r.body)
		}
		id := r.body["id"].(float64)
		a.queries.take()
		for _, view := range []map[string]map[string]any{a.rosterOf(admin, id), a.gridOf(admin, soc, id)} {
			if view["jo@example.com"]["opensLater"] != true {
				t.Error("the server did not distinguish tomorrow's opening from a closed window")
			}
		}
		if n := a.queries.take(); n["GetCoursePackage"]+n["GetCoursePackageZip"] != 0 || n["ListManifests"] != 2 || n["ListCourses"] != 2 {
			t.Errorf("per-Course reads for Campaign progress: %v", n)
		}
		reached, release := a.holdQuery("ListCampaignCourses")
		visible := make(chan bool, 1)
		go func() {
			if grid {
				visible <- len(a.gridOf(admin, soc, id)) != 0
			} else {
				visible <- a.assignments(admin)[id] != nil
			}
		}()
		select {
		case <-reached:
		case <-time.After(10 * time.Second):
			t.Fatal("staff read did not reach Campaign Courses")
		}
		if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", admin); r.status != 204 {
			t.Fatalf("remove: %d %v", r.status, r.body)
		}
		release()
		if <-visible {
			t.Errorf("removed Campaign shown as finished with no Courses (grid=%t)", grid)
		}
	}
}

// rosterOf is each current member's Campaign progress on the Campaign id's roster, by email.
func (a *app) rosterOf(admin string, id float64) map[string]map[string]any {
	a.t.Helper()
	out := map[string]map[string]any{}
	for email, p := range onIt(a.page(admin, fmt.Sprintf("/api/assignments/%v", id))) {
		c, _ := p["campaign"].(map[string]any)
		if c == nil {
			a.t.Fatalf("%s on the roster has no Campaign progress: %v", email, p)
		}
		out[email] = c
	}
	return out
}

// gridOf is each member's progress in the Campaign id on the Class class's grid, by email.
func (a *app) gridOf(admin string, class any, id float64) map[string]map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", admin)
	if r.status != 200 {
		a.t.Fatalf("the Class grid: %d %v", r.status, r.body)
	}
	out := map[string]map[string]any{}
	for _, m := range r.body["members"].([]any) {
		m := m.(map[string]any)
		for _, c := range m["campaigns"].([]any) {
			if c := c.(map[string]any); c["id"] == id {
				out[m["email"].(string)] = c
			}
		}
	}
	return out
}

// Staff's roster and the Class grid show each current member of a Campaign the same count, Courses and waiting
// reason as that member's Home: a late joiner with prior work, someone new,
// two people of the same name and a long email. Reading them records nothing, its database reads do not grow with the
// people on it, a member who moves Class leaves both, and a Trainee lists nobody.
func TestTheRosterAndClassGridShowEachMembersCampaignAsHomeShowsIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	long := strings.Repeat("a", 60) + "@" + strings.Repeat("training-", 6) + "example.com"
	cookies := map[string]string{}
	for _, email := range []string{"sam@example.com", "alex@example.com", "sam@other.example", long} {
		cookies[email] = a.addPerson(email, false, false)
	}
	sam, alex := cookies["sam@example.com"], cookies["alex@example.com"]
	a.approvedKali(admin)
	a.privateCourse(admin, "file-basics", quizCourse("File basics"))
	a.privateCourse(admin, "shared-folders", sharesCourse())

	// Alex finished File basics through an Assignment of their own, which stays.
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "file-basics", "personIds": []any{a.personID(admin, "alex@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.answerAU(alex, "file-basics", "practice", "x")
	a.verifiedPassed(alex, "file-basics")

	soc := a.newClass(admin, "SOC").body["id"]
	blue := a.newClass(admin, "Blue").body["id"]
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Windows shares", "goal": "Share a folder safely.",
		"courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	for email := range cookies {
		a.joinClass(admin, a.personID(admin, email), soc)
	}

	// same checks staff's two reads against every member's Home, read after them, so the staff reads come first.
	same := func(when string, want map[string]string) {
		t.Helper()
		roster, grid := a.rosterOf(admin, id), a.gridOf(admin, soc, id)
		if len(roster) != len(want) || len(grid) != len(want) {
			t.Fatalf("%s: the roster has %d, the grid %d, not %d", when, len(roster), len(grid), len(want))
		}
		for email, w := range want {
			home := progressView(a.campaignOn(cookies[email]))
			if got := progressView(roster[email]); got != home || !strings.HasPrefix(got, w) {
				t.Fatalf("%s: %s on the roster %q, on Home %q, want %q", when, email, got, home, w)
			}
			if got := progressView(grid[email]); got != home {
				t.Fatalf("%s: %s on the grid %q, on Home %q", when, email, got, home)
			}
		}
	}
	same("at the start", map[string]string{
		"alex@example.com": "1: 1 passed 2 not_started | <nil> <nil>", "sam@example.com": "0: 1 not_started 2 L | <nil> <nil>",
		"sam@other.example": "0: 1 not_started 2 L", long: "0: 1 not_started 2 L",
	})

	// Staff see every Course named, with the version each person is measured on, for the evidence link.
	roster := a.rosterOf(admin, id)
	if s := steps(roster["sam@example.com"]); s[1]["title"] != "Shared folders" || s[1]["slug"] != "shared-folders" || s[0]["version"] != 1.0 {
		t.Fatalf("Sam's Courses to staff: %v", s)
	}

	// Sam finishes the first: staff see the second Course open before Sam's Home is read, and a read records nothing.
	a.answerAU(sam, "file-basics", "practice", "x")
	opens := func() (n int) {
		t.Helper()
		if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM campaign_opens WHERE person_id = $1", a.personID(admin, "sam@example.com")).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	was := opens()
	if got := a.rosterOf(admin, id)["sam@example.com"]["stepsDone"]; got != 1.0 {
		t.Fatalf("Sam's Courses done on the roster: %v", got)
	}
	if n := opens(); n != was {
		t.Fatalf("Sam's openings recorded by staff reads: %d, was %d", n, was)
	}
	same("after Sam's pass", map[string]string{"sam@example.com": "1: 1 passed 2 not_started", "alex@example.com": "1:", "sam@other.example": "0:", long: "0:"})

	// However many people it reaches, each read is a fixed set of queries, none of them per person and none a write.
	count := func() map[string]int {
		a.queries.take()
		a.assignments(admin)
		a.gridOf(admin, soc, id)
		return a.queries.take()
	}
	before := count()
	for _, email := range []string{"jo@example.com", "kim@example.com"} {
		cookies[email] = a.addPerson(email, false, false)
		a.joinClass(admin, a.personID(admin, email), soc)
	}
	after := count()
	for _, name := range []string{"ListCampaignOpens", "ListAssignmentPeople", "ListCampaignCourses"} {
		if before[name] != after[name] || after[name] == 0 {
			t.Fatalf("%s with 4 people %d, with 6 %d", name, before[name], after[name])
		}
	}
	if n := after["CampaignOpensOf"] + after["RecordCampaignOpen"] + after["CampaignCoursesOf"]; n != 0 {
		t.Fatalf("per-person Campaign queries in staff reads: %v", after)
	}

	// Leaving the Class leaves the roster and the grid; the work stays with the person, and the Campaign is not the other Class's.
	a.joinClass(admin, a.personID(admin, "sam@other.example"), blue)
	a.leaveClass(admin, a.personID(admin, "sam@other.example"), soc)
	delete(cookies, "sam@other.example")
	same("after a move", map[string]string{"sam@example.com": "1:", "alex@example.com": "1:", long: "0:", "jo@example.com": "0:", "kim@example.com": "0:"})
	if g := a.gridOf(admin, blue, id); len(g) != 0 {
		t.Fatalf("the Campaign on the other Class's grid: %v", g)
	}

	// A Trainee lists no peers.
	for _, path := range []string{"/api/assignments/page", fmt.Sprintf("/api/classes/%v/progress", soc)} {
		if r := a.do("GET", path, nil, "Cookie", sam); r.status != 403 {
			t.Fatalf("a Trainee reads %s: %d", path, r.status)
		}
	}
}
