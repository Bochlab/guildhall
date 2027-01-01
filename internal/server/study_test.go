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

// Teach reads how often somebody missed the unit they are at, until they pass it.
func TestActiveCountsTries(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("starter@example.com", false, false)
	a.addPerson("other@example.com", false, false)
	teacher := a.addPerson("coach@example.com", false, true)
	a.approvedKali(admin)
	a.publicCourse(admin, "two-flags", map[string]string{"course.yml": oneFlagCourse()["course.yml"] + `  - key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: def}
`, "one.md": "Find it.\n"})
	id := a.launchUnit(learner, "two-flags", "one").body["id"].(float64)
	a.waitState(learner, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(learner, id, "deployed")
	row := func() map[string]any {
		t.Helper()
		_, rows := a.list(teacher, "/api/teaching/active")
		if len(rows) != 1 || rows[0]["email"] != "starter@example.com" {
			t.Fatalf("active: %v", rows)
		}
		return rows[0]
	}
	for n := 1.0; n < 4; n++ {
		a.graded(learner, "two-flags", map[string]string{"fixed": "wrong"})
		if r := row(); r["tries"] != n || r["nextUnit"] != "One" {
			t.Fatalf("after %v misses: %v tries at %v", n, r["tries"], r["nextUnit"])
		}
	}
	a.graded(learner, "two-flags", map[string]string{"fixed": "abc"})
	if r := row(); r["tries"] != nil || r["nextUnit"] != "Two" {
		t.Errorf("after the pass: %v tries at %v", r["tries"], r["nextUnit"])
	}
}

// The cards of Teach count what the pages behind them name: who takes a Course, and how much of what a Class was given is
// passed, its Campaigns' Courses among it and each Course once. Nobody takes a Course of a Campaign before they open it.
func TestTeachingCountsAddUp(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	teacher := a.addPerson("coach@example.com", false, true)
	sam, kim := a.addPerson("sam@example.com", false, false), a.addPerson("kim@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "work", oneFlagCourse())
	a.publicCourse(admin, "after", oneFlagCourse())
	day, empty := a.newClass(teacher, "Day shift").body["id"], a.newClass(teacher, "Night shift").body["id"]
	for _, email := range []string{"sam@example.com", "kim@example.com"} {
		a.joinClass(teacher, a.personID(admin, email), day)
	}
	a.must(201, a.assign(teacher, map[string]any{"kind": "course", "slug": "work", "classIds": []any{day}}))
	a.must(201, a.assign(teacher, map[string]any{"kind": "campaign", "title": "Both", "goal": "Do it.", "courses": []any{"work", "after"}, "classIds": []any{day}}))
	a.passOne(sam, "guildhallp3", "work")
	a.launchUnit(kim, "work", "one")
	got := a.must(200, a.do("GET", "/api/teaching/counts", nil, "Cookie", teacher))
	for _, x := range sliceOf(got["courses"]) {
		x := x.(map[string]any)
		want := map[string]string{"work": "2 1 1", "after": "0 0 0"}[x["slug"].(string)]
		if now := fmt.Sprint(x["people"], " ", x["passed"], " ", x["underWay"]); now != want {
			t.Errorf("%v: %s, not %s", x["slug"], now, want)
		}
	}
	for _, x := range sliceOf(got["classes"]) {
		x := x.(map[string]any)
		want := map[any]string{day: "2 1 4", empty: "0 0 0"}[x["id"]]
		if now := fmt.Sprint(x["courses"], " ", x["passed"], " ", x["all"]); now != want {
			t.Errorf("Class %v: %s, not %s", x["id"], now, want)
		}
	}
	if len(sliceOf(got["courses"])) != 2 || len(sliceOf(got["classes"])) != 2 {
		t.Errorf("counted %v", got)
	}
	// The list of Courses says by what each picture is chosen.
	for _, x := range sliceOf(a.page(teacher, "/api/courses/page?published=1")["items"]) {
		d, _ := x.(map[string]any)["design"].(map[string]any)
		if d == nil || d["id"] == nil || d["banner"] != true || len(sliceOf(d["vms"])) == 0 {
			t.Errorf("the picture of a Course: %v", d)
		}
	}
}
