package server_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// Everybody in an Organization reads who has a qualification, at each of its levels and with their team. Who asks, why,
// and who decided stays with those who answer for it, and another Organization reads nothing.
func TestEverybodyInItReadsWhoHasAQualification(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "Harbor", "ann@example.com")
	other := a.organization(admin, "Pier", "olga@example.com")
	night := &team{a, admin, soc.owner, a.must(201, a.do("POST", soc.at("/teams"), map[string]any{"name": "Night"}, "Cookie", soc.owner))["id"]}
	deep := &team{a, admin, soc.owner, a.must(201, a.do("POST", night.at("/teams"), map[string]any{"name": "Night Desk"}, "Cookie", soc.owner))["id"]}
	kim, kims := soc.member("kim@example.com")
	bo, _ := soc.member("bo@example.com")
	cy, _ := soc.member("cy@example.com")
	gone, _ := soc.member("gone@example.com")
	_, asks := soc.member("asks@example.com")

	var levels []any
	for _, l := range sliceOf(sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", soc.owner))["organizations"])[0].(map[string]any)["levels"]) {
		levels = append(levels, l.(map[string]any)["id"])
	}
	basic := a.must(201, a.do("POST", soc.at("/roles"), map[string]any{"name": "Host Analyst", "description": "Reads hosts.", "levelIds": levels}, "Cookie", soc.owner))["id"].(float64)
	lead := a.must(201, a.do("POST", soc.at("/roles"), map[string]any{"name": "Team Lead", "kind": "certification"}, "Cookie", soc.owner))["id"].(float64)
	_, trains := soc.trainer("theo@example.com", basic)
	assign := func(role any, who ...any) {
		a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": role, "reason": "secret reason", "people": chosen(who...)})
	}
	assign(basic, kim, gone)
	assign(basic+1, bo)
	assign(basic+2, cy)
	assign(lead, cy, kim)
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "join", "targetId": night.id, "people": chosen(bo)})
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "join", "targetId": deep.id, "people": chosen(cy)})
	a.must(204, a.do("POST", fmt.Sprintf("/api/learn/roles/%v/ask", basic), map[string]any{"reason": "secret wish", "revision": 0}, "Cookie", asks))
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", gone), map[string]any{"disabled": true}, "Cookie", admin))

	see := func(cookie string, role any, query string) string {
		t.Helper()
		r := a.do("GET", fmt.Sprintf("/api/work-roles/%v/holders/page?%s", role, query), nil, "Cookie", cookie)
		for _, secret := range []string{"secret", "asks@example.com", "theo@example.com"} {
			if strings.Contains(fmt.Sprint(r.body), secret) {
				t.Errorf("%q shows in who has it: %v", secret, r.body)
			}
		}
		if r.status != 200 {
			return fmt.Sprint(r.status)
		}
		out := []string{fmt.Sprintf("%v", r.body["answers"])}
		for _, x := range sliceOf(r.body["people"].(map[string]any)["items"]) {
			x := x.(map[string]any)
			s := strings.TrimSuffix(x["email"].(string), "@example.com") + "/" + x["role"].(map[string]any)["level"].(string)
			for _, n := range sliceOf(x["teams"]) {
				s += " in " + n.(map[string]any)["name"].(string)
			}
			for _, n := range sliceOf(x["others"]) {
				s += strings.TrimSuffix(fmt.Sprintf(" +%v %v", n.(map[string]any)["name"], n.(map[string]any)["level"]), " ")
			}
			out = append(out, s)
		}
		return strings.Join(out, ", ")
	}
	const everybody = "kim/Basic in Harbor +Team Lead, bo/Senior in Night, cy/Master in Night Desk +Team Lead"
	for _, x := range []struct{ name, got, want string }{
		{"a member", see(kims, basic, ""), "false, " + everybody},
		{"a member, by another level", see(kims, basic+2, ""), "false, " + everybody},
		{"one level", see(kims, basic, fmt.Sprintf("only=level:%v", basic+1)), "false, bo/Senior in Night"},
		{"a team, with the teams in it", see(kims, basic, fmt.Sprintf("only=team:%v", night.id)), "false, bo/Senior in Night, cy/Master in Night Desk +Team Lead"},
		{"a level in a team", see(kims, basic, "only="+url.QueryEscape(fmt.Sprintf("level:%v,team:%v", basic+2, night.id))), "false, cy/Master in Night Desk +Team Lead"},
		{"a search", see(kims, basic, "search=desk"), "false, cy/Master in Night Desk +Team Lead"},
		{"a filter there is not", see(kims, basic, "only=asking"), "false"},
		{"a page of one", see(kims, basic, "limit=1"), "false, kim/Basic in Harbor +Team Lead"},
		{"a certification", see(kims, lead, ""), "false, cy/ in Night Desk +Host Analyst Master, kim/ in Harbor +Host Analyst Basic"},
		{"its trainer", see(trains, basic, ""), "true, gone/Basic in Harbor, " + everybody},
		{"its trainer, at a level of others", see(trains, basic+1, ""), "false, " + everybody},
		{"an Owner", see(soc.owner, basic+1, ""), "true, gone/Basic in Harbor, " + everybody},
		{"an Admin", see(admin, lead, ""), "true, cy/ in Night Desk +Host Analyst Master, kim/ in Harbor +Host Analyst Basic"},
		{"another Organization", see(other.owner, basic, ""), "404"},
		{"none there", see(kims, 999999, ""), "404"},
		{"somebody of no Organization", see(a.author("author@example.com"), basic, ""), "403"},
	} {
		if x.got != x.want {
			t.Errorf("%s sees %q, want %q", x.name, x.got, x.want)
		}
	}
	// What the chart counts is who its page names.
	for _, x := range sliceOf(a.must(200, a.do("GET", "/api/org/chart", nil, "Cookie", kims))["teams"]) {
		for _, w := range sliceOf(x.(map[string]any)["roles"]) {
			if w := w.(map[string]any); w["id"] == basic && w["people"] != 1.0 {
				t.Errorf("the chart counts %v at Basic, and the page names one", w["people"])
			}
		}
	}
	// Archived, it is there for those who answer for it alone.
	cert := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", lead), nil, "Cookie", soc.owner))
	a.must(204, a.do("POST", fmt.Sprintf("/api/work-roles/%v", lead), map[string]any{"name": "Team Lead", "archived": true, "revision": cert["revision"]}, "Cookie", soc.owner))
	if got := see(kims, lead, ""); got != "404" {
		t.Errorf("a member opens an archived one: %s", got)
	}
	if got := see(soc.owner, lead, ""); !strings.HasPrefix(got, "true, cy/") {
		t.Errorf("its Owner opens it archived: %s", got)
	}
}

