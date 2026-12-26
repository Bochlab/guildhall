package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// sharesCourse is a Course with a knowledge check and a Range Unit (one), titled Shared folders.
func sharesCourse() map[string]string {
	f := mixqCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: MixQ", "title: Shared folders", 1)
	return f
}

// campaignOn is the person's one Campaign row on Home.
func (a *app) campaignOn(cookie string) map[string]any {
	a.t.Helper()
	c := campaignRow(a.t, a.home(cookie))
	if c == nil {
		a.t.Fatal("no Campaign on Home")
	}
	return c
}

// stepsView is a Campaign row as "done: position title state ...", a state L when locked, else its status.
func stepsView(c map[string]any) string {
	done, _ := c["stepsDone"].(float64) // absent when none
	out := fmt.Sprintf("%v:", done)
	for _, s := range steps(c) {
		state := fmt.Sprint(s["status"])
		if s["locked"] == true {
			state = "L"
		}
		out += fmt.Sprintf(" %v %v %s", s["position"], s["title"], state)
	}
	return out
}

// verifiedPassed checks that the person's Course slug counts as passed.
func (a *app) verifiedPassed(cookie, slug string) {
	a.t.Helper()
	if p, _ := a.learn(cookie, slug).body["progress"].(map[string]any); p["status"] != "passed" {
		a.t.Fatalf("%s: %v", slug, p)
	}
}

// A late joiner who finished the first Course elsewhere goes straight to the second; a new member starts at the first and
// sees the second only once the first counts, and then the same next unit as everyone else, on Home and the Course page
// alike. A new version of a passed prerequisite locks nothing, and leaving keeps the work and the Range. One Registration.
func TestACampaignOpensTheNextCourseOnceTheOneBeforeCounts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)   // guildhallp2
	alex := a.addPerson("alex@example.com", false, false) // guildhallp3
	samID, alexID := a.personID(admin, "sam@example.com"), a.personID(admin, "alex@example.com")
	a.approvedKali(admin)
	basics := a.privateCourse(admin, "file-basics", quizCourse("File basics"))
	a.privateCourse(admin, "shared-folders", sharesCourse())

	// Alex finished File basics through a direct Assignment, since removed.
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "file-basics", "personIds": []any{alexID}})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.answerAU(alex, "file-basics", "practice", "x")
	a.verifiedPassed(alex, "file-basics")
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", r.body["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}

	soc := a.newClass(admin, "SOC").body["id"]
	if r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Windows shares", "goal": "Share a folder safely.",
		"courses": []any{"file-basics", "shared-folders"}, "classIds": []any{soc}}); r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	a.joinClass(admin, samID, soc)
	a.joinClass(admin, alexID, soc)

	// Alex: 1 of 2, the second open by the Campaign alone, Continue at its first unit, the same on its page.
	if got := stepsView(a.campaignOn(alex)); got != "1: 1 File basics passed 2 Shared folders not_started" {
		t.Fatalf("Alex's Campaign: %s", got)
	}
	h := a.home(alex)
	if to, _ := continueTo(h); to != "shared-folders/practice" {
		t.Fatalf("Alex's Continue: %v", h["continue"])
	}
	if next := a.learn(alex, "shared-folders").body["next"].(map[string]any); fmt.Sprint(next) != fmt.Sprint(h["continue"]) {
		t.Fatalf("the Course page's next %v, Home's %v", next, h["continue"])
	}
	l, start := a.playAU(alex, "shared-folders", a.auIndex(alex, "shared-folders", "practice"), "")
	if start.status != 200 {
		t.Fatalf("Alex starts the second Course's check: %d %v", start.status, start.body)
	}
	if to, started := continueTo(a.home(alex)); to != "shared-folders/practice" || !started {
		t.Fatalf("Alex resumes: %s %v", to, started)
	}
	if r := a.auDo(alex, l, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}

	// Sam: 0 of 2, the second locked, unnamed, and refused by direct URL.
	c := a.campaignOn(sam)
	if got := stepsView(c); got != "0: 1 File basics not_started 2 <nil> L" || c["waiting"] != nil {
		t.Fatalf("Sam's Campaign: %s %v", got, c["waiting"])
	}
	if r := a.learn(sam, "shared-folders"); r.status != 404 {
		t.Fatalf("Sam opens the locked Course: %d", r.status)
	}
	if r := a.launchUnit(sam, "shared-folders", "one"); r.status != 404 {
		t.Fatalf("Sam launches the locked Course's Range: %d %v", r.status, r.body)
	}

	// Sam finishes the first: counted once, the second open with the same next unit as Alex's.
	a.answerAU(sam, "file-basics", "practice", "x")
	c = a.campaignOn(sam)
	if got := stepsView(c); got != "1: 1 File basics passed 2 Shared folders not_started" || c["waiting"] != nil {
		t.Fatalf("Sam's Campaign after: %s %v", got, c["waiting"])
	}
	if to, _ := continueTo(a.home(sam)); to != "shared-folders/practice" {
		t.Fatalf("Sam's Continue: %v", a.home(sam)["continue"])
	}
	var regs int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM registrations WHERE person_id = $1 AND course_id = $2", samID, basics).Scan(&regs); err != nil || regs != 1 {
		t.Fatalf("Sam's registrations of File basics: %d %v", regs, err)
	}

	// Alex takes the second Course's Range through the Campaign alone.
	rangeID := a.passOne(alex, "guildhallp3", "shared-folders")

	// Leaving ends the grant and keeps the Range and the pass; rejoining gives them back.
	beforeLeaving := a.rangeLaunch(alex, "shared-folders", "one", "")
	a.leaveClass(admin, alexID, soc)
	if r := a.learn(alex, "shared-folders"); r.status != 404 {
		t.Fatalf("Alex opens the second Course after leaving: %d", r.status)
	}
	if a.ranges(alex)[rangeID] == nil {
		t.Fatal("leaving the Campaign took the Range")
	}
	a.joinClass(admin, alexID, soc)
	if r := a.submitOn(alex, beforeLeaving, newAction(), map[string]string{"fixed": "abc"}); r.status != 409 || r.body["code"] != "au_closed" {
		t.Fatalf("Submit on the pre-departure launch: %d %v", r.status, r.body)
	}
	if u := a.unit(alex, "shared-folders"); u["passedAt"] == nil {
		t.Fatalf("Alex's pass after rejoining: %v", u)
	}

	// A new version of the first Course, given to everyone, leaves Alex's pass of it: the second stays open, its work kept.
	a.moved(admin, a.newVersion(admin, "file-basics", func() map[string]string { f := quizCourse("File basics"); f["intro.md"] = "# Again\n"; return f }()), 0, true)
	if got := stepsView(a.campaignOn(alex)); got != "1: 1 File basics passed 2 Shared folders in_progress" {
		t.Fatalf("Alex's Campaign after a new version of the first Course: %s", got)
	}
	if u := a.unit(alex, "shared-folders"); u["passedAt"] == nil {
		t.Fatalf("Alex's pass after a new version of the first Course: %v", u)
	}
	if a.ranges(alex)[rangeID] == nil {
		t.Fatal("a new version of the first Course took the Range")
	}
}

