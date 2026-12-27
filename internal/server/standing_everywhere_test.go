package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

// mixqCourse is a Course with a page to read (NotApplicable), a knowledge check (Completed) and a Range Unit
// (Passed): two units count toward its standing.
func mixqCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: MixQ
units:
  - page: intro.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No."}
          - {key: x, text: x, feedback: "Yes."}
        answer: x
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
`,
		"intro.md": "# Intro\n",
		"one.md":   "Find it.\n",
	}
}

// view is one person's standing in one Course as a read shows it: "status passed/units", "+due" when past due,
// "+at" when it has a passed time; "gone" when the read leaves the Course out.
func view(s map[string]any, passedKey, unitsKey string) string {
	if s == nil {
		return "gone"
	}
	out := fmt.Sprintf("%v %v/%v", s["status"], s["unitsPassed"], s[unitsKey])
	if s["pastDue"] == true {
		out += " +due"
	}
	if s[passedKey] != nil {
		out += " +at"
	}
	return out
}

// exact is view with the passed time itself, "@<time>", in place of "+at".
func exact(s map[string]any, passedKey, unitsKey string) string {
	out := view(s, passedKey, unitsKey)
	if s != nil && s[passedKey] != nil {
		out = strings.TrimSuffix(out, " +at") + fmt.Sprintf(" @%v", s[passedKey])
	}
	return out
}

// atless reads every exact passed time of got as "+at", for a check that needs only that there is one.
func atless(got map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range got {
		if i := strings.Index(v, " @"); i >= 0 {
			v = v[:i] + " +at"
		}
		out[k] = v
	}
	return out
}

// everywhere is the person's standing in Course slug (version id) on every read that shows one, with exact passed
// times: staff progress, the person read, the Class grid, each Assignment ("assignment <id>"), Home's row of each
// Assignment ("home <id>", "passed" added once passed, which Home keeps as finished; or "home": "gone" when Home has none), the Learn list and the Course page; and what
// Continue offers on Home ("continue") and on the Course page ("next").
func (a *app) everywhere(admin, cookie string, person, id, class any, slug string) map[string]string {
	a.t.Helper()
	out := map[string]string{}
	email := ""
	for e, p := range a.trainees(admin, id) {
		if p["id"] == person {
			email = e
			out["trainees"] = exact(p, "passedAt", "units")
		}
	}
	if r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", id, person), nil, "Cookie", admin); r.status == 200 {
		s, _ := r.body["standing"].(map[string]any)
		out["person"] = exact(s, "passedAt", "units")
	}
	if class != nil {
		r := a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", admin)
		for _, m := range r.body["members"].([]any) {
			if m := m.(map[string]any); m["id"] == person {
				s, _ := m["courses"].(map[string]any)[slug].(map[string]any)
				out["class"] = exact(s, "passedAt", "units")
			}
		}
	}
	for aid, as := range a.assignments(admin) {
		if as["slug"] != slug {
			continue
		}
		for _, p := range as["people"].([]any) {
			if p := p.(map[string]any); p["email"] == email {
				out[fmt.Sprintf("assignment %v", aid)] = exact(p, "doneAt", "units")
			}
		}
	}
	home := a.home(cookie)
	out["home"] = "gone"
	for _, x := range home["assigned"].([]any) {
		if x := x.(map[string]any); x["slug"] == slug {
			row := fmt.Sprintf("%v/%v", x["unitsPassed"], x["unitsTotal"])
			if x["pastDue"] == true {
				row += " +due"
			}
			if x["status"] == "passed" {
				row += " passed"
			}
			delete(out, "home")
			out[fmt.Sprintf("home %v", x["id"])] = row // each Assignment's row of its own
		}
	}
	_, list := a.list(cookie, "/api/learn/courses")
	for _, c := range list {
		if c["slug"] == slug {
			s, _ := c["progress"].(map[string]any)
			out["learn list"] = exact(s, "passedAt", "units")
		}
	}
	page := a.learn(cookie, slug).body
	s, _ := page["progress"].(map[string]any)
	out["learn"] = exact(s, "passedAt", "units")
	out["continue"], out["next"] = continueOf(home["continue"]), continueOf(page["next"])
	return out
}

// same checks that every read in got shows want, except Home's rows, which show homeWant. Every read a person
// with the Course has must be there.
func same(t *testing.T, when string, got map[string]string, want, homeWant string) {
	t.Helper()
	got = atless(got)
	delete(got, "continue")
	delete(got, "next")
	for _, k := range []string{"trainees", "person", "learn", "learn list"} {
		if _, ok := got[k]; !ok && want != "gone" && len(got) > 2 {
			t.Errorf("%s: no %s read (all: %v)", when, k, got)
		}
	}
	for k, v := range got {
		w := want
		if strings.HasPrefix(k, "home") {
			w = homeWant
		}
		if v != w {
			t.Errorf("%s: %s reads %q, want %q (all: %v)", when, k, v, w, got)
		}
	}
}

// equal checks that got is exactly want: every expected read present, none extra, each with its exact value.
func equal(t *testing.T, when string, got, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			t.Errorf("%s: %s reads %q, want %q", when, k, g, w)
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: an unexpected read %s: %q", when, k, g)
		}
	}
}

// One standing everywhere: a person reached by two Assignments (through their Class, and directly by one whose days
// closed yesterday) reads the same status, denominator, passed count, exact passed time and past due on staff
// progress, the person read, the Class grid, both Assignments, Home's row of each, the Learn list and the Course page,
// and Home and the Course page offer the same next unit. The denominator counts the units whose moveOn counts (the
// knowledge check and the Range Unit, not the page), a finished one counts at once, the passed time is the later unit's (the Range Unit's graded Attempt).
func TestEveryReadShowsOneStanding(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.approvedKali(admin)
	id := a.privateCourse(admin, "mixq", mixqCourse())
	tid := a.personID(admin, "trainee@example.com")
	soc := a.newClass(admin, "SOC").body["id"]
	a.joinClass(admin, tid, soc)
	byClass := a.assign(admin, map[string]any{"kind": "course", "slug": "mixq", "classIds": []any{soc}, "dueOn": dayFrom(-1)}).body["id"]
	closed := a.assign(admin, map[string]any{"kind": "course", "slug": "mixq", "personIds": []any{tid}, "dueOn": dayFrom(-1), "opensOn": dayFrom(-3), "closesOn": dayFrom(-1)}).body["id"]
	if byClass == nil || closed == nil {
		t.Fatalf("the Assignments: %v %v", byClass, closed)
	}
	reads := func(standing, home, next string) map[string]string {
		w := map[string]string{"trainees": standing, "person": standing, "class": standing, "learn list": standing, "learn": standing,
			fmt.Sprintf("assignment %v", byClass): standing, fmt.Sprintf("assignment %v", closed): standing, "continue": next, "next": next}
		if home == "gone" {
			w["home"] = "gone"
		} else {
			w[fmt.Sprintf("home %v", byClass)], w[fmt.Sprintf("home %v", closed)] = home, home
		}
		return w
	}
	practice := fmt.Sprintf("knowledge_check practice au=%d", a.auIndex(trainee, "mixq", "practice"))
	equal(t, "before", a.everywhere(admin, trainee, tid, id, soc, "mixq"), reads("not_started 0/2 +due", "0/2 +due", practice))

	// The knowledge check, done: counted at once; the Range Unit is next.
	a.answerAU(trainee, "mixq", "practice", "x")
	equal(t, "after the knowledge check", a.everywhere(admin, trainee, tid, id, soc, "mixq"), reads("in_progress 1/2 +due", "1/2 +due", "range one"))

	// The Range Unit passed: passed everywhere at its graded Attempt's time, not past due; Home leaves it out and
	// nothing is next.
	a.passOne(trainee, "guildhallp2", "mixq")
	at := unitByKey(a.learn(trainee, "mixq").body, "one")["attempts"].([]any)[0].(map[string]any)["gradedAt"]
	if at == nil {
		t.Fatal("the Attempt has no graded time")
	}
	equal(t, "after the pass", a.everywhere(admin, trainee, tid, id, soc, "mixq"), reads(fmt.Sprintf("passed 2/2 @%v", at), "2/2 passed", "none"))
}

func TestPracticeRangeLeavesCourseAndPortfolioCreditToRequiredWork(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	files := mixqCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "  - key: one", "  - kind: range\n    key: one\n    move_on: NotApplicable\n    debrief: Review your work.", 1)
	a.writeCourse("mixq", files)
	id := a.submitFolder(admin, "mixq")
	a.must(200, a.approveCourse(admin, id))
	class := a.newClass(admin, "Practice class").body["id"]
	a.must(204, a.joinClass(admin, tid, class))
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "mixq", "classIds": []any{class}}))
	a.privateCourse(admin, "second", quizCourse("Second"))
	campaign := a.assign(admin, map[string]any{"kind": "campaign", "title": "Practice Campaign", "goal": "Review the work.", "courses": []string{"mixq", "second"}, "classIds": []any{class}})
	a.must(201, campaign)
	rubric := api.CampaignRubric{Instructions: "Review the work.", PassMark: 50,
		Sections: []api.RubricSection{{Title: "Practice", Weight: 100, Criteria: []api.RubricCriterion{
			{Key: "live", Title: "Live work", Guide: "Review the work.", Max: 10, Required: true, Source: "range", Course: "mixq", Unit: "one"},
		}}},
	}
	rubricPath := fmt.Sprintf("/api/assignments/%v/rubric", campaign.body["id"])
	r := a.do("POST", rubricPath, rubric, "Cookie", admin)
	if r.status != 400 || !strings.Contains(fmt.Sprint(r.body["error"]), "practice") {
		t.Fatalf("attach practice criterion: %d %v", r.status, r.body)
	}
	before := a.everywhere(admin, trainee, tid, id, class, "mixq")
	same(t, "before", before, "not_started 0/1", "0/1")
	if !strings.HasPrefix(before["next"], "knowledge_check practice ") {
		t.Fatalf("next: %v", before)
	}
	export := exported(t, a.exportOf(admin, id))
	if len(export) != 1 || export[0].MoveOn != "NotApplicable" || export[0].Mastery != 0 {
		t.Fatalf("exported practice AU: %+v", export)
	}
	a.answerAU(trainee, "mixq", "practice", "x")
	same(t, "reading complete", a.everywhere(admin, trainee, tid, id, class, "mixq"), "passed 1/1 +at", "1/1 passed")
	completed := a.learn(trainee, "mixq").body["passedAt"]
	a.passOne(trainee, "guildhallp2", "mixq")
	course := a.learn(trainee, "mixq").body
	practice := unitByKey(course, "one")
	at := practice["attempts"].([]any)[0].(map[string]any)
	if course["passedAt"] != completed || practice["satisfied"] != nil || practice["passedAt"] != nil ||
		practice["debrief"] != "Review your work." || at["points"] != float64(10) || at["passed"] != true ||
		fmt.Sprint(practice["xp"]) != fmt.Sprint(at["xp"]) || (at["xp"] != nil && at["xp"] != float64(0)) {
		t.Fatalf("practice unit: %+v; completion = %v, was %v", practice, course["passedAt"], completed)
	}
	same(t, "practice passed", a.everywhere(admin, trainee, tid, id, class, "mixq"), "passed 1/1 +at", "1/1 passed")

	// Attachment uses the approved release. Scoring still uses the practice release the learner completed.
	a.newVersion(admin, "mixq", mixqCourse())
	a.must(204, a.do("POST", rubricPath, rubric, "Cookie", admin))
	reviewPath := fmt.Sprintf("/api/assignments/%v/portfolios/%v", campaign.body["id"], tid)
	review := a.must(200, a.do("GET", reviewPath, nil, "Cookie", admin))
	mark := review["mark"].(map[string]any)
	if mark["complete"] != false || mark["total"] != float64(0) {
		t.Fatalf("practice result counted for the portfolio: %v", mark)
	}
}

// rulesCourse has one unit per moveOn rule: four one-question quizzes (Completed, Passed, CompletedAndPassed,
// CompletedOrPassed), a page set NotApplicable and a page that sets none (the omitted default, NotApplicable).
func rulesCourse() map[string]string {
	quiz := func(key, rule string) string {
		return fmt.Sprintf(`  - kind: quiz
    key: %s
    title: %s
    move_on: %s
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`, key, key, rule)
	}
	return map[string]string{
		"course.yml": "title: Rules\nunits:\n" + quiz("c", "Completed") + quiz("p", "Passed") + quiz("cap", "CompletedAndPassed") +
			quiz("cop", "CompletedOrPassed") + "  - kind: page\n    key: na\n    title: Read\n    page: intro.md\n    move_on: NotApplicable\n  - page: intro.md\n",
		"intro.md": "# Intro\n",
	}
}

// satisfiedUnits is each counted unit's satisfied flag on the person's Course page, by key; units that do not count
// are absent.
func (a *app) satisfiedUnits(cookie, slug string) map[string]any {
	a.t.Helper()
	out := map[string]any{}
	for _, u := range a.learn(cookie, slug).body["units"].([]any) {
		if u := u.(map[string]any); u["satisfied"] != nil {
			out[u["key"].(string)] = u["satisfied"]
		}
	}
	return out
}

// Each moveOn rule counts in the one standing: a failed quiz satisfies Completed and
// CompletedOrPassed, not Passed or CompletedAndPassed; NotApplicable and the omitted default never count. A pass on
// a retry satisfies the rest. A right answer alone changes nothing.
func TestEachMoveOnRuleCountsInTheOneStanding(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeCourse("rules", rulesCourse())
	id := a.submitFolder(admin, "rules")
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "rules", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	answer := func(key, choice string) {
		t.Helper()
		l, _ := a.playAU(trainee, "rules", a.auIndex(trainee, "rules", key), "")
		if r := a.auDo(trainee, l, "responses", map[string]any{"responses": map[string]string{"q": choice}}); r.status != 200 {
			t.Fatalf("answer %s: %d %v", key, r.status, r.body)
		}
		if r := a.auDo(trainee, l, "close", nil); r.status != 204 {
			t.Fatalf("close %s: %d %v", key, r.status, r.body)
		}
	}
	if got := fmt.Sprint(a.satisfiedUnits(trainee, "rules")); got != "map[c:false cap:false cop:false p:false]" {
		t.Fatalf("before: %s", got)
	}
	for _, k := range []string{"c", "p", "cap", "cop"} {
		answer(k, "b") // wrong: completed, failed
	}
	if got := fmt.Sprint(a.satisfiedUnits(trainee, "rules")); got != "map[c:true cap:false cop:true p:false]" {
		t.Fatalf("after failing each: %s", got)
	}
	same(t, "after failing each", map[string]string{"trainees": view(a.trainees(admin, id)["trainee@example.com"], "passedAt", "units"),
		"learn": view(a.learn(trainee, "rules").body["progress"].(map[string]any), "passedAt", "units")}, "in_progress 2/4", "")
	for _, k := range []string{"p", "cap"} {
		answer(k, "a")
	}
	if got := fmt.Sprint(a.satisfiedUnits(trainee, "rules")); got != "map[c:true cap:true cop:true p:true]" {
		t.Fatalf("after passing: %s", got)
	}
	if got := view(a.learn(trainee, "rules").body["progress"].(map[string]any), "passedAt", "units"); got != "passed 4/4 +at" {
		t.Fatalf("the Course: %s", got)
	}
	if a.xp(trainee) != 0 {
		t.Fatalf("XP from quizzes: %v", a.xp(trainee))
	}
}

// A committed pass counts at once; a Course whose units all are NotApplicable counts nothing and reads passed once
// it was launched.
func TestACommittedPassCountsAtOnceAndAnAutomaticCourseOnceLaunched(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	l := a.rangeLaunch(trainee, "flags", "one", "")
	if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	eventually(t, "the pass counted", func() bool {
		p, _ := a.learn(trainee, "flags").body["progress"].(map[string]any)
		return p["status"] == "passed"
	})

	// All NotApplicable: 0/0, passed once launched.
	a.writeCourse("auto", map[string]string{
		"course.yml": "title: Auto\nunits:\n  - kind: page\n    key: watch\n    title: Watch\n    page: intro.md\n    move_on: NotApplicable\n" +
			"    media:\n      - file: media/demo.mp4\n        alt: A terminal\n        transcript: media/demo.md\n",
		"intro.md": "# Intro\n", "media/demo.mp4": "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "media/demo.md": "Words.\n"})
	id := a.submitFolder(admin, "auto")
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve auto: %d %v", r.status, r.body)
	}
	a.setVisibility(admin, id, true)
	if got := view(a.learn(trainee, "auto").body["progress"].(map[string]any), "passedAt", "units"); got != "not_started 0/0" {
		t.Fatalf("before: %s", got)
	}
	w, _ := a.playAU(trainee, "auto", a.auIndex(trainee, "auto", "watch"), "")
	a.auDo(trainee, w, "close", nil)
	if got := view(a.learn(trainee, "auto").body["progress"].(map[string]any), "passedAt", "units"); got != "passed 0/0 +at" {
		t.Fatalf("after a visit: %s", got)
	}
	if got := view(a.trainees(admin, id)["trainee@example.com"], "passedAt", "units"); got != "passed 0/0 +at" {
		t.Fatalf("staff: %s", got)
	}
	// Passed when first launched: another visit and a restart keep that time.
	first := a.learn(trainee, "auto").body["passedAt"]
	w, _ = a.playAU(trainee, "auto", a.auIndex(trainee, "auto", "watch"), "")
	a.auDo(trainee, w, "close", nil)
	a.start()
	if again := a.learn(trainee, "auto").body["passedAt"]; again != first || a.trainees(admin, id)["trainee@example.com"]["passedAt"] != first {
		t.Fatalf("the passed time moved: %v, was %v", again, first)
	}
}

// The standing follows a person's grants and the Course's versions: a Class move takes the row to the
// new Class's grid unchanged; a new version leaves a pass as it is everywhere; retirement drops the
// Course from the Home of who did not start it, and keeps it on the Home of who did and on staff reads.
func TestTheStandingFollowsClassMovesNewVersionsAndRetirement(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	fresh := a.addPerson("fresh@example.com", false, false)
	a.approvedKali(admin)
	v1 := a.privateCourse(admin, "one-flag", oneFlagCourse())
	tid, fid := a.personID(admin, "trainee@example.com"), a.personID(admin, "fresh@example.com")
	red, blue := a.newClass(admin, "Red").body["id"], a.newClass(admin, "Blue").body["id"]
	a.joinClass(admin, tid, red)
	a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid, fid}, "classIds": []any{red, blue}})
	a.passOne(trainee, "guildhallp2", "one-flag")
	same(t, "passed", a.everywhere(admin, trainee, tid, v1, red, "one-flag"), "passed 1/1 +at", "1/1 passed")

	a.leaveClass(admin, tid, red)
	a.joinClass(admin, tid, blue)
	got := a.everywhere(admin, trainee, tid, v1, blue, "one-flag")
	same(t, "moved", got, "passed 1/1 +at", "1/1 passed")
	for _, m := range a.do("GET", fmt.Sprintf("/api/classes/%v/progress", red), nil, "Cookie", admin).body["members"].([]any) {
		if m.(map[string]any)["id"] == tid {
			t.Fatalf("still on Red's grid: %v", m)
		}
	}

	files := oneFlagCourse()
	files["course.yml"] += "  - key: two\n    title: Two\n    blueprint: kali-desktop\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}\n"
	a.writeCourse("one-flag", files)
	v2 := a.submitFolder(admin, "one-flag")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	// Given to everyone, it starts fresh for who did not start v1, and leaves the pass on v1.
	a.moved(admin, v2, 0, true)
	same(t, "a new version", a.everywhere(admin, trainee, tid, v2, blue, "one-flag"), "passed 1/1 +at", "1/1 passed")
	same(t, "a new version, not started", a.everywhere(admin, fresh, fid, v2, nil, "one-flag"), "not_started 0/2", "0/2")
	if a.xp(trainee) != 10 {
		t.Fatalf("XP after a new version: %v", a.xp(trainee))
	}

	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", v2), map[string]any{}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if got := view(a.trainees(admin, v2)["trainee@example.com"], "passedAt", "units"); got != "passed 1/1 +at" {
		t.Fatalf("staff after retirement: %s", got)
	}
	if got := view(a.trainees(admin, v2)["fresh@example.com"], "passedAt", "units"); got != "not_started 0/2" {
		t.Fatalf("staff after retirement, not started: %s", got)
	}
	if as := a.home(fresh)["assigned"].([]any); len(as) != 0 {
		t.Fatalf("Home keeps a retired Course never started: %v", as)
	}
	if as := a.home(trainee)["assigned"].([]any); len(as) != 1 || as[0].(map[string]any)["status"] != "passed" {
		t.Fatalf("Home after the retirement of a Course passed: %v", as)
	}
}