// Somebody who only belongs to an Organization makes a key that looks at it, over the API and MCP, and at nothing else. It
// ends with their place in it.
func TestAMembersKeyLooksAtTheirOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "Harbor", "ann@example.com")
	other := a.organization(admin, "Pier", "olga@example.com")
	role, theirs := soc.role("Host Analyst"), other.role("Crane Driver")
	kim, kims := soc.member("kim@example.com")
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": role, "people": chosen(kim)})
	if r := a.do("POST", "/api/me/keys", map[string]any{"name": "x", "days": 7, "opens": "org-look"}, "Cookie", a.author("author@example.com")); r.status != 403 {
		t.Errorf("somebody of no Organization makes one: %d", r.status)
	}
	g := &agent{a: a, key: a.keyFor(kims, "org-look"), version: newest}
	if text := g.uses("read_chart", nil, "Harbor", "kim@example.com", "Has: Host Analyst", fmt.Sprintf("Work Role %v", role)); strings.Contains(text, "Pier") {
		t.Errorf("the chart shows another Organization: %s", text)
	}
	g.uses("list_holders", map[string]any{"qualification": role}, "Host Analyst, in Harbor", "kim@example.com", "Teams: Harbor")
	g.uses("list_holders", map[string]any{"qualification": role, "search": "nobody"}, "Nobody.")
	if text, ok := g.call("list_holders", map[string]any{"qualification": theirs}); ok {
		t.Errorf("who has a qualification of another Organization: %s", text)
	}
	if _, out := g.send("tools/call", map[string]any{"name": "read_work_role", "arguments": map[string]any{"work_role": role}}); out["error"] == nil {
		t.Errorf("it reads the record of a Work Role: %v", out)
	}
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "remove", "people": chosen(kim)})
	if r := a.do("GET", "/api/org/chart", nil, "Authorization", "Bearer "+g.key); r.status != 403 {
		t.Errorf("the key of somebody who left: %d", r.status)
	}
}