// A publisher's lease launched through a Campaign's second Course holds while the Campaign still reaches the person,
// also when someone else joins; it ends on leaving and is not revived by rejoining, which takes a fresh launch. Before
// the unlock and after the window closes the Course does not launch; a direct Assignment stands on its own.
func TestACampaignLeaseOnALaterCourseFollowsMembership(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	a.addPerson("alex@example.com", false, false)
	samID, alexID := a.personID(admin, "sam@example.com"), a.personID(admin, "alex@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	geo := a.geoAssigned(admin)
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, samID, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Geology", "goal": "Read maps.",
		"courses": []string{"first", "geo"}, "classIds": []any{soc}, "closesOn": dayFrom(5)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	campaign := r.body["id"]
	if l := a.launchAU(sam, "geo", 0, nil); l.status != 404 {
		t.Fatalf("launch before the unlock: %d %v", l.status, l.body)
	}
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	eventually(t, "geo open", func() bool { return a.learn(sam, "geo").status == 200 })

	lease, entry, _ := a.handedOver(sam, 0)
	a.joinClass(admin, alexID, soc)
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("Sam's lease after Alex joined: %d", r.status)
	}
	a.leaveClass(admin, samID, soc)
	if r := a.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("Sam's lease after leaving: %d", r.status)
	}
	a.joinClass(admin, samID, soc)
	if r := a.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("the old lease after rejoining: %d", r.status)
	}
	lease, entry, _ = a.handedOver(sam, 0)
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("a fresh lease after rejoining: %d", r.status)
	}

	// A revised prerequisite, given to everyone, leaves Sam's pass of it, and with it the Course and the lease.
	a.moved(admin, a.newVersion(admin, "first", quizCourse("First revised")), 0, true)
	if r := a.learn(sam, "geo"); r.status != 200 {
		t.Fatalf("access after a prerequisite changed: %d", r.status)
	}
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("the lease after a prerequisite changed: %d", r.status)
	}

	// The window closed: no launch through it.
	a.offset.Store(int64(7 * 24 * time.Hour))
	if l := a.launchAU(sam, "geo", 0, nil); l.status != 409 || !strings.Contains(fmt.Sprint(l.body["error"]), "closed on") {
		t.Fatalf("launch after the window closed: %d %v", l.status, l.body)
	}
	if r := a.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("lease after the window closed: %d", r.status)
	}
	a.offset.Store(0)

	// A direct Assignment launched beside it holds on its own once the Campaign is removed.
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{samID}}); r.status != 201 {
		t.Fatalf("a direct Assignment: %d %v", r.status, r.body)
	}
	lease, entry, _ = a.handedOver(sam, 0)
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", campaign), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("the lease with its direct grant after the Campaign went: %d", r.status)
	}

	// Two Campaigns and a direct Assignment of the same Course: a row each, and still one Registration of its version.
	for _, title := range []string{"Maps", "More maps"} {
		if r := a.assign(admin, map[string]any{"kind": "campaign", "title": title, "goal": "Read maps.",
			"courses": []string{"first", "geo"}, "classIds": []any{soc}}); r.status != 201 {
			t.Fatalf("assign %s: %d %v", title, r.status, r.body)
		}
	}
	if rows := assignedOf(a.home(sam)); len(rows) != 3 {
		t.Fatalf("Sam's Home rows: %v", rows)
	}
	a.handedOver(sam, 0)
	var regs int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM registrations WHERE person_id = $1 AND course_id = $2", samID, geo).Scan(&regs); err != nil || regs != 1 {
		t.Fatalf("Sam's registrations of geo: %d %v", regs, err)
	}
}

