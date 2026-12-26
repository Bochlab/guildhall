package server_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// classCell is what the page of a Class shows of its only member in the Course slug, and the Courses the page has.
func (a *app) classCell(cookie string, class any, slug string) (cell map[string]any, courses string) {
	a.t.Helper()
	r := a.must(200, a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", cookie))
	var slugs []string
	for _, c := range r["courses"].([]any) {
		slugs = append(slugs, c.(map[string]any)["slug"].(string))
	}
	slices.Sort(slugs)
	cell, _ = r["members"].([]any)[0].(map[string]any)["courses"].(map[string]any)[slug].(map[string]any)
	return cell, strings.Join(slugs, ",")
}

// Two Classes ask for one Course on other days: the learner has it on the days of either, is late only once no due date is
// ahead, and does it once. The page of each Class counts by its own days, and has no Course that only the other asks for.
func TestTwoClassesAskForOneCourseOnOtherDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // guildhallp2
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	course := a.privateCourse(admin, "one-flag", oneFlagCourse())
	a.privateCourse(admin, "alone", titledCourse("Alone"))
	red, blue := a.newClass(admin, "Red").body["id"], a.newClass(admin, "Blue").body["id"]
	a.must(204, a.joinClass(admin, id, red))
	a.must(204, a.joinClass(admin, id, blue))
	give := func(slug string, class any, opens, due, closes int) {
		t.Helper()
		a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": slug, "classIds": []any{class}, "opensOn": dayFrom(opens), "dueOn": dayFrom(due), "closesOn": dayFrom(closes)}))
	}
	give("one-flag", red, 0, 1, 2)
	give("one-flag", blue, 4, 5, 6)
	give("alone", red, 0, 5, 6)

	for _, x := range []struct {
		day                       int
		blocked                   string
		late, lateInRed, lateBlue bool
	}{
		{0, "", false, false, false},
		{2, "", false, true, false}, // Red's due date has gone by, and Blue's is ahead
		{3, "opens on " + dayFrom(4), false, true, false},
		{4, "", false, true, false},
		{6, "", true, true, true},
		{7, "closed on " + dayFrom(6), true, true, true},
	} {
		a.offset.Store(int64(time.Duration(x.day) * 24 * time.Hour))
		if got := fmt.Sprint(a.unit(sam, "one-flag")["blocked"]); x.blocked == "" && got != "<nil>" || !strings.Contains(got, x.blocked) {
			t.Errorf("day %d: the unit is blocked by %q, want %q", x.day, got, x.blocked)
		}
		if got := a.learn(sam, "one-flag").body["progress"].(map[string]any)["pastDue"]; got != x.late {
			t.Errorf("day %d: late to the learner %v, want %v", x.day, got, x.late)
		}
		ofRed, reds := a.classCell(admin, red, "one-flag")
		ofBlue, blues := a.classCell(admin, blue, "one-flag")
		if ofRed["pastDue"] != x.lateInRed || ofBlue["pastDue"] != x.lateBlue {
			t.Errorf("day %d: late in Red %v and in Blue %v, want %v and %v", x.day, ofRed["pastDue"], ofBlue["pastDue"], x.lateInRed, x.lateBlue)
		}
		if reds != "alone,one-flag" || blues != "one-flag" {
			t.Errorf("day %d: the Courses of Red are %s, of Blue %s", x.day, reds, blues)
		}
	}

	// Done once, it is done for both.
	a.offset.Store(0)
	a.passOne(sam, "guildhallp2", "one-flag")
	for _, class := range []any{red, blue} {
		if c, _ := a.classCell(admin, class, "one-flag"); c["status"] != "passed" {
			t.Errorf("the Course passed, on the page of Class %v: %v", class, c)
		}
	}
	// The report has the person in each Class, and once in all.
	if r := a.report(admin, course); r["people"] != 1.0 || fmt.Sprint(r["classes"]) != "[map[class:Blue people:1 satisfied:1 started:1] map[class:Red people:1 satisfied:1 started:1]]" {
		t.Errorf("the Course's report: %v", r)
	}
}

