package server_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bochlab/guildhall/internal/server"
)

// team is an Organization with one Owner, who is a learner elsewhere.
type team struct {
	*app
	admin, owner string
	id           any
}

// organization makes one as admin, and names owner, who is invited for it.
func (a *app) organization(admin, name, owner string) *team {
	a.t.Helper()
	id := a.must(201, a.do("POST", "/api/organizations", map[string]any{"name": name}, "Cookie", admin))["id"]
	cookie := a.addPerson(owner, false, false)
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", id), map[string]any{"personId": a.personID(admin, owner), "owner": true}, "Cookie", admin))
	return &team{a, admin, cookie, id}
}

func (o *team) at(path string, args ...any) string {
	return fmt.Sprintf("/api/org/%v", o.id) + fmt.Sprintf(path, args...)
}

// invites has cookie invite the people of a list into the team, and returns the answer by email.
func (o *team) invites(cookie string, req map[string]any) (resp, map[string]map[string]any) {
	o.t.Helper()
	r := o.do("POST", o.at("/invites"), req, "Cookie", cookie)
	out := map[string]map[string]any{}
	for _, p := range sliceOf(r.body["people"]) {
		out[p.(map[string]any)["email"].(string)] = p.(map[string]any)
	}
	return r, out
}

// member adds a new person as the Owner does, with a link, and returns who they are and their login.
func (o *team) member(email string) (id any, cookie string) {
	o.t.Helper()
	r, ps := o.invites(o.owner, map[string]any{"list": email})
	if r.status != 201 {
		o.t.Fatalf("invite %s: %d %v", email, r.status, r.body)
	}
	if link := ps[email]["url"]; link != nil {
		if s := o.accept(link); s != 200 {
			o.t.Fatalf("the link for %s: %d", email, s)
		}
	}
	return o.personID(o.admin, email), o.signIn(email)
}

func (o *team) role(name string) any {
	o.t.Helper()
	return o.must(201, o.do("POST", o.at("/roles"), map[string]any{"name": name, "description": "What it is."}, "Cookie", o.owner))["id"]
}

func (a *app) tick(cookie string, role, person any, trains bool) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/work-roles/%v/trainers", role), map[string]any{"personId": person, "trains": trains}, "Cookie", cookie)
}

// trainer adds a member and ticks them for a role.
func (o *team) trainer(email string, role any) (id any, cookie string) {
	o.t.Helper()
	id, cookie = o.member(email)
	o.must(204, o.tick(o.owner, role, id, true))
	return id, cookie
}

func (a *app) askRole(cookie string, role any, revision any) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/learn/roles/%v/ask", role), map[string]any{"revision": revision, "reason": "I would like to learn it."}, "Cookie", cookie)
}

func (a *app) decide(cookie string, role, person any, decision string, revision any, reason string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/work-roles/%v/people/%v/%s", role, person, decision), map[string]any{"revision": revision, "reason": reason}, "Cookie", cookie)
}

// inRole is a person's place in a Work Role as cookie sees it, and its revision.
func (a *app) inRole(cookie string, role, person any) (string, any) {
	a.t.Helper()
	for _, p := range sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", role), nil, "Cookie", cookie))["people"]) {
		if p := p.(map[string]any); p["id"] == person {
			return p["state"].(string), p["revision"]
		}
	}
	return "", 0
}

// several changes several people of the team, or with check only asks, and returns a line for each.
func (a *app) several(cookie, path string, req map[string]any) (int, []map[string]any) {
	a.t.Helper()
	b, _ := json.Marshal(req)
	q, _ := http.NewRequest("POST", a.url+path, strings.NewReader(string(b)))
	q.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(q)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var out []map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func chosen(ids ...any) []any {
	var out []any
	for _, id := range ids {
		out = append(out, map[string]any{"id": id})
	}
	return out
}

// What one Owner has, another reaches through no page, request or stream; and an Owner reaches no setting of the server.
func TestAnOwnerRunsOnlyTheirOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	soc, net := a.organization(admin, "SOC", "ann@example.com"), a.organization(admin, "Networks", "bob@example.com")
	analyst, operator := soc.role("Analyst"), net.role("Operator")
	sam, _ := soc.member("sam@example.com")
	eve, _ := net.member("eve@example.com")

	site := a.must(200, a.do("GET", "/api/org", nil, "Cookie", soc.owner))
	if s := fmt.Sprint(site); strings.Contains(s, "Networks") || strings.Contains(s, "Operator") || !strings.Contains(s, "Analyst") {
		t.Fatalf("what Ann's Org shows: %s", s)
	}
	people := a.must(200, a.do("GET", soc.at("/people/page"), nil, "Cookie", soc.owner))
	if s := fmt.Sprint(people); !strings.Contains(s, "sam@example.com") || strings.Contains(s, "eve@example.com") || strings.Contains(s, "bob@example.com") {
		t.Fatalf("the people Ann sees: %s", s)
	}

	// Each request that names Bob's Organization, his Work Role or his people, as Ann. Then the same as an Owner of nothing
	// that is there, so that both answers read the same.
	role, person := fmt.Sprint(operator), fmt.Sprint(eve)
	for _, x := range []struct {
		method, path string
		body         any
	}{
		{"GET", net.at(""), nil},
		{"GET", net.at("/people/page"), nil},
		{"POST", net.at("/people"), map[string]any{"do": "remove", "people": chosen(eve)}},
		{"POST", net.at("/people"), map[string]any{"do": "own", "people": chosen(sam)}},
		{"POST", net.at("/people"), map[string]any{"do": "assign", "targetId": operator, "people": chosen(eve)}},
		{"POST", soc.at("/people"), map[string]any{"do": "assign", "targetId": operator, "people": chosen(sam)}},
		{"POST", net.at("/invites"), map[string]any{"list": "x@example.com"}},
		{"POST", net.at("/roles"), map[string]any{"name": "Mine"}},
		{"GET", "/api/work-roles/" + role, nil},
		{"GET", "/api/work-roles/" + role + "/choices", nil},
		{"GET", "/api/work-roles/" + role + "/people/" + person, nil},
		{"POST", "/api/work-roles/" + role, map[string]any{"name": "Taken over", "revision": 1}},
		{"POST", "/api/work-roles/" + role + "/trainers", map[string]any{"personId": sam, "trains": true}},
		{"POST", "/api/work-roles/" + role + "/people/" + person + "/approve", map[string]any{"revision": 1}},
	} {
		r := a.do(x.method, x.path, x.body, "Cookie", soc.owner)
		if r.status != 404 || strings.Contains(fmt.Sprint(r.body), "Networks") {
			t.Errorf("%s %s %v: %d %v", x.method, x.path, x.body, r.status, r.body)
		}
	}
	// Somebody else's person is not told apart from nobody.
	if code, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": chosen(eve)}); code != 200 || got[0]["failed"] != true || got[0]["done"] == true {
		t.Errorf("assign another's person: %d %v", code, got)
	}
	for _, path := range []string{"/api/settings", "/api/people", "/api/organizations", "/api/audit", "/api/classes", "/api/teach"} {
		if r := a.do("GET", path, nil, "Cookie", soc.owner); r.status != 403 {
			t.Errorf("an Owner reads %s: %d", path, r.status)
		}
	}

	// A stream follows only their own.
	theirs := a.events("/api/events?on="+net.at("/people/page"), soc.owner)
	if m := <-theirs; !strings.Contains(m, `"tag":"404"`) {
		t.Fatalf("Ann follows Bob's people: %s", m)
	}
	net.member("fay@example.com")
	quiet(t, theirs, 4*time.Second)

	// The last Owner stays, unless an Admin says so.
	ann := a.personID(admin, "ann@example.com")
	for _, do := range []string{"disown", "remove"} {
		if code, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": do, "people": chosen(ann)}); code != 200 || got[0]["failed"] != true || !strings.Contains(fmt.Sprint(got[0]["why"]), "last Owner") {
			t.Errorf("%s the last Owner: %d %v", do, code, got)
		}
	}
	if code, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "own", "people": chosen(sam)}); code != 200 || got[0]["done"] != true {
		t.Fatalf("name a second Owner: %d %v", code, got)
	}
	a.disable(admin, sam) // who cannot sign in is no Owner to leave it to
	if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "disown", "people": chosen(ann)}); got[0]["failed"] != true {
		t.Errorf("leave it to a disabled Owner: %v", got)
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", soc.id), map[string]any{"personId": ann, "owner": false}, "Cookie", admin))
	if r := a.do("GET", "/api/org", nil, "Cookie", soc.owner); r.status != 403 {
		t.Errorf("Org after the Admin took it away: %d", r.status)
	}
}

