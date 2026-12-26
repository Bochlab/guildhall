package server_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// newRange is the Ludus Range that start makes, once there is one.
func (a *app) newRange(start func()) (lr string) {
	a.t.Helper()
	had := map[string]bool{}
	for _, r := range a.ludus.Ranges() {
		had[r.RangeID] = true
	}
	start()
	eventually(a.t, "the Range in Ludus", func() bool {
		for _, r := range a.ludus.Ranges() {
			if !had[r.RangeID] {
				lr = r.RangeID
			}
		}
		return lr != ""
	})
	return lr
}

// failedRange waits until Range id deploys in Ludus Range lr, and makes that fail.
func (a *app) failedRange(cookie string, id float64, lr string) {
	a.t.Helper()
	a.waitState(cookie, id, "deploying")
	a.ludus.FinishDeploy(lr, "ERROR")
	a.waitState(cookie, id, "failed")
}

// lookedAfter is what cookie is answered about Range id, by who may only look after it: the Range, its deploy log and
// whether it stands as theirs on the page of the Assignment and of the Class.
func (a *app) lookedAfter(cookie string, id float64, assignment, class any) string {
	a.t.Helper()
	at := fmt.Sprintf("/api/ranges/%v", id)
	logged, _, _ := a.raw("GET", at+"/log", cookie)
	out := fmt.Sprintf("range %d, log %d", a.do("GET", at, nil, "Cookie", cookie).status, logged)
	for _, page := range []struct {
		name, path, people string
	}{{"assignment", fmt.Sprintf("/api/assignments/%v", assignment), "people"}, {"class", fmt.Sprintf("/api/classes/%v/progress", class), "members"}} {
		r := a.do("GET", page.path, nil, "Cookie", cookie)
		if r.status != 200 {
			out += fmt.Sprintf(", %s %d", page.name, r.status)
			continue
		}
		yours := false
		for _, p := range r.body[page.people].([]any) {
			for _, x := range p.(map[string]any)["ranges"].([]any) {
				x := x.(map[string]any)
				yours = yours || x["id"] == id && x["yours"] == true
			}
		}
		out += fmt.Sprintf(", %s %v", page.name, yours)
	}
	return out
}

