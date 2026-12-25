package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// basicsYML is a generated Course of every non-Range kind: a page with a video, its captions and transcript, a
// knowledge check, and a quiz of three questions passing at 0.67, so two of three right passes at the boundary.
const basicsYML = `title: Basics
description: Read, practise, and pass a quiz.
units:
  - kind: page
    key: intro
    title: Introduction
    page: intro.md
    media:
      - file: media/demo.mp4
        alt: A terminal listing files
        captions: media/demo.vtt
        transcript: media/demo.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No: r lets them read it."}
          - {key: x, text: x, feedback: "Yes: x lets them run it."}
        answer: x
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.67
    questions:
      - {key: q1, prompt: "First?", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
      - {key: q2, prompt: "Second?", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
      - {key: q3, prompt: "Third?", choices: [{key: a, text: A}, {key: b, text: B}], answer: a}
`

// basicsFiles is the Basics Course folder.
func basicsFiles() map[string]string {
	return map[string]string{
		"course.yml":     basicsYML,
		"intro.md":       "# Files\n\nEvery file has an owner.\n",
		"media/demo.mp4": "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom",
		"media/demo.vtt": "WEBVTT\n\n00:00.000 --> 00:02.000\nls -l lists files\n",
		"media/demo.md":  "The presenter runs ls -l.\n",
	}
}

// basicsAssigned approves Basics, assigns it to the people with these emails,
// and returns the version's ID.
func (a *app) basicsAssigned(admin string, emails ...string) int64 {
	a.t.Helper()
	a.writeCourse("basics", basicsFiles())
	id := a.submitFolder(admin, "basics")
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve basics: %d %v", r.status, r.body)
	}
	var ids []any
	for _, e := range emails {
		ids = append(ids, a.personID(admin, e))
	}
	if len(ids) > 0 {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": ids}); r.status != 201 {
			a.t.Fatalf("assign basics: %d %v", r.status, r.body)
		}
	}
	return id
}

// playAU launches AU index of the Course slug in mode ("" for Normal) and starts it, returning the start's answer.
func (a *app) playAU(cookie, slug string, index int, mode string) (launch any, start resp) {
	a.t.Helper()
	body := map[string]any{}
	if mode != "" {
		body["mode"] = mode
	}
	l := a.launchAU(cookie, slug, index, body)
	if l.status != 201 || l.body["state"] != "active" {
		a.t.Fatalf("launch %s/%d: %d %v", slug, index, l.status, l.body)
	}
	return l.body["id"], a.auDo(cookie, l.body["id"], "start", nil)
}

// auDo posts one action (start, responses, state, complete, close) on a launch.
func (a *app) auDo(cookie string, launch any, action string, body any) resp {
	a.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	return a.do("POST", fmt.Sprintf("/api/learn/launches/%v/%s", launch, action), body, "Cookie", cookie)
}

// A start records initialized after launched, on the launch's session. The view shows the page and its media and none
// of the launch material.
func TestStartingAGeneratedAUShowsItAndRecordsInitialized(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	before := len(a.ludus.Calls())
	_, r := a.playAU(trainee, "basics", 0, "")
	if r.status != 200 || r.body["kind"] != "page" || r.body["title"] != "Introduction" || r.body["open"] != true ||
		!strings.Contains(fmt.Sprint(r.body["text"]), "Every file has an owner") {
		t.Fatalf("start: %d %v", r.status, r.body)
	}
	sts, l := a.statements(), a.launches()[0]
	if len(sts) != 2 || sts[0].verb != "launched" || !sts[0].lms || sts[1].verb != "initialized" || sts[1].lms || sts[0].session != l.session || sts[1].session != l.session {
		t.Fatalf("statements %+v", sts)
	}
	prefs, _ := r.body["preferences"].(map[string]any)
	if prefs["language"] != "en-US" || prefs["audio"] != "on" {
		t.Fatalf("default preferences: %v", prefs)
	}
	media, _ := r.body["media"].([]any)
	if len(media) != 1 {
		t.Fatalf("media: %v", r.body["media"])
	}
	m := media[0].(map[string]any)
	if m["kind"] != "video" || m["alt"] != "A terminal listing files" || !strings.Contains(fmt.Sprint(m["transcript"]), "ls -l") {
		t.Fatalf("media: %v", m)
	}
	raw, _ := json.Marshal(r.body)
	for _, leak := range []string{"fetch", "auth", l.reg, l.session, l.actor, "/lrs"} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("the view carries %s: %s", leak, raw)
		}
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("starting made %d Ludus calls", n)
	}
}

