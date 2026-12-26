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

// joinClass has the person learn in the Class classID too, and leaveClass no more in that one.
func (a *app) joinClass(cookie string, person, classID any) resp {
	a.t.Helper()
	return a.learnIn(cookie, person, classID, true)
}

func (a *app) leaveClass(cookie string, person, classID any) resp {
	a.t.Helper()
	return a.learnIn(cookie, person, classID, false)
}

func (a *app) learnIn(cookie string, person, classID any, learns bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/classes/%v/learners", classID), map[string]any{"personId": person, "learns": learns}, "Cookie", cookie)
}

// learnsIn is the IDs of the Classes a person learns in, as People has them.
func (a *app) learnsIn(admin string, person any) string {
	a.t.Helper()
	return fmt.Sprint(a.person(admin, person)["classIds"])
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

func TestAdminsCreateRenameAndDeleteClassesAndChooseWhoLearnsInThem(t *testing.T) {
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

	// Put a person in one, in another beside it, and out of one.
	if r := a.joinClass(instructor, tid, soc); r.status != 403 {
		t.Fatalf("an Instructor of none adds a person: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, tid, soc); r.status != 204 {
		t.Fatalf("join: %d %v", r.status, r.body)
	}
	if l := a.lastAudit(); l["action"] != "class.add_learner" || l["person"] != "trainee@example.com" || l["reason"] != fmt.Sprintf("class:%v", soc) {
		t.Fatalf("audit line: %v", l)
	}
	a.joinClass(admin, a.personID(admin, "instructor@example.com"), soc)
	if cs := a.classes(admin); members(cs["SOC 2026-Q4"]) != "instructor@example.com,trainee@example.com" || members(cs["Red Team"]) != "" {
		t.Fatalf("the Classes after joining: %v", cs)
	}
	a.joinClass(admin, tid, red)
	if cs := a.classes(admin); members(cs["SOC 2026-Q4"]) != "instructor@example.com,trainee@example.com" || members(cs["Red Team"]) != "trainee@example.com" {
		t.Fatalf("the Classes once they are in both: %v", cs)
	}
	if in := a.learnsIn(admin, tid); in != fmt.Sprintf("[%v %v]", soc, red) {
		t.Fatalf("the person's Classes: %s", in)
	}
	// What is so already changes nothing and is no event.
	said := len(a.logLines("audit"))
	if r := a.joinClass(admin, tid, red); r.status != 204 || a.leaveClass(admin, a.personID(admin, "instructor@example.com"), red).status != 204 || len(a.logLines("audit")) != said {
		t.Fatalf("joining again, and leaving one they are not in: %d, %v", r.status, a.lastAudit())
	}
	if r := a.joinClass(admin, tid, 999999); r.status != 404 {
		t.Fatalf("join no Class: %d %v", r.status, r.body)
	}
	if r := a.joinClass(admin, 999999, soc); r.status != 404 {
		t.Fatalf("add nobody: %d %v", r.status, r.body)
	}
	if r := a.leaveClass(admin, tid, soc); r.status != 204 || a.learnsIn(admin, tid) != fmt.Sprintf("[%v]", red) {
		t.Fatalf("leave one of two: %d %v, in %s", r.status, r.body, a.learnsIn(admin, tid))
	}
	if l := a.lastAudit(); l["action"] != "class.remove_learner" || l["reason"] != fmt.Sprintf("class:%v", soc) {
		t.Fatalf("audit line: %v", l)
	}

	// Delete: its members are in it no more.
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
	if cs := a.classes(admin); len(cs) != 1 || a.learnsIn(admin, tid) != "[]" {
		t.Fatalf("after the delete: %v, %v", cs, a.person(admin, tid))
	}
}

// An Instructor chooses who is in the Classes they made, and in no other: they neither add to another's nor take from it.
// Whom they add may be in another's, which stays as it is and stays the other's to choose.
func TestAnInstructorChoosesWhoIsInTheClassesTheyTeach(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	a.addPerson("tom@example.com", false, false)
	tom := a.personID(admin, "tom@example.com")
	mine, theirs := a.must(201, a.newClass(ina, "Mine"))["id"], a.must(201, a.newClass(ivo, "Theirs"))["id"]
	did := func(what string, r resp, want int, in ...any) {
		t.Helper()
		ids := append([]any{}, in...)
		if got := a.learnsIn(admin, tom); r.status != want || got != fmt.Sprint(ids) {
			t.Fatalf("%s: %d %v, want %d; in %s, want %v", what, r.status, r.body, want, got, ids)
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
	did("into another's", a.joinClass(ina, tom, theirs), 403)
	did("into one's own", a.joinClass(ina, tom, mine), 204, mine)
	did("out of another's", a.leaveClass(ivo, tom, mine), 403, mine)
	did("who is in another's into one's own", a.joinClass(ivo, tom, theirs), 204, mine, theirs)
	did("out of one's own", a.leaveClass(ina, tom, mine), 204, theirs)
	did("an Admin into any", a.joinClass(admin, tom, mine), 204, mine, theirs)
	did("an Admin out of any", a.leaveClass(admin, tom, theirs), 204, mine)
	for _, path := range []string{"/api/classes/%v", "/api/classes/%v/delete"} {
		if r := a.do("POST", fmt.Sprintf(path, mine), map[string]any{"name": "X"}, "Cookie", ina); r.status != 403 {
			t.Errorf("%s by who made it: %d", path, r.status)
		}
	}
}

// teach has a person teach a Class, or teach it no more.
func (a *app) teach(cookie string, class, person any, teaches bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/classes/%v/instructors", class), map[string]any{"personId": person, "teaches": teaches}, "Cookie", cookie)
}

// teachers is the emails of a Class's Instructors, in order.
func teachers(c map[string]any) string {
	var out []string
	for _, m := range c["instructors"].([]any) {
		out = append(out, m.(map[string]any)["email"].(string))
	}
	return strings.Join(out, ",")
}

// A Class has several Instructors, and each of them chooses its people and its Instructors. One keeps it unless an Admin says
// so, and a Class whose Instructors all left shows none.
func TestAClassHasSeveralInstructors(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	a.addPerson("tom@example.com", false, false)
	id := func(name string) any { return a.personID(admin, name+"@example.com") }
	class := a.must(201, a.newClass(ina, "SOC"))["id"]
	soc := func() map[string]any { return a.classes(admin)["SOC"] }
	did := func(what string, r resp, want int, teach, learn string) {
		t.Helper()
		if c := soc(); r.status != want || teachers(c) != teach || members(c) != learn {
			t.Fatalf("%s: %d %v, want %d; taught by %q, want %q; members %q, want %q", what, r.status, r.body, want, teachers(c), teach, members(c), learn)
		}
	}
	const one, two = "ina@example.com", "ina@example.com,ivo@example.com"
	did("someone who does not teach it adds themselves", a.teach(ivo, class, id("ivo"), true), 403, one, "")
	did("a learner as Instructor", a.teach(ina, class, id("tom"), true), 409, one, "")
	did("nobody", a.teach(ina, class, 4711, true), 404, one, "")
	did("the only Instructor leaves", a.teach(ina, class, id("ina"), false), 409, one, "")
	did("the only Instructor learns in it", a.joinClass(ina, id("ina"), class), 409, one, "")

	did("a colleague who learns", a.joinClass(ina, id("ivo"), class), 204, one, "ivo@example.com")
	did("and now teaches", a.teach(ina, class, id("ivo"), true), 204, two, "")
	if e := a.auditEvents(admin, nil)[0]; e["action"] != "class.add_instructor" || e["principal"] != one || e["target"] != "person:ivo@example.com" || e["reason"] != fmt.Sprintf("class:%v", class) {
		t.Fatalf("the audit: %v", e)
	}
	did("the second chooses its people", a.joinClass(ivo, id("tom"), class), 204, two, "tom@example.com")
	if g := a.must(200, a.do("GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, "Cookie", ivo)); g["yours"] != true || teachers(g) != two || len(g["members"].([]any)) != 1 {
		t.Fatalf("the Class page of the second: %v", g)
	}
	did("the second takes the first off", a.teach(ivo, class, id("ina"), false), 204, "ivo@example.com", "tom@example.com")
	if e := a.auditEvents(admin, nil)[0]; e["action"] != "class.remove_instructor" || e["principal"] != "ivo@example.com" || e["target"] != "person:"+one {
		t.Fatalf("the audit: %v", e)
	}
	did("who no longer teaches it", a.leaveClass(ina, id("tom"), class), 403, "ivo@example.com", "tom@example.com")

	// Without the role nobody teaches: the Class shows that it has no Instructor, and an Admin adds one.
	role := func(is bool) resp {
		return a.do("POST", fmt.Sprintf("/api/people/%v", id("ivo")), map[string]any{"isInstructor": is}, "Cookie", admin)
	}
	did("the last loses the role", role(false), 200, "", "tom@example.com")
	// Invited into it as a learner meanwhile, they do not teach it again with the role.
	did("invited into it as a learner", a.do("POST", "/api/invites", map[string]any{"list": "ivo@example.com", "classId": class}, "Cookie", admin), 201, "", "ivo@example.com,tom@example.com")
	did("with the role again", role(true), 200, "", "ivo@example.com,tom@example.com")
	did("and now teaches", a.teach(admin, class, id("ivo"), true), 204, "ivo@example.com", "tom@example.com")
	did("loses the role again", role(false), 200, "", "tom@example.com")
	did("is taken off without it", a.teach(admin, class, id("ivo"), false), 204, "", "tom@example.com")
	if e := a.auditEvents(admin, nil)[0]; e["action"] != "class.remove_instructor" || e["target"] != "person:ivo@example.com" {
		t.Fatalf("the audit: %v", e)
	}
	did("an Admin adds another", a.teach(admin, class, id("ina"), true), 204, one, "tom@example.com")
	did("an Admin leaves it with none", a.teach(admin, class, id("ina"), false), 204, "", "tom@example.com")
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
	a.leaveClass(admin, tid, soc)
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
	a.leaveClass(admin, tid, soc)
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
	a.leaveClass(admin, oid, red)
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
