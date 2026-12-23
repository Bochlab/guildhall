package server_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// receipt is a completion receipt as the database keeps it.
type receipt struct {
	versions string
	at       time.Time
}

// receiptsOf is every completion receipt the person holds, by Campaign.
func (a *app) receiptsOf(person any) map[float64]receipt {
	a.t.Helper()
	rows, err := a.pool.QueryContext(a.t.Context(), "SELECT r.assignment_id, c.course_id, r.completed_at FROM campaign_receipts r JOIN campaign_receipt_courses c ON c.receipt_id = r.id WHERE r.person_id = $1 ORDER BY r.id, c.position", person)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	out := map[float64]receipt{}
	for rows.Next() {
		var id, version int64
		var at db.Time
		if err := rows.Scan(&id, &version, &at); err != nil {
			a.t.Fatal(err)
		}
		if r, ok := out[float64(id)]; ok {
			out[float64(id)] = receipt{fmt.Sprintf("%s,%d}", strings.TrimSuffix(r.versions, "}"), version), at.Time}
		} else {
			out[float64(id)] = receipt{fmt.Sprintf("{%d}", version), at.Time}
		}
	}
	return out
}

// receiptOn is the receipt a Campaign row or a staff read shows, as "versions at", "" when none.
func receiptOn(c map[string]any) string {
	r, _ := c["receipt"].(map[string]any)
	if r == nil {
		return ""
	}
	return fmt.Sprint(r["versions"], " ", r["completedAt"])
}

// courseReach is who an Approval or retirement of Course version id reaches.
func (a *app) courseReach(admin string, id any) map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/reach", id), nil, "Cookie", admin)
	if r.status != 200 {
		a.t.Fatalf("reach: %d %v", r.status, r.body)
	}
	return r.body
}