// The person's own learner preferences apply at a start; someone who has none gets the defaults.
func TestALearnersPreferencesApplyAtTheStart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com", "other@example.com")
	l := a.launchAU(trainee, "basics", 0, nil)
	_, actor := a.regOf(0)
	a.sql("UPDATE actors SET preferences = $2 WHERE name = $1", actor, `{"languagePreference":"fr-FR,en-US","audioPreference":"off"}`)
	r := a.auDo(trainee, l.body["id"], "start", nil)
	if prefs, _ := r.body["preferences"].(map[string]any); r.status != 200 || prefs["language"] != "fr-FR" || prefs["audio"] != "off" {
		t.Fatalf("kept preferences: %d %v", r.status, r.body)
	}
	_, r = a.playAU(other, "basics", 0, "")
	if prefs, _ := r.body["preferences"].(map[string]any); r.status != 200 || prefs["language"] != "en-US" || prefs["audio"] != "on" {
		t.Fatalf("no preferences: %d %v", r.status, r.body)
	}
}

// A publisher's AU (geology) is refused at start: Guildhall plays only the AUs it
// generates (LoadEntry's own test refuses a changed entry).
func TestAPublishersAUDoesNotStartOnTheAppOrigin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	l := a.launchAU(trainee, "geo", 0, nil)
	if r := a.auDo(trainee, l.body["id"], "start", nil); r.status != 409 {
		t.Fatalf("a publisher's AU: %d %v", r.status, r.body)
	}
	if v := a.verbs(); len(v) != 0 {
		t.Fatalf("recorded %v", v)
	}
}

// me is /api/me for the login.
func (a *app) me(cookie string) map[string]any {
	a.t.Helper()
	return a.do("GET", "/api/me", nil, "Cookie", cookie).body
}

