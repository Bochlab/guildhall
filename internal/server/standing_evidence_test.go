package server_test

import (
	"fmt"
	"net/url"
	"testing"
)

// The evidence behind a version's standing: its report counts only that version's work against an explicit denominator, by
// Class; a person's timeline links each launch to its Attempt, labels each statement of their registration with its
// class, pages without gaps or repeats, and holds no answer. Staff only.
func TestTheEvidenceBehindAStanding(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, false) // guildhallp2
	bob := a.addPerson("bob@example.com", false, false)
	a.approvedKali(admin)
	v1 := a.publicCourse(admin, "one-flag", carryCourse("One", "kali-desktop"))
	a.passOne(alice, "guildhallp2", "one-flag")
	v2 := a.newVersion(admin, "one-flag", carryCourse("One", "kali-desktop", "two"))
	red := a.newClass(admin, "Red").body["id"]
	a.joinClass(admin, a.personID(admin, "bob@example.com"), red)
	a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{red}})

	report := func(id any) map[string]any {
		t.Helper()
		r := a.do("GET", fmt.Sprintf("/api/courses/%v/report", id), nil, "Cookie", admin)
		if r.status != 200 {
			t.Fatalf("report %v: %d %v", id, r.status, r.body)
		}
		return r.body
	}
	r1 := report(v1)
	if r1["current"] != false || r1["units"] != 1.0 || r1["people"] != 1.0 || r1["started"] != 1.0 || r1["satisfied"] != 1.0 ||
		r1["sessions"] != 1.0 || fmt.Sprint(r1["scores"]) != "[map[attempts:1 best:10 key:one total:10]]" {
		t.Fatalf("v1's report: %v", r1)
	}
	r2 := report(v2) // bob's alone: alice stays on v1
	if r2["current"] != true || r2["units"] != 2.0 || r2["people"] != 1.0 || r2["started"] != 0.0 || r2["satisfied"] != 0.0 || r2["sessions"] != 0.0 ||
		fmt.Sprint(r2["classes"]) != "[map[class:Red people:1 satisfied:0 started:0]]" {
		t.Fatalf("v2's report: %v", r2)
	}

	aliceID := a.personID(admin, "alice@example.com")
	timeline := func(cookie string, id any, q string) resp {
		t.Helper()
		return a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline%s", id, aliceID, q), nil, "Cookie", cookie)
	}
	full := timeline(admin, v1, "?limit=200")
	if full.status != 200 || full.body["next"] != nil {
		t.Fatalf("the timeline: %d %v", full.status, full.body)
	}
	events := full.body["events"].([]any)
	kinds := map[string]int{}
	var launch, attempt map[string]any
	for _, e := range events {
		e := e.(map[string]any)
		kinds[e["kind"].(string)]++
		switch e["kind"] {
		case "launch":
			launch = e
		case "attempt":
			attempt = e
		case "statement":
			kinds["class:"+e["class"].(string)]++
		}
	}
	if launch == nil || attempt == nil || launch["attemptId"] != attempt["id"] && launch["attemptId"] != attempt["attemptId"] || attempt["points"] != 10.0 ||
		attempt["passed"] != true || launch["unit"] != "one" || kinds["class:au"] == 0 || kinds["class:course"] != 1 || kinds["statement"] != len(a.statements()) {
		t.Fatalf("the timeline's events: %v (%v)", events, kinds)
	}
	noEvidenceOfAnswers(t, "the timeline", full.body, "abc", "answers")
	// Paged two at a time: the same events, in order, once each.
	var paged []any
	for before := ""; ; {
		q := "?limit=2"
		if before != "" {
			q += "&before=" + url.QueryEscape(before)
		}
		p := timeline(admin, v1, q)
		if p.status != 200 {
			t.Fatalf("a page: %d %v", p.status, p.body)
		}
		paged = append(paged, p.body["events"].([]any)...)
		next, _ := p.body["next"].(string)
		if next == "" {
			break
		}
		before = next
	}
	if fmt.Sprint(paged) != fmt.Sprint(events) {
		t.Fatalf("paged: %v\nwhole: %v", paged, events)
	}
	if r := timeline(admin, v1, "?before=nonsense"); r.status != 400 {
		t.Fatalf("a made-up cursor: %d %v", r.status, r.body)
	}

	for who, cookie := range map[string]string{"trainee": bob, "self": alice, "nobody": ""} {
		want := map[string]int{"trainee": 403, "self": 403, "nobody": 401}[who]
		if r := timeline(cookie, v1, ""); r.status != want {
			t.Fatalf("the timeline to %s: %d", who, r.status)
		}
		if r := a.do("GET", fmt.Sprintf("/api/courses/%v/report", v1), nil, "Cookie", cookie); r.status != want {
			t.Fatalf("the report to %s: %d", who, r.status)
		}
	}
}