// A Campaign completed keeps one dated receipt with the exact versions: kept by the standing check with no read of the
// person's, at a join for work done before, once however many reads race, and through a rejoin, a new version, a
// retirement and the Campaign's removal. Home and staff show the same receipt, Home offers no Continue in it, Course
// reach names the Campaign and who has not finished it, staff are alerted to a retired Course, and the results export
// carries every receipt.
func TestACompletedCampaignKeepsOneDatedReceiptAcrossCourseUpdates(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	alex := a.addPerson("alex@example.com", false, false)
	kim := a.addPerson("kim@example.com", false, false)
	samID, alexID, kimID := a.personID(admin, "sam@example.com"), a.personID(admin, "alex@example.com"), a.personID(admin, "kim@example.com")
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", quizCourse("Second"))
	versions := fmt.Sprintf("{%v,%v}", first, second)

	// Alex finished both Courses through Assignments of their own before the Campaign was made.
	for _, slug := range []string{"first", "second"} {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{alexID}}); r.status != 201 {
			t.Fatalf("assign: %d %v", r.status, r.body)
		}
		a.answerAU(alex, slug, "practice", "x")
		a.verifiedPassed(alex, slug)
	}
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, samID, soc)
	a.joinClass(admin, kimID, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks for sam@example.com", "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	if len(a.receiptsOf(samID)) != 0 || len(a.receiptsOf(kimID)) != 0 {
		t.Fatal("a receipt for someone who has not finished")
	}

	// Alex joins with the work done: completed at the join, before any read of theirs.
	a.joinClass(admin, alexID, soc)
	if got := a.receiptsOf(alexID)[id]; got.versions != versions {
		t.Fatalf("Alex's receipt at the join: %v, want %s", got, versions)
	}

	// Sam passes both; the last result's standing check keeps the receipt, with the tab closed and nothing read.
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	a.answerAU(sam, "second", "practice", "x")
	eventually(t, "Sam's receipt", func() bool { return a.receiptsOf(samID)[id].versions == versions })
	kept := a.receiptsOf(samID)[id]

	// However many reads race, one receipt each; Home and both staff reads show the same one, and no Continue.
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { a.home(sam); a.home(alex) })
	}
	wg.Wait()
	var n int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM campaign_receipts").Scan(&n); err != nil || n != 2 {
		t.Fatalf("receipts: %d %v", n, err)
	}
	h := a.home(sam)
	c := campaignRow(t, h)
	if c["status"] != "passed" || receiptOn(c) == "" || h["continue"] != nil {
		t.Fatalf("Sam's completed Campaign on Home: %v, continue %v", c, h["continue"])
	}
	if at, _ := time.Parse(time.RFC3339Nano, c["receipt"].(map[string]any)["completedAt"].(string)); !at.Equal(kept.at) || at.Location() != time.UTC {
		t.Fatalf("Home's date %v, kept %v", at, kept.at)
	}
	if v := fmt.Sprint(c["receipt"].(map[string]any)["versions"]); v != "[1 1]" {
		t.Fatalf("Home's receipt versions: %s", v)
	}
	roster, grid := a.rosterOf(admin, id), a.gridOf(admin, soc, id)
	for _, email := range []string{"sam@example.com", "alex@example.com"} {
		if receiptOn(roster[email]) == "" || receiptOn(roster[email]) != receiptOn(grid[email]) {
			t.Fatalf("%s's receipt on the roster %v, the grid %v", email, roster[email], grid[email])
		}
	}
	if receiptOn(roster["sam@example.com"]) != receiptOn(c) || receiptOn(roster["kim@example.com"]) != "" {
		t.Fatalf("staff's receipts: %v", roster)
	}

	// Leaving and rejoining keeps the one receipt, with its date.
	a.joinClass(admin, samID, 0)
	a.joinClass(admin, samID, soc)
	a.home(sam)
	if got := a.receiptsOf(samID); len(got) != 1 || got[id] != kept {
		t.Fatalf("Sam's receipts after a rejoin: %v, kept %v", got, kept)
	}

	// Before a new version of the first Course is approved, its reach names the Campaign at Course 1 and Kim, the one
	// current member who has not finished it.
	a.writeCourse("first", func() map[string]string { f := quizCourse("First"); f["intro.md"] = "# Again\n"; return f }())
	next := a.submitFolder(admin, "first")
	reach := a.courseReach(admin, next)
	if cs := fmt.Sprint(reach["campaigns"]); reach["unfinished"] != 1.0 || !strings.Contains(cs, "position:1") || !strings.Contains(cs, "unfinished:1") || strings.Contains(cs, "gap") {
		t.Fatalf("reach of the new version: %v", reach)
	}
	if r := a.approveCourse(admin, next); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	// The receipt stands; Sam's Home still shows it with no Continue, and Kim resumes at Course 1 as before.
	h = a.home(sam)
	if c := campaignRow(t, h); a.receiptsOf(samID)[id] != kept || c["status"] != "passed" || receiptOn(c) != receiptOn(roster["sam@example.com"]) || h["continue"] != nil {
		t.Fatalf("Sam after a new version: %v, continue %v", c, h["continue"])
	}
	if got := stepsView(a.campaignOn(kim)); got != "0: 1 First not_started 2 <nil> L" {
		t.Fatalf("Kim after a new version: %s", got)
	}

	// Retiring the second Course: its reach warns, staff are alerted, nobody new is granted it, and receipts stay.
	reach = a.courseReach(admin, second)
	if cs := fmt.Sprint(reach["campaigns"]); !strings.Contains(cs, "position:2") || !strings.Contains(cs, "Retiring it leaves Course 2") {
		t.Fatalf("reach of a retirement: %v", reach)
	}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", second), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if gaps := fmt.Sprint(a.assignments(admin)[id]["gaps"]); !strings.Contains(gaps, "Course 2, Second, is retired") {
		t.Fatalf("staff not alerted to the retired Course: %s", gaps)
	}
	if r := a.learn(kim, "second"); r.status != 404 {
		t.Fatalf("a retired Course opened to kim: %d", r.status)
	}
	if r := a.learn(sam, "second"); r.status != 200 || r.body["retired"] != false {
		t.Fatalf("a retired Course closed to sam, who passed it: %d %v", r.status, r.body)
	}
	if a.receiptsOf(samID)[id] != kept || a.receiptsOf(alexID)[id].versions != versions {
		t.Fatal("a retirement changed a receipt")
	}

	a.start()
	if after := receiptOn(a.campaignOn(sam)); after != receiptOn(c) {
		t.Fatalf("receipt changed on restart: %s", after)
	}

	// Removing the Campaign keeps every receipt, and the results export gives them, filtered by person.
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	if a.receiptsOf(samID)[id] != kept {
		t.Fatal("removing the Campaign took Sam's receipt")
	}
	impact := a.do("GET", fmt.Sprintf("/api/people/%v/impact", samID), nil, "Cookie", admin)
	if impact.status != 200 || !slices.Contains(impact.body["held"].([]any), "campaign_receipts") {
		t.Fatalf("receipt missing from retention: %v", impact.body)
	}
	for _, f := range []struct {
		filters map[string]any
		want    int
	}{{map[string]any{}, 2}, {map[string]any{"person": samID}, 1}, {map[string]any{"person": kimID}, 0}, {map[string]any{"version": first}, 2}, {map[string]any{"course": "second"}, 2},
		{map[string]any{"course": "second", "version": second}, 2}, {map[string]any{"course": "second", "version": first}, 0}} {
		st, x, body := a.startExport(admin, "results", f.filters)
		if st != 201 && st != 200 {
			t.Fatalf("export %v: %d %s", f.filters, st, body)
		}
		var got []map[string]any
		for _, it := range a.pagesOf(admin, x, 1) {
			var row map[string]any
			json.Unmarshal(it, &row)
			if row["kind"] == "campaign_receipt" {
				got = append(got, row)
			}
		}
		if len(got) != f.want {
			t.Fatalf("receipts in an export by %v: %v", f.filters, got)
		}
		for _, row := range got {
			if row["campaign"] != id || row["title"] != nil || !strings.HasSuffix(fmt.Sprint(row["at"]), "Z") || fmt.Sprint(row["courses"]) != "[first second]" || fmt.Sprint(row["versions"]) != "[1 1]" ||
				fmt.Sprint(row["versionIds"]) != fmt.Sprint([]any{first, second}) || row["state"] != "completed" {
				t.Fatalf("an exported receipt: %v", row)
			}
		}
	}
}