// Leaving one of two Classes takes what that Class alone gave. What the other gives, or an Assignment that names the person,
// stays; so do the results, and a launch goes on for as long as anything still gives the Course.
func TestLeavingOneOfTwoClassesTakesOnlyWhatItGave(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // guildhallp2
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.geoAssigned(admin)
	a.privateCourse(admin, "next", quizCourse("Next"))
	reds := a.privateCourse(admin, "one-flag", oneFlagCourse())
	a.privateCourse(admin, "named", titledCourse("Named"))
	red, blue := a.newClass(admin, "Red").body["id"], a.newClass(admin, "Blue").body["id"]
	a.must(204, a.joinClass(admin, id, red))
	a.must(204, a.joinClass(admin, id, blue))
	give := func(slug string, req map[string]any) {
		t.Helper()
		req["kind"], req["slug"] = "course", slug
		a.must(201, a.assign(admin, req))
	}
	give("geo", map[string]any{"classIds": []any{red}})
	a.must(201, a.assign(admin, map[string]any{"kind": "campaign", "title": "Geology", "goal": "Read maps.", "courses": []string{"geo", "next"}, "classIds": []any{blue}}))
	give("one-flag", map[string]any{"classIds": []any{red}})
	give("named", map[string]any{"classIds": []any{red}})
	give("named", map[string]any{"personIds": []any{id}})
	a.passOne(sam, "guildhallp2", "one-flag")
	lease, entry, _ := a.handedOver(sam, 0)

	a.must(204, a.leaveClass(admin, id, red))
	for slug, want := range map[string]int{"geo": 200, "named": 200, "one-flag": 404} {
		if got := a.learn(sam, slug).status; got != want {
			t.Errorf("%s once out of Red: %d, want %d", slug, got, want)
		}
	}
	if got := a.deliver("GET", entry, lease).status; got != 200 {
		t.Errorf("a launch that Blue's Campaign gives too, once out of Red: %d", got)
	}
	if p := a.trainees(admin, reds)["sam@example.com"]; p["status"] != "passed" {
		t.Errorf("what was passed for Red: %v", p)
	}
	if a.xp(sam) != 10 {
		t.Errorf("XP once out of Red: %v", a.xp(sam))
	}

	// Back in Red and out of Blue, the launch that went on by Blue goes on by Red only if Red gave it all along.
	a.must(204, a.joinClass(admin, id, red))
	a.must(204, a.leaveClass(admin, id, blue))
	if got := a.learn(sam, "geo").status; got != 200 {
		t.Errorf("the Course that Red gives, once out of Blue: %d", got)
	}
	a.must(204, a.leaveClass(admin, id, red))
	if got := a.deliver("GET", entry, lease).status; got != 403 {
		t.Errorf("the launch once nothing gives the Course: %d", got)
	}
	if got := a.learn(sam, "named").status; got != 200 {
		t.Errorf("the Course assigned by name, once out of both: %d", got)
	}
}

