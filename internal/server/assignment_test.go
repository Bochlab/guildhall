package server_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func (a *app) setBlueprintVisibility(cookie string, id any, public bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/blueprints/%v/visibility", id), map[string]any{"public": public}, "Cookie", cookie)
}

func TestABlueprintIsPublicUntilStaffMakeItPrivate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]

	// Public by default.
	if _, bs := a.bySlug(admin, "/api/blueprints"); bs["kali-desktop"]["public"] != true {
		t.Fatalf("a new Range design: %v", bs["kali-desktop"])
	}
	if _, pg := a.bySlug(trainee, "/api/designs"); pg["kali-desktop"] == nil {
		t.Fatalf("a Trainee's Ranges page while Public: %v", pg)
	}

	if r := a.setBlueprintVisibility(trainee, kali["id"], false); r.status != 403 {
		t.Fatalf("a Trainee sets Visibility: %d %v", r.status, r.body)
	}
	if r := a.setBlueprintVisibility(instructor, 999999, false); r.status != 404 {
		t.Fatalf("Visibility of no Range design: %d %v", r.status, r.body)
	}
	if r := a.setBlueprintVisibility(instructor, kali["id"], false); r.status != 204 {
		t.Fatalf("an Instructor sets Visibility: %d %v", r.status, r.body)
	}
	lines := a.logLines("audit")
	if l := lines[len(lines)-1]; l["action"] != "catalog.blueprint_visibility" || l["actor"] != "instructor@example.com" || l["slug"] != "kali-desktop" || l["public"] != false {
		t.Fatalf("audit line: %v", l)
	}
	if _, bs := a.bySlug(admin, "/api/blueprints"); bs["kali-desktop"]["public"] != false {
		t.Fatalf("a Private Range design on the Range designs page: %v", bs["kali-desktop"])
	}

	// Private: a Trainee neither sees nor launches it; staff still do.
	if _, pg := a.bySlug(trainee, "/api/designs"); len(pg) != 0 {
		t.Fatalf("a Trainee's Ranges page while Private: %v", pg)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("a Trainee launches a Private Range design: %d %v", r.status, r.body)
	}
	a.sql("UPDATE blueprints SET status = 'retired' WHERE slug = $1", "kali-desktop")
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("a Trainee launches a retired Private Range design: %d %v", r.status, r.body)
	}
	a.sql("UPDATE blueprints SET status = 'approved' WHERE slug = $1", "kali-desktop")
	if _, pg := a.bySlug(instructor, "/api/designs"); pg["kali-desktop"] == nil {
		t.Fatalf("an Instructor's Ranges page: %v", pg)
	}
	a.launch(instructor, map[string]any{"blueprintId": kali["id"]})
}

