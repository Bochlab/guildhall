package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// draftFiles is a generated Course of every kind: Basics with a Range Unit appended.
func draftFiles() map[string]string {
	f := basicsFiles()
	f["course.yml"] = basicsYML + `  - kind: range
    key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    summary: Leave a file for the grader.
    checks: [{key: k, kind: flag, description: The flag, points: 1, answer: CANARY-preview-flag}]
`
	f["one.md"] = "# Do it\n\nLeave a file.\n"
	return f
}

// pvStart takes a Preview of the draft of Course folder as cookie; a.upload saves that draft.
func (a *app) pvStart(cookie, folder string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/forge/projects/%d/preview", a.projectID("courses/"+folder)), map[string]any{}, "Cookie", cookie)
}

// pvLaunch launches AU index of Preview id in mode and starts it, returning the launch number and the start's answer.
func (a *app) pvLaunch(cookie, id string, index int, mode string) (int, resp) {
	a.t.Helper()
	l := a.do("POST", fmt.Sprintf("/api/previews/%s/aus/%d/launch", id, index), map[string]any{"mode": mode}, "Cookie", cookie)
	if l.status != 201 {
		return 0, l
	}
	n := int(l.body["id"].(float64))
	return n, a.pvDo(cookie, id, n, "start", nil)
}