// One Course in the Campaigns of two Classes is done once and counts in both. Each Campaign has its own row and progress, and
// goes with its Class: a step stays shut there until the ones before it are done, whatever the other Class opened.
func TestOneCourseInTheCampaignsOfTwoClasses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // guildhallp2
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	a.privateCourse(admin, "red-next", titledCourse("Red next"))
	a.privateCourse(admin, "blue-first", titledCourse("Blue first"))
	red, blue := a.newClass(admin, "Red").body["id"], a.newClass(admin, "Blue").body["id"]
	for _, c := range []struct {
		title   string
		class   any
		courses []any
	}{{"Of Red", red, []any{"one-flag", "red-next"}}, {"Of Blue", blue, []any{"blue-first", "one-flag"}}} {
		a.must(204, a.joinClass(admin, id, c.class))
		a.must(201, a.assign(admin, map[string]any{"kind": "campaign", "title": c.title, "goal": "Learn.", "courses": c.courses, "classIds": []any{c.class}}))
	}
	rows := func() string {
		t.Helper()
		var out []string
		for _, x := range a.home(sam)["assigned"].([]any) {
			x := x.(map[string]any)
			out = append(out, fmt.Sprintf("%v %s", x["title"], stepsView(x)))
		}
		slices.Sort(out)
		return strings.Join(out, "; ")
	}
	if got := rows(); got != "Of Blue 0: 1 Blue first not_started 2 One Flag L; Of Red 0: 1 One Flag not_started 2 <nil> L" {
		t.Errorf("before: %s", got)
	}
	a.passOne(sam, "guildhallp2", "one-flag")
	eventually(t, "Red's next Course opens", func() bool { return a.learn(sam, "red-next").status == 200 })
	if got := rows(); got != "Of Blue 1: 1 Blue first not_started 2 One Flag L; Of Red 1: 1 One Flag passed 2 Red next not_started" {
		t.Errorf("once passed: %s", got)
	}
	a.must(204, a.leaveClass(admin, id, red))
	if got := rows(); got != "Of Blue 1: 1 Blue first not_started 2 <nil> L" {
		t.Errorf("out of Red: %s", got)
	}
	if got := a.learn(sam, "red-next").status; got != 404 {
		t.Errorf("what Red's Campaign had opened, once out of Red: %d", got)
	}
}

// An Exam assigned to two Classes at once is one sitting for who is in both, on each Class's page. Assigned to each apart it
// is two, and each Class's page has its own: the one made last is taken while both are open, and the other keeps its result.
func TestAnExamReachesAPersonThroughTwoClasses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // guildhallp2
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	course := a.privateCourse(admin, "exam", examCourse())
	red, blue := a.newClass(admin, "Red").body["id"], a.newClass(admin, "Blue").body["id"]
	a.must(204, a.joinClass(admin, id, red))
	a.must(204, a.joinClass(admin, id, blue))
	give := func(classes ...any) any {
		t.Helper()
		return a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "classIds": classes, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}))["id"]
	}
	pages := func() string {
		t.Helper()
		r, _ := a.classCell(admin, red, "exam")
		b, _ := a.classCell(admin, blue, "exam")
		return fmt.Sprintf("Red %v, Blue %v", r["status"], b["status"])
	}

	both := give(red, blue)
	if rows, on := a.home(sam)["assigned"].([]any), a.assignments(admin)[both.(float64)]["people"].([]any); len(rows) != 1 || len(on) != 1 {
		t.Fatalf("one Assignment to both Classes: %d rows on Home, %d people on it", len(rows), len(on))
	}
	a.examTaken(admin, sam, course, id)
	a.must(204, a.endExam(admin, both, id))
	a.must(204, a.signOff(admin, both, id, "passed", "Well done."))
	if got := pages(); got != "Red passed, Blue passed" {
		t.Errorf("one sitting, signed off: %s", got)
	}

	again := give(blue)
	if got := pages(); got != "Red passed, Blue not_started" {
		t.Errorf("Blue assigned it once more: %s", got)
	}
	if got := a.learn(sam, "exam").body["exam"].(map[string]any)["assignmentId"]; got != again {
		t.Errorf("the sitting while both are open: %v, want %v", got, again)
	}
	if s := a.personRead(admin, course, id)["sittings"].([]any); len(s) != 2 {
		t.Errorf("the sittings: %v", s)
	}
	// Out of Blue, its sitting goes; Red's is the one there is.
	a.must(204, a.leaveClass(admin, id, blue))
	if e := a.learn(sam, "exam").body["exam"].(map[string]any); e["assignmentId"] != both || e["state"] != "passed" {
		t.Errorf("out of Blue: %v", e)
	}
}

