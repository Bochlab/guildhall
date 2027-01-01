package server_test

import (
	"fmt"
	"testing"
)

// Before a release takes the place of the live one, its answer names the Scenarios that stop with that: to people and to
// programs, for a Range design and for a Course, and only those.
func TestAReleaseNamesTheScenariosItStops(t *testing.T) {
	t.Parallel()
	d := newDrill(t) // its Scenario Practice starts from kali-desktop
	stops := func(release any) []any {
		t.Helper()
		got := d.must(200, d.do("GET", fmt.Sprintf("/api/forge/releases/%v", release), nil, "Cookie", d.admin))["stops"]
		list, ok := got.([]any)
		if !ok {
			t.Fatalf("no list: %v", got)
		}
		return list
	}
	named := func(list []any) string {
		s := ""
		for _, x := range list {
			x := x.(map[string]any)
			s += fmt.Sprintf("%v waiting=%v trains=%v; ", x["name"], x["waiting"], x["trains"])
		}
		return s
	}
	step := func(s string) string { return s + "\n# One more line.\n" }
	next := func() any {
		t.Helper()
		d.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": step})
		return d.must(200, d.submit(d.admin, "kali-desktop"))["id"]
	}
	// A design that nothing uses stops nothing, and neither does the first release of one.
	if got := stops(d.releaseOf("blueprint_id", d.submitted(d.admin)["ad-basic"]["id"])); len(got) != 0 {
		t.Errorf("a design nothing uses: %v", got)
	}

	id := next()
	if got := named(stops(id)); got != "Practice waiting=0 trains=false; " {
		t.Fatalf("one Scenario: %s", got)
	}
	// A Simulation that waits, and the training of a Work Role.
	person := d.personID(d.admin, "admin@example.com")
	d.run(d.admin, "Friday", nil, person)
	soc := d.organization(d.admin, "SOC", "olive@example.com")
	role := d.must(201, d.do("POST", soc.at("/roles"), map[string]any{"name": "Analyst", "levelIds": []any{}}, "Cookie", soc.owner))["id"]
	d.must(204, d.do("POST", fmt.Sprintf("/api/work-roles/%v/pipeline", role), map[string]any{"scenarioIds": []any{d.scenario}, "revision": 1}, "Cookie", soc.owner))
	if got := named(stops(id)); got != "Practice waiting=1 trains=true; " {
		t.Fatalf("with a Simulation and a Work Role: %s", got)
	}
	// Programs read the same, and an agent in words.
	ann := d.author("ann@example.com")
	g := &agent{a: d.app, key: d.key(ann), version: newest}
	g.uses("read_release", map[string]any{"release": id}, "Practice: it stops being available", "training of a Work Role", "did not end: 1")
	// It is true: once the release is live the Scenario cannot be scheduled.
	if r := d.approve(d.admin, id, "E"); r.status != 200 {
		t.Fatalf("publish: %d %v", r.status, r.body)
	}
	if r := d.plan(d.admin, "Too late", nil, person); r.status < 400 {
		t.Fatalf("a Scenario on a replaced release is scheduled: %d", r.status)
	}
	// What was on the release before that one is gone already, so the next release does not name it again.
	id = next()
	if got := stops(id); len(got) != 0 {
		t.Errorf("nothing is on the live release: %v", got)
	}

	// A graded activity of a Course stays on the Range design of its own release, and ends with a new one of the Course.
	d.publicCourse(d.admin, "one-flag", oneFlagCourse())
	_, starts := d.list(d.admin, "/api/forge/scenarios/choices")
	for _, x := range starts {
		if x["courseId"] != nil {
			x["name"], x["description"] = "Find the flag", "Find it."
			d.must(200, d.do("POST", "/api/forge/scenarios", x, "Cookie", d.admin))
		}
	}
	if got := stops(id); len(got) != 0 {
		t.Errorf("a new Range design does not stop the activity of a Course: %v", got)
	}
	d.writeCourse("one-flag", withUnitTwo())
	course := d.releaseOf("course_id", d.submitFolder(d.admin, "one-flag"))
	if got := named(stops(course)); got != "Find the flag waiting=0 trains=false; " {
		t.Errorf("a new release of the Course: %s", got)
	}
}
