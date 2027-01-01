package server_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/server"
)

// What a key for its person's Organizations opens is written out here on purpose, as the tools of agents are.
var (
	orgLookReads = []string{"/mcp", "GET /api/me", "GET /api/org/chart", "GET /api/work-roles/{id}/holders/page", "GET /api/work-roles/{id}/skillbook", "GET /api/work-roles/{id}/skillbook/{number}", "GET /api/org/{id}/readiness"}
	orgKeyReads  = []string{"/mcp", "GET /api/me", "GET /api/org/chart", "GET /api/work-roles/{id}/holders/page", "GET /api/org", "GET /api/org/{id}", "GET /api/org/{id}/people/page", "GET /api/work-roles/{id}", "GET /api/work-roles/{id}/people/{person}",
		"GET /api/work-roles/{id}/skillbook", "GET /api/work-roles/{id}/skillbook/{number}", "GET /api/org/{id}/readiness", "GET /api/work-roles/{id}/people/{person}/way", "GET /api/org/choices", "GET /api/org/{id}/standings/page", "GET /api/org/{id}/standings/file"}
	orgKeyChanges = []string{"POST /api/org/{id}", "POST /api/org/{id}/teams", "POST /api/org/{id}/levels", "POST /api/org/{id}/roles", "POST /api/org/{id}/people", "POST /api/work-roles/{id}", "POST /api/work-roles/{id}/pipeline", "POST /api/work-roles/{id}/skillbook/changes", "POST /api/org/{id}/targets"}
)

func TestAnOrganizationsKeyOpensItsOwnListAlone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "owner@example.com")
	other := a.organization(admin, "Bank", "bank@example.com")
	soc.trainer("trainer@example.com", soc.role("Analyst"))
	_, member := soc.member("member@example.com")

	for opens, cookies := range map[string][]string{"org": {a.signIn("trainer@example.com"), member, a.author("author@example.com")}, "org-edit": {member}, "forge": {soc.owner}, "all": {admin}} {
		for _, c := range cookies {
			if s := a.do("POST", "/api/me/keys", map[string]any{"name": "x", "days": 1, "opens": opens}, "Cookie", c).status; s != 403 && s != 400 {
				t.Errorf("a key for %q is made by who has no such right: %d", opens, s)
			}
		}
	}

	read, edit := "Bearer "+a.keyFor(soc.owner, "org"), "Bearer "+a.keyFor(soc.owner, "org-edit")
	look := "Bearer " + a.keyFor(member, "org-look")
	for key, list := range map[string][]string{look: orgLookReads, read: orgKeyReads, edit: append(slices.Clone(orgKeyReads), orgKeyChanges...)} {
		for _, route := range server.Routes() {
			method, at, ok := strings.Cut(route, " ")
			if !ok {
				method, at = "GET", route
			}
			at = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(at, "999999")
			r := a.do(method, at, nil, "Authorization", key)
			why, _ := r.body["error"].(string)
			if closed := r.status == 403 && strings.HasPrefix(why, "an API key cannot do this"); closed == slices.Contains(list, route) {
				t.Errorf("%s: %d %q", route, r.status, why)
			}
		}
	}

	// It reads and changes its person's Organization, and no other.
	if got := sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Authorization", read))["organizations"]); len(got) != 1 {
		t.Errorf("the key lists %v", got)
	}
	for _, at := range []string{"", "/people/page"} {
		if s := a.do("GET", other.at("%s", at), nil, "Authorization", read).status; s != 404 {
			t.Errorf("another Organization%s: %d", at, s)
		}
	}
	a.must(201, a.do("POST", soc.at("/teams"), map[string]any{"name": "Night shift"}, "Authorization", edit))
	if s := a.do("POST", other.at("/teams"), map[string]any{"name": "Night shift"}, "Authorization", edit).status; s != 404 {
		t.Errorf("a team in another Organization: %d", s)
	}
	// It names no Owner, whichever way it asks.
	for _, do := range []string{"own", "disown"} {
		req := map[string]any{"do": do, "check": true, "people": []any{map[string]any{"id": a.personID(admin, "member@example.com")}}}
		if s := a.do("POST", soc.at("/people"), req, "Authorization", edit).status; s != 403 {
			t.Errorf("a key may %s: %d", do, s)
		}
		a.must(200, a.do("POST", soc.at("/people"), req, "Cookie", soc.owner))
	}

	// It ends with the right it stands for.
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", soc.id), map[string]any{"personId": a.personID(admin, "owner@example.com"), "owner": false}, "Cookie", admin))
	for _, key := range []string{read, edit} {
		if s := a.do("GET", "/api/org", nil, "Authorization", key).status; s != 403 {
			t.Errorf("the key of a former Owner: %d", s)
		}
	}
	if s := a.do("POST", soc.at("/teams"), map[string]any{"name": "Day shift"}, "Authorization", edit).status; s != 403 {
		t.Errorf("the key of a former Owner makes a team: %d", s)
	}
}

