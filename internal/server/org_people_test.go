package server_test

import (
	"fmt"
	"strings"
	"testing"
)

// inTeam makes a team in o, run by the same Owner.
func (o *team) inTeam(name string) *team {
	o.t.Helper()
	id := o.must(201, o.do("POST", o.at("/teams"), map[string]any{"name": name}, "Cookie", o.owner))["id"]
	return &team{o.app, o.admin, o.owner, id}
}

// learns is what a login reads in Learn of each Work Role, by name.
func (a *app) learns(cookie string) map[string]map[string]any {
	a.t.Helper()
	out := map[string]map[string]any{}
	for _, w := range sliceOf(a.must(200, a.do("GET", "/api/learn/roles", nil, "Cookie", cookie))["roles"]) {
		out[w.(map[string]any)["name"].(string)] = w.(map[string]any)
	}
	return out
}

// A qualification belongs to a team and is open to the whole Organization: whoever is in no team sees it, asks for it and
// is given it, and keeps it when they leave a team. Another Organization's stays out of sight.
func TestAQualificationIsOpenToTheWholeOrganization(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	harbor := a.organization(admin, "Harbor", "ann@example.com")
	soc := harbor.inTeam("SOC")
	analyst, hunter := soc.role("Analyst"), soc.role("Hunter")
	elsewhere := a.organization(admin, "Clinic", "bob@example.com").role("Nurse")
	sam, learner := harbor.member("sam@example.com")

	mine := a.learns(learner)
	if len(mine) != 2 || mine["Analyst"]["open"] != true || mine["Analyst"]["team"] != "SOC" || mine["Analyst"]["yours"] != false {
		t.Fatalf("what Sam can ask for, in no team: %v", mine)
	}
	for path, want := range map[string]int{"/api/learn/roles/%v": 200, "/api/work-roles/%v/skillbook": 200} {
		if r := a.do("GET", fmt.Sprintf(path, analyst), nil, "Cookie", learner); r.status != want {
			t.Errorf("%s: %d %v", path, r.status, r.body)
		}
		if r := a.do("GET", fmt.Sprintf(path, elsewhere), nil, "Cookie", learner); r.status != 404 {
			t.Errorf("%s of another Organization: %d", path, r.status)
		}
	}
	a.must(204, a.askRole(learner, analyst, 0))
	a.must(204, a.decide(soc.owner, analyst, sam, "approve", 1, ""))
	if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": hunter, "people": chosen(sam)}); got[0]["done"] != true {
		t.Fatalf("given without a team: %v", got)
	}
	a.must(204, a.tick(soc.owner, analyst, sam, true))

	// Into the team and out again: both stay. Out of the Organization: both end, and so does the trainer's tick.
	a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "join", "targetId": soc.id, "people": chosen(sam)})
	if _, got := a.several(harbor.owner, soc.at("/people"), map[string]any{"do": "remove", "people": chosen(sam)}); got[0]["done"] != true || got[0]["why"] != nil {
		t.Fatalf("out of the team: %v", got)
	}
	trains := func() bool {
		return strings.Contains(fmt.Sprint(a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v", analyst), nil, "Cookie", soc.owner))["trainers"]), "sam@example.com")
	}
	if m := a.learns(learner); m["Analyst"]["state"] != "active" || m["Hunter"]["state"] != "active" || !trains() {
		t.Fatalf("after leaving the team: %v, trains %v", m, trains())
	}
	if _, got := a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": "remove", "people": chosen(sam)}); got[0]["why"] != "Also ends Analyst, Hunter. The record stays." {
		t.Fatalf("out of the Organization: %v", got)
	}
	if m := a.learns(learner); m["Analyst"]["state"] != "ended" || m["Analyst"]["open"] != false || trains() {
		t.Errorf("after leaving the Organization: %v, trains %v", m, trains())
	}
}

