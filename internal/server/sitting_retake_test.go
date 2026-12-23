package server_test

import (
	"fmt"
	"testing"
	"time"
)

// A retake is a sitting of its own: once an earlier sitting is signed off passed, a new Assignment of the Exam on the
// same version reads not started everywhere until it is worked on, staff measure that latest sitting and list the
// earlier one's Review apart, and the Assignments page keeps each sitting's own result.
func TestARetakeReadsFreshAndTheEarlierReviewStaysApart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	red := a.newClass(admin, "Red").body["id"]
	a.joinClass(admin, tid, red)
	courseID, first := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	a.examTaken(admin, trainee, courseID, tid)
	if r := a.endExam(admin, first, tid); r.status != 204 {
		t.Fatalf("end: %d %v", r.status, r.body)
	}
	if r := a.signOff(admin, first, tid, "passed", "Well done."); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	eventually(t, "the signed pass", func() bool {
		return atless(a.everywhere(admin, trainee, tid, courseID, red, "exam"))["learn"] == "passed 2/2 +at"
	})
	a.advance(24 * time.Hour)
	second := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(1), "closesOn": dayFrom(2)}).body["id"]
	got := atless(a.everywhere(admin, trainee, tid, courseID, red, "exam"))
	want := map[string]string{"trainees": "not_started 0/2", "person": "not_started 0/2", "class": "not_started 0/2",
		fmt.Sprintf("assignment %v", first): "passed 2/2 +at", fmt.Sprintf("assignment %v", second): "not_started 0/2",
		fmt.Sprintf("home %v", second): "0/2", "learn list": "not_started 0/2", "learn": "not_started 0/2"}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %q, want %q (all: %v)", k, got[k], w, got)
		}
	}
	p := a.personRead(admin, courseID, tid)
	sits := fmt.Sprint(p["sittings"])
	s := p["sittings"].([]any)
	if len(s) != 2 || s[0].(map[string]any)["assignmentId"] != second || s[0].(map[string]any)["current"] != true || s[0].(map[string]any)["result"] != nil ||
		s[1].(map[string]any)["assignmentId"] != first || s[1].(map[string]any)["current"] != false || s[1].(map[string]any)["result"] != "passed" {
		t.Fatalf("the sittings staff see: %s", sits)
	}
	for _, at := range a.traineeUnits(admin, courseID, tid)["one"]["attempts"].([]any) {
		if at.(map[string]any)["sitting"] != first {
			t.Fatalf("an Attempt of the first sitting: %v", at)
		}
	}
	tl := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline", courseID, tid), nil, "Cookie", admin)
	if st, _ := tl.body["standing"].(map[string]any); tl.status != 200 || (st != nil && st["status"] != "not_started") {
		t.Fatalf("the Timeline's standing: %d %v", tl.status, tl.body["standing"])
	}
}

// A sitting ended and signed off failed without a launch, its person then taken off the Assignment, stays their
// history: listed with the Trainees and counted by the report alike, with its Review.
func TestARemovedMembersSittingStaysListedAndCounted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	a.addPerson("bob@example.com", false, false)
	tid, bid := a.personID(admin, "trainee@example.com"), a.personID(admin, "bob@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	update := func(people ...any) {
		t.Helper()
		if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), map[string]any{"kind": "course", "slug": "exam", "personIds": people,
			"opensOn": dayFrom(0), "closesOn": dayFrom(1)}, "Cookie", admin); r.status != 204 {
			t.Fatalf("change the Assignment: %d %v", r.status, r.body)
		}
	}
	update(tid, bid)
	if r := a.endExam(admin, asg, bid); r.status != 204 {
		t.Fatalf("end bob's: %d %v", r.status, r.body)
	}
	if r := a.signOff(admin, asg, bid, "failed", "Did not take it."); r.status != 204 {
		t.Fatalf("sign off bob's: %d %v", r.status, r.body)
	}
	update(tid)
	row, ok := a.trainees(admin, courseID)["bob@example.com"]
	if !ok {
		t.Fatalf("bob is not listed: %v", a.trainees(admin, courseID))
	}
	r := a.report(admin, courseID)
	if r["people"] != 2.0 || r["satisfied"] != 0.0 {
		t.Fatalf("the report: %v", r)
	}
	if row["status"] != "in_progress" || r["started"] != 1.0 {
		t.Fatalf("bob listed %v; the report %v", row, r)
	}
	s := a.personRead(admin, courseID, bid)["sittings"].([]any)
	if len(s) != 1 || s[0].(map[string]any)["result"] != "failed" || s[0].(map[string]any)["current"] != true {
		t.Fatalf("bob's sittings: %v", s)
	}
}