// An agent works in its person's Organization, sees a change before it is made, and gets the tools its key is for.
func TestAnAgentWorksInAnOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "owner@example.com")
	kim, _ := soc.member("kim@example.com")
	analyst := soc.role("Analyst")

	tools := func(g *agent) string {
		_, out := g.send("tools/list", nil)
		var names []string
		for _, x := range sliceOf(out["result"].(map[string]any)["tools"]) {
			names = append(names, x.(map[string]any)["name"].(string))
		}
		return strings.Join(names, " ")
	}
	reader, editor := &agent{a: a, key: a.keyFor(soc.owner, "org"), version: newest}, &agent{a: a, key: a.keyFor(soc.owner, "org-edit"), version: newest}
	const reads = "list_organizations read_organization list_people read_work_role list_holders"
	if got := tools(reader); got != reads {
		t.Errorf("a reading key has %s", got)
	}
	if got := tools(editor); got != reads+" change_people make_team make_work_role" {
		t.Errorf("a changing key has %s", got)
	}
	if _, out := reader.send("tools/call", map[string]any{"name": "make_team", "arguments": map[string]any{"in": soc.id, "name": "x"}}); out["error"] == nil {
		t.Errorf("a reading key makes a team: %v", out)
	}

	reader.uses("list_organizations", nil, "SOC", "Analyst", "Level")
	reader.uses("read_organization", map[string]any{"organization": soc.id}, "nothing decided yet")
	reader.uses("list_people", map[string]any{"organization": soc.id, "search": "kim"}, "kim@example.com")
	editor.uses("make_team", map[string]any{"in": soc.id, "name": "Night shift"}, "Made team")
	editor.uses("make_work_role", map[string]any{"organization": soc.id, "name": "Hunter"}, "Made Work Role")

	assign := map[string]any{"organization": soc.id, "do": "assign", "target": analyst, "people": []any{map[string]any{"id": kim}}}
	text := editor.uses("change_people", assign, "Nothing is changed yet", "kim@example.com", "would change")
	seen := regexp.MustCompile(`seen "([^"]*)"`).FindStringSubmatch(text)
	if seen == nil {
		t.Fatalf("no seen in %s", text)
	}
	assign["confirm"] = "yes"
	if text, ok := editor.call("change_people", assign); ok || !strings.Contains(text, "ask for the preview first") {
		t.Errorf("changed without a preview: %s", text)
	}
	assign["people"] = []any{map[string]any{"id": kim, "seen": seen[1]}}
	editor.uses("change_people", assign, "kim@example.com", "changed")
	reader.uses("read_work_role", map[string]any{"work_role": analyst}, "kim@example.com", "active", "owner@example.com")
	reader.uses("list_people", map[string]any{"organization": soc.id, "work_role": analyst}, "Work Roles: Analyst")
}