// A Campaign grant belongs to one continuous membership. A new launch picks up the saved answer.
func TestCampaignRejoinNeedsAFreshActivityLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	a.privateCourse(admin, "last", finalQuizCourse())
	class := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, class)
	if r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []string{"first", "last"}, "classIds": []any{class}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	index := a.auIndex(sam, "last", "final")
	old, _ := a.playAU(sam, "last", index, "")
	answer := map[string]any{"responses": map[string]string{"q": "b"}}
	if r := a.auDo(sam, old, "state", answer); r.status != 200 {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	a.leaveClass(admin, person, class)
	a.joinClass(admin, person, class)
	if r := a.auDo(sam, old, "state", answer); r.status != 409 || r.body["code"] != "au_closed" {
		t.Fatalf("old launch after rejoining: %d %v", r.status, r.body)
	}
	if to, started := continueTo(a.home(sam)); to != "last/final" || !started {
		t.Fatalf("Continue after rejoining: %s %v", to, started)
	}
	fresh, r := a.playAU(sam, "last", index, "")
	if saved, _ := r.body["saved"].(map[string]any); r.status != 200 || !jsonEqual(saved["responses"], answer["responses"]) {
		t.Fatalf("fresh launch: %d %v", r.status, r.body)
	}
	// A direct grant added after launch cannot substitute for the original Campaign grant.
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "last", "personIds": []any{person}}); r.status != 201 {
		t.Fatalf("direct assignment: %d %v", r.status, r.body)
	}
	a.leaveClass(admin, person, class)
	if r := a.auDo(sam, fresh, "state", answer); r.status != 409 {
		t.Fatalf("substituted a later grant: %d %v", r.status, r.body)
	}
	a.joinClass(admin, person, class)
	both, _ := a.playAU(sam, "last", index, "")
	a.leaveClass(admin, person, class)
	if r := a.auDo(sam, both, "state", answer); r.status != 200 {
		t.Fatalf("lost original direct grant: %d %v", r.status, r.body)
	}
}

// A Range launch can wait behind another launch after reading the Course. Leaving the Class during that wait
// must not let the request spend a slot on a Course the learner can no longer launch.
func TestCampaignRangeLaunchRechecksMembershipAfterWaiting(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "first", sharesCourse())
	a.privateCourse(admin, "second", quizCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, soc)
	if r := a.campaignFor(admin, soc, "Checks"); r.status != 201 {
		t.Fatal(r.status, r.body)
	}

	held, release := a.holdQuery("turn")
	answer := make(chan resp, 1)
	go func() { answer <- a.launchUnit(sam, "first", "one") }()
	a.awaitHold(held, answer)
	if r := a.leaveClass(admin, person, soc); r.status != 204 {
		t.Fatal(r.status, r.body)
	}
	release()
	if r := <-answer; r.status != 404 || a.count("SELECT count(*) FROM ranges WHERE person_id = $1", person) != 0 {
		t.Fatalf("launch after departure: %d", r.status)
	}
}
