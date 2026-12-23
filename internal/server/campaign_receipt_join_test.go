package server_test

import (
	"fmt"
	"testing"
	"time"
)

// finishedBoth has the person pass both quiz Courses first and second through Assignments of their own.
func (a *app) finishedBoth(admin, cookie string, person any) {
	a.t.Helper()
	for _, slug := range []string{"first", "second"} {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{person}}); r.status != 201 {
			a.t.Fatalf("assign: %d %v", r.status, r.body)
		}
		a.answerAU(cookie, slug, "practice", "x")
		a.verifiedPassed(cookie, slug)
	}
}

// campaignFor assigns a Campaign of first and second to class and gives the answer.
func (a *app) campaignFor(admin string, class any, title string) resp {
	a.t.Helper()
	return a.assign(admin, map[string]any{"kind": "campaign", "title": title, "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{class}})
}

// count is one number the database answers.
func (a *app) count(query string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRowContext(a.t.Context(), query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// The receipts that prior work earns commit with the Campaign or the join that earns them, or nothing does: a receipt
// refused partway through a Class fails the whole creation, and a refused join leaves the person where they were.
func TestPriorWorkReceiptsCommitWithTheCampaignOrTheJoin(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	alex := a.addPerson("alex@example.com", false, false)
	sam := a.addPerson("sam@example.com", false, false)
	alexID, samID := a.personID(admin, "alex@example.com"), a.personID(admin, "sam@example.com")
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", quizCourse("Second"))
	versions := fmt.Sprintf("{%v,%v}", first, second)
	a.finishedBoth(admin, alex, alexID)
	a.finishedBoth(admin, sam, samID)
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, alexID, soc)
	a.joinClass(admin, samID, soc)

	// Sam's receipt is refused after Alex's is written: no Campaign and no receipt are left.
	stop := a.failNth(2, "AddCampaignReceipt", "disk full")
	if r := a.campaignFor(admin, soc, "Checks"); r.status < 400 {
		t.Fatalf("a Campaign whose receipts failed: %d %v", r.status, r.body)
	}
	if n := a.count("SELECT count(*) FROM assignments WHERE kind = 'campaign'"); n != 0 {
		t.Fatalf("Campaigns left after a failed creation: %d", n)
	}
	if n := a.count("SELECT count(*) FROM campaign_receipts"); n != 0 {
		t.Fatalf("receipts left after a failed creation: %d", n)
	}
	stop()
	a.queries.take()
	r := a.campaignFor(admin, soc, "Checks")
	if n := a.queries.take(); n["ListRegistrationStandings"] != 1 || n["ListManifests"] != 1 || n["AddCampaignReceipt"] != 2 {
		t.Fatalf("expected one projection and two receipts: %v", n)
	}
	if r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	if a.receiptsOf(alexID)[id].versions != versions || a.receiptsOf(samID)[id].versions != versions {
		t.Fatalf("receipts at creation: Alex %v, Sam %v", a.receiptsOf(alexID), a.receiptsOf(samID))
	}

	// A join whose receipt is refused fails and leaves Sam in SOC; once it can be written, the join keeps it.
	blue := a.newClass(admin, "Blue").body["id"]
	r = a.campaignFor(admin, blue, "Blue checks")
	if r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	other := r.body["id"].(float64)
	stop = a.failQuery("AddCampaignReceipt", "disk full")
	if r := a.joinClass(admin, samID, blue); r.status < 400 {
		t.Fatalf("a join whose receipt failed: %d %v", r.status, r.body)
	}
	if n := a.count("SELECT count(*) FROM people WHERE id = $1 AND class_id = $2", samID, soc); n != 1 {
		t.Fatal("a failed join moved Sam")
	}
	stop()
	if r := a.joinClass(admin, samID, blue); r.status >= 300 {
		t.Fatalf("join: %d %v", r.status, r.body)
	}
	if got := a.receiptsOf(samID); len(got) != 2 || got[other].versions != versions || got[id].versions != versions {
		t.Fatalf("Sam's receipts after the join: %v", got)
	}
}

// A join racing a Campaign's creation for the same Class keeps exactly one receipt of the joiner's prior work,
// whichever writes first.
func TestAJoinRacingCampaignCreationKeepsOneReceipt(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	kim := a.addPerson("kim@example.com", false, false)
	kimID := a.personID(admin, "kim@example.com")
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", quizCourse("Second"))
	versions := fmt.Sprintf("{%v,%v}", first, second)
	a.finishedBoth(admin, kim, kimID)

	race := func(name, held string, start, then func() resp) {
		t.Helper()
		reached, release := a.holdQuery(held)
		answers := make(chan resp, 2)
		go func() { answers <- start() }()
		select {
		case <-reached:
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: never reached %s", name, held)
		}
		go func() { answers <- then() }()
		a.waitForWriter()
		release()
		var id float64
		for range 2 {
			r := <-answers
			if r.status >= 300 {
				t.Fatalf("%s: %d %v", name, r.status, r.body)
			}
			if x, ok := r.body["id"].(float64); ok {
				id = x
			}
		}
		if got := a.receiptsOf(kimID); got[id].versions != versions || a.count("SELECT count(*) FROM campaign_receipts WHERE assignment_id = $1", id) != 1 {
			t.Fatalf("%s: Kim's receipts %v for Campaign %v", name, got, id)
		}
	}

	// The Campaign writes first: the join waits, then sees it.
	soc := a.newClass(admin, "SOC").body["id"]
	race("Campaign first", "ClassMemberIDs",
		func() resp { return a.campaignFor(admin, soc, "Checks") },
		func() resp { return a.joinClass(admin, kimID, soc) })

	// The join writes first: the Campaign waits, then sees Kim as a member.
	blue := a.newClass(admin, "Blue").body["id"]
	race("join first", "PersonAssignments",
		func() resp { return a.joinClass(admin, kimID, blue) },
		func() resp { return a.campaignFor(admin, blue, "Blue checks") })
}

// An Assignment to a person and their Class, and a Campaign for that Class, made at once: both go through.
func TestCampaignCreationAlongsideAnAssignmentToAMemberAndTheirClass(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	a.addPerson("kim@example.com", false, false)
	kim := a.personID(admin, "kim@example.com")
	soc := a.newClass(admin, "SOC").body["id"]
	if r := a.joinClass(admin, kim, soc); r.status != 204 {
		t.Fatal(r.status, r.body)
	}
	a.privateCourse(admin, "first", quizCourse("First"))
	a.privateCourse(admin, "second", quizCourse("Second"))

	answers := make(chan resp, 2)
	held, release := a.holdQuery("AddAssignmentClasses")
	go func() {
		answers <- a.assign(admin, map[string]any{"kind": "course", "slug": "first",
			"personIds": []any{kim}, "classIds": []any{soc}})
	}()
	select {
	case <-held:
	case <-time.After(within):
		t.Fatal("Assignment never reached the Class")
	}
	go func() { answers <- a.campaignFor(admin, soc, "Checks") }()
	a.waitForWriter()
	release()
	for range 2 {
		if r := <-answers; r.status != 201 {
			t.Errorf("assignment: %d %v", r.status, r.body)
		}
	}
}
