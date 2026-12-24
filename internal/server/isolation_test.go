package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// A Trainee cannot see a Private Course or Blueprint they were not given,
// another person's Attempts or XP, any expected answer, command, seeded flag, or grader credential, and cannot
// submit or reset another person's unit.
func TestATraineeSeesAndTouchesOnlyWhatIsTheirs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	other := a.addPerson("other@example.com", false, false)
	given := a.addPerson("given@example.com", false, false)
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]
	a.publicCourse(admin, "flags", flagCourse())

	// The Trainee's own Attempt, with every kind of secret in play.
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	_, flags := seededFlags(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	var key, password string
	if err := a.pool.QueryRowContext(context.Background(), "SELECT grader_key, grader_password FROM ranges WHERE id = $1", int64(id)).Scan(&key, &password); err != nil || key == "" || password == "" {
		t.Fatalf("the grader key: %q %v", key, err)
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": flags["/root/flag.txt"], "not-seeded": "other"})

	// Another person sees none of the Trainee's Attempts, passes, or XP, and cannot submit or reset the Trainee's unit.
	u := a.unit(other, "flags")
	if u["attempts"] != nil || u["passedAt"] != nil || a.xp(other) != 0 || a.xp(trainee) != 10 {
		t.Fatalf("another person's view: %v", u)
	}
	if r := a.submitUnit(other, "flags", "one", map[string]string{"seeded": flags["/root/flag.txt"]}); r.status != 409 {
		t.Fatalf("another person submits: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", other); r.status != 404 {
		t.Fatalf("another person resets: %d %v", r.status, r.body)
	}
	if r := a.submitUnit(trainee, "flags", "nope", nil); r.status != 404 { // no such Range Unit to launch and submit on
		t.Fatalf("submit no such unit: %d %v", r.status, r.body)
	}
	for _, path := range []string{"/api/home", "/api/learn/courses/flags", "/api/ranges"} {
		if status, body, _ := a.raw("GET", path, other); status != 200 || strings.Contains(body, "trainee@example.com") {
			t.Fatalf("another person's %s names the Trainee: %d %s", path, status, body)
		}
	}

	// No API the Trainee calls holds an expected answer, a path, a command, a seeded flag, the grader's credential, or what a state Check found.
	secrets := []string{"answer-abc", "answer-decoy", "/root/flag.txt", "/tmp/other.txt", "\"true\"", "Use sudo", "Think of abc", flags["/root/flag.txt"], flags["/tmp/other.txt"], password, key, "command not found"}
	for _, path := range []string{"/api/home", "/api/learn/courses", "/api/learn/courses/flags", "/api/learn/courses/flags/scoreboards", "/api/ranges",
		fmt.Sprintf("/api/ranges/%d", int(id)), fmt.Sprintf("/api/ranges/%d/topology", int(id)), "/api/me", "/api/status"} {
		status, body, _ := a.raw("GET", path, trainee)
		for _, s := range secrets {
			// The hints come with a failed Check only, and these Attempts passed both hinted Checks.
			if status == 200 && strings.Contains(body, s) {
				t.Fatalf("%s holds %q: %s", path, s, body)
			}
		}
	}
	// Ludus prints role variables, the seeded flags and grader password among them, in the deploy log.
	if status, body, _ := a.raw("GET", fmt.Sprintf("/api/ranges/%d/log", int(id)), trainee); status != 403 {
		t.Fatalf("a Trainee reads their Range Unit's deploy log: %d %s", status, body)
	}
	b, _ := json.Marshal(a.unit(trainee, "flags"))
	if !strings.Contains(string(b), "\"attempts\"") {
		t.Fatalf("the Trainee's own view lacks Attempts: %s", b)
	}

	// A Private Course and a Private Blueprint, given to someone else.
	a.setBlueprintVisibility(admin, kali["id"], false)
	priv := a.privateCourse(admin, "good", goodCourse())
	gid := a.personID(admin, "given@example.com")
	for kind, slug := range map[string]string{"course": "good", "blueprint": "kali-desktop"} {
		if r := a.assign(admin, map[string]any{"kind": kind, "slug": slug, "personIds": []any{gid}}); r.status != 201 {
			t.Fatalf("assign %s: %d %v", kind, r.status, r.body)
		}
	}
	if _, cs := a.list(given, "/api/learn/courses"); len(cs) != 2 {
		t.Fatalf("the given Trainee's Courses: %v", cs)
	}
	if _, pg := a.bySlug(given, "/api/designs"); len(pg) != 1 {
		t.Fatalf("the given Trainee's Ranges page: %v", pg)
	}
	held := len(a.ranges(trainee))
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/learn/courses/good", nil},
		{"GET", "/api/learn/courses/good/scoreboards", nil},
		{"POST", "/api/learn/courses/good/units/one/launch", nil},
		{"POST", "/api/learn/courses/good/aus/0/launch", map[string]any{}},
		{"GET", fmt.Sprintf("/api/courses/%v/files/img/map.png", priv), nil},
		{"GET", fmt.Sprintf("/api/blueprints/%v/banner", kali["id"]), nil},
		{"POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}},
	} {
		if r := a.do(c.method, c.path, c.body, "Cookie", trainee); r.status != 404 {
			t.Errorf("%s %s: %d %v", c.method, c.path, r.status, r.body)
		}
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 1 || cs[0]["slug"] != "flags" {
		t.Fatalf("the Trainee's Courses: %v", cs)
	}
	if _, pg := a.bySlug(trainee, "/api/designs"); len(pg) != 0 {
		t.Fatalf("the Trainee's Ranges page: %v", pg)
	}
	if len(a.ranges(trainee)) != held {
		t.Fatal("the Trainee launched Private content")
	}

	// Staff views, which hold every expected answer and command and other people's progress, are refused.
	for _, path := range []string{"/api/courses", "/api/dependencies", "/api/people", "/api/people/page", "/api/courses/page", "/api/blueprints/page", "/api/ranges/page", "/api/assignments/page", "/api/classes", fmt.Sprintf("/api/courses/%v/files", priv),
		fmt.Sprintf("/api/courses/%v/trainees", priv), fmt.Sprintf("/api/courses/%v/trainees/%v", priv, a.personID(admin, "other@example.com")),
		fmt.Sprintf("/api/classes/%v/progress", a.newClass(admin, "SOC").body["id"])} {
		if status, _, _ := a.raw("GET", path, trainee); status != 403 {
			t.Fatalf("a Trainee reads %s: %d", path, status)
		}
	}
}

// A Trainee cannot read an events Check's pattern or the events it
// found, an Exam's results before sign-off, or another person's review, and cannot sign off.
func TestATraineeReadsNoEventsCheckOrExamResultAndSignsOffNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	a.approvedKali(admin)
	courseID := a.privateCourse(admin, "exam", map[string]string{
		"course.yml": `title: Final Exam
style: exam
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc, hint: Think of abc}
      - {key: scanned, kind: events, description: You scanned the network, points: 10, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=nmap a1=-sn', hint: Try nmap}
`,
		"one.md": "Find it.\n",
	})
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid, oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}).body["id"]

	// The Trainee scans and submits their one Submit, which makes the Exam ready for review.
	a.deployedUnit(trainee, "guildhallp2", "exam")
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{"auditd": {auditEvent(time.Now(), "kali", "nmap", "-sn", "10.9.9.0/24")}}
	})
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	var graded map[string]any
	eventually(t, "the Attempt graded", func() bool {
		if at := a.traineeUnits(admin, courseID, tid)["one"]["attempts"].([]any); len(at) == 1 && at[0].(map[string]any)["gradedAt"] != nil {
			graded = at[0].(map[string]any)
		}
		return graded != nil
	})

	// Staff read the pattern, the events found, and the result: what follows must not reach the Trainee.
	review := a.review(instructor, asg, tid)
	b, _ := json.Marshal(review.body)
	for _, s := range []string{"a0=nmap a1=-sn", "1 matching events", "10.9.9.0/24", "\"passed\":true"} {
		if review.status != 200 || !strings.Contains(string(b), s) {
			t.Fatalf("staff's review lacks %q: %d %s", s, review.status, b)
		}
	}
	secrets := []string{"a0=nmap", "matching events", "10.9.9.0/24", "auditd", "pattern", "Try nmap", "Think of abc", "\"found\"", "\"expected\""}
	for _, path := range []string{"/api/home", "/api/learn/courses", "/api/learn/courses/exam", "/api/ranges", "/api/me"} {
		status, body, _ := a.raw("GET", path, trainee)
		for _, s := range secrets {
			if status != 200 || strings.Contains(body, s) {
				t.Fatalf("%s holds %q: %d %s", path, s, status, body)
			}
		}
	}
	u := a.examUnit(trainee, "one")
	if at := u["attempts"].([]any)[0].(map[string]any); at["passed"] != false || at["points"] != 0.0 || len(at["results"].([]any)) != 0 || u["passedAt"] != nil {
		t.Fatalf("the Trainee sees a result before sign-off: %v", u)
	}

	// No review, theirs or another person's, and no sign-off.
	if st, _ := a.reviews(trainee); st != 403 {
		t.Fatalf("a Trainee lists the Reviews: %d", st)
	}
	for _, p := range []any{tid, oid} {
		if r := a.review(trainee, asg, p); r.status != 403 {
			t.Fatalf("a Trainee reads the review of %v: %d %v", p, r.status, r.body)
		}
		if r := a.review(other, asg, p); r.status != 403 {
			t.Fatalf("another Trainee reads the review of %v: %d %v", p, r.status, r.body)
		}
		if r := a.signOff(trainee, asg, p, "passed", "me"); r.status != 403 {
			t.Fatalf("a Trainee signs off %v: %d %v", p, r.status, r.body)
		}
	}
	if r := a.review(instructor, asg, tid); r.status != 200 || r.body["result"] != nil {
		t.Fatalf("the Trainee's sign-off took: %d %v", r.status, r.body)
	}
	if a.xp(trainee) != 0 {
		t.Fatalf("XP before sign-off: %v", a.xp(trainee))
	}
}
