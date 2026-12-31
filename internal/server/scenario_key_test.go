package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// An agent makes a Scenario from what is published and gains nothing else: not from a draft, not with the key of somebody
// who may not enter the Forge, not with one for an Organization, and it schedules none.
func TestAnAgentMakesAScenario(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	ann := d.author("ann@example.com")
	g := &agent{a: d.app, key: d.key(ann), version: newest}
	g.uses("read_instructions", nil, "## A Scenario", "No answers.")
	g.uses("list_scenarios", map[string]any{"search": "practice"}, `"Practice"`, "Look around.")
	starts := g.uses("list_scenario_starts", nil, "Practice, not graded: Kali", "GB of memory")
	if strings.Contains(strings.ToLower(starts), "windows") {
		t.Errorf("designs nobody published: %s", starts)
	}
	design := number(t, `design=(\d+)`, starts)
	var draft any
	for _, b := range d.submitted(d.admin) {
		if b["status"] != "approved" {
			draft = b["id"]
		}
	}
	if draft == nil {
		t.Fatal("no design that is not published")
	}
	made := g.uses("create_scenario", map[string]any{"design": atoi(design), "name": "First look", "description": "You join a new team today."}, "is made")
	id := number(t, `Scenario (\d+)`, made)
	g.uses("list_scenarios", map[string]any{"search": "first look"}, "Scenario "+id, "You join a new team today.")
	before := d.count("SELECT count(*) FROM scenarios")
	g.refused("create_scenario", map[string]any{"design": draft, "name": "Early", "description": "x"}, "refused")
	g.refused("create_scenario", map[string]any{"design": 9999, "name": "Early", "description": "x"}, "refused")
	g.refused("create_scenario", map[string]any{"design": atoi(design), "unit": "one", "name": "Early", "description": "x"}, "refused")

	with := func(key, method, path string, body map[string]any) int {
		return d.do(method, path, body, "Authorization", "Bearer "+key).status
	}
	body := map[string]any{"name": "By key", "description": "x", "blueprintId": atoi(design)}
	if s := with(g.key, "POST", "/api/teach/simulations", map[string]any{"name": "x", "scenarioId": atoi(id)}); s != 403 {
		t.Errorf("a key schedules a Simulation: %d", s)
	}
	soc := d.organization(d.admin, "SOC", "olive@example.com")
	for _, use := range []string{"org", "org-edit"} {
		key := d.must(201, d.do("POST", "/api/me/keys", map[string]any{"name": use, "days": 7, "opens": use}, "Cookie", soc.owner))["key"].(string)
		if s := with(key, "POST", "/api/forge/scenarios", body); s != 403 {
			t.Errorf("a key for %s makes a Scenario: %d", use, s)
		}
		if s := with(key, "GET", "/api/forge/scenarios", nil); s != 403 {
			t.Errorf("a key for %s reads Scenarios: %d", use, s)
		}
	}
	// The key goes with the right: Ann is no Author any more.
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", d.personID(d.admin, "ann@example.com")), map[string]any{"isAuthor": false}, "Cookie", d.admin))
	if s := with(g.key, "POST", "/api/forge/scenarios", body); s != 403 && s != 401 {
		t.Errorf("the key of a former Author: %d", s)
	}
	if n := d.count("SELECT count(*) FROM scenarios"); n != before {
		t.Errorf("%d Scenarios, want %d", n, before)
	}
}

func atoi(s string) int {
	var n int
	fmt.Sscan(s, &n)
	return n
}