// An Approval racing a completion never mixes versions: the receipt names the set that was Approved together, or the
// completion waits for the new version, which the person finishes, once.
func TestAnApprovalRacingCompletionKeepsOneConsistentReceipt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	samID := a.personID(admin, "sam@example.com")
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", quizCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, samID, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatalf("a Campaign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.answerAU(sam, "first", "practice", "x")
	a.verifiedPassed(sam, "first")
	a.writeCourse("first", func() map[string]string { f := quizCourse("First"); f["intro.md"] = "# Again\n"; return f }())
	next := a.submitFolder(admin, "first")

	// The completing check reaches its write; the new version of the first Course is approved meanwhile.
	reached, release := a.holdQuery("AddCampaignReceipt")
	answered := make(chan struct{})
	go func() { defer close(answered); a.answerAU(sam, "second", "practice", "x") }()
	select {
	case <-reached:
	case <-time.After(20 * time.Second):
		t.Fatal("the completion never reached its receipt")
	}
	approved := make(chan int, 1)
	go func() { approved <- a.approveCourse(admin, next).status }()
	approvalWon := false
	select {
	case st := <-approved:
		approvalWon = true
		if st != 200 {
			t.Fatalf("approve: %d", st)
		}
		release()
	case <-time.After(3 * time.Second):
		release() // the Approval waits on the completion: the old set was Approved together
		if st := <-approved; st != 200 {
			t.Fatalf("approve: %d", st)
		}
	}
	<-answered
	got := a.receiptsOf(samID)
	switch got[id].versions {
	case fmt.Sprintf("{%v,%v}", first, second):
		if approvalWon {
			t.Fatal("a receipt was written on the old versions after Approval committed")
		}
	case "":
		// The Approval won: the first Course changed, Home says where to resume, and finishing it completes the Campaign.
		c := a.campaignOn(sam)
		if c["receipt"] != nil || !strings.Contains(fmt.Sprint(c["waiting"]), "Course 1 has a new version") {
			t.Fatalf("Sam after the Approval: %v", c)
		}
		if to, _ := continueTo(a.home(sam)); to != "first/practice" {
			t.Fatalf("Sam resumes at %s", to)
		}
		a.answerAU(sam, "first", "practice", "x")
		eventually(t, "Sam's receipt on the new version", func() bool { return a.receiptsOf(samID)[id].versions == fmt.Sprintf("{%v,%v}", next, second) })
	default:
		t.Fatalf("a receipt naming versions never Approved together: %v", got)
	}
	if len(a.receiptsOf(samID)) != 1 {
		t.Fatalf("Sam's receipts: %v", a.receiptsOf(samID))
	}
}

// Two Courses of a Campaign finished at the same moment: whichever answer is stored later sees the other's pass, so the
// receipt is always written, with both versions.
func TestConcurrentFinalResultsKeepACampaignReceipt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", quizCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatal(r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "second", "personIds": []any{person}})
	open := map[string]any{}
	for _, slug := range []string{"first", "second"} {
		l, start := a.playAU(sam, slug, a.auIndex(sam, slug, "practice"), "")
		if start.status != 200 {
			t.Fatalf("start %s: %d %v", slug, start.status, start.body)
		}
		open[slug] = l
	}
	held, release := a.holdQuery("commit after SaveRegistration")
	done := make(chan resp, 2)
	answer := func(slug string) {
		done <- a.auDo(sam, open[slug], "responses", map[string]any{"responses": map[string]string{"run": "x"}})
	}
	go answer("first")
	select {
	case <-held:
	case <-time.After(within):
		t.Fatal("the first result never reached its commit")
	}
	go answer("second")
	// Wait until the second answer either waits for the first or finished without it.
	eventually(t, "the second answer", func() bool {
		return a.waiting() > 0 || len(done) > 0
	})
	release()
	for range 2 {
		if r := <-done; r.status != 200 {
			t.Fatalf("an answer: %d %v", r.status, r.body)
		}
	}
	if got := a.receiptsOf(person)[r.body["id"].(float64)]; got.versions != fmt.Sprintf("{%v,%v}", first, second) {
		t.Fatalf("receipt after both final results: %v", got)
	}
}

