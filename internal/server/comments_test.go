package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// A reviewer sends a release back with comments, on a unit, a file, a line or the whole. They keep the text they are
// about, the Author answers them and marks them done, one at a time, and the next review shows what is still open and is
// approved all the same. None of it is in what learners get.
func TestAReviewersCommentsGoBackWithTheReleaseAndAreAnswered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann, cy := a.author("ann@example.com"), a.author("cy@example.com")
	trainee := a.addPerson("trainee@example.com", false, false)
	a.secondPerson(true)
	a.writeCourse("pages", pages("# One\n\nA line with a mistake\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	at := fmt.Sprintf("/api/forge/projects/%v", id)
	read := func(cookie string) map[string]any {
		t.Helper()
		return a.must(200, a.do("GET", at, nil, "Cookie", cookie))
	}
	release := func(base int) any {
		t.Helper()
		rel := a.must(200, a.do("POST", at+"/release", map[string]any{"base": base}, "Cookie", ann))["id"]
		return rel
	}
	remark := func(unit, path string, line int, body string) map[string]any {
		return map[string]any{"unit": unit, "path": path, "line": line, "about": "", "body": body}
	}
	const file = "courses/pages/one.md"
	rel := release(1)
	if r := a.step(cy, rel, "return", map[string]any{"note": "", "comments": []any{remark("", "", 0, "too early")}}); r.status != 400 {
		t.Fatalf("a comment before the review: %d %v", r.status, r.body)
	}
	a.must(200, a.step(ann, rel, "submit", map[string]any{"note": ""}))
	units := read(cy)["units"].([]any)
	unit := units[0].(map[string]any)["key"].(string)
	many := []any{}
	for range 101 {
		many = append(many, remark("", "", 0, "x"))
	}
	for what, list := range map[string][]any{
		"no words":            {remark(unit, "", 0, " \n ")},
		"too many words":      {remark(unit, "", 0, strings.Repeat("x", 2001))},
		"no such unit":        {remark("nope", "", 0, "x")},
		"no such file":        {remark("", "courses/pages/two.md", 0, "x")},
		"a line past the end": {remark("", file, 40, "x")},
		"a line of no file":   {remark("", "", 3, "x")},
		"a unit and a file":   {remark(unit, file, 0, "x")},
		"one good, one bad":   {remark(unit, "", 0, "x"), remark("nope", "", 0, "x")},
		"too many":            many,
	} {
		if r := a.step(cy, rel, "return", map[string]any{"note": "", "comments": list}); r.status != 400 {
			t.Errorf("%s: %d %v", what, r.status, r.body)
		}
	}
	if n := a.count("SELECT count(*) FROM review_comments"); n != 0 || a.release(cy, rel)["state"] != "review" {
		t.Fatalf("%d comments of a refused return, the release is %v", n, a.release(cy, rel)["state"])
	}
	a.must(200, a.step(cy, rel, "return", map[string]any{"note": "", "comments": []any{
		remark(unit, "", 0, "CANARY too short"), remark("", file, 3, "CANARY which mistake?"), remark("", file, 0, "CANARY a file"), remark("", "", 0, "CANARY all of it")}}))

	list := func(cookie string) (out []map[string]any) {
		t.Helper()
		for _, c := range read(cookie)["comments"].([]any) {
			out = append(out, c.(map[string]any))
		}
		return out
	}
	got := list(ann)
	if len(got) != 4 || got[0]["unit"] != unit || got[0]["title"] == "" || got[1]["about"] != "A line with a mistake" || got[1]["line"] != 3.0 || got[1]["by"] != "cy@example.com" || got[1]["revision"] != 1.0 {
		t.Fatalf("the comments: %v", got)
	}
	answer := func(cookie string, c map[string]any, text string, done bool) resp {
		t.Helper()
		return a.do("POST", fmt.Sprintf("%s/comments/%v", at, c["id"]), map[string]any{"changes": c["changes"], "answer": text, "done": done}, "Cookie", cookie)
	}
	before := a.must(200, a.do("GET", at+"/progress", nil, "Cookie", cy))["commentChanges"]
	a.must(204, answer(ann, got[1], "The word is fixed", true))
	if now := a.must(200, a.do("GET", at+"/progress", nil, "Cookie", cy))["commentChanges"]; now == before {
		t.Error("an open page does not learn of the answer")
	}
	if r := answer(cy, got[1], "", false); r.status != 409 {
		t.Fatalf("over someone's answer: %d %v", r.status, r.body)
	}
	if r := answer(ann, got[0], strings.Repeat("x", 2001), false); r.status != 400 {
		t.Fatalf("an answer without end: %d", r.status)
	}
	a.writeCourse("other", pages("# Other\n"))
	other := a.must(200, a.upload(ann, "courses/other"))["projectId"]
	if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/comments/%v", other, got[0]["id"]), map[string]any{"changes": 1, "answer": "x", "done": true}, "Cookie", ann); r.status != 409 {
		t.Fatalf("through another project: %d %v", r.status, r.body)
	}

	// The next review: one is answered and done, three are open, and it is approved with them.
	a.must(200, a.save(ann, id, map[string]string{file: "# One\n\nA line without\n"}))
	rel = release(2)
	a.must(200, a.step(ann, rel, "submit", map[string]any{"note": ""}))
	got = list(cy)
	if got[1]["answer"] != "The word is fixed" || got[1]["answerBy"] != "ann@example.com" || got[1]["doneBy"] != "ann@example.com" || got[0]["doneBy"] != "" || got[1]["about"] != "A line with a mistake" {
		t.Fatalf("in the next review: %v", got)
	}
	a.must(204, answer(cy, got[1], "The word is fixed", false)) // open again, and the answer stays Ann's
	if c := list(ann)[1]; c["doneBy"] != "" || c["answerBy"] != "ann@example.com" {
		t.Fatalf("opened again: %v", c)
	}
	a.must(200, a.approve(cy, rel, ""))
	if len(list(ann)) != 4 {
		t.Fatal("the comments left the project's history")
	}
	version := a.courseVersions(cy, "pages")[0]["id"]
	a.sql("INSERT INTO course_settings (slug, public) VALUES ('pages', $1) ON CONFLICT (slug) DO UPDATE SET public = excluded.public", true)
	if s := fmt.Sprint(a.learn(trainee, "pages").body, a.do("GET", fmt.Sprintf("/api/courses/%v", version), nil, "Cookie", cy).body); strings.Contains(s, "CANARY") {
		t.Fatalf("a published Course holds a review comment: %s", s)
	}
}
