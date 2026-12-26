package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestCourseNotebookIsPrivateAndHasNoLearningEffects(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	person := a.personID(admin, "learner@example.com")
	version := a.publicCourse(admin, "journal", twoActsCourse("Journal"))
	const path = "/api/learn/courses/journal/notebook"
	const notes, report = "fictional private notes", "fictional private report"
	get := func(cookie, path string, revision float64, notes, report string) {
		t.Helper()
		r := a.do("GET", path, nil, "Cookie", cookie)
		if r.status != 200 || len(r.body) != 5 || r.body["version"] != version || r.body["revision"] != revision ||
			r.body["notes"] != notes || r.body["report"] != report || !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
			t.Fatalf("notebook read: %d %v", r.status, r.body)
		}
	}
	payload := map[string]any{"viewer": person, "version": version, "revision": 0, "notes": notes, "report": report}
	for _, method := range []string{"GET", "POST"} {
		if r := a.do(method, path, payload); r.status != 401 {
			t.Fatalf("unsigned %s: %d", method, r.status)
		}
	}
	get(learner, path, 0, "", "")
	if r := a.do("GET", path, nil, "Cookie", learner); r.body["viewer"] != person {
		t.Fatalf("notebook viewer: %v", r.body)
	}
	if r := a.do("POST", path, payload, "Cookie", learner); r.status != 204 || r.body != nil {
		t.Fatalf("first save: %d %v", r.status, r.body)
	}
	get(learner, path, 1, notes, report)
	target := fmt.Sprintf("%s?person=%v", path, person)
	for _, cookie := range []string{other, instructor, admin} {
		get(cookie, target, 0, "", "")
	}
	payload["notes"], payload["report"] = "another account", ""
	if r := a.do("POST", target, payload, "Cookie", instructor); r.status != 403 {
		t.Fatalf("write after account switch: %d %v", r.status, r.body)
	}
	get(instructor, target, 0, "", "")
	payload["viewer"] = a.personID(admin, "instructor@example.com")
	if r := a.do("POST", target, payload, "Cookie", instructor); r.status != 204 {
		t.Fatalf("instructor saves their notebook: %d %v", r.status, r.body)
	}
	get(instructor, path, 1, "another account", "")
	get(learner, path, 1, notes, report)
	for _, table := range []string{"registrations", "attempts", "course_people", "assignments", "class_people"} {
		if n := a.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("notebook changed %s: %d rows", table, n)
		}
	}
	for _, path := range []string{"/api/home", "/api/learn/courses/journal", fmt.Sprintf("/api/courses/%v/report", version)} {
		status, body, _ := a.raw("GET", path, admin)
		if status != 200 || strings.Contains(body, notes) || strings.Contains(body, report) {
			t.Errorf("notebook privacy on %s: HTTP %d", path, status)
		}
	}
	if log := a.logs.String(); strings.Contains(log, notes) || strings.Contains(log, report) {
		t.Error("private notebook text appeared in a log")
	}
}