// oneFlagCourse is a Course of one Range Unit on kali-desktop, passed by one flag answer.
func oneFlagCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: One Flag
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}
`,
		"one.md": "Find it.\n",
	}
}

// privateCourse approves kali-desktop and files as the Course slug, left Private.
func (a *app) privateCourse(admin, slug string, files map[string]string) any {
	a.t.Helper()
	a.writeCourse(slug, files)
	id := a.submitCourse(admin, slug).body["courseId"]
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve the Course: %d %v", r.status, r.body)
	}
	return id
}

func (a *app) assign(cookie string, req map[string]any) resp {
	a.t.Helper()
	return a.do("POST", "/api/assignments", req, "Cookie", cookie)
}

// assignments is every Assignment on the Assignments page by ID, each as its own page shows it.
func (a *app) assignments(cookie string) map[float64]map[string]any {
	a.t.Helper()
	out := map[float64]map[string]any{}
	for _, x := range a.page(cookie, "/api/assignments/page?limit=1000")["items"].([]any) {
		id := x.(map[string]any)["assignment"].(map[string]any)["id"].(float64)
		if r := a.do("GET", fmt.Sprintf("/api/assignments/%v", id), nil, "Cookie", cookie); r.status == 200 { // 404 when it was removed since
			out[id] = r.body
		}
	}
	return out
}

// page is one page of a long list.
func (a *app) page(cookie, path string) map[string]any {
	a.t.Helper()
	r := a.do("GET", path, nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("GET %s: %d %v", path, r.status, r.body)
	}
	return r.body
}

// onIt maps the people on an Assignment by email.
func onIt(asg map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, p := range asg["people"].([]any) {
		out[p.(map[string]any)["email"].(string)] = p.(map[string]any)
	}
	return out
}

// dayFrom is the local day n days from today, as YYYY-MM-DD.
func dayFrom(n int) string { return time.Now().AddDate(0, 0, n).Format(time.DateOnly) }

// passOne launches the Range Unit "one" of slug, deploys it, and passes it with the answer abc.
func (a *app) passOne(cookie, ludusUser, slug string) float64 {
	a.t.Helper()
	r := a.launchUnit(cookie, slug, "one")
	if r.status != 202 {
		a.t.Fatalf("launch the unit: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, ludusUser).RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	if at := a.graded(cookie, slug, map[string]string{"fixed": "abc"}); at["passed"] != true {
		a.t.Fatalf("the Attempt: %v", at)
	}
	return id
}

func TestAnAssignmentGivesItsPeopleAPrivateCourseAndRemovingItKeepsWhatTheyDid(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")

	// Only staff assign, and list Assignments.
	req := map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid}, "dueOn": dayFrom(7)}
	if r := a.assign(trainee, req); r.status != 403 {
		t.Fatalf("a Trainee assigns: %d %v", r.status, r.body)
	}
	if status, _ := a.list(trainee, "/api/assignments/page"); status != 403 {
		t.Fatalf("a Trainee lists Assignments: %d", status)
	}
	r := a.assign(instructor, req)
	if r.status != 201 {
		t.Fatalf("an Instructor assigns: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	lines := a.logLines("audit")
	if l := lines[len(lines)-1]; l["action"] != "assignment.create" || l["actor"] != "instructor@example.com" || l["assignment"] != id ||
		l["kind"] != "course" || l["slug"] != "one-flag" || fmt.Sprint(l["people"]) != fmt.Sprint([]any{tid}) {
		t.Fatalf("audit line: %v", l)
	}

	// The Trainee it reaches sees the Private Course and takes it; the other one sees and launches nothing.
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 1 || cs[0]["slug"] != "one-flag" {
		t.Fatalf("the assigned Trainee's Courses: %v", cs)
	}
	if _, cs := a.list(other, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("another Trainee's Courses: %v", cs)
	}
	if r := a.learn(other, "one-flag"); r.status != 404 {
		t.Fatalf("another Trainee opens it: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(other, "one-flag", "one"); r.status != 404 {
		t.Fatalf("another Trainee launches it: %d %v", r.status, r.body)
	}

	// The Assignments page: what, to whom, and how far each person is.
	asg := a.assignments(admin)[id]
	if asg["kind"] != "course" || asg["slug"] != "one-flag" || asg["title"] != "One Flag" || asg["style"] != "course" ||
		fmt.Sprint(asg["units"]) != "[map[blueprint:Kali desktop counted:true key:one kind:range rank:E title:One xp:10]]" || asg["dueOn"] != dayFrom(7) || asg["opensOn"] != "" || asg["open"] != true || asg["createdBy"] != "instructor@example.com" {
		t.Fatalf("the Assignment: %v", asg)
	}
	if p := onIt(asg)["trainee@example.com"]; len(onIt(asg)) != 1 || p["status"] != "not_started" || p["unitsPassed"] != 0.0 || p["pastDue"] != false {
		t.Fatalf("its people before a launch: %v", asg["people"])
	}
	// Its own page reads it alone, and Teach's first page counts it.
	one := fmt.Sprintf("/api/assignments/%v", id)
	if r := a.do("GET", one, nil, "Cookie", instructor); r.status != 200 || !reflect.DeepEqual(r.body, asg) || r.body["to"] != "trainee" {
		t.Fatalf("the one Assignment: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/assignments/999999", nil, "Cookie", instructor); r.status != 404 {
		t.Fatalf("an Assignment that is not there: %d %v", r.status, r.body)
	}
	late := a.assign(instructor, map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid, oid}, "opensOn": dayFrom(-3), "dueOn": dayFrom(-1)}).body["id"]
	home := a.must(200, a.do("GET", "/api/teach", nil, "Cookie", instructor))
	item := func(list string) map[string]any { return sliceOf(home[list])[0].(map[string]any) }
	if home["runningAll"] != 1.0 || home["lateAll"] != 1.0 || home["newerAll"] != 0.0 || home["reviewsAll"] != 0.0 || item("late")["id"] != late ||
		item("late")["pastDue"] != 2.0 || item("running")["people"] != 2.0 || item("running")["to"] != "2 people" {
		t.Fatalf("Teach's first page: %v", home)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", late), nil, "Cookie", instructor); r.status != 204 {
		t.Fatalf("remove it: %d %v", r.status, r.body)
	}
	rangeID := a.passOne(trainee, "guildhallp2", "one-flag")
	if p := onIt(a.assignments(instructor)[id])["trainee@example.com"]; p["status"] != "passed" || p["unitsPassed"] != 1.0 || p["doneAt"] == nil ||
		fmt.Sprint(p["ranges"]) != fmt.Sprintf("[map[id:%v state:deployed title:One yours:true]]", rangeID) {
		t.Fatalf("after the pass: %v", p)
	}

	// Change: the other Trainee instead, opening later.
	req = map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{oid}, "opensOn": dayFrom(3)}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), req, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee changes it: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), req, "Cookie", instructor); r.status != 204 {
		t.Fatalf("change: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/assignments/999999", req, "Cookie", instructor); r.status != 404 {
		t.Fatalf("change no Assignment: %d %v", r.status, r.body)
	}
	lines = a.logLines("audit")
	if l := lines[len(lines)-1]; l["action"] != "assignment.change" || l["assignment"] != id || l["opens_on"] != dayFrom(3) || fmt.Sprint(l["people"]) != fmt.Sprint([]any{oid}) {
		t.Fatalf("audit line: %v", l)
	}
	asg = a.assignments(admin)[id]
	if p := onIt(asg); len(p) != 1 || p["other@example.com"] == nil || asg["opensOn"] != dayFrom(3) || asg["dueOn"] != "" || asg["open"] != false {
		t.Fatalf("the changed Assignment: %v", asg)
	}
	if r := a.learn(trainee, "one-flag"); r.status != 404 {
		t.Fatalf("the Trainee taken off it opens it: %d %v", r.status, r.body)
	}

	// Remove: the Trainee keeps their Attempts, pass, and Range, and sees them again once given the Course again.
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee removes it: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", instructor); r.status != 204 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", id), nil, "Cookie", instructor); r.status != 404 {
		t.Fatalf("remove again: %d %v", r.status, r.body)
	}
	lines = a.logLines("audit")
	if l := lines[len(lines)-1]; l["action"] != "assignment.remove" || l["assignment"] != id || l["slug"] != "one-flag" {
		t.Fatalf("audit line: %v", l)
	}
	if len(a.assignments(admin)) != 0 {
		t.Fatal("the Assignment is still listed")
	}
	if a.ranges(trainee)[rangeID] == nil {
		t.Fatal("removing the Assignment took the Range")
	}
	r = a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid}})
	if u := a.unit(trainee, "one-flag"); r.status != 201 || u["passedAt"] == nil || len(u["attempts"].([]any)) != 1 || u["range"] == nil {
		t.Fatalf("the Trainee's unit after the Assignment came back: %d %v", r.status, u)
	}
}

func TestAnAssignmentIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.writeCourse("cand", oneFlagCourse())
	a.submitCourse(admin, "cand") // a Candidate, never approved
	ad := a.submitted(admin)["ad-basic"]
	for _, c := range []struct {
		req  map[string]any
		want string
	}{
		{map[string]any{"kind": "exam", "slug": "cand", "personIds": []any{tid}}, "course or blueprint"},
		{map[string]any{"kind": "course", "slug": "nope", "personIds": []any{tid}}, "no live Course"},
		{map[string]any{"kind": "course", "slug": "cand", "personIds": []any{tid}}, "no live Course"},
		{map[string]any{"kind": "blueprint", "slug": ad["slug"], "personIds": []any{tid}}, "no live Range design"},
		{map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{}}, "at least one person or Class"},
		{map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{999999}}, "no such person"},
		{map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid}, "opensOn": "tomorrow"}, "YYYY-MM-DD"},
		{map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid}, "opensOn": dayFrom(3), "closesOn": dayFrom(2)}, "before it opens"},
	} {
		if r := a.assign(admin, c.req); r.status != 400 || !strings.Contains(fmt.Sprint(r.body["error"]), c.want) {
			t.Errorf("%v: %d %v, want %q", c.req, r.status, r.body, c.want)
		}
	}
	if len(a.assignments(admin)) != 0 {
		t.Fatal("a refused Assignment was made")
	}
}

func TestAnAssignmentWindowRefusesLaunchesOutsideItAndADueDateOnlyMarksPastDue(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	opens, closes := dayFrom(2), dayFrom(4)
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid}, "opensOn": opens, "closesOn": closes, "dueOn": dayFrom(3)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)

	// Before it opens the Course shows, and its unit says why it cannot be launched.
	want := "opens on " + opens
	if u := a.unit(trainee, "one-flag"); !strings.Contains(fmt.Sprint(u["blocked"]), want) {
		t.Fatalf("the unit before it opens: %v", u)
	}
	if r := a.launchUnit(trainee, "one-flag", "one"); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), want) {
		t.Fatalf("launch before it opens: %d %v", r.status, r.body)
	}
	if p := onIt(a.assignments(admin)[id])["trainee@example.com"]; p["pastDue"] != false {
		t.Fatalf("past due before the due date: %v", p)
	}

	// Open: the launch goes ahead. The day after the due date it is past due, and still open.
	a.offset.Store(int64(2 * 24 * time.Hour))
	if u := a.unit(trainee, "one-flag"); u["blocked"] != nil {
		t.Fatalf("the unit once open: %v", u)
	}
	rangeID := a.launchUnit(trainee, "one-flag", "one").body["id"]
	a.offset.Store(int64(4 * 24 * time.Hour))
	asg := a.assignments(admin)[id]
	if p := onIt(asg)["trainee@example.com"]; asg["open"] != true || p["pastDue"] != true || p["status"] != "in_progress" {
		t.Fatalf("the day after the due date: %v", asg)
	}

	// After it closes a launch is refused, and the Range already launched stays.
	a.offset.Store(int64(5 * 24 * time.Hour))
	a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", rangeID), nil, "Cookie", trainee)
	a.waitGone(trainee, rangeID.(float64))
	want = "closed on " + closes
	if r := a.launchUnit(trainee, "one-flag", "one"); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), want) {
		t.Fatalf("launch after it closed: %d %v", r.status, r.body)
	}
	if a.assignments(admin)[id]["open"] != false {
		t.Fatal("the Assignment shows open after it closed")
	}
	// Made Public, the Course launches whatever the Assignment says.
	a.setVisibility(admin, a.courseVersions(admin, "one-flag")[0]["id"], true)
	if r := a.launchUnit(trainee, "one-flag", "one"); r.status != 202 {
		t.Fatalf("launch of a Public Course: %d %v", r.status, r.body)
	}
}

func TestAnAssignedPrivateBlueprintShowsOnThatTraineesRangesPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	tid, aid := a.personID(admin, "trainee@example.com"), a.personID(admin, adminEmail)
	a.approvedKali(admin) // the Admin's test deploy is no launch through the Assignment
	kali := a.submitted(admin)["kali-desktop"]
	a.setBlueprintVisibility(admin, kali["id"], false)
	r := a.assign(admin, map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid, aid}, "dueOn": dayFrom(-1)})
	if r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	asg := a.assignments(admin)[id]
	if p := onIt(asg)["trainee@example.com"]; asg["title"] != "Kali desktop" || fmt.Sprint(asg["units"]) != "[map[blueprint:Kali desktop counted:false kind:range rank:E title:Kali desktop xp:0]]" ||
		p["status"] != "not_started" || p["pastDue"] != true || onIt(asg)[adminEmail]["status"] != "not_started" {
		t.Fatalf("the Assignment before a launch: %v", asg)
	}

	if _, pg := a.bySlug(trainee, "/api/designs"); len(pg) != 1 || pg["kali-desktop"] == nil || pg["kali-desktop"]["blocked"] != nil {
		t.Fatalf("the assigned Trainee's Ranges page: %v", pg)
	}
	if _, pg := a.bySlug(other, "/api/designs"); len(pg) != 0 {
		t.Fatalf("another Trainee's Ranges page: %v", pg)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", other); r.status != 404 {
		t.Fatalf("another Trainee launches it: %d %v", r.status, r.body)
	}
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/blueprints/%v/banner", kali["id"]), other); status != 404 {
		t.Fatalf("another Trainee loads its banner: %d", status)
	}
	rg := a.launch(trainee, map[string]any{"blueprintId": kali["id"]})
	if p := onIt(a.assignments(admin)[id])["trainee@example.com"]; len(p["ranges"].([]any)) != 1 || p["ranges"].([]any)[0].(map[string]any)["id"] != rg["id"] {
		t.Fatalf("the Range by itself on the Assignment: %v", p)
	}
	// The Admin's test deploy, from before the Assignment, is not a Range of it.
	if p := onIt(a.assignments(admin)[id])[adminEmail]; len(p["ranges"].([]any)) != 0 || p["status"] != "not_started" {
		t.Fatalf("the Admin's Ranges on it: %v", p)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", rg["id"]), nil, "Cookie", trainee)
	a.waitGone(trainee, rg["id"].(float64))
	if p := onIt(a.assignments(admin)[id])["trainee@example.com"]; p["status"] != "launched" || p["doneAt"] == nil || p["pastDue"] != false {
		t.Fatalf("after a launch, the Range gone: %v", p)
	}
	// A launch of a Range Unit on the same Blueprint is no launch through the Assignment.
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	a.launchUnit(other, "one-flag", "one")
	a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid, a.personID(admin, "other@example.com")}}, "Cookie", admin)
	if p := onIt(a.assignments(admin)[id])["other@example.com"]; p["status"] != "not_started" {
		t.Fatalf("after a Range Unit launch: %v", p)
	}

	// Outside its window the card says why, and a launch is refused.
	a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid}, "closesOn": dayFrom(-1)}, "Cookie", admin)
	if _, pg := a.bySlug(trainee, "/api/designs"); !strings.Contains(fmt.Sprint(pg["kali-desktop"]["blocked"]), "closed on "+dayFrom(-1)) {
		t.Fatalf("the card after it closed: %v", pg)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee); r.status != 409 {
		t.Fatalf("a launch after it closed: %d %v", r.status, r.body)
	}

	// Once the Blueprint is retired, the Assignment still changes, but cannot move to another retired one.
	if r := a.do("POST", fmt.Sprintf("/api/blueprints/%v/retire", kali["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{tid}}, "Cookie", admin); r.status != 204 {
		t.Fatalf("change after the Range design was retired: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "course", "slug": "nope", "personIds": []any{tid}}, "Cookie", admin); r.status != 400 {
		t.Fatalf("change to no Course: %d %v", r.status, r.body)
	}
}