func TestCampaignReadsShowTheWinningReceipt(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	for _, slug := range []string{"first", "second"} {
		a.privateCourse(admin, slug, quizCourse(slug))
		a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{person}})
		a.answerAU(sam, slug, "practice", "x")
	}
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{soc}})
	if r.status != 201 || len(a.receiptsOf(person)) != 1 {
		t.Fatal("Campaign creation did not keep the member's prior work")
	}
	// Simulate an existing Campaign with no receipt yet. Two reads discover completion together.
	a.sql("DELETE FROM campaign_receipts")
	held, release := a.holdQuery("turn")
	loser := make(chan string, 1)
	go func() { loser <- receiptOn(a.campaignOn(sam)) }()
	select {
	case <-held:
	case <-time.After(within):
		t.Fatal("first read never attempted to keep the receipt")
	}
	winner := receiptOn(a.campaignOn(sam))
	release()
	if got := <-loser; got == "" || got != winner {
		t.Fatalf("losing read returned %q, winner %q", got, winner)
	}
}

func TestCampaignWarnsOnReplacementOfItsLastCourse(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	person := a.personID(admin, "sam@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	a.privateCourse(admin, "second", quizCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, person, soc)
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Checks", "goal": "Practice.",
		"courses": []any{"first", "second"}, "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatal(r.body)
	}
	a.answerAU(sam, "first", "practice", "x")
	old, _ := a.playAU(sam, "second", a.auIndex(sam, "second", "practice"), "")
	a.moved(admin, a.newVersion(admin, "second", quizCourse("Second revised")), 0, true)
	c := a.campaignOn(sam)
	if c["stepsDone"] != 1.0 || !strings.Contains(fmt.Sprint(c["waiting"]), "Course 2 has a new version") {
		t.Fatalf("no notice for the last Course: %v", c)
	}
	if to, _ := continueTo(a.home(sam)); to != "second/practice" {
		t.Fatalf("resume at %s", to)
	}
	if r := a.auDo(sam, old, "responses", map[string]any{"responses": map[string]string{"run": "x"}}); r.status != 409 || r.body["code"] != "au_closed" {
		t.Fatalf("old launch still accepts results: %d", r.status)
	}
}

// A retired prerequisite stays required: who passed it goes on, who did not start it is stopped there, and staff are
// alerted. Staff can restore the same slug.
func TestCampaignGapBlocksLaterCoursesUntilAnOrdinaryApproval(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	late := a.addPerson("late@example.com", false, false)
	a.approvedKali(admin)
	first := a.privateCourse(admin, "first", quizCourse("First"))
	second := a.privateCourse(admin, "second", titledCourse("Second"))
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, a.personID(admin, "sam@example.com"), soc)
	a.joinClass(admin, a.personID(admin, "late@example.com"), soc)
	for _, title := range []string{"Checks", "Practice"} {
		r := a.assign(admin, map[string]any{"kind": "campaign", "title": title, "goal": "Practice.",
			"courses": []any{"first", "second"}, "classIds": []any{soc}})
		if r.status != 201 {
			t.Fatal(r.body)
		}
	}
	a.answerAU(sam, "first", "practice", "x")
	if a.imageOf(sam, second) != 200 {
		t.Fatal("second Course did not open")
	}
	reach := a.courseReach(admin, first)
	if reach["unfinished"] != 2.0 || len(reach["campaigns"].([]any)) != 2 || strings.Count(fmt.Sprint(reach["campaigns"]), "gap:") != 2 {
		t.Fatalf("reach: %v", reach)
	}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", first), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if a.learn(sam, "first").status != 200 || a.imageOf(sam, second) != 200 {
		t.Fatal("the retirement took away what Sam's pass opened")
	}
	if a.learn(late, "first").status != 404 || a.imageOf(late, second) != 404 || a.home(late)["continue"] != nil {
		t.Fatal("the retired step still grants access to someone who did not start it")
	}
	for _, c := range a.assignments(admin) {
		if c["kind"] == "campaign" && !strings.Contains(fmt.Sprint(c["gaps"]), "Course 1") {
			t.Fatalf("no staff alert: %v", c)
		}
	}
	a.moved(admin, a.newVersion(admin, "first", quizCourse("First restored")), 0, false)
	if a.imageOf(late, second) != 404 {
		t.Fatal("restoration bypassed the new prerequisite")
	}
	a.answerAU(late, "first", "practice", "x")
	if a.imageOf(late, second) != 200 {
		t.Fatal("second Course stayed locked after passing the new ordinary version")
	}
}