// js is v as JSON.
func js(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func (a *app) pvDo(cookie, id string, n int, action string, body any) resp {
	a.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	return a.do("POST", fmt.Sprintf("/api/previews/%s/launches/%d/%s", id, n, action), body, "Cookie", cookie)
}

// counts is what learners and the Catalog show, what Guildhall keeps of any learner's work, and what Ludus was asked: a
// Preview changes none of it.
func (a *app) counts(admin string) string {
	a.t.Helper()
	_, courses := a.courses(admin)
	return fmt.Sprintf("courses %d, assignments %d, reviews %d, xp %v, work %s, ludus %d", len(courses), len(a.assignments(admin)),
		a.waitingExams(admin), a.xp(admin), a.kept(), len(a.ludus.Calls()))
}

// Authors play a draft before its release through the same runtime as a Trainee: page, knowledge check, quiz
// failed then passed on a new launch, a saved draft that comes back, and a Range Unit with a simulated grader. The
// Preview is for Authors only, and it changes nothing learners or the Catalog see.
func TestStaffPreviewADraftAndNothingElseChanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeCourse("draft", draftFiles())
	a.must(200, a.upload(admin, "courses/draft"))
	before := a.counts(admin)
	// Not one row of anyone's record, while it plays and once it ended.
	unrecorded := func(when string) {
		t.Helper()
		for _, table := range []string{"cmi5_statements", "cmi5_documents", "actors", "registrations", "launches",
			"au_sessions", "deliveries", "attempts", "exam_takes", "exam_records", "unit_passes", "campaign_receipts"} {
			var n int
			if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil || n != 0 {
				t.Fatalf("%s: %d rows in %s, %v", when, n, table, err)
			}
		}
	}

	if r := a.pvStart(trainee, "draft"); r.status != 403 {
		t.Fatalf("a Trainee's Preview: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%d/preview", a.projectID("courses/draft")), map[string]any{}); r.status != 401 {
		t.Fatalf("signed out: %d", r.status)
	}
	if r := a.pvStart(a.addPerson("instructor@example.com", false, true), "draft"); r.status != 403 {
		t.Fatalf("an Instructor's Preview: %d %v", r.status, r.body)
	}
	r := a.pvStart(admin, "draft")
	if r.status != 201 || r.body["revision"] != 1.0 || len(r.body["activities"].([]any)) != 4 {
		t.Fatalf("preview: %d %v", r.status, r.body)
	}
	id := r.body["id"].(string)

	// The page.
	n, s := a.pvLaunch(admin, id, 0, "Normal")
	if s.status != 200 || s.body["preview"] != id || s.body["kind"] != "page" || s.body["open"] != true ||
		s.body["preferences"].(map[string]any)["language"] != "en-US" {
		t.Fatalf("page start: %d %v", s.status, s.body)
	}
	if c := a.pvDo(admin, id, n, "complete", nil); c.status != 200 || c.body["saved"].(map[string]any)["completed"] != true {
		t.Fatalf("complete: %d %v", c.status, c.body)
	}
	if f, _, _ := a.raw("GET", fmt.Sprintf("/api/previews/%s/launches/%d/files/media/demo.vtt", id, n), admin); f != 200 {
		t.Fatalf("captions: %d", f)
	}
	// The knowledge check: feedback, and no answer in the view.
	n, s = a.pvLaunch(admin, id, 1, "Normal")
	if b, _ := js(s.body); strings.Contains(b, "feedback\":\"Yes") {
		t.Fatalf("the view holds feedback before an answer: %s", b)
	}
	if c := a.pvDo(admin, id, n, "responses", map[string]any{"responses": map[string]string{"run": "x"}}); c.status != 200 ||
		c.body["saved"].(map[string]any)["completed"] != true {
		t.Fatalf("knowledge check: %d %v", c.status, c.body)
	}
	// The quiz: a draft saved and back after a close, a failure, then a pass on a new launch.
	n, _ = a.pvLaunch(admin, id, 2, "Normal")
	if c := a.pvDo(admin, id, n, "state", map[string]any{"responses": map[string]string{"q1": "b"}}); c.status != 200 {
		t.Fatalf("save: %d %v", c.status, c.body)
	}
	if c := a.pvDo(admin, id, n, "close", nil); c.status != 204 {
		t.Fatalf("close: %d %v", c.status, c.body)
	}
	n, s = a.pvLaunch(admin, id, 2, "Normal")
	if s.body["saved"].(map[string]any)["responses"].(map[string]any)["q1"] != "b" {
		t.Fatalf("the draft did not come back: %v", s.body)
	}
	wrong := map[string]string{"q1": "b", "q2": "b", "q3": "a"}
	if c := a.pvDo(admin, id, n, "responses", map[string]any{"responses": wrong}); c.status != 200 || c.body["saved"].(map[string]any)["result"].(map[string]any)["passed"] != false {
		t.Fatalf("fail: %d %v", c.status, c.body)
	}
	n, _ = a.pvLaunch(admin, id, 2, "Normal")
	right := map[string]string{"q1": "a", "q2": "a", "q3": "b"}
	if c := a.pvDo(admin, id, n, "responses", map[string]any{"responses": right}); c.status != 200 || c.body["saved"].(map[string]any)["result"].(map[string]any)["passed"] != true {
		t.Fatalf("pass: %d %v", c.status, c.body)
	}
	// The Range Unit: its display contract, and a simulated grade marked so.
	n, s = a.pvLaunch(admin, id, 3, "Normal")
	if s.status != 200 || s.body["kind"] != "range" || !strings.Contains(fmt.Sprint(s.body["text"]), "Leave a file") {
		t.Fatalf("range start: %d %v", s.status, s.body)
	}
	g := a.pvDo(admin, id, n, "grade", map[string]any{"passed": true})
	res, _ := g.body["saved"].(map[string]any)["result"].(map[string]any)
	if g.status != 200 || res["simulated"] != true || g.body["saved"].(map[string]any)["satisfied"] != true {
		t.Fatalf("simulated grade: %d %v", g.status, g.body)
	}
	if b, _ := js(g.body); strings.Contains(b, "CANARY-preview-flag") {
		t.Fatal("the view holds the flag")
	}

	// Nothing of it is kept, and nothing else changed.
	if after := a.counts(admin); after != before {
		t.Fatalf("a Preview changed what others see:\nbefore %s\nafter  %s", before, after)
	}
	unrecorded("after every activity")

	// Ending it: gone.
	if e := a.do("POST", "/api/previews/"+id+"/end", map[string]any{}, "Cookie", admin); e.status != 204 {
		t.Fatalf("end: %d", e.status)
	}
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 404 {
		t.Fatalf("an ended Preview: %d", g.status)
	}
	unrecorded("once ended")
}