// An Instructor's right is over the Classes they teach, not over whoever is in them: a Range launched for what only another
// Class asked for is that Class's to look after, until their own Class asks for it too.
func TestARangeForAnotherClassIsNotLookedAfter(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	inas, ivos := a.must(201, a.newClass(ina, "Red"))["id"], a.must(201, a.newClass(ivo, "Blue"))["id"]
	a.must(204, a.joinClass(ina, id, inas))
	a.must(204, a.joinClass(ivo, id, ivos))
	give := func(class any) any {
		t.Helper()
		return a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{class}}))["id"]
	}
	first := give(ivos)
	var unit float64
	lr := a.newRange(func() { unit = a.must(202, a.launchUnit(sam, "one-flag", "one"))["id"].(float64) })
	a.failedRange(sam, unit, lr)
	const all, none = "range 200, log 200, assignment true, class true", "range 404, log 404, assignment false, class false"
	want := func(when, forIna, forIvo string) {
		t.Helper()
		if got := a.lookedAfter(ina, unit, first, inas); got != forIna {
			t.Errorf("%s, who teaches the other Class: %s; want %s", when, got, forIna)
		}
		if got := a.lookedAfter(ivo, unit, first, ivos); got != forIvo {
			t.Errorf("%s, who teaches the Class that asked: %s; want %s", when, got, forIvo)
		}
	}
	want("asked for by one Class", none, all)
	give(inas)
	want("asked for by both", all, all)
}

// Anyone can be put in a Class, so that opens nothing others gave the person: not the Range of what is assigned to them by
// name, nor one of an Exam, whose Range is of the sitting it was launched in alone.
func TestBeingPutInAClassOpensNothingOthersGave(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false) // guildhallp2
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	id := a.personID(admin, "sam@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "exam", examCourse())
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	exam := map[string]any{"kind": "course", "slug": "exam", "opensOn": dayFrom(0), "closesOn": dayFrom(1)}
	give := func(cookie string, req map[string]any, to string, who any) any {
		t.Helper()
		req = maps.Clone(req)
		req[to] = []any{who}
		return a.must(201, a.assign(cookie, req))["id"]
	}
	give(ivo, exam, "personIds", id)
	give(ivo, map[string]any{"kind": "course", "slug": "one-flag"}, "personIds", id)
	ranges := map[string]float64{}
	for _, slug := range []string{"exam", "one-flag"} {
		lr := a.newRange(func() { ranges[slug] = a.must(202, a.launchUnit(sam, slug, "one"))["id"].(float64) })
		a.failedRange(sam, ranges[slug], lr)
	}
	class := a.must(201, a.newClass(ina, "Red"))["id"]
	a.must(204, a.joinClass(ina, id, class))

	reaches := func(cookie, slug string) string {
		t.Helper()
		at := fmt.Sprintf("/api/ranges/%v", ranges[slug])
		logged, _, _ := a.raw("GET", at+"/log", cookie)
		return fmt.Sprintf("range %d, log %d", a.do("GET", at, nil, "Cookie", cookie).status, logged)
	}
	shown := func() int {
		t.Helper()
		r := a.must(200, a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", admin))
		return len(r["members"].([]any)[0].(map[string]any)["ranges"].([]any))
	}
	for slug := range ranges {
		if got := reaches(ina, slug); got != "range 404, log 404" {
			t.Errorf("%s assigned by another, to who teaches a Class of its holder: %s", slug, got)
		}
		if got := reaches(ivo, slug); got != "range 200, log 200" {
			t.Errorf("%s to who assigned it: %s", slug, got)
		}
		if r := a.destroyRange(ina, ranges[slug]); r.status != 404 {
			t.Errorf("destroy of the Range of %s: %d", slug, r.status)
		}
	}
	if n := shown(); n != 0 {
		t.Errorf("%d of them are on the page of the Class", n)
	}
	// The Class sits the Exam too, which is another sitting.
	give(ina, exam, "classIds", class)
	if got := reaches(ina, "exam"); got != "range 404, log 404" {
		t.Errorf("the Range of another sitting: %s", got)
	}
	// Asked for by the Class as well, the Course's is.
	give(ina, map[string]any{"kind": "course", "slug": "one-flag"}, "classIds", class)
	if got := reaches(ina, "one-flag"); got != "range 200, log 200" || shown() != 1 {
		t.Errorf("once the Class asks for the Course: %s, %d on its page", got, shown())
	}
}