func TestCourseNotebookFollowsLearnAccessAndVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	other := a.addPerson("other@example.com", false, false)
	viewers := map[string]any{learner: person, other: a.personID(admin, "other@example.com"), admin: a.personID(admin, adminEmail)}
	first := a.privateCourse(admin, "journal", twoActsCourse("Journal"))
	get := func(cookie, slug string) resp {
		return a.do("GET", "/api/learn/courses/"+slug+"/notebook", nil, "Cookie", cookie)
	}
	save := func(cookie, slug string, version any) resp {
		return a.do("POST", "/api/learn/courses/"+slug+"/notebook",
			map[string]any{"viewer": viewers[cookie], "version": version, "revision": 0, "notes": "first draft", "report": ""}, "Cookie", cookie)
	}
	check := func(cookie, slug string, version any, status int) {
		t.Helper()
		if r := get(cookie, slug); r.status != status || status == 200 && r.body["version"] != version {
			t.Fatalf("%s: %d %v, wanted %d on version %v", slug, r.status, r.body, status, version)
		}
	}
	check(learner, "journal", nil, 404)
	if r := save(learner, "journal", first); r.status != 404 {
		t.Fatalf("private write: %d", r.status)
	}
	assignment := a.assign(admin, map[string]any{"kind": "course", "slug": "journal", "personIds": []any{person}})
	if assignment.status != 201 {
		t.Fatalf("assignment: %d %v", assignment.status, assignment.body)
	}
	check(learner, "journal", first, 200)
	check(other, "journal", nil, 404)
	if r := save(learner, "journal", first); r.status != 204 {
		t.Fatalf("assigned write: %d %v", r.status, r.body)
	}
	second := a.publicCourse(admin, "journal", twoActsCourse("Journal updated"))
	check(learner, "journal", first, 200)
	check(other, "journal", second, 200)
	if r := save(other, "journal", first); r.status != 409 {
		t.Fatalf("stale release write: %d %v", r.status, r.body)
	}
	if r := get(other, "journal"); r.body["revision"] != 0.0 || r.body["notes"] != "" {
		t.Fatalf("new release: %v", r.body)
	}
	if r := a.setVisibility(admin, second, false); r.status != 204 {
		t.Fatalf("private visibility: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", assignment.body["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("end assignment: %d %v", r.status, r.body)
	}
	check(learner, "journal", nil, 404)
	if r := save(learner, "journal", first); r.status != 404 {
		t.Fatalf("write after lost access: %d", r.status)
	}
	if r := a.setVisibility(admin, second, true); r.status != 204 {
		t.Fatalf("public visibility: %d %v", r.status, r.body)
	}
	check(learner, "journal", second, 200)
	if r := get(learner, "journal"); r.body["revision"] != 0.0 || r.body["notes"] != "" {
		t.Fatalf("the same account on a different release: %v", r.body)
	}
	a.writeCourse("draft", twoActsCourse("Draft"))
	draft := a.submitCourse(admin, "draft").body["courseId"]
	check(admin, "draft", nil, 404)
	if r := save(admin, "draft", draft); r.status != 404 {
		t.Fatalf("candidate write: %d", r.status)
	}
	ctf := a.approvedCourse(admin)
	exam := a.privateCourse(admin, "exam", examCourse())
	for slug, version := range map[string]any{"good": ctf, "exam": exam} {
		check(admin, slug, nil, 404)
		if r := save(admin, slug, version); r.status != 404 {
			t.Fatalf("%s write: %d", slug, r.status)
		}
	}
}

func TestCourseNotebookRejectsInvalidAndConcurrentSaves(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	version := a.publicCourse(admin, "journal", twoActsCourse("Journal"))
	const path = "/api/learn/courses/journal/notebook"
	viewer := a.personID(admin, adminEmail)
	write := func(payload map[string]any) resp {
		return a.do("POST", path, payload, "Cookie", admin)
	}
	payload := func(revision any, notes, report string) map[string]any {
		return map[string]any{"viewer": viewer, "version": version, "revision": revision, "notes": notes, "report": report}
	}
	limit := strings.Repeat("🙂", 32000)
	for _, field := range []string{"viewer", "version", "revision", "notes", "report"} {
		p := payload(0, "", "")
		delete(p, field)
		if r := write(p); r.status != 400 {
			t.Errorf("missing %s: %d", field, r.status)
		}
		p[field] = nil
		if r := write(p); r.status != 400 {
			t.Errorf("null %s: %d", field, r.status)
		}
	}
	for _, p := range []map[string]any{
		payload(-1, "", ""), payload(0, limit+"🙂", ""), payload(0, "", limit+"🙂"),
		payload(0, "prefix\x00suffix", ""), payload(0, "", "prefix\x00suffix"),
	} {
		if r := write(p); r.status != 400 {
			t.Errorf("invalid notebook: %d", r.status)
		}
	}
	if r := write(payload(1, "", "")); r.status != 409 {
		t.Fatalf("nonzero revision for new notebook: %d %v", r.status, r.body)
	}
	if r := write(payload(0, limit, limit)); r.status != 204 {
		t.Fatalf("Unicode limit: %d %v", r.status, r.body)
	}
	if r := write(payload(0, "", "")); r.status != 409 {
		t.Fatalf("stale revision: %d %v", r.status, r.body)
	}
	get := func() resp { return a.do("GET", path, nil, "Cookie", admin) }
	if r := get(); r.status != 200 || r.body["revision"] != 1.0 || r.body["notes"] != limit || r.body["report"] != limit {
		t.Fatalf("Unicode round trip or stale write: %d", r.status)
	}

	saves := make(chan int, 2)
	for range 2 {
		go func() { saves <- write(payload(1, "", "")).status }()
	}
	one, two := <-saves, <-saves
	if !(one == 204 && two == 409 || one == 409 && two == 204) {
		t.Fatalf("concurrent saves: %d, %d", one, two)
	}
	if r := get(); r.status != 200 || r.body["revision"] != 2.0 || r.body["notes"] != "" || r.body["report"] != "" {
		t.Fatalf("clear: %d %v", r.status, r.body)
	}
}

func TestCourseNotebookIsUnavailableToAnExternalLMS(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	cookie := a.opened(l.launch("learner", 0))
	if r := a.learn(cookie, "flags"); r.status != 200 {
		t.Fatalf("the external LMS can open its Course: %d %v", r.status, r.body)
	}
	for _, method := range []string{"GET", "POST"} {
		if r := a.do(method, "/api/learn/courses/flags/notebook", nil, "Cookie", cookie); r.status != 403 {
			t.Errorf("LMS %s: %d %v", method, r.status, r.body)
		}
	}
}

func TestCourseNotebookRechecksAccessInTheWriteTransaction(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	version := a.publicCourse(admin, "journal", twoActsCourse("Journal"))
	const path = "/api/learn/courses/journal/notebook"
	reached, release := a.holdQuery("turn")
	done := make(chan resp, 1)
	go func() {
		done <- a.do("POST", path, map[string]any{
			"viewer": person, "version": version, "revision": 0, "notes": "stale access", "report": "",
		}, "Cookie", learner)
	}()
	select {
	case <-reached:
	case r := <-done:
		t.Fatalf("notebook save never reached a write transaction: %d %v", r.status, r.body)
	case <-t.Context().Done():
		t.Fatal("save did not reach its write transaction")
	}
	if r := a.setVisibility(admin, version, false); r.status != 204 {
		t.Fatalf("revoke access: %d %v", r.status, r.body)
	}
	release()
	if r := <-done; r.status != 404 {
		t.Fatalf("save after concurrent access loss: %d %v", r.status, r.body)
	}
	if n := a.count("SELECT count(*) FROM course_notebooks"); n != 0 {
		t.Fatalf("save after access loss left %d notebook rows", n)
	}
}

func TestCourseNotebookUsesCampaignAccessWithoutRecordingProgress(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	version := a.privateCourse(admin, "second", quizCourse("Second"))
	class := a.newClass(admin, "Notebook class").body["id"]
	r := a.assign(admin, map[string]any{
		"kind": "campaign", "title": "Two Courses", "goal": "Practice both skills.", "courses": []any{"first", "second"}, "classIds": []any{class},
	})
	if r.status != 201 {
		t.Fatalf("assignment: %d %v", r.status, r.body)
	}
	assignment := r.body["id"]
	a.joinClass(admin, person, class)
	const path = "/api/learn/courses/second/notebook"
	get := func() resp { return a.do("GET", path, nil, "Cookie", learner) }
	if r := get(); r.status != 404 {
		t.Fatalf("locked Course: %d %v", r.status, r.body)
	}
	a.answerAU(learner, "first", "practice", "x")
	a.answerAU(learner, "second", "practice", "x")
	// Leave the Course standing intact with the Campaign rows still to be recorded.
	a.sql("DELETE FROM campaign_opens WHERE assignment_id = $1", assignment)
	a.sql("DELETE FROM campaign_receipts WHERE assignment_id = $1", assignment)

	if r := get(); r.status != 200 || r.body["version"] != version {
		t.Errorf("unlocked Course notebook: %d %v", r.status, r.body)
	}
	if r := a.do("POST", path, map[string]any{
		"viewer": person, "version": version, "revision": 0, "notes": "private", "report": "",
	}, "Cookie", learner); r.status != 204 {
		t.Errorf("save through a Campaign grant: %d %v", r.status, r.body)
	}
	for _, table := range []string{"campaign_opens", "campaign_receipts"} {
		if n := a.count("SELECT count(*) FROM "+table+" WHERE assignment_id = $1", assignment); n != 0 {
			t.Errorf("notebook access recorded %d rows in %s", n, table)
		}
	}
}
