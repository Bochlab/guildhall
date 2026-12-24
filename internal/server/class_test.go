package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// classes is the Classes list by name.
func (a *app) classes(cookie string) map[string]map[string]any {
	a.t.Helper()
	status, list := a.list(cookie, "/api/classes")
	if status != 200 {
		a.t.Fatalf("the Classes list: %d", status)
	}
	out := map[string]map[string]any{}
	for _, c := range list {
		out[c["name"].(string)] = c
	}
	return out
}

func (a *app) newClass(cookie, name string) resp {
	a.t.Helper()
	return a.do("POST", "/api/classes", map[string]any{"name": name}, "Cookie", cookie)
}

// joinClass puts the person in the Class classID, or in none when it is 0.
func (a *app) joinClass(cookie string, person, classID any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/people/%v/class", person), map[string]any{"classId": classID}, "Cookie", cookie)
}

// members is the emails of a Class's members, in order.
func members(c map[string]any) string {
	var out []string
	for _, m := range c["members"].([]any) {
		out = append(out, m.(map[string]any)["email"].(string))
	}
	return strings.Join(out, ",")
}

func (a *app) lastAudit() map[string]any {
	a.t.Helper()
	lines := a.logLines("audit")
	return lines[len(lines)-1]
}

func TestAdminsCreateRenameAndDeleteClassesAndMovePeopleBetweenThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")

	// Staff make and list Classes, Trainees do not. What an Instructor may do with one is in the test below.
	if r := a.newClass(trainee, "SOC 2026-Q4"); r.status != 403 {
		t.Fatalf("a Trainee makes a Class: %d %v", r.status, r.body)
	}
	if status, _ := a.list(trainee, "/api/classes"); status != 403 {
		t.Fatalf("a Trainee lists Classes: %d", status)
	}
	r := a.newClass(admin, "  SOC 2026-Q4 ")
	if r.status != 201 {
		t.Fatalf("make a Class: %d %v", r.status, r.body)
	}
	soc := r.body["id"]
	if l := a.lastAudit(); l["action"] != "class.create" || l["actor"] != adminEmail || l["class"] != soc || l["name"] != "SOC 2026-Q4" {
		t.Fatalf("audit line: %v", l)
	}
	red := a.newClass(admin, "Red Cell").body["id"]
	for name, want := range map[string]int{"": 400, "   ": 400, "soc 2026-q4": 409, strings.Repeat("x", 81): 400} {
		if r := a.newClass(admin, name); r.status != want {
			t.Errorf("make a Class named %q: %d %v, want %d", name, r.status, r.body, want)
		}
	}
	if cs := a.classes(instructor); len(cs) != 2 || cs["SOC 2026-Q4"]["id"] != soc || members(cs["SOC 2026-Q4"]) != "" {
		t.Fatalf("the Classes: %v", cs)
	}

	// Rename.
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v", red), map[string]any{"name": "Red Team"}, "Cookie", instructor); r.status != 403 {
		t.Fatalf("an Instructor renames: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v", red), map[string]any{"name": "Red Team"}, "Cookie", admin); r.status != 204 {
		t.Fatalf("rename: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "class.rename" || l["class"] != red || l["name"] != "Red Team" || l["was"] != "Red Cell" {
		t.Fatalf("audit line: %v", l)
	}
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v", red), map[string]any{"name": "SOC 2026-Q4"}, "Cookie", admin); r.status != 409 {
		t.Fatalf("rename to a name taken: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/classes/999999", map[string]any{"name": "X"}, "Cookie", admin); r.status != 404 {
		t.Fatalf("rename no Class: %d %v", r.status, r.body)
	}

	// Move a person in, across, and out; they are in one Class at most.
	if r := a.joinClass(instructor, tid, soc); r.status != 403 {
		t.Fatalf("an Instructor moves a person: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, tid, soc); r.status != 204 {
		t.Fatalf("join: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "person.class" || l["person"] != "trainee@example.com" || l["class"] != soc || l["name"] != "SOC 2026-Q4" {
		t.Fatalf("audit line: %v", l)
	}
	a.joinClass(admin, a.personID(admin, "instructor@example.com"), soc)
	if cs := a.classes(admin); members(cs["SOC 2026-Q4"]) != "instructor@example.com,trainee@example.com" || members(cs["Red Team"]) != "" {
		t.Fatalf("the Classes after joining: %v", cs)
	}
	if p := a.person(admin, tid); p["classId"] != soc {
		t.Fatalf("the person's Class: %v", p)
	}
	a.joinClass(admin, tid, red)
	if l := a.lastAudit(); l["class"] != red || l["was"] != soc {
		t.Fatalf("audit line of a move: %v", l)
	}
	if cs := a.classes(admin); members(cs["SOC 2026-Q4"]) != "instructor@example.com" || members(cs["Red Team"]) != "trainee@example.com" {
		t.Fatalf("the Classes after a move: %v", cs)
	}
	if r := a.joinClass(admin, tid, 999999); r.status != 404 {
		t.Fatalf("join no Class: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, 999999, soc); r.status != 404 {
		t.Fatalf("move no person: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, tid, 0); r.status != 204 || a.person(admin, tid)["classId"] != 0.0 {
		t.Fatalf("leave: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "person.class" || l["class"] != 0.0 {
		t.Fatalf("audit line: %v", l)
	}

	// Delete: its members are in no Class.
	a.joinClass(admin, tid, red)
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v/delete", red), nil, "Cookie", instructor); r.status != 403 {
		t.Fatalf("an Instructor deletes: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v/delete", red), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "class.delete" || l["class"] != red || l["name"] != "Red Team" {
		t.Fatalf("audit line: %v", l)
	}
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v/delete", red), nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("delete again: %d %v", r.status, r.body)
	}
	if cs := a.classes(admin); len(cs) != 1 || a.person(admin, tid)["classId"] != 0.0 {
		t.Fatalf("after the delete: %v, %v", cs, a.person(admin, tid))
	}
}

// An Instructor chooses who is in the Classes they made, and in no other: they neither add to another's nor take from it.
func TestAnInstructorChoosesWhoIsInTheClassesTheyMade(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	a.addPerson("tom@example.com", false, false)
	tom := a.personID(admin, "tom@example.com")
	mine, theirs := a.must(201, a.newClass(ina, "Mine"))["id"], a.must(201, a.newClass(ivo, "Theirs"))["id"]
	move := func(what, cookie string, to any, want int) {
		t.Helper()
		if r := a.joinClass(cookie, tom, to); r.status != want {
			t.Fatalf("%s: %d %v, want %d", what, r.status, r.body, want)
		}
	}
	for cookie, want := range map[string][2]bool{ina: {true, false}, ivo: {false, true}, admin: {true, true}} {
		cs := a.classes(cookie)
		if cs["Mine"]["yours"] != want[0] || cs["Theirs"]["yours"] != want[1] {
			t.Errorf("whose the Classes are: %v, want %v", cs, want)
		}
		if g := a.must(200, a.do("GET", fmt.Sprintf("/api/classes/%v/progress", mine), nil, "Cookie", cookie)); g["yours"] != want[0] {
			t.Errorf("whose the Class page is: %v, want %v", g["yours"], want[0])
		}
	}
	move("into another's", ina, theirs, 403)
	move("into one's own", ina, mine, 204)
	move("out of another's into one's own", ivo, theirs, 403)
	move("out of another's", ivo, 0, 403)
	if p := a.person(admin, tom); p["classId"] != mine {
		t.Fatalf("a refused move moved: %v", p)
	}
	move("out of one's own", ina, 0, 204)
	move("an Admin into any", admin, theirs, 204)
	move("from another's", ina, mine, 403)
	move("an Admin across", admin, mine, 204)
	for _, path := range []string{"/api/classes/%v", "/api/classes/%v/delete"} {
		if r := a.do("POST", fmt.Sprintf(path, mine), map[string]any{"name": "X"}, "Cookie", ina); r.status != 403 {
			t.Errorf("%s by who made it: %d", path, r.status)
		}
	}
}

// classesOn is the names of the Classes an Assignment names, in order.
func classesOn(asg map[string]any) string {
	var out []string
	for _, c := range asg["classes"].([]any) {
		out = append(out, c.(map[string]any)["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestAnAssignmentToAClassReachesWhoeverIsInItAtEachCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // person 2
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "one-flag", oneFlagCourse())
	soc := a.newClass(admin, "SOC 2026-Q4").body["id"]
	a.joinClass(admin, oid, soc)

	// An Instructor assigns to the Class alone, and the audit line names it.
	r := a.assign(instructor, map[string]any{"kind": "course", "slug": "one-flag", "classIds": []any{soc}})
	if r.status != 201 {
		t.Fatalf("assign to a Class: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	if l := a.lastAudit(); l["action"] != "assignment.create" || fmt.Sprint(l["classes"]) != fmt.Sprint([]any{soc}) || fmt.Sprint(l["people"]) != "[]" {
		t.Fatalf("audit line: %v", l)
	}
	asg := a.assignments(admin)[id]
	if classesOn(asg) != "SOC 2026-Q4" || len(onIt(asg)) != 1 || onIt(asg)["other@example.com"]["direct"] != false {
		t.Fatalf("the Assignment: %v", asg)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("a Trainee outside the Class sees: %v", cs)
	}
	if _, cs := a.list(other, "/api/learn/courses"); len(cs) != 1 {
		t.Fatalf("a member's Courses: %v", cs)
	}

	// Joining gives it at once; the Trainee takes it.
	a.joinClass(admin, tid, soc)
	rangeID := a.passOne(trainee, "guildhallp2", "one-flag")
	if p := onIt(a.assignments(admin)[id])["trainee@example.com"]; p["status"] != "passed" || p["direct"] != false {
		t.Fatalf("the member on the Assignment: %v", p)
	}

	// Leaving takes it away, and keeps the pass and the Range.
	a.joinClass(admin, tid, 0)
	if r := a.learn(trainee, "one-flag"); r.status != 404 {
		t.Fatalf("after leaving, the Trainee opens it: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(trainee, "one-flag", "one"); r.status != 404 {
		t.Fatalf("after leaving, the Trainee launches it: %d %v", r.status, r.body)
	}
	if a.ranges(trainee)[rangeID] == nil {
		t.Fatal("leaving the Class took the Range")
	}
	if p := onIt(a.assignments(admin)[id]); p["trainee@example.com"] != nil {
		t.Fatalf("the Assignment still lists who left: %v", p)
	}

	// Named directly as well, they are on it once, and stay on it when they leave the Class.
	req := map[string]any{"kind": "course", "slug": "one-flag", "personIds": []any{tid}, "classIds": []any{soc}}
	a.joinClass(admin, tid, soc)
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), req, "Cookie", instructor); r.status != 204 {
		t.Fatalf("change: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "assignment.change" || fmt.Sprint(l["classes"]) != fmt.Sprint([]any{soc}) {
		t.Fatalf("audit line: %v", l)
	}
	asg = a.assignments(admin)[id]
	if len(asg["people"].([]any)) != 2 || onIt(asg)["trainee@example.com"]["direct"] != true {
		t.Fatalf("named directly and through the Class: %v", asg["people"])
	}
	a.joinClass(admin, tid, 0)
	if u := a.unit(trainee, "one-flag"); u["passedAt"] == nil {
		t.Fatalf("the directly named Trainee's unit: %v", u)
	}

	// Deleting the Class takes it from its members, and the Assignment stays.
	a.do("POST", fmt.Sprintf("/api/classes/%v/delete", soc), nil, "Cookie", admin)
	if r := a.learn(other, "one-flag"); r.status != 404 {
		t.Fatalf("after the Class was deleted, its member opens it: %d %v", r.status, r.body)
	}
	if asg := a.assignments(admin)[id]; classesOn(asg) != "" || len(onIt(asg)) != 1 {
		t.Fatalf("the Assignment after its Class was deleted: %v", asg)
	}

	// A Private Blueprint assigned to a Class shows on its members' Ranges page, and goes when they leave.
	kali := a.submitted(admin)["kali-desktop"]
	a.setBlueprintVisibility(admin, kali["id"], false)
	red := a.newClass(admin, "Red Cell").body["id"]
	if r := a.assign(admin, map[string]any{"kind": "blueprint", "slug": "kali-desktop", "classIds": []any{red}}); r.status != 201 {
		t.Fatalf("assign a Range design to a Class: %d %v", r.status, r.body)
	}
	if _, pg := a.bySlug(other, "/api/designs"); len(pg) != 0 {
		t.Fatalf("the Ranges page outside the Class: %v", pg)
	}
	a.joinClass(admin, oid, red)
	if _, pg := a.bySlug(other, "/api/designs"); pg["kali-desktop"] == nil {
		t.Fatalf("a member's Ranges page: %v", pg)
	}
	a.joinClass(admin, oid, 0)
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", other); r.status != 404 {
		t.Fatalf("after leaving, a launch of the Range design: %d %v", r.status, r.body)
	}

	// Someone or some Class to give it to, and a Class that exists.
	for c, want := range map[string]map[string]any{
		"at least one person or Class": {"kind": "course", "slug": "one-flag", "personIds": []any{}, "classIds": []any{}},
		"no such Class":                {"kind": "course", "slug": "one-flag", "classIds": []any{999999}},
	} {
		if r := a.assign(admin, want); r.status != 400 || !strings.Contains(fmt.Sprint(r.body["error"]), c) {
			t.Errorf("%v: %d %v, want %q", want, r.status, r.body, c)
		}
	}
}
