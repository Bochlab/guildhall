package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestStartBeforeLaunchAndCoach(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("starter@example.com", false, false)
	teacher := a.addPerson("coach@example.com", false, true)
	a.approvedKali(admin)
	id := a.publicCourse(admin, "one-flag", oneFlagCourse())
	if len(a.trainees(teacher, id)) != 0 {
		t.Fatal("preview counted")
	}
	start := "/api/learn/courses/one-flag/start"
	if r := a.do("POST", start, map[string]any{"version": 99999}, "Cookie", learner); r.status != 404 {
		t.Fatalf("stale release %d", r.status)
	}
	for range 2 {
		if r := a.do("POST", start, map[string]any{"version": id}, "Cookie", learner); r.status != 200 {
			t.Fatalf("start %d %v", r.status, r.body)
		}
	}
	if row := a.trainees(teacher, id)["starter@example.com"]; row["status"] != "in_progress" || row["attempts"] != 0.0 || row["lastActivity"] == nil {
		t.Fatalf("standing %v", row)
	}
	home := a.do("GET", "/api/home", nil, "Cookie", learner).body
	if next, ok := home["continue"].(map[string]any); !ok || next["course"] != "one-flag" || next["unit"] != "one" {
		t.Fatalf("resume %v", next)
	}
	guide := fmt.Sprintf("/api/courses/%v/guide", id)
	for _, path := range []string{guide, "/api/teaching/active"} {
		if r := a.do("GET", path, nil, "Cookie", learner); r.status != 403 {
			t.Fatalf("learner access %s %d", path, r.status)
		}
	}
	if status, rows := a.list(teacher, "/api/teaching/active"); status != 200 || len(rows) != 1 || rows[0]["courseId"] != id || rows[0]["assigned"] != false {
		t.Fatalf("active %d %v", status, rows)
	}
	if _, rows := a.list(teacher, "/api/teaching/active"); rows[0]["nextUnit"] != "One" {
		t.Error("missing first unfinished unit")
	}
	if reach := a.must(200, a.do("GET", fmt.Sprintf("/api/courses/%v/reach", id), nil, "Cookie", teacher)); reach["worked"] != 1.0 {
		t.Error("start missing from Course reach")
	}
	if r := a.do("GET", guide, nil, "Cookie", teacher); r.status != 200 || r.body["revision"] != 0.0 {
		t.Fatalf("guide %d %v", r.status, r.body)
	}
	edit := map[string]any{"revision": 0, "notes": "Coach privately"}
	for _, tc := range []struct {
		cookie string
		want   int
	}{{learner, 403}, {teacher, 200}, {teacher, 409}} {
		if r := a.do("POST", guide, edit, "Cookie", tc.cookie); r.status != tc.want {
			t.Fatalf("edit %d %v", r.status, r.body)
		}
	}
	if r := a.do("GET", guide, nil, "Cookie", teacher); r.body["notes"] != "Coach privately" {
		t.Fatal("guide missing")
	}
}

func TestStudyPathReviewAndVisibility(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("reader@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "first", oneFlagCourse())
	last := a.publicCourse(admin, "last", oneFlagCourse())
	path := "/api/forge/paths"
	draft := map[string]any{"title": "Two steps", "courses": []string{"last", "first"}}
	req := map[string]any{"draft": draft}
	for _, to := range []string{path, path + "/publish"} {
		if r := a.do("POST", to, req, "Cookie", learner); r.status != 403 {
			t.Fatal(r.status)
		}
	}
	r := a.do("POST", path, req, "Cookie", admin)
	if r.status != 200 || r.body["id"] == nil {
		t.Fatalf("create %d %v", r.status, r.body)
	}
	req["id"] = r.body["id"]
	req["revision"] = 1
	home := func() string { return fmt.Sprint(a.do("GET", "/api/home", nil, "Cookie", learner).body["courses"]) }
	if strings.Contains(home(), "Two steps") {
		t.Fatal("draft visible")
	}
	draft["courses"] = []string{"first", "last"}
	if r := a.do("POST", path+"/publish", req, "Cookie", admin); r.status != 409 {
		t.Fatal("published a different order", r.status)
	}
	draft["courses"] = []string{"last", "first"}
	if r := a.do("POST", path+"/publish", req, "Cookie", admin); r.status != 200 {
		t.Fatal(r.status, r.body)
	}
	if !strings.Contains(home(), "path:1/2:Two steps") {
		t.Fatal(home())
	}
	a.setVisibility(admin, last, false)
	if strings.Contains(home(), "Two steps") {
		t.Fatal("partial path leaked")
	}
}

func TestPathFactsFollowVisibleSteps(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("moss@example.com", false, false)
	a.approvedKali(admin)
	files := oneFlagCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "units:", "tags: ['role:Operator', 'entry:Reading logs', 'path:1/2:Observe']\nunits:", 1)
	files["course.yml"] = strings.Replace(files["course.yml"], "title: One\n", "title: One\n    minutes: 15\n", 1)
	id := a.publicCourse(admin, "observe", files)
	home := func() string {
		return fmt.Sprint(a.must(200, a.do("GET", "/api/home", nil, "Cookie", learner))["courses"])
	}
	if got := home(); !strings.Contains(got, "role:Operator") || !strings.Contains(got, "minutes:15") || !strings.Contains(got, "equipment:required") {
		t.Fatal(got)
	}
	a.setVisibility(admin, id, false)
	if strings.Contains(home(), "Reading logs") {
		t.Fatal("lost access left entry knowledge visible")
	}
}
