package server_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// typedCourse has practice and a quiz with a question of each kind.
func typedCourse() map[string]string {
	return map[string]string{"course.yml": `title: Typed
units:
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - {key: list, kind: fill_in, prompt: "Which command lists files?", answers: [CANARY ls, dir], feedback: Think of the word list.}
      - key: steps
        kind: ordering
        prompt: How do you take a copy?
        feedback: Look before you leap.
        choices:
          - {key: first, text: Zoom in on the file}
          - {key: second, text: Make the copy}
          - {key: third, text: Compare both}
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 1
    questions:
      - {key: q1, kind: fill_in, prompt: "Who am I?", answers: [CANARY whoami]}
      - key: q2
        kind: ordering
        prompt: Put them in order.
        orders: ["second, first, third"]
        choices: [{key: first, text: Zoom in on the file}, {key: second, text: Make the copy}, {key: third, text: Compare both}]
      - {key: q3, prompt: "Yes or no?", choices: [{key: y, text: "Yes"}, {key: n, text: "No"}], answer: y}
`}
}

// A fill-in takes its Author's variants whatever the case and the spaces, and an ordering every order its Author calls
// right. The server scores both, and nothing it sends before says what is right.
func TestFillInAndOrderingQuestionsAreScoredOnTheServer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeCourse("typed", typedCourse())
	a.must(200, a.approveCourse(admin, a.submitFolder(admin, "typed")))
	a.must(204, a.setVisibility(admin, a.courseVersions(admin, "typed")[0]["id"], true))
	answer := func(id any, q, given string) resp {
		t.Helper()
		return a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{q: given}})
	}
	quiet := func(what string, v any) {
		t.Helper()
		b, _ := json.Marshal(v)
		for _, no := range []string{"CANARY", "second", "third", "Think of", "Look before", "answers", "orders"} {
			if strings.Contains(string(b), no) {
				t.Fatalf("%s says %q: %s", what, no, b)
			}
		}
	}
	quiet("the Course", a.learn(trainee, "typed").body)
	id, r := a.playAU(trainee, "typed", 0, "")
	quiet("the practice", r.body)
	// The steps come by their text, not as their Author wrote them.
	steps := r.body["questions"].([]any)[1].(map[string]any)
	if fmt.Sprint(steps["choices"]) != "[map[key:1 text:Compare both] map[key:2 text:Make the copy] map[key:3 text:Zoom in on the file]]" {
		t.Fatalf("the steps: %v", steps)
	}
	for _, c := range []struct {
		q, given string
		right    bool
	}{
		{"list", "  canary   LS ", true}, {"list", "Dir", true}, {"list", "canaryls", false}, {"list", "cat", false},
		{"steps", "3,2,1", true}, {"steps", "2,3,1", false}, {"steps", "1,2,3", false},
	} {
		r := answer(id, c.q, c.given)
		fb, _ := r.body["saved"].(map[string]any)["feedback"].(map[string]any)[c.q].(map[string]any)
		if r.status != 200 || fb["correct"] != c.right || fb["response"] != c.given || fb["feedback"] == nil {
			t.Fatalf("%s %q: %d %v", c.q, c.given, r.status, r.body)
		}
	}
	for q, given := range map[string]string{"list": "  ", "steps": "1,2", "none": "x"} {
		if r := answer(id, q, given); r.status != 400 {
			t.Fatalf("%s %q: %d %v", q, given, r.status, r.body)
		}
	}
	for _, given := range []string{"1,1,2", "3,2,1,", "03,2,1", "first,second,third", strings.Repeat("x", 201)} {
		if r := answer(id, ifString(len(given) > 200, "list", "steps"), given); r.status != 400 {
			t.Fatalf("%q: %d %v", given, r.status, r.body)
		}
	}

	// A quiz: every question answered, then its score and nothing on which were right.
	id, r = a.playAU(trainee, "typed", 1, "")
	quiet("the quiz", r.body)
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "who\x00ami", "q2": "3,2,1", "q3": "y"}}); r.status != 400 { // no database keeps it
		t.Fatalf("a typed answer with a control character: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": " ", "q2": "3,2,1", "q3": "y"}}); r.status != 400 {
		t.Fatalf("a blank answer in a quiz: %d %v", r.status, r.body)
	}
	r = a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "who\tam i", "q2": "1,2,3", "q3": "y"}})
	quiet("a failed quiz", r.body)
	if res := r.body["saved"].(map[string]any)["result"].(map[string]any); r.status != 200 || res["passed"] != false || res["score"] != 0.33 {
		t.Fatalf("one of three: %d %v", r.status, r.body)
	}
	id, _ = a.playAU(trainee, "typed", 1, "") // the other right order
	r = a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "Canary Whoami", "q2": "2,3,1", "q3": "y"}})
	if res := r.body["saved"].(map[string]any)["result"].(map[string]any); r.status != 200 || res["passed"] != true || res["score"] != 1.0 {
		t.Fatalf("all right: %d %v", r.status, r.body)
	}

	// Each answer is an xAPI interaction of its type, on the session, that is no cmi5 defined statement and says nothing
	// of the right answer. The engine took it by the rules every statement is held to.
	types := map[string]int{}
	for _, s := range a.statementsOf("answered") {
		def := s.body["object"].(map[string]any)["definition"].(map[string]any)
		ctx := s.body["context"].(map[string]any)
		types[def["interactionType"].(string)]++
		if def["correctResponsesPattern"] != nil || def["type"] != "http://adlnet.gov/expapi/activities/cmi.interaction" || len(ids(ctx["contextActivities"].(map[string]any)["category"])) != 0 ||
			s.session == "" || s.body["result"].(map[string]any)["success"] == nil || (def["interactionType"] == "sequencing") != strings.Contains(s.body["result"].(map[string]any)["response"].(string), "[,]") {
			t.Fatalf("an answer's statement: %v", s.body)
		}
	}
	if fmt.Sprint(types) != "map[choice:2 fill-in:6 sequencing:5]" {
		t.Fatalf("the answers recorded: %v", types)
	}

	// Its Author sees which wrong answers people gave, without who, and a learner does not.
	project := a.count("SELECT id FROM projects WHERE slug = 'typed'")
	author := a.author("author@example.com")
	res := a.do("GET", fmt.Sprintf("/api/forge/projects/%d/answers", project), nil, "Cookie", trainee)
	if res.status != 403 {
		t.Fatalf("a learner reads the wrong answers: %d", res.status)
	}
	_, wrong := a.list(author, fmt.Sprintf("/api/forge/projects/%d/answers", project))
	var got []string
	for _, w := range wrong {
		got = append(got, fmt.Sprintf("%s/%s %s %v", w["unit"], w["question"], w["response"], w["people"]))
	}
	want := []string{"final/q1 who am i 1", "final/q2 third,second,first 1", "practice/list canaryls 1", "practice/list cat 1", "practice/steps second,first,third 1", "practice/steps third,second,first 1"}
	if !slices.Equal(got, want) {
		t.Fatalf("the wrong answers:\n%q\nwant\n%q", got, want)
	}
	if r := a.do("GET", "/api/forge/projects/999/answers", nil, "Cookie", author); r.status != 404 {
		t.Fatalf("of no project: %d", r.status)
	}
}

func ifString(b bool, x, y string) string {
	if b {
		return x
	}
	return y
}