// A page is completed when the person says they read it: one completed, with the moveOn category and a duration,
// however often they say so, and none again on a later launch, which shows it completed.
func TestAPageIsCompletedOnceInItsRegistration(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, _ := a.playAU(trainee, "basics", 0, "")
	r := a.auDo(trainee, id, "complete", nil)
	if saved, _ := r.body["saved"].(map[string]any); r.status != 200 || saved["completed"] != true {
		t.Fatalf("complete: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "complete", nil); r.status != 200 {
		t.Fatalf("complete again: %d %v", r.status, r.body)
	}
	cs := a.statementsOf("completed")
	if len(cs) != 1 {
		t.Fatalf("completed %d times: %v", len(cs), a.verbs())
	}
	ctx := cs[0].body["context"].(map[string]any)
	res := cs[0].body["result"].(map[string]any)
	if !slices.Contains(ids(ctx["contextActivities"].(map[string]any)["category"]), moveOnCategory) || res["completion"] != true || res["duration"] == nil {
		t.Fatalf("the completed statement: %v", cs[0].body)
	}
	// A later launch: the page shows completed, and completing it sends nothing.
	if r := a.auDo(trainee, id, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}
	id2, r := a.playAU(trainee, "basics", 0, "")
	if saved, _ := r.body["saved"].(map[string]any); saved["completed"] != true {
		t.Fatalf("the later start: %v", r.body)
	}
	a.auDo(trainee, id2, "complete", nil)
	if n := len(a.statementsOf("completed")); n != 1 {
		t.Fatalf("completed %d times", n)
	}
	// A page's view never had questions to answer.
	if r := a.auDo(trainee, id2, "responses", map[string]any{"responses": map[string]string{"q1": "a"}}); r.status != 409 {
		t.Fatalf("responses on a page: %d %v", r.status, r.body)
	}
}

// A quiz is graded on the server at the precision its pass mark is published with: two of three right against 0.67
// passes with score 0.67, one of three fails. Completed goes first, once per registration, then passed or failed
// with the mastery score extension. A failed attempt is final for its session; a new launch retries it; after a pass
// nothing more is recorded. The same submission twice, or two at once, records one result.
func TestAQuizFailsThenPassesOnRetryAtItsMasteryBoundary(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	before := a.me(trainee)
	id, r := a.playAU(trainee, "basics", 2, "")
	qs, _ := r.body["questions"].([]any)
	raw, _ := json.Marshal(r.body)
	if len(qs) != 3 || r.body["passMark"] != 0.67 || strings.Contains(string(raw), "answer") {
		t.Fatalf("the quiz view: %s", raw)
	}
	// Not every question answered: refused, nothing sent.
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a"}}); r.status != 400 {
		t.Fatalf("a partial submission: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "z", "q3": "a"}}); r.status != 400 {
		t.Fatalf("an unknown choice: %d %v", r.status, r.body)
	}
	one := map[string]string{"q1": "a", "q2": "b", "q3": "b"}
	r = a.auDo(trainee, id, "responses", map[string]any{"responses": one})
	res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any)
	if r.status != 200 || res["passed"] != false || res["score"] != 0.33 {
		t.Fatalf("one of three: %d %v", r.status, r.body)
	}
	if v := a.verbs(); !slices.Equal(v, []string{"initialized", "answered", "answered", "answered", "completed", "failed"}) {
		t.Fatalf("statements %v", v)
	}
	// The same submission again is the same answer; another one in this session is refused.
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": one}); r.status != 200 {
		t.Fatalf("the same submission again: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}}); r.status != 409 {
		t.Fatalf("a second attempt in the session: %d %v", r.status, r.body)
	}
	failed := a.statementsOf("failed")[0].body
	if s := failed["result"].(map[string]any)["score"].(map[string]any)["scaled"]; s != 0.33 ||
		failed["context"].(map[string]any)["extensions"].(map[string]any)[masteryExt] != 0.67 {
		t.Fatalf("the failed statement: %v", failed)
	}
	// Retry in a new launch: two of three is the boundary, and passes; two submissions at once record one.
	id2, _ := a.playAU(trainee, "basics", 2, "")
	two := map[string]string{"q1": "a", "q2": "a", "q3": "b"}
	done := make(chan resp, 2)
	for range 2 {
		go func() { done <- a.auDo(trainee, id2, "responses", map[string]any{"responses": two}) }()
	}
	rs := []resp{<-done, <-done}
	for _, r := range rs {
		saved, _ := r.body["saved"].(map[string]any)
		res, _ := saved["result"].(map[string]any)
		if r.status != 200 || res["passed"] != true || res["score"] != 0.67 {
			t.Fatalf("two of three: %d %v", r.status, r.body)
		}
	}
	if v := a.verbs(); !slices.Equal(v, []string{"initialized", "answered", "answered", "answered", "completed", "failed", "initialized", "answered", "answered", "answered", "passed"}) {
		t.Fatalf("statements %v", v)
	}
	// After a pass, a new attempt records nothing.
	id3, r := a.playAU(trainee, "basics", 2, "")
	if saved := r.body["saved"].(map[string]any); saved["passed"] != true || saved["completed"] != true {
		t.Fatalf("after the pass: %v", r.body)
	}
	if r := a.auDo(trainee, id3, "responses", map[string]any{"responses": two}); r.status != 409 {
		t.Fatalf("an attempt after the pass: %d %v", r.status, r.body)
	}
	if n := len(a.statementsOf("passed")) + len(a.statementsOf("failed")); n != 2 {
		t.Fatalf("%d results", n)
	}
	// No XP, Attempt or Review from a quiz.
	after := a.me(trainee)
	if after["xp"] != before["xp"] {
		t.Fatalf("XP %v then %v", before["xp"], after["xp"])
	}
	if n := a.waitingExams(admin); n != 0 {
		t.Fatalf("reviews: %v", n)
	}
}

