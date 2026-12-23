package server_test

import (
	"fmt"
	"testing"
	"time"
)

// An ended Preview answers nothing more, however it ended: an action already waiting for it when its login signs out
// gets 404, a role taken away and given back with no request between leaves the old links dead, a changed
// project ends it for good, End past its time answers 404, and a restart ends every one.
func TestAnEndedPreviewAnswersNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("basics", basicsFiles())
	a.must(200, a.upload(admin, "courses/basics"))
	id := a.pvStart(admin, "basics").body["id"].(string)
	launch := fmt.Sprintf("/api/previews/%s/aus/0/launch", id)

	// One launch held at its recheck, a second waiting for the Preview, then the login signs out.
	arrived, release := a.holdQuery("ListBlueprints")
	held, waiter := make(chan resp, 1), make(chan resp, 1)
	go func() { held <- a.do("POST", launch, map[string]any{"mode": "Normal"}, "Cookie", admin) }()
	<-arrived
	go func() { waiter <- a.do("POST", launch, map[string]any{"mode": "Normal"}, "Cookie", admin) }()
	time.Sleep(200 * time.Millisecond) // the second is past its login check, waiting for the Preview
	if r := a.do("POST", "/api/logout", map[string]any{}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("logout: %d %v", r.status, r.body)
	}
	release()
	if r := <-held; r.status != 404 {
		t.Fatalf("the held launch after the Preview ended: %d %v", r.status, r.body)
	}
	if r := <-waiter; r.status != 404 {
		t.Fatalf("the waiting launch: %d %v", r.status, r.body)
	}

	// A role taken away and given back, with no Preview request between.
	admin = "__Host-Http-guildhall_session=" + sessionCookie(t, <-a.loginAsync(adminEmail, adminPass)).Value
	author := a.author("author@example.com")
	iid := a.pvStart(author, "basics").body["id"].(string)
	pid := a.personID(admin, "author@example.com")
	a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAuthor": false}, "Cookie", admin)
	a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAuthor": true}, "Cookie", admin)
	if r := a.do("POST", fmt.Sprintf("/api/previews/%s/aus/0/launch", iid), map[string]any{"mode": "Normal"}, "Cookie", author); r.status != 404 {
		t.Fatalf("an old link after the role came back: %d %v", r.status, r.body)
	}

	// The project changed: the Preview ends, and stays ended once its files are as they were.
	id = a.pvStart(admin, "basics").body["id"].(string)
	pr := a.projectID("courses/basics")
	a.must(200, a.save(admin, pr, map[string]string{"courses/basics/more.md": "# More\n"}))
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 409 {
		t.Fatalf("the project changed: %d %v", g.status, g.body)
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%d/restore", pr), map[string]any{"base": 2, "revision": 1}, "Cookie", admin))
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 404 {
		t.Fatalf("the project as it was: %d %v", g.status, g.body)
	}

	// End past its time, with an activity open.
	id = a.pvStart(admin, "basics").body["id"].(string)
	if _, s := a.pvLaunch(admin, id, 0, "Normal"); s.status != 200 {
		t.Fatalf("start: %d %v", s.status, s.body)
	}
	a.advance(31 * time.Minute)
	if e := a.do("POST", "/api/previews/"+id+"/end", map[string]any{}, "Cookie", admin); e.status != 404 {
		t.Fatalf("End past its time: %d %v", e.status, e.body)
	}

	// A restart.
	id = a.pvStart(admin, "basics").body["id"].(string)
	a.start()
	if g := a.do("GET", "/api/previews/"+id, nil, "Cookie", admin); g.status != 404 {
		t.Fatalf("after a restart: %d %v", g.status, g.body)
	}
}

// A Range Unit's simulated grader in a Preview: a failure, then on a new launch a pass, which stays: a failure after
// it is refused, as cmi5 keeps a pass for the registration.
func TestAPreviewSimulatesAPassAfterAFailure(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("draft", draftFiles())
	a.must(200, a.upload(admin, "courses/draft"))
	id := a.pvStart(admin, "draft").body["id"].(string)
	result := func(r resp) map[string]any {
		res, _ := r.body["saved"].(map[string]any)["result"].(map[string]any)
		return res
	}
	n, _ := a.pvLaunch(admin, id, 3, "Normal")
	if g := a.pvDo(admin, id, n, "grade", map[string]any{"passed": false}); g.status != 200 || result(g)["passed"] != false || result(g)["thisSession"] != true {
		t.Fatalf("a simulated failure: %d %v", g.status, g.body)
	}
	n, s := a.pvLaunch(admin, id, 3, "Normal")
	if r := result(s); r["passed"] != false || r["thisSession"] == true {
		t.Fatalf("reopened after a failure: %v", s.body)
	}
	if g := a.pvDo(admin, id, n, "grade", map[string]any{"passed": true}); g.status != 200 || result(g)["passed"] != true || g.body["saved"].(map[string]any)["satisfied"] != true {
		t.Fatalf("a simulated pass after it: %d %v", g.status, g.body)
	}
	n, _ = a.pvLaunch(admin, id, 3, "Normal")
	if g := a.pvDo(admin, id, n, "grade", map[string]any{"passed": false}); g.status != 409 {
		t.Fatalf("a failure after a pass: %d %v", g.status, g.body)
	}
}

// A role lost while a Preview's snapshot is built publishes nothing: Start answers 404 with no snapshot, and a role taken
// away and given back meanwhile does the same. Only a fresh Start after that plays.
func TestARoleLostDuringAPreviewSnapshotPublishesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("basics", basicsFiles())
	a.must(200, a.upload(admin, "courses/basics"))
	author := a.author("author@example.com")
	pid := a.personID(admin, "author@example.com")
	role := func(on bool) {
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"isAuthor": on}, "Cookie", admin); r.status/100 != 2 {
			t.Fatalf("role %v: %d %v", on, r.status, r.body)
		}
	}
	for name, meanwhile := range map[string]func(){
		"taken away":                func() { role(false) },
		"taken away and given back": func() { role(false); role(true) },
	} {
		arrived, release := a.holdQuery("ListBlueprints")
		got := make(chan resp, 1)
		go func() { got <- a.pvStart(author, "basics") }()
		<-arrived
		meanwhile()
		release()
		r := <-got
		if r.status != 404 || r.body["id"] != nil {
			t.Fatalf("%s: Start answered %d %v", name, r.status, r.body)
		}
		role(true)
	}
	r := a.pvStart(author, "basics")
	if r.status != 201 {
		t.Fatalf("a fresh Start: %d %v", r.status, r.body)
	}
	if _, s := a.pvLaunch(author, r.body["id"].(string), 0, "Normal"); s.status != 200 {
		t.Fatalf("the fresh Preview: %d %v", s.status, s.body)
	}
}
