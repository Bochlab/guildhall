package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// examV2 is the Exam with a third Range Unit added: a new version approved while people sit the first.
func examV2() map[string]string {
	files := examCourse()
	files["course.yml"] += `  - key: three
    title: Three
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
  - kind: knowledge_check
    key: warmup
    title: Warm-up
    questions:
      - {key: q, prompt: "Pick a", choices: [{key: a, text: A, feedback: "Yes."}, {key: b, text: B, feedback: "No."}], answer: a}
`
	return files
}

func TestASittingKeepsTheExamVersionItStartedOnThroughSignOff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	other := a.addPerson("other@example.com", false, false)     // guildhallp3
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid, oid},
		"opensOn": dayFrom(0), "closesOn": dayFrom(1)}, "Cookie", admin)
	a.examTaken(admin, trainee, courseID, tid)
	a.examUnitDeployed(other, "guildhallp3", "one")
	if r := a.submitUnit(other, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("other submits one: %d %v", r.status, r.body)
	}

	// A new version with a third Range Unit is approved, and given to everyone, between the Submits and the review.
	a.writeCourse("exam", examV2())
	sub := a.submitCourse(admin, "exam")
	v2 := sub.body["courseId"]
	if v2 == nil {
		t.Fatalf("submit v2: %d %v", sub.status, sub.body)
	}
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	if r := a.moveTo(admin, v2, asg, true); r.status != 200 || r.body["moved"] != 0.0 || r.body["kept"] != 2.0 {
		t.Fatalf("move everyone: %d %v, want both started sittings kept", r.status, r.body)
	}

	// The Assignment says which version its units are of, and each person's count is of the version they are measured
	// on: the sittings started on v1 count v1's two Range Units, someone new starts v2 with three, and its practice
	// counts toward nothing.
	a.addPerson("new@example.com", false, false)
	nid := a.personID(admin, "new@example.com")
	a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid, oid, nid},
		"opensOn": dayFrom(0), "closesOn": dayFrom(1)}, "Cookie", admin)
	card := a.assignments(admin)[asg.(float64)]
	units := []string{}
	for _, u := range card["units"].([]any) {
		u := u.(map[string]any)
		units = append(units, fmt.Sprintf("%v=%v", u["title"], u["counted"]))
	}
	people := map[any]string{}
	for _, p := range card["people"].([]any) {
		p := p.(map[string]any)
		people[p["id"]] = fmt.Sprintf("v%v %v/%v", p["version"], p["unitsPassed"], p["units"])
	}
	if got := fmt.Sprintf("v%v %s | %s %s %s", card["version"], strings.Join(units, " "), people[tid], people[oid], people[nid]); got != "v2 One=true Two=true Three=true Warm-up=false | v1 0/2 v1 0/2 v2 0/3" {
		t.Fatalf("the Assignment after v2: %s", got)
	}

	// The finished sitting stays ready for review, on the version it was taken on.
	_, list := a.reviews(instructor)
	if len(list) != 1 || list[0]["personId"] != tid || list[0]["submitsAllowed"] != 3.0 || list[0]["courseId"] != courseID {
		t.Fatalf("the Reviews after v2: %v", list)
	}
	if r := a.review(instructor, asg, tid); r.status != 200 || len(r.body["units"].([]any)) != 2 {
		t.Fatalf("the review after v2: %d %v", r.status, r.body)
	}
	if c := a.learn(trainee, "exam").body; c["exam"].(map[string]any)["state"] != "review" || c["id"] != courseID || len(c["units"].([]any)) != 3 {
		t.Fatalf("the Trainee's finished Exam after v2: %v", c)
	}
	// A sitting under way carries on with the version it started on, too.
	if c := a.learn(other, "exam").body; c["id"] != courseID || len(c["units"].([]any)) != 3 || c["exam"].(map[string]any)["state"] != "open" {
		t.Fatalf("other's sitting after v2: %v", c)
	}

	// Once someone has started it, the Assignment's Course cannot change.
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	r := a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid, oid},
		"opensOn": dayFrom(0), "closesOn": dayFrom(1)}, "Cookie", admin)
	if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "started") {
		t.Fatalf("retarget an Assignment with work on it: %d %v", r.status, r.body)
	}
	if r := a.review(instructor, asg, tid); r.status != 200 {
		t.Fatalf("the review after the refused change: %d %v", r.status, r.body)
	}

	// Signed off on that version: both its units pass.
	if r := a.signOff(instructor, asg, tid, "passed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	if a.xp(trainee) != 20 {
		t.Fatalf("XP: %v", a.xp(trainee))
	}
	// The pass is the signed version's alone: v2's reads and report never count it.
	if got := view(a.personRead(admin, courseID, tid)["standing"].(map[string]any), "passedAt", "units"); got != "passed 2/2 +at" {
		t.Fatalf("the signed version: %s", got)
	}
	if got := view(a.personRead(admin, v2, tid)["standing"].(map[string]any), "passedAt", "units"); strings.HasPrefix(got, "passed") {
		t.Fatalf("v2 counts v1's pass: %s", got)
	}
	if r := a.report(admin, v2); r["satisfied"] != 0.0 {
		t.Fatalf("v2's report: %v", r)
	}
	if r := a.report(admin, courseID); r["satisfied"] != 1.0 || r["people"] != 2.0 {
		t.Fatalf("v1's report: %v", r)
	}
	if tl := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v/timeline", v2, tid), nil, "Cookie", admin); strings.HasPrefix(view(tl.body["standing"].(map[string]any), "passedAt", "units"), "passed") {
		t.Fatalf("v2's Timeline counts v1's pass: %v", tl.body["standing"])
	}
}