// A trainer is a tick on a person for one Work Role. It opens that role in Org and nothing else, and ends with the tick.
func TestATrainerGetsOneWorkRoleAndNothingElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst, handler := soc.role("Analyst"), soc.role("Handler")
	tom, trainer := soc.trainer("tom@example.com", analyst)
	sam, learner := soc.member("sam@example.com")
	class := a.must(201, a.newClass(admin, "Night shift"))["id"]
	a.must(204, a.do("POST", fmt.Sprintf("/api/classes/%v", class), map[string]any{"name": "Night shift", "organizationId": soc.id}, "Cookie", admin))
	a.joinClass(admin, sam, class)
	if got := a.whoami("Cookie", trainer); got != `[learner trainer] as "": [learn arena teach org]` {
		t.Errorf("a trainer is %s", got)
	}
	if s := fmt.Sprint(a.must(200, a.do("GET", "/api/org", nil, "Cookie", trainer))); !strings.Contains(s, "Analyst") || strings.Contains(s, "Handler") || strings.Contains(s, "ann@example.com") || strings.Contains(s, "sam@example.com") {
		t.Errorf("what a trainer's Org shows: %s", s)
	}
	for _, x := range []struct {
		method, path string
		body         any
		want         int
	}{
		{"GET", fmt.Sprintf("/api/work-roles/%v", analyst), nil, 200},
		{"GET", fmt.Sprintf("/api/work-roles/%v", handler), nil, 404},
		{"POST", fmt.Sprintf("/api/work-roles/%v/trainers", handler), map[string]any{"personId": sam, "trains": true}, 404},
		{"POST", fmt.Sprintf("/api/work-roles/%v", analyst), map[string]any{"name": "Mine", "revision": 1}, 403},
		{"GET", soc.at(""), nil, 403}, {"GET", soc.at("/people/page"), nil, 403},
		{"POST", soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": chosen(sam)}, 403},
		{"POST", soc.at("/invites"), map[string]any{"list": "x@example.com"}, 403},
		{"GET", "/api/classes", nil, 403}, {"GET", fmt.Sprintf("/api/classes/%v/progress", class), nil, 403},
		{"GET", "/api/people", nil, 403}, {"GET", "/api/reviews", nil, 403},
		// Of Teach they have the Simulations they may run, which here are none, and nothing else.
		{"GET", "/api/teach/simulations", nil, 200}, {"GET", "/api/teach/choices", nil, 403}, {"GET", "/api/teaching/active", nil, 403}, {"GET", "/api/teach", nil, 403},
	} {
		if r := a.do(x.method, x.path, x.body, "Cookie", trainer); r.status != x.want {
			t.Errorf("a trainer: %s %s: %d %v, want %d", x.method, x.path, r.status, r.body, x.want)
		}
	}
	// Whom they may choose from are names alone.
	_, list := a.list(trainer, fmt.Sprintf("/api/work-roles/%v/choices", analyst))
	if s := fmt.Sprint(list); !strings.Contains(s, "sam@example.com") || strings.Contains(s, "Night shift") {
		t.Errorf("whom a trainer chooses from: %s", s)
	}

	// A trainer adds one, and only an Owner or an Admin takes one away.
	a.must(204, a.tick(trainer, analyst, sam, true))
	if r := a.tick(trainer, analyst, sam, false); r.status != 403 {
		t.Errorf("a trainer unticks another: %d %v", r.status, r.body)
	}
	if r := a.tick(trainer, analyst, tom, false); r.status != 403 {
		t.Errorf("a trainer unticks themself: %d %v", r.status, r.body)
	}
	a.must(204, a.tick(soc.owner, analyst, sam, false))
	a.must(204, a.tick(admin, handler, sam, true))
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", analyst), nil, "Cookie", learner); r.status != 404 {
		t.Errorf("a role somebody trains no more: %d", r.status)
	}

	// Archived, it is no trainer's; its record stays and its Owner still reads it.
	a.must(204, a.do("POST", fmt.Sprintf("/api/work-roles/%v", analyst), map[string]any{"name": "Analyst", "revision": 1, "archived": true}, "Cookie", soc.owner))
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", analyst), nil, "Cookie", soc.owner); r.status != 200 || r.body["archived"] != true || len(sliceOf(r.body["trainers"])) != 1 {
		t.Errorf("an archived role as its Owner: %d %v", r.status, r.body)
	}
	if got := a.whoami("Cookie", trainer); got != `[learner] as "": [learn arena org]` { // which they still look at, as they belong to it
		t.Errorf("the trainer of an archived role is %s", got)
	}
	// An old page changes nothing.
	if r := a.do("POST", fmt.Sprintf("/api/work-roles/%v", analyst), map[string]any{"name": "Older", "revision": 1}, "Cookie", soc.owner); r.status != 409 {
		t.Errorf("an edit on an old page: %d %v", r.status, r.body)
	}
}

// Nobody answers for themself, whatever else they are.
func TestNobodyApprovesOrMarksThemself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst := soc.role("Analyst")
	tom, trainer := soc.trainer("tom@example.com", analyst)
	ann, boss := a.personID(admin, "ann@example.com"), a.personID(admin, adminEmail)
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", soc.id), map[string]any{"personId": boss, "owner": true}, "Cookie", admin))
	for who, x := range map[string]struct {
		cookie string
		id     any
	}{"an Owner": {soc.owner, ann}, "a trainer": {trainer, tom}, "an Admin": {admin, boss}} {
		if who != "a trainer" {
			if r := a.tick(x.cookie, analyst, x.id, true); r.status != 403 || !strings.Contains(fmt.Sprint(r.body), "themself") {
				t.Errorf("%s marks themself: %d %v", who, r.status, r.body)
			}
			if _, got := a.several(x.cookie, soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": chosen(x.id)}); got[0]["failed"] != true {
				t.Errorf("%s assigns themself: %v", who, got)
			}
		}
		a.must(204, a.askRole(x.cookie, analyst, 0))
		if n := sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", x.cookie))["waiting"]); slices.ContainsFunc(n, func(w any) bool { return w.(map[string]any)["person"].(map[string]any)["id"] == x.id }) {
			t.Errorf("%s waits for themself", who)
		}
		for _, d := range []string{"approve", "decline"} {
			if r := a.decide(x.cookie, analyst, x.id, d, 1, "Because."); r.status != 403 {
				t.Errorf("%s: %s of themself: %d %v", who, d, r.status, r.body)
			}
		}
		if s, _ := a.inRole(soc.owner, analyst, x.id); s != "requested" {
			t.Errorf("%s is %q after their own answer", who, s)
		}
	}
	// Another answers.
	a.must(204, a.decide(trainer, analyst, ann, "approve", 1, ""))
	a.must(204, a.decide(soc.owner, analyst, tom, "approve", 1, ""))
}

// A right that is taken away ends what it had open: the next action is refused, and the page hears of it.
func TestARightInAnOrganizationEndsAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst, handler := soc.role("Analyst"), soc.role("Handler")
	tom, trainer := soc.trainer("tom@example.com", analyst)
	a.must(204, a.tick(soc.owner, handler, tom, true)) // still a trainer, of another role
	sam, learner := soc.member("sam@example.com")
	a.must(204, a.askRole(learner, analyst, 0))

	at := fmt.Sprintf("/api/work-roles/%v", analyst)
	page := a.events("/api/events?on="+at, trainer)
	if m := <-page; strings.Contains(m, `"tag":"404"`) {
		t.Fatalf("a trainer's page: %s", m)
	}
	a.must(204, a.tick(soc.owner, analyst, tom, false))
	if m, ok := <-page; ok && !strings.Contains(m, `"tag":"404"`) {
		t.Fatalf("the page of a former trainer goes on: %s", m)
	}
	if r := a.decide(trainer, analyst, sam, "approve", 1, ""); r.status != 404 {
		t.Fatalf("a former trainer approves: %d %v", r.status, r.body)
	}

	// An Owner no more, with Org open. Another Owner did it.
	bob, _ := soc.member("bob@example.com")
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "own", "people": chosen(bob)})
	mine := a.events("/api/events?on="+soc.at("/people/page"), soc.owner)
	<-mine
	if _, got := a.several(a.signIn("bob@example.com"), soc.at("/people"), map[string]any{"do": "disown", "people": chosen(a.personID(admin, "ann@example.com"))}); got[0]["done"] != true {
		t.Fatalf("one Owner takes it from another: %v", got)
	}
	if m, ok := <-mine; ok && !strings.Contains(m, `"tag":"40`) {
		t.Fatalf("the page of a former Owner goes on: %s", m)
	}
	if r := a.do("POST", soc.at("/roles"), map[string]any{"name": "Late"}, "Cookie", soc.owner); r.status != 403 {
		t.Fatalf("a former Owner makes a role: %d %v", r.status, r.body)
	}

	// Retired, the Organization is nobody's, and comes back as it was.
	retire := func(on bool) {
		a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v", soc.id), map[string]any{"name": "SOC", "retired": on}, "Cookie", admin))
	}
	retire(true)
	if r := a.do("GET", "/api/org", nil, "Cookie", trainer); r.status != 403 {
		t.Fatalf("Org of a retired Organization: %d", r.status)
	}
	if got := a.whoami("Cookie", admin); got != everything {
		t.Errorf("an Admin with no Organization in use: %s", got)
	}
	retire(false)
	if s, _ := a.inRole(trainer, handler, sam); s != "" {
		t.Fatal(s)
	}
	if s, _ := a.inRole(admin, analyst, sam); s != "requested" {
		t.Fatalf("the request after it came back: %q", s)
	}
}

