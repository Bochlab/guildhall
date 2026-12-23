package server_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/hosting"
)

// outlineRows is a Course page's units as "kind key title [block] au=N sat=S blocked", one per unit, in order.
func outlineRows(c map[string]any) []string {
	var out []string
	for _, x := range c["units"].([]any) {
		u := x.(map[string]any)
		row := fmt.Sprintf("%v %v %v", u["kind"], u["key"], u["title"])
		if u["block"] != nil {
			row += fmt.Sprintf(" [%v]", u["block"])
		}
		if u["au"] != nil {
			row += fmt.Sprintf(" au=%v", u["au"])
		}
		if u["satisfied"] != nil {
			row += fmt.Sprintf(" sat=%v", u["satisfied"])
		}
		if u["blocked"] != nil {
			row += " blocked"
		}
		out = append(out, row)
	}
	return out
}

// continueOf is Continue as "kind key au=N", "none" when absent.
func continueOf(x any) string {
	c, _ := x.(map[string]any)
	if c == nil {
		return "none"
	}
	s := fmt.Sprintf("%v %v", c["kind"], c["unit"])
	if c["au"] != nil {
		s += fmt.Sprintf(" au=%v", c["au"])
	}
	return s
}

// One outline for every AU: an imported Course's page lists the publisher's AUs in its outline's order,
// each in the blocks it sits in, its title as text, with the AU index its launch takes and whether it is satisfied
// when it counts; the Learn list carries the same units, so Home's Continue can offer one. Continue offers the first
// outstanding one, on Home and the Course page alike.
func TestAPublishersAUsAreUnitsOfTheOutline(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	c := a.learn(trainee, "geo").body
	want := []string{
		"publisher https://publisher.example/geology/au/how How rocks form [Intro] au=0 sat=false",
		"publisher https://publisher.example/geology/au/quiz Quiz [Intro / Deeper] au=1 sat=false",
		"publisher https://publisher.example/geology/au/wrap Wrap up au=2",
	}
	if got := outlineRows(c); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the outline:\n%s", strings.Join(got, "\n"))
	}
	_, list := a.list(trainee, "/api/learn/courses")
	if len(list) != 1 || strings.Join(outlineRows(list[0]), "\n") != strings.Join(want, "\n") {
		t.Fatalf("the Learn list: %v", list)
	}
	if got, home := continueOf(c["next"]), continueOf(a.home(trainee)["continue"]); got != "publisher https://publisher.example/geology/au/how au=0" || home != got {
		t.Fatalf("Continue: Course page %s, Home %s", got, home)
	}
	// A title is text: the outline never carries the AU's launch URL or files.
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), "index.html") || strings.Contains(string(raw), "wrap.html") {
		t.Fatalf("the Course page names a launch file: %s", raw)
	}
}

// While the publisher site is blocked, a publisher's AU says why it cannot be launched, and Continue offers none of them.
func TestAPublishersAUWithoutItsSiteIsBlockedAndNotOffered(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.hosting = hosting.New(appURL, appURL)
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	c := a.learn(trainee, "geo").body
	for _, x := range c["units"].([]any) {
		if u := x.(map[string]any); !strings.Contains(fmt.Sprint(u["blocked"]), "publisher site") {
			t.Fatalf("a unit not blocked: %v", u)
		}
	}
	if got, home := continueOf(c["next"]), continueOf(a.home(trainee)["continue"]); got != "none" || home != "none" {
		t.Fatalf("Continue: Course page %s, Home %s", got, home)
	}
}

// finalQuizCourse is a Course of one quiz that passes at the one right answer.
func finalQuizCourse() map[string]string {
	return map[string]string{"course.yml": `title: Quiz only
units:
  - kind: quiz
    key: final
    title: Final quiz
    move_on: Passed
    pass_mark: 1
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`}
}