// An Instructor looks after the Ranges of whoever is in a Class they made, and those launched for what they assigned, and
// no other. They read the state, the reason, since when and the deploy log, and destroy it. No way into the Range opens to
// them, and nothing else changes it.
func TestAnInstructorLooksAfterTheRangesOfTheirPeople(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	classes := a.addPerson("classes@example.com", false, true)
	assigns := a.addPerson("assigns@example.com", false, true)
	other := a.addPerson("other@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	class := a.must(201, a.newClass(classes, "Night shift"))["id"]
	if r := a.joinClass(classes, tid, class); r.status >= 300 {
		t.Fatalf("join: %d %v", r.status, r.body)
	}
	// Assigned to the Class, which this Instructor did not make: they look after what it launches for this Course only.
	assignment := a.must(201, a.assign(assigns, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{class}}))["id"]

	before := time.Now().Add(-time.Second)
	var unit, own float64
	lr := a.newRange(func() { unit = a.launchUnit(trainee, "one-flag", "one").body["id"].(float64) })
	a.failedRange(trainee, unit, lr)
	lr = a.newRange(func() {
		own = a.launch(trainee, map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]})["id"].(float64)
	})
	a.waitState(trainee, own, "deploying")
	a.ludus.FinishDeploy(lr, "SUCCESS")
	a.waitState(trainee, own, "deployed")

	const all, none = "range 200, log 200, assignment true, class true", "range 404, log 404, assignment false, class false"
	const ofClass = "range 200, log 200, assignment false, class true" // the page of the Assignment has the Course's alone
	for _, x := range []struct {
		who, cookie string
		id          float64
		want        string
	}{
		{"an Admin", admin, unit, all}, {"an Admin", admin, own, ofClass},
		{"who made the Class", classes, unit, all}, {"who made the Class", classes, own, ofClass},
		{"who assigned the Course", assigns, unit, all}, {"who assigned the Course", assigns, own, none},
		{"another Instructor", other, unit, none}, {"another Instructor", other, own, none},
	} {
		if got := a.lookedAfter(x.cookie, x.id, assignment, class); got != x.want {
			t.Errorf("%s about Range %v: %s; want %s", x.who, x.id, got, x.want)
		}
	}

	r := a.must(200, a.do("GET", fmt.Sprintf("/api/ranges/%v", unit), nil, "Cookie", classes))
	since, err := time.Parse(time.RFC3339, fmt.Sprint(r["since"]))
	if r["state"] != "failed" || r["error"] == "" || r["owner"] != "trainee@example.com" || r["unitTitle"] == nil || err != nil || since.Before(before) || since.After(time.Now().Add(time.Second)) {
		t.Errorf("the failed Range: %v", r)
	}
	if log := strings.Join(streamEnds(t, a.events(fmt.Sprintf("/api/ranges/%v/log", int(unit)), classes)), "\n"); !strings.Contains(log, "PLAY RECAP") {
		t.Errorf("its deploy log: %q", log)
	}

	// The deployed one has a Workstation: its login and every way in stay with its owner, as does what changes it.
	at := fmt.Sprintf("/api/ranges/%v", own)
	if mine, theirs := a.must(200, a.do("GET", at, nil, "Cookie", trainee)), a.must(200, a.do("GET", at, nil, "Cookie", classes)); mine["login"] == nil || theirs["login"] != nil {
		t.Errorf("the Workstation's login: %v for its owner, %v for an Instructor", mine["login"], theirs["login"])
	}
	calls := len(a.ludus.Calls())
	for _, route := range []string{"GET /topology", "GET /rdp", "GET /wireguard", "GET /console/view", "POST /console", "GET /desktop/view", "POST /desktop", "POST /extend", "POST /reset", "POST /power"} {
		method, path, _ := strings.Cut(route, " ")
		if r := a.do(method, at+path, map[string]any{"on": false}, "Cookie", classes); r.status != 404 {
			t.Errorf("an Instructor and %s: %d %v", route, r.status, r.body)
		}
	}
	for _, c := range a.ludus.Calls()[calls:] {
		if c.Method != "GET" {
			t.Errorf("a refusal reached Ludus: %v", c)
		}
	}
	if list := a.ranges(classes); len(list) != 0 {
		t.Errorf("an Instructor's own Ranges: %v", list)
	}

	// Who does not look after it cannot destroy it, and is not told that it is there.
	if r, missing := a.destroyRange(assigns, own), a.destroyRange(assigns, 999999); r.status != 404 || fmt.Sprint(r.body) != fmt.Sprint(missing.body) {
		t.Errorf("destroy of a Range they do not look after: %d %v", r.status, r.body)
	}
	// It goes with the right: as a learner, without the role, or once the person left the Class.
	a.viewAs(classes, "learner")
	if r := a.do("GET", at, nil, "Cookie", classes); r.status != 404 {
		t.Errorf("an Instructor working as a learner: %d", r.status)
	}
	a.viewAs(classes, "")
	a.sql("UPDATE people SET is_instructor = $1 WHERE email = $2", false, "assigns@example.com")
	if r := a.do("GET", fmt.Sprintf("/api/ranges/%v", unit), nil, "Cookie", assigns); r.status != 404 {
		t.Errorf("a former Instructor: %d", r.status)
	}
	a.sql("UPDATE people SET is_instructor = $1 WHERE email = $2", true, "assigns@example.com")

	// Destroyed by the Instructor, it is gone and the person launches again.
	accepted := a.destroyRange(assigns, unit)
	a.must(202, accepted)
	a.waitGone(trainee, unit)
	owner := a.personID(admin, "trainee@example.com")
	found := false
	for _, e := range a.auditFor(admin, accepted) {
		if e["action"] == "range.destroy" && e["principal"] == "assigns@example.com" {
			found = e["reason"] == "instructor" && e["ownerId"] == owner && e["outcome"] == "ok" && e["target"] == fmt.Sprintf("range:%v", unit)
		}
	}
	if !found {
		t.Errorf("the audit of an Instructor's destroy: %v", a.auditFor(admin, accepted))
	}
	if r := a.launchUnit(trainee, "one-flag", "one"); r.status != 202 {
		t.Errorf("the next launch: %d %v", r.status, r.body)
	}

	a.leaveClass(classes, tid, class)
	if got := a.do("GET", at, nil, "Cookie", classes).status; got != 404 {
		t.Errorf("once the person left the Class: %d", got)
	}
}

// A Range design and a Campaign's Courses give the same as a Course does. A Range someone had before the design was
// assigned is not of the Assignment, and an Author's test is the Forge's, whoever's Class the Author is in.
func TestWhatAnAssignmentLetsAnInstructorLookAfter(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	kali := map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]}
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	a.publicCourse(admin, "flags", flagCourse())
	class := a.must(201, a.newClass(admin, "Night shift"))["id"]
	a.joinClass(admin, tid, class)
	reaches := func(id float64) bool {
		t.Helper()
		return a.do("GET", fmt.Sprintf("/api/ranges/%v", id), nil, "Cookie", instructor).status == 200
	}

	had := a.launch(trainee, kali)["id"].(float64)
	a.must(201, a.assign(instructor, map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid}}))
	since := a.launch(trainee, kali)["id"].(float64)
	a.waitState(trainee, had, "deploying")
	a.waitState(trainee, since, "deploying")
	var unit float64
	lr := a.newRange(func() { unit = a.launchUnit(trainee, "one-flag", "one").body["id"].(float64) })
	a.failedRange(trainee, unit, lr) // its log ends, so that reading it does
	if reaches(had) || !reaches(since) || reaches(unit) {
		t.Errorf("with the design assigned: the one before %v, the one after %v, a Course's %v", reaches(had), reaches(since), reaches(unit))
	}
	campaign := a.must(201, a.assign(instructor, map[string]any{"kind": "campaign", "title": "First weeks", "goal": "Find your way.", "courses": []any{"one-flag", "flags"}, "classIds": []any{class}}))["id"]
	if !reaches(unit) || reaches(had) {
		t.Errorf("with a Campaign of the Course: its Range %v, another %v", reaches(unit), reaches(had))
	}
	if got := a.lookedAfter(instructor, unit, campaign, class); got != "range 200, log 200, assignment true, class true" {
		t.Errorf("the Campaign's page: %s", got)
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", campaign), nil, "Cookie", instructor))
	if reaches(unit) {
		t.Error("the Campaign is removed, and its Range is still looked after")
	}

	a.must(204, a.teach(admin, class, a.personID(admin, "instructor@example.com"), true))
	if !reaches(had) {
		t.Error("the Class is theirs, and its member's Range is not looked after")
	}
	for _, column := range []string{"test_of", "test_run"} {
		a.sql("UPDATE ranges SET "+column+" = 1 WHERE id = $1", had)
		if reaches(had) {
			t.Errorf("a test's Range (%s) is looked after", column)
		}
		a.sql("UPDATE ranges SET "+column+" = 0 WHERE id = $1", had)
	}
}