// Teams nest in an Organization to any depth. Whoever is in one belongs to all it is in, whoever runs one runs all in it and
// nothing beside or above it, and a Work Role is open to who belongs where it is.
func TestTeamsNestInAnOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	harbor := a.organization(admin, "Harbor", "ann@example.com")
	made := func(cookie string, in any, name string) *team {
		t.Helper()
		id := a.must(201, a.do("POST", fmt.Sprintf("/api/org/%v/teams", in), map[string]any{"name": name}, "Cookie", cookie))["id"]
		return &team{a, admin, cookie, id}
	}
	cyber, finance := made(harbor.owner, harbor.id, "Cybersecurity"), made(harbor.owner, harbor.id, "Finance")
	night := made(harbor.owner, cyber.id, "Night shift")
	if r := a.do("POST", harbor.at("/teams"), map[string]any{"name": "finance"}, "Cookie", harbor.owner); r.status != 409 {
		t.Errorf("two teams of one name in one place: %d %v", r.status, r.body)
	}
	made(admin, a.organization(admin, "Other", "olga@example.com").id, "Finance") // elsewhere the name is free

	// Invited to the innermost, Nora belongs to what it is in, and to nothing beside it.
	nora, noras := night.member("nora@example.com")
	people := func(o *team, cookie string) string {
		var out []string
		for _, p := range sliceOf(a.must(200, a.do("GET", o.at("/people/page"), nil, "Cookie", cookie))["items"]) {
			p := p.(map[string]any)
			var teams []string
			for _, x := range sliceOf(p["teams"]) {
				teams = append(teams, x.(map[string]any)["name"].(string))
			}
			out = append(out, fmt.Sprint(strings.TrimSuffix(p["email"].(string), "@example.com"), teams))
		}
		return strings.Join(out, " ")
	}
	for name, x := range map[string]struct {
		o    *team
		want string
	}{"Harbor": {harbor, "ann[] nora[Cybersecurity Night shift]"}, "Cybersecurity": {cyber, "nora[Night shift]"}, "Night shift": {night, "nora[]"}, "Finance": {finance, ""}} {
		if got := people(x.o, harbor.owner); got != x.want {
			t.Errorf("the people of %s: %q, want %q", name, got, x.want)
		}
	}

	// Carl is named an Owner of Cybersecurity alone: he runs the night shift, and neither Finance nor Harbor.
	carl, carls := harbor.member("carl@example.com")
	if _, got := a.several(harbor.owner, cyber.at("/people"), map[string]any{"do": "own", "people": chosen(carl)}); got[0]["failed"] != true {
		t.Errorf("an Owner of a team they are not in: %v", got)
	}
	if _, got := a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "join", "targetId": cyber.id, "people": chosen(carl, nora)}); got[0]["done"] != true || got[1]["done"] == true || got[1]["why"] != "Already in it." {
		t.Fatalf("put in a team: %v", got)
	}
	a.several(harbor.owner, cyber.at("/people"), map[string]any{"do": "own", "people": chosen(carl)})
	if s := fmt.Sprint(a.must(200, a.do("GET", "/api/org", nil, "Cookie", carls))); !strings.Contains(s, "Night shift") || strings.Contains(s, "Finance") {
		t.Errorf("Carl's Org: %s", s)
	}
	for _, x := range []struct {
		o    *team
		want int
	}{{night, 200}, {cyber, 200}, {harbor, 404}, {finance, 404}} {
		if r := a.do("GET", x.o.at("/people/page"), nil, "Cookie", carls); r.status != x.want {
			t.Errorf("Carl reads %s: %d, want %d", x.o.at(""), r.status, x.want)
		}
	}
	for _, x := range []struct {
		path string
		body map[string]any
		want int
	}{{night.at(""), map[string]any{"name": "Night watch"}, 204}, {cyber.at(""), map[string]any{"name": "Mine"}, 404}, {harbor.at("/teams"), map[string]any{"name": "IT"}, 404}, {cyber.at("/teams"), map[string]any{"name": "Day shift"}, 201}} {
		if r := a.do("POST", x.path, x.body, "Cookie", carls); r.status != x.want {
			t.Errorf("Carl: %s %v: %d %v, want %d", x.path, x.body, r.status, r.body, x.want)
		}
	}
	if r := a.do("POST", harbor.at(""), map[string]any{"name": "Mine"}, "Cookie", harbor.owner); r.status != 404 {
		t.Errorf("an Owner renames their Organization, which is an Admin's: %d", r.status)
	}
	// A team can be without an Owner of its own, as whoever is above runs it.
	if _, got := a.several(carls, cyber.at("/people"), map[string]any{"do": "disown", "people": chosen(carl)}); got[0]["done"] != true {
		t.Errorf("the only Owner of a team steps down: %v", got)
	}

	// Roles: the Organization's is open to everybody in it, a team's to who is in that team.
	greeter, watch, books := harbor.role("Greeter"), night.role("Watch"), finance.role("Bookkeeper")
	asks := func(cookie string) string {
		var out []string
		for _, w := range sliceOf(a.must(200, a.do("GET", "/api/learn/roles", nil, "Cookie", cookie))["roles"]) {
			out = append(out, fmt.Sprint(w.(map[string]any)["name"], " in ", w.(map[string]any)["organization"]))
		}
		return strings.Join(out, "; ")
	}
	if got := asks(noras); got != "Greeter in Harbor; Watch in Harbor, Cybersecurity, Night watch" {
		t.Errorf("what Nora can ask for: %s", got)
	}
	if got := asks(carls); got != "Greeter in Harbor" {
		t.Errorf("what Carl can ask for: %s", got)
	}
	if _, got := a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "assign", "targetId": books, "people": chosen(nora)}); got[0]["failed"] != true || !strings.Contains(fmt.Sprint(got[0]["why"]), "Finance") {
		t.Errorf("a role of a team they are not in: %v", got)
	}
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "assign", "targetId": watch, "people": chosen(nora)})
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "assign", "targetId": greeter, "people": chosen(nora)})

	// Whoever runs a team reads there what its people have further up, and neither opens nor changes it.
	above := func(o *team, cookie string) string {
		var out []string
		for _, p := range sliceOf(a.must(200, a.do("GET", o.at("/people/page"), nil, "Cookie", cookie))["items"]) {
			for _, w := range sliceOf(p.(map[string]any)["roles"]) {
				w := w.(map[string]any)
				out = append(out, fmt.Sprint(p.(map[string]any)["email"], " ", w["name"], " ", w["state"], " ", w["from"]))
			}
		}
		return strings.Join(out, "; ")
	}
	a.several(harbor.owner, cyber.at("/people"), map[string]any{"do": "own", "people": chosen(carl)})
	if got := above(night, carls); got != "nora@example.com Greeter active Harbor; nora@example.com Watch active " {
		t.Errorf("the roles of Nora as Carl reads them: %s", got)
	}
	if got := above(harbor, harbor.owner); got != "nora@example.com Greeter active ; nora@example.com Watch active " {
		t.Errorf("the roles of Nora as Ann reads them: %s", got)
	}
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", greeter), nil, "Cookie", carls); r.status != 404 {
		t.Errorf("Carl opens a role of Harbor: %d", r.status)
	}
	if r := a.decide(carls, greeter, nora, "end", 1, "Not mine."); r.status != 404 {
		t.Errorf("Carl ends a role of Harbor: %d", r.status)
	}

	// Out of Cybersecurity is out of the night shift in it, and still in Harbor.
	if _, got := a.several(harbor.owner, cyber.at("/people"), map[string]any{"do": "remove", "people": chosen(nora)}); got[0]["done"] != true || got[0]["why"] != "Also ends Watch. The record stays." {
		t.Fatalf("leave a team: %v", got)
	}
	if got := people(harbor, harbor.owner); got != "ann[] carl[Cybersecurity] nora[]" {
		t.Errorf("Harbor after: %s", got)
	}
	if s, _ := a.inRole(harbor.owner, greeter, nora); s != "active" {
		t.Errorf("her role in Harbor is %q", s)
	}

	// Moved to another team in one step: out of all they were in below what both teams are in.
	move := func(cookie string, from, to *team) (string, map[string]any) {
		_, got := a.several(cookie, from.at("/people"), map[string]any{"do": "move", "targetId": to.id, "people": chosen(nora)})
		if len(got) == 0 {
			got = []map[string]any{nil}
		}
		return people(harbor, harbor.owner), got[0]
	}
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "join", "targetId": night.id, "people": chosen(nora)})
	if _, got := a.several(carls, cyber.at("/people"), map[string]any{"do": "move", "targetId": finance.id, "people": chosen(nora)}); len(got) > 0 && got[0]["done"] == true {
		t.Errorf("Carl moves somebody to Finance, which he does not run: %v", got)
	}
	if got, line := move(harbor.owner, night, finance); got != "ann[] carl[Cybersecurity] nora[Finance]" || line["now"] != "In Night watch" || line["then"] != "In Finance, not in Cybersecurity" {
		t.Errorf("moved to Finance: %s %v", got, line)
	}
	if s, _ := a.inRole(harbor.owner, greeter, nora); s != "active" {
		t.Errorf("her role in Harbor after the move is %q", s)
	}
	a.several(harbor.owner, finance.at("/people"), map[string]any{"do": "own", "people": chosen(nora)})
	if got, line := move(noras, finance, night); got != "ann[] carl[Cybersecurity] nora[Finance]" || line["done"] == true {
		t.Errorf("Nora, who runs Finance alone, moves herself: %s %v", got, line)
	}
	move(harbor.owner, finance, cyber)
	if r := a.do("GET", finance.at("/people/page"), nil, "Cookie", noras); r.status == 200 {
		t.Error("whoever was moved away still runs the team they left")
	}

	// Retired with what is in it, and back, but for the team that was retired before.
	retire := func(o *team, name string, on bool) {
		t.Helper()
		a.must(204, a.do("POST", o.at(""), map[string]any{"name": name, "retired": on}, "Cookie", harbor.owner))
	}
	uses := func() string {
		var out []string
		for _, o := range sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", harbor.owner))["organizations"]) {
			out = append(out, o.(map[string]any)["name"].(string))
		}
		return strings.Join(out, ", ")
	}
	if got := uses(); got != "Harbor, Cybersecurity, Day shift, Night watch, Finance" {
		t.Errorf("the teams: %s", got)
	}
	retire(night, "Night watch", true)
	retire(cyber, "Cybersecurity", true)
	if got := uses(); got != "Harbor, Finance" {
		t.Errorf("retired: %s", got)
	}
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", watch), nil, "Cookie", harbor.owner); r.status != 404 {
		t.Errorf("a role of a retired team: %d", r.status)
	}
	retire(cyber, "Cybersecurity", false)
	if got := uses(); got != "Harbor, Cybersecurity, Day shift, Finance" {
		t.Errorf("back: %s", got)
	}
}