// Responses saved before a submission, and a knowledge check's answers, come back on a later launch; a first start
// with no state starts empty. Close terminates the session: the launch reads ended and records nothing more.
func TestSavedWorkComesBackAfterCloseAndRelaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, r := a.playAU(trainee, "basics", 2, "")
	if saved := r.body["saved"].(map[string]any); len(saved["responses"].(map[string]any)) != 0 || saved["result"] != nil {
		t.Fatalf("a first start: %v", r.body)
	}
	if r := a.auDo(trainee, id, "state", map[string]any{"responses": map[string]string{"q1": "b"}}); r.status != 200 {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "close", nil); r.status != 204 {
		t.Fatalf("close: %d %v", r.status, r.body)
	}
	if got := a.launchState(trainee, id); got.body["state"] != "ended" {
		t.Fatalf("the closed launch: %v", got.body)
	}
	ts := a.statementsOf("terminated")
	if len(ts) != 1 || ts[0].body["result"].(map[string]any)["duration"] == nil {
		t.Fatalf("terminated: %v", a.verbs())
	}
	n := len(a.verbs())
	for _, action := range []string{"state", "responses", "complete"} {
		if r := a.auDo(trainee, id, action, map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}}); r.status != 409 {
			t.Fatalf("%s after close: %d %v", action, r.status, r.body)
		}
	}
	if len(a.verbs()) != n {
		t.Fatalf("recorded after close: %v", a.verbs())
	}
	_, r = a.playAU(trainee, "basics", 2, "")
	if got := r.body["saved"].(map[string]any)["responses"]; !jsonEqual(got, map[string]any{"q1": "b"}) {
		t.Fatalf("the saved responses: %v", got)
	}
}

// A knowledge check shows no answer or feedback before an answer; each answer gets its own feedback, and the check is
// completed once every question has one.
func TestAKnowledgeCheckGivesFeedbackAndCompletesOnceAnswered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, r := a.playAU(trainee, "basics", 1, "")
	raw, _ := json.Marshal(r.body)
	if r.status != 200 || strings.Contains(string(raw), "Yes: x") || strings.Contains(string(raw), "No: r") || strings.Contains(string(raw), "correct") {
		t.Fatalf("the check before an answer: %s", raw)
	}
	r = a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"run": "r"}})
	fb := r.body["saved"].(map[string]any)["feedback"].(map[string]any)["run"].(map[string]any)
	if r.status != 200 || fb["correct"] != false || fb["feedback"] != "No: r lets them read it." {
		t.Fatalf("a wrong answer: %d %v", r.status, r.body)
	}
	if n := len(a.statementsOf("completed")); n != 1 {
		t.Fatalf("completed %d times once every question had an answer", n)
	}
	r = a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"run": "x"}})
	fb = r.body["saved"].(map[string]any)["feedback"].(map[string]any)["run"].(map[string]any)
	if fb["correct"] != true || len(a.statementsOf("completed")) != 1 {
		t.Fatalf("the right answer: %v, %v", r.body, a.verbs())
	}
}

// Review opens the AU read only: it starts, shows the saved result, and records nothing.
func TestReviewShowsTheSavedResultAndRecordsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, _ := a.playAU(trainee, "basics", 2, "")
	a.auDo(trainee, id, "responses", map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}})
	rid, r := a.playAU(trainee, "basics", 2, "Review")
	res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any)
	if r.status != 200 || r.body["mode"] != "Review" || res["passed"] != true || res["score"] != 1.0 {
		t.Fatalf("Review: %d %v", r.status, r.body)
	}
	n := len(a.verbs())
	for _, action := range []string{"state", "responses", "complete"} {
		if r := a.auDo(trainee, rid, action, map[string]any{"responses": map[string]string{"q1": "a", "q2": "a", "q3": "a"}}); r.status != 409 {
			t.Fatalf("%s in Review: %d %v", action, r.status, r.body)
		}
	}
	if len(a.verbs()) != n {
		t.Fatalf("Review recorded %v", a.verbs())
	}
}

