package server_test

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/server"
)

// What a key for its person's Organizations opens is written out here on purpose, as the tools of agents are.
var (
	orgLookReads = []string{"/mcp", "GET /api/me", "GET /api/org/chart", "GET /api/org/people/{id}/profile", "GET /api/work-roles/{id}/holders/page", "GET /api/work-roles/{id}/skillbook", "GET /api/work-roles/{id}/skillbook/{number}", "GET /api/org/{id}/readiness"}
	orgKeyReads  = []string{"/mcp", "GET /api/me", "GET /api/org/chart", "GET /api/org/people/{id}/profile", "GET /api/work-roles/{id}/holders/page", "GET /api/org", "GET /api/org/{id}", "GET /api/org/{id}/people/page", "GET /api/work-roles/{id}", "GET /api/work-roles/{id}/people/{person}",
		"GET /api/work-roles/{id}/skillbook", "GET /api/work-roles/{id}/skillbook/{number}", "GET /api/org/{id}/readiness", "GET /api/work-roles/{id}/people/{person}/way", "GET /api/org/choices", "GET /api/org/{id}/standings/page", "GET /api/org/{id}/standings/file"}
	orgKeyChanges = []string{"GET /api/org/{id}/accounts", "POST /api/org/{id}", "POST /api/org/{id}/teams", "POST /api/org/{id}/levels", "POST /api/org/{id}/roles", "POST /api/org/{id}/people", "POST /api/work-roles/{id}", "POST /api/work-roles/{id}/pipeline", "POST /api/work-roles/{id}/skillbook/changes", "POST /api/org/{id}/targets"}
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
	const reads = "list_organizations read_organization list_people read_work_role list_holders read_readiness read_skillbook read_way list_standings list_training"
	if got := tools(reader); got != reads {
		t.Errorf("a reading key has %s", got)
	}
	if got := tools(editor); got != reads+" list_accounts change_people make_team make_work_role set_training suggest_line_items set_target" {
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
	a.addPerson("lee@example.com", false, false)
	lee := a.personID(admin, "lee@example.com")
	editor.uses("list_accounts", map[string]any{"organization": soc.id, "search": "LEE"}, fmt.Sprintf("Person %v, ", lee))
	if text := editor.uses("list_accounts", map[string]any{"organization": soc.id}, "kim@example.com>. In it already"); strings.Contains(text, "more") {
		t.Errorf("the accounts: %s", text)
	}
	editor.uses("change_people", map[string]any{"organization": soc.id, "do": "add", "people": []any{map[string]any{"id": lee}}}, "would change, from Not in SOC to In SOC")
	editor.uses("change_people", map[string]any{"organization": soc.id, "do": "add", "people": []any{map[string]any{"id": 999999}}}, "Person 999999: cannot")
	reader.uses("read_work_role", map[string]any{"work_role": analyst}, "kim@example.com", "active", "owner@example.com")
	reader.uses("list_people", map[string]any{"organization": soc.id, "work_role": analyst}, "Work Roles: Analyst")
}

// An agent reads the way through a Work Role and prepares it, and a person alone signs, approves and certifies. One of somebody
// who only belongs to the Organization reads the sums and the Skillbook in use, and nobody's way.
func TestAnAgentPreparesASkillbookAndApprovesNone(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	a := d.app
	x := d.analysts("SOC")
	editor := &agent{a: a, key: a.keyFor(x.owner, "org-edit"), version: newest}
	looker := &agent{a: a, key: a.keyFor(x.learner, "org-look"), version: newest}
	role := map[string]any{"work_role": x.role}
	with := func(more map[string]any) map[string]any { m := maps.Clone(role); maps.Copy(m, more); return m }

	editor.uses("list_training", nil, fmt.Sprintf("Scenario %v: Practice", d.scenario))
	revision := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", x.role), nil, "Cookie", x.owner))["revision"]
	editor.uses("set_training", with(map[string]any{"scenarios": []any{d.scenario}, "revision": revision}), "The training is set.")
	editor.uses("read_work_role", role, "Training: the Simulation Practice", "in training, training 0 of 1")
	editor.refused("set_training", with(map[string]any{"revision": revision}), "changed")

	editor.uses("read_skillbook", role, "version_id 0, revision 0")
	looker.uses("read_skillbook", role, "none yet")
	editor.uses("suggest_line_items", with(map[string]any{"version_id": 0, "revision": 0, "about": "Any order.", "changes": []any{
		map[string]any{"section": "On the job", "text": "Read a log."}, map[string]any{"section": "On the job", "scenario": d.scenario, "text": "Name the account."},
	}}), "A person looks at it")
	if text := looker.uses("read_skillbook", role, "none yet"); strings.Contains(text, "Read a log") {
		t.Errorf("a member reads what is being prepared: %s", text)
	}
	text := editor.uses("read_skillbook", role, "Version 1, being prepared", "About it: Any order.", "On the job:", "Read a log.", `the Simulation "Practice". Name the account.`)
	for _, name := range []string{"send", "publish", "return", "drop"} {
		if r := a.do("POST", fmt.Sprintf("/api/work-roles/%v/skillbook/%s", x.role, name), map[string]any{}, "Authorization", "Bearer "+editor.key); r.status != 403 {
			t.Errorf("a key does %s: %d", name, r.status)
		}
	}
	a.must(204, a.judge(x.trainer, x.role, "send", showing(a.book(x.trainer, x.role)), ""))
	a.must(204, a.judge(x.trainer, x.role, "publish", showing(a.book(x.trainer, x.role)), ""))

	a.openBook(x.trainer, x.learner, x.role, x.person)
	way := a.way(x.trainer, x.role, x.person)
	a.must(200, a.sign(x.trainer, x.role, x.person, way, theirs(way, 1, 1), map[string]any{"note": "Shown at night."}))
	editor.uses("read_way", with(map[string]any{"person": x.person}), "Skillbook open, training 0 of 1, signed 1 of 2", "signed ", "soc-trainer@example.com", "Shown at night.", "Training, simulation Practice: not started", "book_opened")
	editor.uses("list_standings", map[string]any{"organization": x.id, "stage": "signing"}, "soc-person@example.com", "signed 1 of 2")
	editor.uses("list_standings", map[string]any{"organization": x.id, "stage": "certified"}, "Nobody.")

	// What it changes says whether a signature still counts, and an old page is refused.
	of := regexp.MustCompile(`version_id (\d+), revision (\d+)`).FindStringSubmatch
	line := regexp.MustCompile(`Line (\d+), line_revision (\d+): Read a log`).FindStringSubmatch
	text = editor.uses("read_skillbook", role, "Version 1, in use")
	v, l := of(text), line(text)
	if v == nil || l == nil {
		t.Fatal(text)
	}
	number := func(s string) int { n, _ := strconv.Atoi(s); return n }
	change := map[string]any{"line": number(l[1]), "line_revision": number(l[2]), "text": "Read a log of a week.", "reason": "A day is too short."}
	suggest := with(map[string]any{"version_id": number(v[1]), "revision": number(v[2]), "changes": []any{change}})
	editor.refused("suggest_line_items", suggest, "the_same")
	change["means"] = "something_else"
	editor.uses("suggest_line_items", suggest, "being prepared")
	editor.uses("read_skillbook", role, "Version 2, being prepared", "asks for something else now", "A day is too short.", "1 people who are partway for 1 new signatures")
	change["text"] = "Another."
	editor.refused("suggest_line_items", suggest, "")

	// Names are for who runs the Organization, the sums for everybody in it.
	editor.uses("set_target", map[string]any{"team": x.id, "work_role": x.role, "needs": 3, "was": 0}, "It needs 3.")
	editor.refused("set_target", map[string]any{"team": x.id, "work_role": x.role, "needs": 4, "was": 0}, "")
	if text := looker.uses("read_readiness", map[string]any{"organization": x.id}, "SOC", "ready 0, on the way 1, needs 3 (of its own 3), missing 3"); strings.Contains(text, "@") {
		t.Errorf("the sums name somebody: %s", text)
	}
	for _, name := range []string{"read_way", "list_standings", "suggest_line_items", "set_target", "set_training", "list_training"} {
		if _, out := looker.send("tools/call", map[string]any{"name": name, "arguments": map[string]any{}}); out["error"] == nil {
			t.Errorf("a key that looks has %s: %v", name, out)
		}
	}
}