// An Organization names its proficiency levels, and its teams use them. A Work Role has some of them, each with its own
// trainers and people, or none. A level that a role has keeps it through a new name or place, and cannot go.
func TestAWorkRoleHasTheLevelsOfItsOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc, net := a.organization(admin, "SOC", "ann@example.com"), a.organization(admin, "Networks", "bob@example.com")
	red := &team{a, admin, soc.owner, a.must(201, a.do("POST", soc.at("/teams"), map[string]any{"name": "Red team"}, "Cookie", soc.owner))["id"]}
	// The levels and roles of an Organization, as its Owner reads them.
	see := func(o *team) (levels []any, names, roles string) {
		t.Helper()
		var l, w []string
		for _, x := range sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", o.owner))["organizations"]) {
			x := x.(map[string]any)
			if x["id"] != o.id {
				continue
			}
			levels = sliceOf(x["levels"])
			for _, y := range levels {
				l = append(l, y.(map[string]any)["name"].(string))
			}
			for _, y := range sliceOf(x["roles"]) {
				w = append(w, fmt.Sprint(y.(map[string]any)["name"], "/", y.(map[string]any)["level"]))
			}
		}
		return levels, strings.Join(l, " "), strings.Join(w, " ")
	}
	level := func(x any, name string) map[string]any {
		return map[string]any{"id": x.(map[string]any)["id"], "name": name}
	}
	set := func(o *team, cookie string, levels ...any) resp {
		return a.do("POST", o.at("/levels"), map[string]any{"levels": levels}, "Cookie", cookie)
	}
	was, names, _ := see(soc)
	if names != "Basic Senior Master" {
		t.Fatalf("a new Organization has %q", names)
	}
	make := func(o *team, name string, levels ...any) resp {
		ids := []any{}
		for _, l := range levels {
			ids = append(ids, l.(map[string]any)["id"])
		}
		return a.do("POST", o.at("/roles"), map[string]any{"name": name, "levelIds": ids}, "Cookie", o.owner)
	}
	basic := a.must(201, make(red, "Penetration tester", was[0], was[2]))["id"]
	a.must(201, make(red, "Driver"))
	for what, r := range map[string]resp{"the same level twice": make(red, "Penetration tester", was[0]), "without a level twice": make(red, "driver"), "another's level": make(net, "Operator", was[0])} {
		if r.status != 409 {
			t.Errorf("%s: %d %v", what, r.status, r.body)
		}
	}

	// Renamed, turned round and one added: the roles keep their level. The one without a role can go, the others not.
	a.must(204, set(soc, soc.owner, level(was[2], "Basic"), level(was[0], "Apprentice"), map[string]any{"name": "Journeyman"}))
	if _, names, _ := see(red); names != "Basic Apprentice Journeyman" {
		t.Errorf("the levels a team has: %q", names)
	}
	if _, _, roles := see(red); roles != "Driver/ Penetration tester/Basic Penetration tester/Apprentice" {
		t.Errorf("the roles: %q", roles)
	}
	now, _, _ := see(soc)
	for what, x := range map[string]struct {
		r    resp
		want int
	}{
		"one that a role has is left out": {set(soc, soc.owner, now[0], now[2]), 409},
		"two of one name":                 {set(soc, soc.owner, now[0], level(now[1], "basic")), 400},
		"none":                            {set(soc, soc.owner), 409},
		"for a team":                      {set(red, soc.owner, now[0], now[1]), 400},
		"for another's":                   {set(soc, net.owner, now[0], now[1]), 404},
		"another's level in one's own":    {set(net, net.owner, now[0]), 409},
	} {
		if x.r.status != x.want {
			t.Errorf("%s: %d %v, want %d", what, x.r.status, x.r.body, x.want)
		}
	}
	if _, names, _ := see(soc); names != "Basic Apprentice Journeyman" {
		t.Errorf("after what was refused: %q", names)
	}

	// Each level has its own trainers and people. A new name is that of the whole role.
	soc.member("tom@example.com")
	red.invites(soc.owner, map[string]any{"list": "tom@example.com"})
	tom, toms := a.personID(admin, "tom@example.com"), a.signIn("tom@example.com")
	a.must(204, a.tick(soc.owner, basic, tom, true))
	page := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", basic), nil, "Cookie", soc.owner))
	if len(sliceOf(page["levels"])) != 2 || page["level"] != "Apprentice" {
		t.Errorf("the role: %v", page)
	}
	if s := sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", basic), nil, "Cookie", toms))["levels"]); len(s) != 1 {
		t.Errorf("the levels a trainer of one opens: %v", s)
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/work-roles/%v", basic), map[string]any{"name": "Pentester", "revision": page["revision"]}, "Cookie", soc.owner))
	if _, _, roles := see(red); roles != "Driver/ Pentester/Basic Pentester/Apprentice" {
		t.Errorf("the roles after a new name: %q", roles)
	}
}

// Owner and Trainer are roles to work in like the others: they take rights away and give none.
// A Work Role is listed under a category of the Organization's own words, which all its levels share. A change that names none
// keeps it, and only whoever runs the Organization sets it.
func TestAWorkRoleHasACategory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	soc := a.organization(a.adminCookie(), "SOC", "olive@example.com")
	site := func() map[string]any {
		return sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", soc.owner))["organizations"])[0].(map[string]any)
	}
	var levels []any
	for _, l := range sliceOf(site()["levels"])[:2] {
		levels = append(levels, l.(map[string]any)["id"])
	}
	categories := func() string {
		var out []string
		for _, r := range sliceOf(site()["roles"]) {
			out = append(out, r.(map[string]any)["category"].(string))
		}
		return strings.Join(out, "|")
	}
	id := a.must(201, a.do("POST", soc.at("/roles"), map[string]any{"name": "Hunter", "category": "  Red   Team ", "levelIds": levels}, "Cookie", soc.owner))["id"]
	path := fmt.Sprintf("/api/work-roles/%v", id)
	if got := categories(); got != "Red Team|Red Team" {
		t.Fatalf("made under %q", got)
	}
	change := func(cookie string, more map[string]any) resp {
		body := map[string]any{"name": "Hunter", "description": "Finds them.", "archived": false, "revision": a.must(200, a.do("GET", path, nil, "Cookie", soc.owner))["revision"]}
		maps.Copy(body, more)
		return a.do("POST", path, body, "Cookie", cookie)
	}
	a.must(204, change(soc.owner, nil))
	if got := categories(); got != "Red Team|Red Team" {
		t.Errorf("a change that names no category made it %q", got)
	}
	for _, r := range sliceOf(site()["roles"]) {
		if d := r.(map[string]any)["description"]; d != "Finds them." {
			t.Errorf("a level still says %q", d)
		}
	}
	a.must(204, change(soc.owner, map[string]any{"category": "Offense"}))
	if got := categories(); got != "Offense|Offense" {
		t.Errorf("changed to %q", got)
	}
	_, trainer := soc.trainer("theo@example.com", id)
	if r := change(trainer, map[string]any{"category": "Mine"}); r.status != 403 {
		t.Errorf("a trainer changes it: %d", r.status)
	}
	if r := change(soc.owner, map[string]any{"category": strings.Repeat("x", 81)}); r.status != 400 {
		t.Errorf("too long: %d", r.status)
	}
	a.must(204, change(soc.owner, map[string]any{"category": ""}))
	if got := categories(); got != "|" {
		t.Errorf("taken away: %q", got)
	}
}