// agree checks that Home's Continue and the Course page's next are the same unit, and that unit is want.
func (a *app) agree(t *testing.T, when, cookie, slug, want string) {
	t.Helper()
	page, home := continueOf(a.learn(cookie, slug).body["next"]), continueOf(a.home(cookie)["continue"])
	if page != want || home != want {
		t.Fatalf("%s: Course page %s, Home %s, want %s", when, page, home, want)
	}
}

// Continue is the first counted, outstanding unit that can be launched today, of any kind, and Home
// and the Course page offer the same one: a quiz-only Course offers its quiz; a mixed Course its knowledge check
// beside a passed Range Unit, never the passed Range Unit; a Course whose Assignment closed or has not opened yet, a
// Course where nothing counts and a passed Course offer nothing, and a closed unit's launch is refused.
func TestContinueOffersTheSameReachableUnitOnHomeAndTheCoursePage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	mixed := a.addPerson("mixed@example.com", false, false) // guildhallp2
	quiz := a.addPerson("quiz@example.com", false, false)
	closed := a.addPerson("closed@example.com", false, false)
	later := a.addPerson("later@example.com", false, false)
	auto := a.addPerson("auto@example.com", false, false)
	a.approvedKali(admin)
	a.privateCourse(admin, "mixq", mixqCourse())
	a.privateCourse(admin, "quiz", finalQuizCourse())
	a.privateCourse(admin, "auto", map[string]string{"course.yml": "title: Auto\nunits:\n  - kind: page\n    key: read\n    title: Read\n    page: intro.md\n    move_on: NotApplicable\n", "intro.md": "# Intro\n"})
	give := func(email, slug string, extra map[string]any) {
		t.Helper()
		req := map[string]any{"kind": "course", "slug": slug, "personIds": []any{a.personID(admin, email)}}
		for k, v := range extra {
			req[k] = v
		}
		if r := a.assign(admin, req); r.status != 201 {
			t.Fatalf("assign %s to %s: %d %v", slug, email, r.status, r.body)
		}
	}
	give("mixed@example.com", "mixq", nil)
	give("quiz@example.com", "quiz", map[string]any{"opensOn": dayFrom(0), "closesOn": dayFrom(0)})
	give("closed@example.com", "quiz", map[string]any{"opensOn": dayFrom(-3), "closesOn": dayFrom(-1)})
	give("later@example.com", "quiz", map[string]any{"opensOn": dayFrom(1), "closesOn": dayFrom(2)})
	give("auto@example.com", "auto", nil)
	quizAU := a.auIndex(quiz, "quiz", "final")

	a.agree(t, "a quiz-only Course, open today", quiz, "quiz", fmt.Sprintf("quiz final au=%d", quizAU))
	a.agree(t, "a quiz-only Course that closed yesterday", closed, "quiz", "none")
	if r := a.launchAU(closed, "quiz", quizAU, nil); r.status != 409 {
		t.Fatalf("launch the closed quiz: %d %v", r.status, r.body)
	}
	if u := unitByKey(a.learn(closed, "quiz").body, "final"); u["blocked"] == nil {
		t.Fatalf("the closed quiz says nothing: %v", u)
	}
	a.agree(t, "a quiz-only Course that opens tomorrow", later, "quiz", "none")
	a.agree(t, "a Course where nothing counts", auto, "auto", "none")

	practice := a.auIndex(mixed, "mixq", "practice")
	a.agree(t, "a mixed Course before anything", mixed, "mixq", fmt.Sprintf("knowledge_check practice au=%d", practice))
	a.passOne(mixed, "guildhallp2", "mixq")
	a.agree(t, "a mixed Course after its Range Unit passed", mixed, "mixq", fmt.Sprintf("knowledge_check practice au=%d", practice))
	l, _ := a.playAU(mixed, "mixq", practice, "")
	if r := a.auDo(mixed, l, "responses", map[string]any{"responses": map[string]string{"run": "x"}}); r.status != 200 {
		t.Fatalf("answer: %d %v", r.status, r.body)
	}
	if r := a.auDo(mixed, l, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}
	a.agree(t, "a passed Course", mixed, "mixq", "none")
}