// An Owner finds by name who is in their Organization and who is in none, and adds them with one request. Whoever is only
// in another Organization is not told apart from nobody. An Admin finds everybody.
func TestAnOwnerAddsWhoHasAnAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	harbor, clinic := a.organization(admin, "Harbor", "ann@example.com"), a.organization(admin, "Clinic", "bob@example.com")
	soc := harbor.inTeam("SOC")
	sam, _ := harbor.member("sam@example.com")
	eve, _ := clinic.member("eve@example.com")
	a.addPerson("free@example.com", false, false)
	free := a.personID(admin, "free@example.com")
	finds := func(o *team, cookie string) string {
		_, list := a.list(cookie, o.at("/accounts"))
		out := []string{}
		for _, p := range list {
			line := strings.TrimSuffix(p["email"].(string), "@example.com")
			if p["why"] != nil {
				line += " (" + p["why"].(string) + ")"
			}
			out = append(out, line)
		}
		return strings.Join(out, ", ")
	}
	if got := finds(harbor, harbor.owner); got != "ann (In it already), free, sam (In it already)" && !strings.HasPrefix(got, "ad") {
		t.Errorf("whom Ann finds for Harbor: %s", got)
	} else if strings.Contains(got, "eve") || strings.Contains(got, "bob") {
		t.Errorf("Ann finds people of the Clinic: %s", got)
	}
	if got := finds(soc, harbor.owner); !strings.Contains(got, "sam") || strings.Contains(got, "sam (") {
		t.Errorf("whom Ann finds for the team: %s", got)
	}
	if got := finds(harbor, admin); !strings.Contains(got, "eve") {
		t.Errorf("whom an Admin finds: %s", got)
	}
	if r := a.do("GET", clinic.at("/accounts"), nil, "Cookie", harbor.owner); r.status != 404 {
		t.Errorf("Ann reads the accounts for the Clinic: %d", r.status)
	}

	// Into the team, and so into what it is in. A second press changes nothing.
	for try, want := range []string{"[true <nil> true]", "[<nil> <nil> <nil>]"} {
		_, got := a.several(harbor.owner, soc.at("/people"), map[string]any{"do": "add", "people": chosen(free, eve, sam)})
		if s := fmt.Sprint(got); strings.Contains(s, "eve@") {
			t.Errorf("an Owner reads who somebody of the Clinic is: %s", s)
		}
		done := []any{}
		for _, x := range got {
			if x["done"] == true {
				done = append(done, true)
			} else {
				done = append(done, nil)
			}
		}
		if s := fmt.Sprint(done); s != want || got[1]["refused"] != true {
			t.Errorf("try %d: %s %v", try, s, got)
		}
	}
	for _, do := range []string{"join", "assign", "remove", "learn", "unlearn"} {
		if _, got := a.several(harbor.owner, harbor.at("/people"), map[string]any{"do": do, "targetId": soc.id, "check": true, "people": chosen(eve)}); strings.Contains(fmt.Sprint(got), "eve@") {
			t.Errorf("%s tells an Owner who somebody of the Clinic is: %v", do, got)
		}
	}
	if n := a.count("SELECT count(*) FROM organization_people WHERE person_id = $1", free); n != 2 {
		t.Errorf("free is in %d, want the team and the Organization", n)
	}
	if n := a.count("SELECT count(*) FROM organization_people WHERE person_id = $1", eve); n != 1 {
		t.Errorf("eve is in %d", n)
	}
	_ = sam
}

// Whoever runs an Organization begins a qualification without waiting for anybody. How they did in it stays for another to say.
func TestAnOwnerGivesThemselfAQualification(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	analyst, hunter := soc.role("Analyst"), soc.role("Hunter")
	ann := a.personID(admin, "ann@example.com")
	if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": analyst, "people": chosen(ann)}); got[0]["done"] != true {
		t.Fatalf("given to themself: %v", got)
	}
	a.must(204, a.askRole(soc.owner, hunter, 0))
	if n := len(sliceOf(a.must(200, a.do("GET", "/api/org", nil, "Cookie", soc.owner))["waiting"])); n != 1 {
		t.Fatalf("%d requests wait, want their own", n)
	}
	a.must(204, a.decide(soc.owner, hunter, ann, "approve", 1, ""))
	a.must(204, a.tick(soc.owner, hunter, ann, true))
	for _, d := range []string{"qualify", "certify", "return"} {
		if r := a.decide(soc.owner, hunter, ann, d, 2, "I am good at it."); r.status != 403 || !strings.Contains(fmt.Sprint(r.body), "themself") {
			t.Errorf("%s themself: %d %v", d, r.status, r.body)
		}
	}
}