// Everybody in an Organization looks at all of it, and changes nothing. What only those who run it read is not in it, and
// nobody else learns that it is there.
func TestEverybodyInAnOrganizationSeesWhoIsWhere(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	harbor := a.organization(admin, "Harbor", "ann@example.com")
	other := a.organization(admin, "Other", "olga@example.com")
	team := func(in *team, name string) *team {
		id := a.must(201, a.do("POST", in.at("/teams"), map[string]any{"name": name}, "Cookie", harbor.owner))["id"]
		x := *in
		x.id = id
		return &x
	}
	night, day := team(harbor, "Night"), team(harbor, "Day")
	nora, noras := night.member("nora@example.com")
	dan, dans := day.member("dan@example.com")
	harbor.member("amy@example.com")
	day.invites(harbor.owner, map[string]any{"list": "ivy@example.com"})
	var levels []any
	for _, l := range sliceOf(sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", harbor.owner))["organizations"])[0].(map[string]any)["levels"]) {
		levels = append(levels, l.(map[string]any)["id"])
	}
	host := a.must(201, a.do("POST", harbor.at("/roles"), map[string]any{"name": "Host Analyst", "levelIds": levels}, "Cookie", harbor.owner))["id"].(float64)
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "assign", "targetId": host + 1, "people": chosen(nora)})
	// A certification stands beside the Work Role, and has no levels.
	lead := map[string]any{"name": "Team Lead", "kind": "certification", "levelIds": levels}
	if r := a.do("POST", harbor.at("/roles"), lead, "Cookie", harbor.owner); r.status != 400 {
		t.Errorf("a certification with levels: %d %v", r.status, r.body)
	}
	delete(lead, "levelIds")
	cert := a.must(201, a.do("POST", harbor.at("/roles"), lead, "Cookie", harbor.owner))["id"]
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "assign", "targetId": cert, "people": chosen(nora)})
	if r := a.do("POST", harbor.at("/roles"), map[string]any{"name": "Odd", "kind": "badge"}, "Cookie", harbor.owner); r.status != 400 {
		t.Errorf("a kind there is not: %d", r.status)
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/learn/roles/%v/ask", host), map[string]any{"reason": "secret wish", "revision": 0}, "Cookie", dans))

	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "join", "targetId": night.id, "people": chosen(dan)})
	see := func(cookie string) string {
		r := a.do("GET", "/api/org/chart", nil, "Cookie", cookie)
		out := []string{fmt.Sprint(r.status)}
		for _, x := range sliceOf(r.body["teams"]) {
			x := x.(map[string]any)
			var who []string
			for _, p := range sliceOf(x["right"]) {
				p := p.(map[string]any)
				s := strings.TrimSuffix(p["email"].(string), "@example.com")
				if p["owner"] == true {
					s += "*"
				}
				if p["invited"] == true {
					s += "?"
				}
				for _, w := range sliceOf(p["roles"]) {
					w := w.(map[string]any)
					s += fmt.Sprintf(" %v/%v/%v/%v", w["kind"], w["name"], w["level"], w["rank"])
				}
				who = append(who, s)
			}
			for _, w := range sliceOf(x["roles"]) {
				if w := w.(map[string]any); w["asking"] != 0.0 || w["trainers"] != 0.0 {
					t.Errorf("the chart says who asks or trains: %v", w)
				}
			}
			out = append(out, fmt.Sprintf("%v%v", x["name"], who))
		}
		if strings.Contains(fmt.Sprint(r.body), "secret wish") {
			t.Error("the chart holds a request")
		}
		return strings.Join(out, " ")
	}
	if got, want := see(noras), "200 Harbor[ann* amy] Day[dan ivy] Night[dan nora role/Host Analyst/Senior/2 certification/Team Lead//0]"; got != want {
		t.Errorf("somebody in it sees %q, want %q", got, want)
	}
	if got, want := see(harbor.owner), "200 Harbor[ann* amy] Day[dan ivy?] Night[dan nora role/Host Analyst/Senior/2 certification/Team Lead//0]"; got != want {
		t.Errorf("its Owner sees %q, want %q", got, want)
	}
	if got := see(other.owner); got != "200 Other[olga*]" {
		t.Errorf("an Owner of another sees %q", got)
	}
	if got := see(admin); !strings.Contains(got, "Harbor[ann* amy]") || !strings.Contains(got, "Other[olga*]") {
		t.Errorf("an Admin sees %q", got)
	}
	if m := a.do("GET", "/api/me", nil, "Cookie", noras); fmt.Sprint(m.body["sites"]) != "[learn arena org]" {
		t.Errorf("their sites: %v", m.body["sites"])
	}
	// To look is all: every other route of Org is as shut as before.
	for _, x := range []struct {
		method, path string
		body         any
	}{{"GET", "/api/org", nil}, {"GET", harbor.at(""), nil}, {"GET", night.at("/people/page"), nil}, {"GET", fmt.Sprintf("/api/work-roles/%v", host), nil},
		{"POST", night.at("/teams"), map[string]any{"name": "Mine"}}, {"POST", harbor.at("/invites"), map[string]any{"list": "x@example.com"}},
		{"POST", harbor.at("/people"), map[string]any{"do": "remove", "people": chosen(dan)}}, {"POST", harbor.at("/roles"), map[string]any{"name": "Mine"}}} {
		if r := a.do(x.method, x.path, x.body, "Cookie", noras); r.status != 403 {
			t.Errorf("%s %s by somebody who only belongs: %d", x.method, x.path, r.status)
		}
	}
	// Out of it, they see it no more, also where the page is open.
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "remove", "people": chosen(nora)})
	if got := see(noras); got != "403" {
		t.Errorf("taken out, they see %q", got)
	}
}

func TestViewAsOwnerAndTrainerOnlyTakesRightsAway(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc, net := a.organization(admin, "SOC", "ann@example.com"), a.organization(admin, "Networks", "bob@example.com")
	analyst, operator := soc.role("Analyst"), net.role("Operator")
	net.invites(net.owner, map[string]any{"list": "ann@example.com"})
	ann := a.personID(admin, "ann@example.com")
	a.must(204, a.tick(net.owner, operator, ann, true)) // Owner of one, trainer in the other
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", ann), map[string]any{"isInstructor": true}, "Cookie", admin))
	see := func(cookie string) string {
		r := a.do("GET", "/api/org", nil, "Cookie", cookie)
		var out []string
		for _, o := range sliceOf(r.body["organizations"]) {
			for _, w := range sliceOf(o.(map[string]any)["roles"]) {
				out = append(out, fmt.Sprintf("%v/%v", w.(map[string]any)["name"], o.(map[string]any)["owner"]))
			}
		}
		return fmt.Sprint(r.status, slices.Sorted(slices.Values(out)))
	}
	for _, x := range []struct{ cookie, role, sites, org string }{
		{soc.owner, "", "[learn arena teach org]", "200 [Analyst/true Operator/false]"},
		{soc.owner, "owner", "[learn arena org]", "200 [Analyst/true]"},
		{soc.owner, "trainer", "[learn arena teach org]", "200 [Operator/false]"},
		{soc.owner, "instructor", "[learn arena teach org]", "403 []"},
		{soc.owner, "learner", "[learn arena org]", "403 []"},
		{admin, "", "[learn arena teach org forge admin]", "200 [Analyst/true Operator/true]"},
		{admin, "owner", "[learn arena org]", "200 [Analyst/true Operator/true]"},
		{admin, "trainer", "[learn arena teach org]", "200 [Analyst/false Operator/false]"},
		{admin, "author", "[learn arena forge]", "403 []"},
	} {
		m := a.viewAs(x.cookie, x.role)
		if got := fmt.Sprint(m["sites"]); got != x.sites || see(x.cookie) != x.org {
			t.Errorf("as %q: %s and %s, want %s and %s", x.role, got, see(x.cookie), x.sites, x.org)
		}
	}
	a.viewAs(admin, "owner")
	if r := a.do("POST", "/api/organizations", map[string]any{"name": "More"}, "Cookie", admin); r.status != 403 {
		t.Errorf("an Admin who works as Owner makes an Organization: %d", r.status)
	}
	if _, got := a.several(admin, soc.at("/people"), map[string]any{"do": "disown", "people": chosen(ann)}); got[0]["failed"] != true {
		t.Errorf("an Admin who works as Owner takes the last one away: %v", got)
	}
	// Each is refused all that the table refuses that role, for somebody who may do everything.
	hole := regexp.MustCompile(`\{[^}]*\}`)
	for _, role := range []string{"owner", "trainer"} {
		a.viewAs(admin, role)
		for _, route := range server.Routes() {
			if strings.Fields(rights[route])[slices.Index(roles, role)] != "x" {
				continue
			}
			method, path, ok := strings.Cut(route, " ")
			if !ok {
				method, path = "GET", route
			}
			if r := a.do(method, hole.ReplaceAllString(path, "1"), nil, "Cookie", admin); r.status != 403 {
				t.Errorf("%s as %s: %d %v", route, role, r.status, r.body)
			}
		}
	}
	a.viewAs(soc.owner, "trainer")
	if r := a.tick(soc.owner, analyst, ann, false); r.status != 404 {
		t.Errorf("an Owner who works as a trainer elsewhere: %d", r.status)
	}
}