// Teaching a Class opens the Ranges of its learners. Of a colleague in it, only what they launched since for an Assignment
// that names the Class, or that the Instructor made: the rest is the colleague's own work. Teaching one Class opens nothing in
// another.
func TestTeachingAColleagueOpensOnlyWhatTheClassGaveThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo, col := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true), a.addPerson("col@example.com", false, true)
	id := func(name string) any { return a.personID(admin, name+"@example.com") }
	a.approvedKali(admin)
	kali := map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]}
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	class, other := a.must(201, a.newClass(ina, "SOC"))["id"], a.must(201, a.newClass(ivo, "Red Cell"))["id"]
	a.must(204, a.joinClass(ina, id("col"), class))
	reaches := func(cookie string, id float64) bool {
		t.Helper()
		return a.do("GET", fmt.Sprintf("/api/ranges/%v", id), nil, "Cookie", cookie).status == 200
	}
	own := a.launch(col, kali)["id"].(float64)
	before := a.launchUnit(col, "one-flag", "one").body["id"].(float64)
	a.waitState(col, own, "deploying")
	a.waitState(col, before, "deploying")
	if reaches(ina, own) || reaches(ina, before) {
		t.Fatalf("a colleague's own Ranges: %v %v", reaches(ina, own), reaches(ina, before))
	}
	// Assigned to the Class by someone else: what the colleague launches from then on is the Class's, and nobody's in another.
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{class}}))
	if reaches(ina, before) {
		t.Fatal("the Range they had before the Assignment is looked after")
	}
	a.must(202, a.destroyRange(col, before))
	a.waitGone(col, before)
	since := a.launchUnit(col, "one-flag", "one").body["id"].(float64)
	a.waitState(col, since, "deploying")
	if !reaches(ina, since) || reaches(ina, own) || reaches(ivo, since) {
		t.Fatalf("what the Class was assigned: %v; the colleague's own %v; an Instructor of another Class %v", reaches(ina, since), reaches(ina, own), reaches(ivo, since))
	}
	// A learner's Ranges are looked after whatever they are for, by each Instructor of their Class.
	tom := a.addPerson("tom@example.com", false, false)
	a.must(204, a.joinClass(ivo, id("tom"), other))
	theirs := a.launch(tom, kali)["id"].(float64)
	a.waitState(tom, theirs, "deploying")
	if reaches(ina, theirs) || !reaches(ivo, theirs) {
		t.Fatalf("a learner's: by another Class's Instructor %v, by their own %v", reaches(ina, theirs), reaches(ivo, theirs))
	}
	a.must(204, a.teach(ivo, other, id("ina"), true))
	if !reaches(ina, theirs) || reaches(ina, own) {
		t.Fatalf("once she teaches it too: the learner's %v, her colleague's own %v", reaches(ina, theirs), reaches(ina, own))
	}
}

// A destroy by an Instructor asks for no Submit and costs none: the one that waits is given back.
func TestADestroyByAnInstructorCostsNobodyASubmit(t *testing.T) {
	t.Parallel()
	w := waitingSubmit(t, true)
	instructor := w.addPerson("instructor@example.com", false, true)
	class := w.must(201, w.newClass(instructor, "Night shift"))["id"]
	w.joinClass(instructor, w.tid, class)
	// The Class is on the Assignment too: one of an Exam that only names the person opens nothing to who teaches their Class.
	w.must(204, w.do("POST", fmt.Sprintf("/api/assignments/%v", w.assignment), map[string]any{"kind": "course", "slug": "exam", "personIds": []any{w.tid},
		"classIds": []any{class}, "opensOn": dayFrom(0), "closesOn": dayFrom(9)}, "Cookie", w.admin))
	reached, goOn := w.holdQuery("GetAttempt") // between two gradings, or one could still read its VMs
	<-reached
	w.must(202, w.destroyRange(instructor, w.id))
	w.tunnelBack()
	goOn()
	w.waitGone(w.trainee, w.id)
	w.notCounted("")
	if u := w.examUnit(w.trainee, "one"); u["submitsUsed"] != 0.0 && u["submitsUsed"] != nil {
		t.Errorf("the unit after: %v", u)
	}
}