func TestASittingOutlivesItsPlaceOnTheAssignmentWhichCannotBeRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	courseID, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examTaken(admin, trainee, courseID, tid)

	// Taken off the Assignment after finishing: the sitting is still reviewed and signed off.
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), map[string]any{"kind": "course", "slug": "exam", "personIds": []any{oid},
		"opensOn": dayFrom(0), "closesOn": dayFrom(1)}, "Cookie", admin); r.status != 204 {
		t.Fatalf("take the trainee off: %d %v", r.status, r.body)
	}
	if _, list := a.reviews(instructor); len(list) != 1 || list[0]["personId"] != tid {
		t.Fatalf("the Reviews once off the Assignment: %v", list)
	}
	if r := a.review(instructor, asg, tid); r.status != 200 {
		t.Fatalf("the review once off the Assignment: %d %v", r.status, r.body)
	}
	if r := a.signOff(instructor, asg, tid, "failed", "Not this time."); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}

	// Removing it would lose the sign-off: refused with why, and the decision stays.
	r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg), nil, "Cookie", admin)
	if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "started") {
		t.Fatalf("remove it: %d %v", r.status, r.body)
	}
	if r := a.review(instructor, asg, tid); r.status != 200 || r.body["result"] != "failed" || r.body["note"] != "Not this time." {
		t.Fatalf("the review after the refused removal: %d %v", r.status, r.body)
	}
	if a.assignments(admin)[asg.(float64)]["kept"] == nil {
		t.Fatalf("the Assignments page does not say why it stays: %v", a.assignments(admin)[asg.(float64)])
	}

	// An Exam Assignment nobody started is removed as before.
	other := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{oid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}).body["id"]
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", other), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("remove an untouched one: %d %v", r.status, r.body)
	}
}

// homeAssigned is the person's Home entry for the Assignment id.
func (a *app) homeAssigned(cookie string, id any) map[string]any {
	a.t.Helper()
	for _, x := range a.home(cookie)["assigned"].([]any) {
		if x := x.(map[string]any); x["id"] == id {
			return x
		}
	}
	a.t.Fatalf("no Assignment %v on Home", id)
	return nil
}

func TestHomeShowsAScheduledExamsTitleAndDaysOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	_, asg := a.examAssigned(admin, tid, dayFrom(1), dayFrom(1))

	h := a.homeAssigned(trainee, asg)
	if h["title"] != "Final Exam" || h["opensOn"] != dayFrom(1) || h["closesOn"] != dayFrom(1) || h["open"] != false || len(h["units"].([]any)) != 0 {
		t.Fatalf("Home before the Exam's day: %v", h)
	}
	a.advance(24 * time.Hour)
	if h := a.homeAssigned(trainee, asg); h["open"] != true || len(h["units"].([]any)) != 2 {
		t.Fatalf("Home on the Exam's day: %v", h)
	}
	a.advance(24 * time.Hour)
	if h := a.homeAssigned(trainee, asg); h["open"] != false || len(h["units"].([]any)) != 0 {
		t.Fatalf("Home after the Exam's day: %v", h)
	}
}

func TestARetakeShowsOnlyItsOwnSubmits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	courseID, _ := a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}

	// The first sitting closes; a retake is a new Assignment.
	a.advance(24 * time.Hour)
	a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(1), "closesOn": dayFrom(2)})
	u := a.examUnit(trainee, "one")
	if at, _ := u["attempts"].([]any); u["submitsUsed"] != nil || len(at) != 0 {
		t.Fatalf("unit one in the retake: %v", u)
	}
	// Staff still see every Attempt.
	if at := a.traineeUnits(admin, courseID, tid)["one"]["attempts"].([]any); len(at) != 1 {
		t.Fatalf("staff see %d Attempts", len(at))
	}
}

func TestWhatWaitsIsCountedForStaffOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	_, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	count := func(cookie string) any { return a.badges(cookie)["teach"] }
	if n := count(instructor); n != 0.0 {
		t.Fatalf("the count before: %v", n)
	}
	a.endExam(instructor, asg, tid)
	if n := count(instructor); n != 1.0 {
		t.Fatalf("the count once ended: %v", n)
	}
	if r := a.do("GET", "/api/waiting", nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee reads the count: %d %v", r.status, r.body)
	}
}

// badges is what the menu and the switcher count for whoever has cookie.
func (a *app) badges(cookie string) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("GET", "/api/waiting", nil, "Cookie", cookie))
}