// A learner asks for a Work Role of an Organization they belong to, and gets it from its Owner or a trainer: no site, right
// or Course with it. Each decision stays, longer than the audit, and neither Owner reads what they do in the other's.
func TestALearnerAsksForAWorkRole(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.privateCourse(admin, "capture", ctfCourse())
	soc, net := a.organization(admin, "SOC", "ann@example.com"), a.organization(admin, "Networks", "bob@example.com")
	analyst, operator, other := soc.role("Analyst"), net.role("Operator"), net.role("Cabling")
	sam, learner := soc.member("sam@example.com")
	mine := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, w := range sliceOf(a.must(200, a.do("GET", "/api/learn/roles", nil, "Cookie", learner))["roles"]) {
			out[w.(map[string]any)["name"].(string)] = w.(map[string]any)
		}
		return out
	}
	if m := mine(); len(m) != 1 || m["Analyst"]["open"] != true || m["Analyst"]["state"] != "" {
		t.Fatalf("what Sam can ask for: %v", m)
	}
	if r := a.askRole(learner, operator, 0); r.status != 409 {
		t.Fatalf("ask for a role of a team one is not in: %d %v", r.status, r.body)
	}
	net.invites(net.owner, map[string]any{"list": "sam@example.com"})
	before := a.whoami("Cookie", learner)
	courses := fmt.Sprint(a.do("GET", "/api/home", nil, "Cookie", learner).body["courses"])

	a.must(204, a.askRole(learner, analyst, 0))
	a.must(204, a.askRole(learner, analyst, 0)) // pressed twice
	a.must(204, a.askRole(learner, operator, 0))
	if n := a.count("SELECT count(*) FROM work_role_events"); n != 2 {
		t.Fatalf("%d events of two requests", n)
	}
	if n := a.must(200, a.do("GET", "/api/waiting", nil, "Cookie", soc.owner))["org"]; n != 1.0 {
		t.Errorf("what waits for Ann: %v", n)
	}
	// Declined with a reason, asked again, taken back, asked again and approved: one row, and each step kept.
	if r := a.decide(soc.owner, analyst, sam, "decline", 1, " "); r.status != 400 {
		t.Fatalf("declined without a reason: %d", r.status)
	}
	a.must(204, a.decide(soc.owner, analyst, sam, "decline", 1, "After the summer."))
	if r := a.decide(soc.owner, analyst, sam, "approve", 1, ""); r.status != 409 {
		t.Fatalf("an old page approves: %d", r.status)
	}
	if last := mine()["Analyst"]["last"].(map[string]any); last["reason"] != "After the summer." || last["byEmail"] != "ann@example.com" {
		t.Fatalf("what Sam reads of it: %v", last)
	}
	a.must(204, a.askRole(learner, analyst, 2))
	a.must(204, a.do("POST", fmt.Sprintf("/api/learn/roles/%v/withdraw", analyst), map[string]any{"revision": 3}, "Cookie", learner))
	a.must(204, a.askRole(learner, analyst, 4))
	a.must(204, a.decide(soc.owner, analyst, sam, "approve", 5, ""))
	a.must(204, a.decide(net.owner, operator, sam, "approve", 1, "Welcome."))
	if r := a.decide(net.owner, operator, sam, "approve", 1, ""); r.status != 409 {
		t.Fatalf("approved twice: %d", r.status)
	}
	if m := mine(); m["Analyst"]["state"] != "active" || m["Operator"]["state"] != "active" || m["Cabling"]["state"] != "" {
		t.Fatalf("Sam's roles: %v", m)
	}
	if got := a.whoami("Cookie", learner); got != before {
		t.Errorf("a Work Role made Sam %s, was %s", got, before)
	}
	if got := fmt.Sprint(a.do("GET", "/api/home", nil, "Cookie", learner).body["courses"]); got != courses {
		t.Errorf("a Work Role changed Sam's Courses: %s, were %s", got, courses)
	}
	for _, x := range []struct{ cookie, path, not string }{{soc.owner, soc.at("/people/page"), "Operator"}, {net.owner, net.at("/people/page"), "Analyst"}} {
		if s := fmt.Sprint(a.must(200, a.do("GET", x.path, nil, "Cookie", x.cookie))); strings.Contains(s, x.not) || !strings.Contains(s, "sam@example.com") {
			t.Errorf("an Owner reads %s of the other's person: %s", x.not, s)
		}
	}

	// A mixed group is put in one role: who has it, who asks for it, who is new to it. A retry gives it to nobody twice.
	kim, kims := net.member("kim@example.com")
	lee, _ := net.member("lee@example.com")
	a.must(204, a.askRole(kims, operator, 0))
	req := map[string]any{"do": "assign", "targetId": operator, "people": chosen(sam, kim, lee, lee), "reason": "The new network."}
	for try := range 2 {
		_, got := a.several(net.owner, net.at("/people"), req)
		var done []any
		for _, x := range got {
			if x["done"] == true {
				done = append(done, x["email"])
			}
		}
		if want := []string{"[kim@example.com lee@example.com]", "[]"}[try]; len(got) != 3 || fmt.Sprint(done) != want {
			t.Fatalf("try %d: %v", try, got)
		}
	}
	if n := a.count("SELECT count(*) FROM work_role_people WHERE work_role_id = $1 AND state = 'active'", operator); n != 3 {
		t.Fatalf("%d people have it", n)
	}

	// Ended, its record stays; so it does when the audit is gone.
	a.must(204, a.decide(net.owner, operator, sam, "end", 2, "Moved to the SOC."))
	a.sql("DELETE FROM audit_events")
	var kinds []any
	_, history := a.list(net.owner, fmt.Sprintf("/api/work-roles/%v/people/%v", operator, sam))
	for _, e := range history {
		kinds = append(kinds, e["kind"], e["byEmail"], e["reason"])
		if at, err := time.Parse(time.RFC3339, e["at"].(string)); err != nil || time.Since(at) > time.Hour {
			t.Errorf("when: %v", e["at"])
		}
	}
	if got := fmt.Sprint(kinds); got != "[ended bob@example.com Moved to the SOC. approved bob@example.com Welcome. requested sam@example.com I would like to learn it.]" {
		t.Errorf("the history: %s", got)
	}
	_ = other
}

// Belonging to an Organization changes nothing else, and leaving one leaves everything elsewhere as it was.
func TestLeavingAnOrganizationChangesNothingElsewhere(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc, net := a.organization(admin, "SOC", "ann@example.com"), a.organization(admin, "Networks", "bob@example.com")
	analyst, operator := soc.role("Analyst"), net.role("Operator")
	sam, learner := soc.member("sam@example.com")
	net.invites(net.owner, map[string]any{"list": "sam@example.com"})
	class := a.must(201, a.newClass(admin, "Night shift"))["id"]
	a.must(204, a.do("POST", fmt.Sprintf("/api/classes/%v", class), map[string]any{"name": "Night shift", "organizationId": soc.id}, "Cookie", admin))
	a.joinClass(admin, sam, class)
	a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": chosen(sam)})
	a.several(net.owner, net.at("/people"), map[string]any{"do": "assign", "targetId": operator, "people": chosen(sam)})
	a.must(204, a.tick(soc.owner, analyst, sam, true))
	a.must(204, a.tick(net.owner, operator, sam, true))
	a.sql("INSERT INTO scenarios (id, name, description, blueprint_id) VALUES (1, 'S', '', 1)")
	a.sql("INSERT INTO simulations (id, scenario_id, instructor_id, name, description, starts_at, state) VALUES (1, 1, 1, 'R', '', $1, 'scheduled')", time.Now())
	a.sql("INSERT INTO simulation_seats (simulation_id, person_id) VALUES (1, $1)", sam)
	a.sql("INSERT INTO exam_takes (assignment_id, person_id, ended_at, ended_by, result, signed_by) SELECT max(id), $1, now(), '', 'passed', 'x@example.com' FROM assignments HAVING count(*) > 0", sam)
	elsewhere := func() string {
		var out []string
		for _, q := range []string{"SELECT class_id FROM class_people WHERE person_id = $1", "SELECT * FROM simulation_seats WHERE person_id = $1", "SELECT * FROM exam_takes WHERE person_id = $1",
			"SELECT p.state FROM work_role_people p JOIN work_roles w ON w.id = p.work_role_id WHERE w.name = 'Operator' AND p.person_id = $1",
			"SELECT w.name FROM work_role_trainers t JOIN work_roles w ON w.id = t.work_role_id WHERE w.name = 'Operator' AND t.person_id = $1",
			"SELECT is_admin, is_instructor, is_author, disabled FROM people WHERE id = $1"} {
			out = append(out, fmt.Sprint(a.dbRows(q, sam)))
		}
		return strings.Join(out, "\n")
	}
	before := elsewhere()
	_, plan := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "remove", "check": true, "people": chosen(sam)})
	if plan[0]["changes"] != true || plan[0]["done"] == true || !strings.Contains(fmt.Sprint(plan[0]["why"]), "Analyst") || strings.Contains(fmt.Sprint(plan), "Operator") {
		t.Fatalf("what leaving would do: %v", plan)
	}
	if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "remove", "people": chosen(sam)}); got[0]["done"] != true {
		t.Fatalf("leave: %v", got)
	}
	if after := elsewhere(); after != before {
		t.Errorf("elsewhere:\n%s\nwas:\n%s", after, before)
	}
	if s, _ := a.inRole(soc.owner, analyst, sam); s != "ended" {
		t.Errorf("their role in the Organization they left is %q", s)
	}
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", analyst), nil, "Cookie", learner); r.status != 404 {
		t.Errorf("they still train there: %d", r.status)
	}
	if r := a.do("GET", fmt.Sprintf("/api/work-roles/%v", operator), nil, "Cookie", learner); r.status != 200 {
		t.Errorf("they train no more elsewhere: %d", r.status)
	}
	// In its Class they are still somebody its Owner may take out, and not put in again.
	in := func(only string) []any {
		return sliceOf(a.must(200, a.do("GET", soc.at("/people/page?only=%s", only), nil, "Cookie", soc.owner))["items"])
	}
	if got := in(fmt.Sprintf("class:%v", class)); len(got) != 1 || got[0].(map[string]any)["member"] != false {
		t.Fatalf("the Class: %v", got)
	}
	if s := fmt.Sprint(in("")); strings.Contains(s, "sam@example.com") {
		t.Errorf("still a member: %s", s)
	}
	for _, x := range []struct {
		do   string
		done bool
	}{{"unlearn", true}, {"learn", false}} {
		if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": x.do, "targetId": class, "people": chosen(sam)}); (got[0]["done"] == true) != x.done {
			t.Errorf("%s: %v", x.do, got)
		}
	}
}

