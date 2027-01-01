package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// examplesOf are the example teams as the Owner's page has them: each by its key, and whether more can be added.
func (o *team) examplesOf() (map[string]map[string]any, bool) {
	o.t.Helper()
	page := o.must(200, o.do("GET", o.at("/examples"), nil, "Cookie", o.owner))
	out := map[string]map[string]any{}
	for _, x := range sliceOf(page["items"]) {
		out[x.(map[string]any)["key"].(string)] = x.(map[string]any)
	}
	return out, page["offered"] == true
}

// rolesAt are the qualifications of a team: name and level, and its ID.
func (o *team) rolesAt(id any) map[string]any {
	o.t.Helper()
	out := map[string]any{}
	for _, x := range sliceOf(o.must(200, o.do("GET", "/api/org", nil, "Cookie", o.owner))["organizations"]) {
		if x := x.(map[string]any); x["id"] == id {
			for _, w := range sliceOf(x["roles"]) {
				w := w.(map[string]any)
				out[strings.TrimSpace(fmt.Sprint(w["name"], " ", w["level"]))] = w["id"]
			}
		}
	}
	return out
}

var allExamples = map[string]any{"keys": []any{"help-desk", "networking-team", "red-team", "blue-team", "soc"}}

// An Owner adds the examples to an empty Organization, takes one person through a Work Role, changes another and removes the
// rest. What that person did stays to the last row, and so does what the Owner made their own.
func TestExamplesAreAddedAndRemovedWithoutLosingARecord(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	a.buildTemplates()
	plan, _ := a.readyMade(admin)
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	o := a.organization(admin, "Northwind", "ann@example.com")
	tomID, tom := o.member("tom@example.com")
	samID, sam := o.member("sam@example.com")

	items, offered := o.examplesOf()
	if !offered || len(items) != 5 || items["red-team"]["teamId"] != nil || len(sliceOf(items["soc"]["missing"])) != 0 {
		t.Fatalf("an empty Organization: %v %v", offered, items)
	}
	for who, cookie := range map[string]string{"a member": sam, "nobody's Owner": a.addPerson("eve@example.com", false, false)} {
		if r := a.do("POST", o.at("/examples"), allExamples, "Cookie", cookie); r.status != 403 {
			t.Errorf("%s adds examples: %d", who, r.status)
		}
	}
	a.must(204, a.do("POST", o.at("/examples"), allExamples, "Cookie", o.owner))
	items, offered = o.examplesOf()
	for key, x := range items {
		if x["teamId"] == nil || x["kept"] != nil {
			t.Errorf("%s after adding: %v", key, x)
		}
	}
	if !offered || a.count("SELECT count(*) FROM study_paths") != 5 || a.count("SELECT count(*) FROM scenarios") != 2 {
		t.Fatalf("offered %v, %d Paths, %d Scenarios", offered, a.count("SELECT count(*) FROM study_paths"), a.count("SELECT count(*) FROM scenarios"))
	}
	red := o.rolesAt(items["red-team"]["teamId"])
	lead := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", red["Team Lead"]), nil, "Cookie", o.owner))
	if lead["kind"] != "certification" || lead["buildsOn"].(map[string]any)["name"] != "Penetration Tester, Senior" {
		t.Errorf("the certification: %v builds on %v", lead["kind"], lead["buildsOn"])
	}
	desk := items["help-desk"]["teamId"]
	role := o.rolesAt(desk)["Support Technician Basic"]
	if steps := sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", role), nil, "Cookie", o.owner))["pipeline"].(map[string]any)["steps"]); len(steps) != 3 {
		t.Errorf("the training has %d steps, not two Courses and a Simulation", len(steps))
	}
	if r := a.do("POST", o.at("/examples"), map[string]any{"keys": []any{"soc"}}, "Cookie", o.owner); r.status != 400 {
		t.Errorf("added twice: %d %v", r.status, r.body)
	}

	// One person goes the whole way through a Work Role of the help desk, and another one trains it.
	a.several(o.owner, o.at("/people"), map[string]any{"do": "join", "targetId": desk, "people": chosen(tomID, samID)})
	a.must(204, a.tick(o.owner, role, tomID, true))
	if _, got := a.several(o.owner, o.at("/people"), map[string]any{"do": "assign", "targetId": role, "people": chosen(samID)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	a.must(204, a.decideNow(tom, role, samID, "qualify", "Did this job before."))
	a.openBook(tom, sam, role, samID)
	w := a.way(tom, role, samID)
	a.must(200, a.sign(tom, role, samID, w, theirs(w, 1, len(sliceOf(w["items"]))), nil))
	a.must(204, a.onward(sam, role, "submit"))
	a.must(204, a.decideNow(o.owner, role, samID, "certify", ""))
	record := func() string {
		out := a.dbRows("SELECT * FROM work_role_people ORDER BY id")
		out = append(out, a.dbRows("SELECT * FROM work_role_events ORDER BY id")...)
		out = append(out, a.dbRows("SELECT * FROM skillbook_signatures ORDER BY id")...)
		out = append(out, a.dbRows("SELECT * FROM organization_people ORDER BY organization_id, person_id")...)
		return strings.Join(append(out, fmt.Sprint(a.myWay(sam, role))), "\n")
	}
	before := record()
	// Another is changed: it is the Owner's own now.
	network := items["networking-team"]["teamId"]
	tech := o.rolesAt(network)["Network Technician Basic"]
	a.must(204, a.suggest(o.owner, tech, showing(a.book(o.owner, tech)), map[string]any{"section": "Looking", "text": "Read a packet capture."}))

	gone := a.must(200, a.do("POST", o.at("/examples/remove"), allExamples, "Cookie", o.owner))
	if got := fmt.Sprint(gone["removed"]); got != "[Blue Team Red Team SOC]" {
		t.Errorf("removed %s", got)
	}
	why := map[string]string{}
	for _, x := range sliceOf(gone["kept"]) {
		why[fmt.Sprint(x.(map[string]any)["name"])] = fmt.Sprint(x.(map[string]any)["kept"])
	}
	if len(why) != 2 || why["Help Desk"] != "2 people belong to it." || !strings.Contains(why["Networking Team"], "changed") {
		t.Errorf("kept %v", why)
	}
	if after := record(); after != before {
		t.Errorf("the record was\n%s\nand is\n%s", before, after)
	}
	if n := a.count("SELECT count(*) FROM organizations"); n != 3 {
		t.Errorf("%d Organizations and teams are left", n)
	}
	for table, n := range map[string]int{"work_roles": 4, "study_paths": 2, "scenarios": 2, "organization_example_parts": 4, "skillbook_versions": 5, "readiness_targets": 4} {
		if got := a.count("SELECT count(*) FROM " + table); got != n {
			t.Errorf("%d rows are left in %s, not %d", got, table, n)
		}
	}

	// Somebody who leaves the team leaves their record in it, so it stays.
	a.several(o.owner, o.at("/people"), map[string]any{"do": "remove", "targetId": desk, "people": chosen(samID, tomID)})
	a.sql("DELETE FROM organization_people WHERE organization_id = $1", desk)
	if items, _ := o.examplesOf(); !strings.Contains(fmt.Sprint(items["help-desk"]["kept"]), "record") {
		t.Errorf("with nobody in it any more: %v", items["help-desk"]["kept"])
	}
	a.must(200, a.do("POST", o.at("/examples/remove"), allExamples, "Cookie", o.owner))
	if a.count("SELECT count(*) FROM skillbook_signatures") == 0 || a.count("SELECT count(*) FROM work_role_events WHERE kind = 'certified'") != 1 {
		t.Error("a record is gone")
	}
	if acts := a.auditActions(); !slices.Contains(acts, "organization.add_example") || !slices.Contains(acts, "organization.remove_example") {
		t.Errorf("the audit has %v", acts)
	}
}

// Examples come only into an Organization that holds nothing else, bring no training while its Courses are not Public, and
// share a Path with the examples of another Organization.
func TestExamplesComeOnlyWhereTheyFit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	o := a.organization(admin, "Northwind", "ann@example.com")
	if a.count("SELECT count(*) FROM organizations") != 1 {
		t.Fatal("an installation begins with teams that nobody added")
	}
	items, _ := o.examplesOf()
	if got := fmt.Sprint(items["soc"]["missing"]); got != "[Network basics Windows basics for administrators]" {
		t.Errorf("the SOC misses %s", got)
	}
	a.must(204, a.do("POST", o.at("/examples"), map[string]any{"keys": []any{"soc"}}, "Cookie", o.owner))
	if n := a.count("SELECT count(*) FROM study_paths"); n != 0 {
		t.Errorf("%d Paths of Courses nobody can take", n)
	}
	if out := a.must(200, a.do("POST", o.at("/examples/remove"), allExamples, "Cookie", o.owner)); fmt.Sprint(out["removed"]) != "[SOC]" {
		t.Errorf("removed %v", out)
	}
	a.buildTemplates()
	plan, _ := a.readyMade(admin)
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	two := a.organization(admin, "Southwind", "bob@example.com")
	a.must(204, a.do("POST", o.at("/levels"), map[string]any{"levels": []any{}}, "Cookie", o.owner))
	for _, x := range []*team{o, two} {
		a.must(204, a.do("POST", x.at("/examples"), map[string]any{"keys": []any{"red-team"}}, "Cookie", x.owner))
	}
	if items, _ := o.examplesOf(); len(o.rolesAt(items["red-team"]["teamId"])) != 2 {
		t.Errorf("an Organization without levels has %v", o.rolesAt(items["red-team"]["teamId"]))
	}
	for i, x := range []*team{o, two} {
		if n := a.count("SELECT count(*) FROM study_paths"); n != 1 {
			t.Errorf("%d Paths before removal %d", n, i+1)
		}
		a.must(200, a.do("POST", x.at("/examples/remove"), allExamples, "Cookie", x.owner))
	}
	if n := a.count("SELECT count(*) FROM study_paths"); n != 0 {
		t.Errorf("%d Paths are left", n)
	}
	a.must(201, a.do("POST", o.at("/teams"), map[string]any{"name": "Ours"}, "Cookie", o.owner))
	if r := a.do("POST", o.at("/examples"), allExamples, "Cookie", o.owner); r.status != 409 {
		t.Errorf("examples beside a team of their own: %d %v", r.status, r.body)
	}
	if _, offered := o.examplesOf(); offered {
		t.Error("and they are offered")
	}
}