// A Preview speaks only for the snapshot it took: a newer revision, or a newly published version of a Range
// design it launches (with the same package), ends it, and its old links answer 404; a fresh Preview works.
func TestAPreviewEndsWhenTheDraftOrAnApprovedConfigChanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("draft", draftFiles())
	a.must(200, a.upload(admin, "courses/draft"))
	id := a.pvStart(admin, "draft").body["id"].(string)
	n, _ := a.pvLaunch(admin, id, 2, "Normal")

	dir := filepath.Join(a.content, "courses", "draft")
	// The draft changes: the next action ends the Preview.
	checkFixture(t, os.WriteFile(filepath.Join(dir, "intro.md"), []byte("# Files, v2\n"), 0o644))
	a.must(200, a.upload(admin, "courses/draft"))
	if s := a.pvDo(admin, id, n, "state", map[string]any{"responses": map[string]string{"q1": "a"}}); s.status != 409 {
		t.Fatalf("after a draft edit: %d %v", s.status, s.body)
	}
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 404 {
		t.Fatalf("the old link: %d", g.status)
	}

	// A fresh Preview; then a new Approved config of kali-desktop, the ZIP the same, ends it too.
	id = a.pvStart(admin, "draft").body["id"].(string)
	bp := filepath.Join(a.content, "blueprints", "kali-desktop")
	cfg, _ := os.ReadFile(filepath.Join(bp, "range-config.yml"))
	checkFixture(t, os.WriteFile(filepath.Join(bp, "range-config.yml"), append(cfg, "# a comment\n"...), 0o644))
	yml, _ := os.ReadFile(filepath.Join(bp, "blueprint.yml"))
	checkFixture(t, os.WriteFile(filepath.Join(bp, "blueprint.yml"), bytes.Replace(yml, []byte("version: 1.0.0"), []byte("version: 1.0.1"), 1), 0o644))
	next := a.submit(admin, "kali-desktop")
	a.testDeploy(admin, next.body["blueprintId"])
	if r := a.approveBlueprint(admin, next.body["blueprintId"], "E"); r.status != 200 {
		t.Fatalf("approve the new kali-desktop: %d %v", r.status, r.body)
	}
	if _, s := a.pvLaunch(admin, id, 0, "Normal"); s.status != 409 {
		t.Fatalf("after the Approved config changed: %d %v", s.status, s.body)
	}
	if r := a.pvStart(admin, "draft"); r.status != 201 {
		t.Fatalf("a fresh Preview: %d %v", r.status, r.body)
	}
}

// A Preview is its login's alone: another Author, a later login of the same person, a person whose staff role
// went, and one left unused past its time all find nothing.
func TestAPreviewIsItsLoginsAloneAndExpires(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("basics", basicsFiles())
	author := a.author("author@example.com")
	a.must(200, a.upload(admin, "courses/basics"))
	id := a.pvStart(admin, "basics").body["id"].(string)
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", author); g.status != 404 {
		t.Fatalf("another Author: %d", g.status)
	}
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 200 {
		t.Fatalf("its own login: %d %v", g.status, g.body)
	}
	// Signing out ends it; a new login of the same Admin does not find it.
	a.do("POST", "/api/logout", map[string]any{}, "Cookie", admin)
	again := <-a.loginAsync(adminEmail, adminPass)
	admin2 := "__Host-Http-guildhall_session=" + sessionCookie(t, again).Value
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin2); g.status != 404 {
		t.Fatalf("after a new login: %d", g.status)
	}
	// Role loss: the Author's Preview ends with the role.
	iid := a.pvStart(author, "basics").body["id"].(string)
	pid := a.personID(admin2, "author@example.com")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAuthor": false}, "Cookie", admin2); r.status/100 != 2 {
		t.Fatalf("remove the role: %d %v", r.status, r.body)
	}
	if g := a.do("GET", "/api/previews/"+iid, nil, "Cookie", author); g.status != 403 {
		t.Fatalf("after the role went: %d", g.status)
	}
	a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAuthor": true}, "Cookie", admin2)
	if g := a.do("GET", "/api/previews/"+iid, nil, "Cookie", author); g.status != 404 {
		t.Fatalf("the role back, the Preview stays ended: %d", g.status)
	}
	// One Preview of a Course a person: a new one ends the old.
	id = a.pvStart(admin2, "basics").body["id"].(string)
	newer := a.pvStart(admin2, "basics").body["id"].(string)
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin2); g.status != 404 || newer == id {
		t.Fatalf("the older Preview of the same Course: %d", g.status)
	}
	id = newer
	// Idle past its time.
	a.advance(31 * time.Minute)
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin2); g.status != 404 {
		t.Fatalf("an idle Preview: %d", g.status)
	}
}