// An Owner chooses who learns in a Class of their Organization, and in no other.
func TestAnOwnerChoosesTheLearnersOfTheirClass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	sam, _ := soc.member("sam@example.com")
	mine, other := a.must(201, a.newClass(admin, "Mine"))["id"], a.must(201, a.newClass(admin, "Other"))["id"]
	a.must(204, a.do("POST", fmt.Sprintf("/api/classes/%v", mine), map[string]any{"name": "Mine", "organizationId": soc.id}, "Cookie", admin))
	learn := func(do string, class any) (int, []map[string]any) {
		return a.several(soc.owner, soc.at("/people"), map[string]any{"do": do, "targetId": class, "people": chosen(sam)})
	}
	if code, got := learn("learn", mine); code != 200 || got[0]["done"] != true || members(a.classes(admin)["Mine"]) != "sam@example.com" {
		t.Fatalf("put in their Class: %d %v", code, got)
	}
	a.joinClass(admin, sam, other)
	for _, do := range []string{"learn", "unlearn"} {
		if code, got := learn(do, other); code != 404 || members(a.classes(admin)["Other"]) != "sam@example.com" {
			t.Errorf("%s in another's Class: %d %v", do, code, got)
		}
	}
	if s := fmt.Sprint(a.must(200, a.do("GET", soc.at("/people/page"), nil, "Cookie", soc.owner))); strings.Contains(s, "Other") || !strings.Contains(s, "Mine") {
		t.Errorf("the Classes an Owner reads: %s", s)
	}
	if r := a.do("POST", fmt.Sprintf("/api/classes/%v", mine), map[string]any{"name": "Mine"}, "Cookie", admin); r.status != 204 || a.classes(admin)["Mine"]["organizationId"] != soc.id {
		t.Errorf("a new name takes the Organization away: %d %v", r.status, a.classes(admin)["Mine"])
	}
}

// Who changes many people sees first what becomes of each. On confirming, whoever is not as the page showed is left alone and
// reported, the others are done, and a retry with what is true now does the rest.
func TestSeveralPeopleAreReadAgainWhenConfirmed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst := soc.role("Analyst")
	var ids []any
	for _, e := range []string{"p1@example.com", "p2@example.com", "p3@example.com"} {
		id, _ := soc.member(e)
		ids = append(ids, id)
	}
	seen := func(lines []map[string]any) []any {
		var out []any
		for _, x := range lines {
			if x["done"] != true {
				out = append(out, map[string]any{"id": x["id"], "seen": x["seen"]})
			}
		}
		return out
	}
	req := map[string]any{"do": "assign", "targetId": analyst, "people": chosen(ids...), "check": true}
	_, plan := a.several(soc.owner, soc.at("/people"), req)
	if len(plan) != 3 || plan[0]["now"] != "Not in this role" || plan[0]["then"] != "In the role" || a.count("SELECT count(*) FROM work_role_people") != 0 {
		t.Fatalf("the plan: %v", plan)
	}
	a.must(204, a.askRole(a.signIn("p2@example.com"), analyst, 0)) // meanwhile, in another tab
	req = map[string]any{"do": "assign", "targetId": analyst, "people": seen(plan)}
	_, got := a.several(soc.owner, soc.at("/people"), req)
	if got[0]["done"] != true || got[2]["done"] != true || got[1]["failed"] != true || got[1]["now"] != "Asks for it" || !strings.Contains(fmt.Sprint(got[1]["why"]), "changed") {
		t.Fatalf("confirmed: %v", got)
	}
	_, got = a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": seen(got)})
	if len(got) != 1 || got[0]["done"] != true || a.count("SELECT count(*) FROM work_role_events WHERE kind = 'assigned'") != 3 {
		t.Fatalf("the retry: %v", got)
	}
	if n := len(a.auditEvents(admin, url.Values{"action": {"role.assign"}})); n != 3 {
		t.Errorf("%d audit events for three people", n)
	}

	// The same for a Class in Teach.
	coach := a.addPerson("coach@example.com", false, true)
	class := a.must(201, a.newClass(coach, "Night shift"))["id"]
	at := fmt.Sprintf("/api/classes/%v/people", class)
	_, plan = a.several(coach, at, map[string]any{"do": "learn", "check": true, "people": chosen(ids[0], ids[1], a.personID(admin, "coach@example.com"))})
	if plan[0]["then"] != "Learns in Night shift" || plan[2]["changes"] == true || plan[2]["why"] != "They teach this Class." || members(a.classes(admin)["Night shift"]) != "" {
		t.Fatalf("the plan for a Class: %v", plan)
	}
	a.joinClass(admin, ids[0], class)
	_, got = a.several(coach, at, map[string]any{"do": "learn", "people": seen(plan)})
	if got[0]["failed"] != true || got[1]["done"] != true || got[2]["failed"] != true || members(a.classes(admin)["Night shift"]) != "p1@example.com,p2@example.com" {
		t.Fatalf("confirmed for a Class: %v", got)
	}
	if code, _ := a.several(a.addPerson("second@example.com", false, true), at, map[string]any{"do": "unlearn", "people": chosen(ids[0])}); code != 403 {
		t.Errorf("another Instructor's Class: %d", code)
	}
	if code, _ := a.several(coach, at, map[string]any{"do": "remove", "people": chosen(ids[0])}); code != 400 {
		t.Errorf("something else than learning: %d", code)
	}
	if code, _ := a.several(coach, at, map[string]any{"do": "learn", "people": []any{}}); code != 400 {
		t.Errorf("nobody chosen: %d", code)
	}
}

// An Owner's invite makes an account in their Organization and nothing more; it says what it would do first, invites nobody
// twice, and its links end with the right of whoever made them.
func TestAnOwnersInviteGivesNoServerRole(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	a.addPerson("elsewhere@example.com", false, false)
	secret := a.must(201, a.newClass(admin, "Secret"))["id"]
	a.joinClass(admin, a.personID(admin, "elsewhere@example.com"), secret)
	soc.member("here@example.com")
	list := "new@example.com\nelsewhere@example.com\nhere@example.com\nnew@example.com\nnobody\n"

	r, ps := soc.invites(soc.owner, map[string]any{"list": list, "check": true})
	if r.status != 200 || len(ps) != 3 || len(sliceOf(r.body["wrong"])) != 1 || strings.Contains(fmt.Sprint(r.body), "Secret") {
		t.Fatalf("the check: %d %v", r.status, r.body)
	}
	for email, want := range map[string]string{"new@example.com": "new link enters", "elsewhere@example.com": "account - enters", "here@example.com": "account - -"} {
		p := ps[email]
		got := fmt.Sprint(p["state"], " ", map[bool]string{true: "link", false: "-"}[p["link"] == true], " ", map[bool]string{true: "enters", false: "-"}[p["enters"] == true])
		if got != want {
			t.Errorf("%s: %s, want %s", email, got, want)
		}
	}
	// Between the check and the word, one is invited by somebody else.
	seen := map[string]any{}
	for email, p := range ps {
		seen[email] = p["seen"]
	}
	a.must(201, a.invite(admin, "new@example.com"))
	r, ps = soc.invites(soc.owner, map[string]any{"list": list, "seen": seen})
	if p := ps["new@example.com"]; r.status != 201 || p["failed"] != true || p["url"] != nil || ps["elsewhere@example.com"]["enters"] != true {
		t.Fatalf("confirmed: %d %v", r.status, r.body)
	}
	_, ps = soc.invites(soc.owner, map[string]any{"list": "new@example.com"}) // the retry
	if p := ps["new@example.com"]; p["state"] != "open" || p["link"] == true || p["enters"] != true {
		t.Fatalf("the retry gives a link to an account somebody else invited: %v", p)
	}
	if n := a.count("SELECT count(*) FROM people WHERE email = 'new@example.com'"); n != 1 {
		t.Fatalf("%d accounts", n)
	}

	_, ps = soc.invites(soc.owner, map[string]any{"list": "fresh@example.com\nlate@example.com"})
	if s := a.accept(ps["fresh@example.com"]["url"]); s != 200 {
		t.Fatalf("an Owner's link: %d", s)
	}
	if got := a.whoami("Cookie", a.signIn("fresh@example.com")); got != `[learner] as "": [learn arena org]` {
		t.Errorf("whom an Owner invites is %s", got)
	}
	for _, e := range a.auditEvents(admin, nil) {
		if strings.Contains(fmt.Sprint(e), "invite#") {
			t.Errorf("the audit holds a link: %v", e)
		}
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", soc.id), map[string]any{"personId": a.personID(admin, "ann@example.com"), "owner": false}, "Cookie", admin))
	if s := a.accept(ps["late@example.com"]["url"]); s != 403 {
		t.Errorf("the link of a former Owner: %d", s)
	}
	// Whoever holds an open invite is named no Owner and no trainer: the link is an account to whoever has it.
	if r := a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", soc.id), map[string]any{"personId": a.personID(admin, "late@example.com"), "owner": true}, "Cookie", admin); r.status != 409 {
		t.Errorf("an Owner who never signed in: %d", r.status)
	}
}