// Every action rechecks the launch: another person's is 404, a signed-out one 401, and once the Assignment is
// removed the next action is refused, records nothing of itself and closes the launch.
func TestALaunchsActionsAreTheOwnersWhileTheyMayTakeTheCourse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.writeCourse("basics", basicsFiles())
	if r := a.approveCourse(admin, a.submitFolder(admin, "basics")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "basics", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	id, _ := a.playAU(trainee, "basics", 0, "")
	if r := a.auDo(other, id, "complete", nil); r.status != 404 {
		t.Fatalf("another person: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/learn/launches/%v/complete", id), map[string]any{}); r.status != 401 {
		t.Fatalf("signed out: %d %v", r.status, r.body)
	}
	if r := a.do("GET", fmt.Sprintf("/api/learn/launches/%v/files/media/demo.mp4", id), nil, "Cookie", other); r.status != 404 {
		t.Fatalf("another person's media: %d", r.status)
	}
	said := len(a.verbs())
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg.body["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove the Assignment: %d %v", r.status, r.body)
	}
	if r := a.auDo(trainee, id, "complete", nil); r.status != 409 || r.body["code"] != "au_closed" {
		t.Fatalf("after the Assignment went: %d %v", r.status, r.body)
	}
	if r := a.do("GET", fmt.Sprintf("/api/learn/launches/%v/files/media/demo.mp4", id), nil, "Cookie", trainee); r.status != 404 {
		t.Fatalf("media after the Assignment went: %d", r.status)
	}
	if v := a.verbs(); slices.Contains(v, "completed") || len(v) > said+1 {
		t.Fatalf("recorded after the Assignment went: %v", v)
	}
	if open := a.openLaunches(); len(open) != 0 {
		t.Fatalf("the launch is still open: %v", open)
	}
}

// A page's media and captions are served only for the started unit that names them, with byte ranges and nosniff;
// course.yml and any other file are not.
func TestAPagesMediaIsServedToItsLaunchWithRanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.basicsAssigned(admin, "trainee@example.com")
	id, r := a.playAU(trainee, "basics", 0, "")
	m := r.body["media"].([]any)[0].(map[string]any)
	req, _ := http.NewRequest("GET", a.url+m["file"].(string), nil)
	req.Header.Set("Cookie", trainee)
	req.Header.Set("Range", "bytes=4-7")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 206 || string(b) != "ftyp" || res.Header.Get("Content-Type") != "video/mp4" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("the video: %d %q %v", res.StatusCode, b, res.Header)
	}
	if r := a.do("GET", m["captions"].(string), nil, "Cookie", trainee); r.status != 200 {
		t.Fatalf("captions: %d", r.status)
	}
	for _, p := range []string{"course.yml", "intro.md", "media/demo.md", "media/other.mp4"} {
		if r := a.do("GET", fmt.Sprintf("/api/learn/launches/%v/files/%s", id, p), nil, "Cookie", trainee); r.status != 404 {
			t.Fatalf("%s: %d", p, r.status)
		}
	}
}

// A Range Unit's AU starts like any other and shows what its Range controls are added to: its summary,
// minutes and instructions. It takes no Range, makes no Ludus call, and takes no answers or completion here.
func TestARangeUnitsAUShowsItsDisplayContractWithoutARange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.writeCourse("flagged", map[string]string{
		"course.yml": "title: Flagged\nunits:\n  - key: flag\n    title: Capture it\n    blueprint: kali-desktop\n    instructions: flag.md\n    summary: Find the flag on the desktop.\n    minutes: 20\n    checks:\n      - {key: answer, kind: flag, description: The flag, points: 10, answer: guildhall}\n",
		"flag.md":    "Find the flag.\n",
	})
	if r := a.approveCourse(admin, a.submitFolder(admin, "flagged")); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.assign(admin, map[string]any{"kind": "course", "slug": "flagged", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	before := len(a.ludus.Calls())
	id, r := a.playAU(trainee, "flagged", 0, "")
	raw, _ := json.Marshal(r.body)
	if r.status != 200 || r.body["kind"] != "range" || r.body["summary"] != "Find the flag on the desktop." || r.body["minutes"] != 20.0 ||
		r.body["text"] != "Find the flag.\n" || r.body["moveOn"] != "Passed" || strings.Contains(string(raw), "guildhall\"") || strings.Contains(string(raw), "checks") {
		t.Fatalf("the Range Unit's view: %d %s", r.status, raw)
	}
	for _, action := range []string{"responses", "complete", "state"} {
		if r := a.auDo(trainee, id, action, map[string]any{"responses": map[string]string{"answer": "guildhall"}}); r.status != 409 {
			t.Fatalf("%s: %d %v", action, r.status, r.body)
		}
	}
	if v := a.verbs(); !slices.Equal(v, []string{"initialized"}) {
		t.Fatalf("statements %v", v)
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("%d Ludus calls", n)
	}
	if _, rs := a.list(trainee, "/api/ranges"); len(rs) != 0 {
		t.Fatalf("Ranges: %v", rs)
	}
}