// A name is how a person asks to be shown. Two may have the same; whoever has none is shown by email; and it is read by those
// who meet the person already.
func TestPeopleAreNamedToWhoMeetsThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.privateCourse(admin, "capture", ctfCourse())
	coach, author := a.addPerson("coach@example.com", false, true), a.author("author@example.com")
	sam, kim := a.addPerson("sam@example.com", false, false), a.addPerson("kim@example.com", false, false)
	name := func(cookie, name string) int {
		return a.do("POST", "/api/me/name", map[string]any{"name": name}, "Cookie", cookie).status
	}
	for cookie, n := range map[string]string{coach: "Casey Moss", sam: "Sam  Lee ", kim: "Sam Lee"} {
		if s := name(cookie, n); s != 204 {
			t.Fatalf("%q: %d", n, s)
		}
	}
	for _, bad := range []string{"admin@example.com", "a\u0000b", strings.Repeat("x", 81)} {
		if s := name(sam, bad); s != 400 {
			t.Errorf("%q as a name: %d", bad, s)
		}
	}
	if m := a.must(200, a.do("GET", "/api/me", nil, "Cookie", sam)); m["name"] != "Sam Lee" || m["email"] != "sam@example.com" {
		t.Errorf("Sam is %v", m)
	}
	reads := func(cookie string) string {
		_, list := a.list(cookie, "/api/names")
		var out []string
		for _, n := range list {
			out = append(out, fmt.Sprint(n["email"], "=", n["name"]))
		}
		return strings.Join(out, ",")
	}
	all := "coach@example.com=Casey Moss,kim@example.com=Sam Lee,sam@example.com=Sam Lee"
	for who, x := range map[string][2]string{"an Admin": {admin, all}, "an Instructor": {coach, all}, "an Author": {author, "coach@example.com=Casey Moss"}, "a learner": {sam, "sam@example.com=Sam Lee"}} {
		if got := reads(x[0]); got != x[1] {
			t.Errorf("%s reads %s", who, got)
		}
	}
	a.assign(coach, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "sam@example.com")}})
	if got := reads(sam); got != "coach@example.com=Casey Moss,sam@example.com=Sam Lee" {
		t.Errorf("a learner with an Assignment reads %s", got)
	}
	if got := reads(kim); got != "kim@example.com=Sam Lee" {
		t.Errorf("a learner without one reads %s", got)
	}
	page := a.must(200, a.do("GET", "/api/people/page?search=sam+lee", nil, "Cookie", coach))
	if page["found"] != 2.0 {
		t.Errorf("two people of one name: %v", page["found"])
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/people/%v/name", a.personID(admin, "kim@example.com")), map[string]any{"name": ""}, "Cookie", admin))
	if m := a.must(200, a.do("GET", "/api/me", nil, "Cookie", kim)); m["name"] != "" {
		t.Errorf("after an Admin cleared it: %v", m)
	}
}

// A database from before Organizations opens unchanged for its people: the same rights, Classes and Simulations, and no new
// site.
func TestOrganizationsLeaveAnOlderDatabaseAsItWas(t *testing.T) {
	t.Parallel()
	a := newEmptyApp(t)
	a.open()
	older, all := fstest.MapFS{}, os.DirFS("../db/schema")
	files, err := os.ReadDir("../db/schema")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name() < "0015" {
			b, _ := os.ReadFile("../db/schema/" + f.Name())
			older[f.Name()] = &fstest.MapFile{Data: b}
		}
	}
	a.pool.UseSchema(older)
	if err := a.pool.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a.count("SELECT count(*) FROM people") != 0 {
		t.Fatal("not an empty database")
	}
	a.sql("INSERT INTO people (id, email, password_hash, is_admin) VALUES (1, 'admin@example.com', 'x', true)")
	a.sql("INSERT INTO people (id, email, password_hash, is_instructor) VALUES (2, 'coach@example.com', 'x', true)")
	a.sql("INSERT INTO people (id, email, password_hash, avatar) VALUES (3, 'sam@example.com', 'x', 'wizard')")
	a.sql("INSERT INTO classes (id, name, key) VALUES (1, 'Night shift', 'night shift')")
	a.sql("INSERT INTO class_instructors (class_id, person_id) VALUES (1, 2)")
	a.sql("INSERT INTO class_people (class_id, person_id) VALUES (1, 3)")
	a.sql("INSERT INTO scenarios (id, name, description, blueprint_id) VALUES (1, 'S', '', 1)")
	a.sql("INSERT INTO simulations (id, scenario_id, instructor_id, name, description, starts_at, state) VALUES (1, 1, 2, 'R', '', $1, 'live')", time.Now())
	a.sql("INSERT INTO simulation_seats (simulation_id, person_id) VALUES (1, 3)")
	a.sql("INSERT INTO api_keys (id, person_id, name, hash, expires_at) VALUES (1, 2, 'ci', 'x', $1)", time.Now().Add(time.Hour))
	columns := map[string]string{"people": "id, email, password_hash, is_admin, is_instructor, is_author, disabled, avatar", "classes": "id, name, key",
		"api_keys":    "id, person_id, name, hash, created_at, expires_at, used_at",
		"settings":    "id, range_limit, server_budget_gb, max_deploys, range_lifetime_hours, range_extension, range_limit_on, server_budget_on, max_deploys_on, range_lifetime_on, track_outside_ranges, second_person, forge_limit_gb, forge_limit_on, instructor_keys",
		"simulations": "id, scenario_id, instructor_id, name, description, starts_at, state, schedule_revision, previous_start, cancelled", "simulation_seats": "simulation_id, person_id, range_id, last_range, problem, retry_at, removal_stalled, feedback, reviewed_at"}
	rows := func() string {
		tables, err := a.pool.Tables(t.Context(), a.pool)
		if err != nil {
			t.Fatal(err)
		}
		added := regexp.MustCompile(`^(organization|work_role|proficiency_level|simulation_staff|skillbook|readiness)`)
		var out []string
		for _, name := range tables {
			if name != "schema_version" && !added.MatchString(name) {
				cols := columns[name]
				if cols == "" {
					cols = "*"
				}
				out = append(out, name+": "+strings.Join(slices.Sorted(slices.Values(a.dbRows("SELECT "+cols+" FROM "+name))), "\n"))
			}
		}
		return strings.Join(out, "\n")
	}
	before := rows()
	a.pool.UseSchema(all)
	if err := a.pool.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rows(); after != before {
		t.Fatalf("the upgrade changed\n%s\nto\n%s", before, after)
	}
	for _, name := range []string{"organizations", "organization_people", "proficiency_levels", "work_roles", "work_role_trainers", "work_role_people", "work_role_events", "work_role_scenarios", "skillbook_versions", "readiness_targets"} {
		if n := a.count("SELECT count(*) FROM " + name); n != 0 {
			t.Errorf("%s starts with %d rows", name, n)
		}
	}
	if n := a.count("SELECT count(*) FROM people WHERE name = ''"); n != 3 {
		t.Errorf("%d of 3 people without a name", n)
	}
	if n := a.count("SELECT count(*) FROM classes WHERE organization_id IS NULL"); n != 1 {
		t.Error("the Class belongs to somebody")
	}
	if n := a.count("SELECT count(*) FROM settings WHERE watchers_shown"); n != 1 {
		t.Error("participants are no longer shown who watches")
	}
	if n := a.count("SELECT count(*) FROM api_keys WHERE opens = 'forge'"); n != 1 {
		t.Error("an API key from before does not open what it opened")
	}
}
