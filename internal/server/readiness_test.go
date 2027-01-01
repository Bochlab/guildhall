package server_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// readyLine is a Work Role in a team of a Readiness answer: who is at which stage, ready, needed and missing.
func readyLine(readiness map[string]any, team, role any) map[string]any {
	for _, t := range sliceOf(readiness["teams"]) {
		if t := t.(map[string]any); t["id"] == team {
			for _, l := range sliceOf(t["counts"]) {
				if l := l.(map[string]any); l["roleId"] == role {
					return l
				}
			}
		}
	}
	return map[string]any{}
}

// What a team needs two levels down adds up to the top, and somebody fills one place. Everybody reads the sums; names, and
// the file with them, are for whoever runs the Organization, and for nobody the moment they do not.
func TestReadinessAddsUpAndNamesPeopleToOwnersOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	o := a.organization(admin, "SOC", "ann@example.com")
	other := a.organization(admin, "Networks", "bob@example.com")
	under := func(in any, name string) any {
		return a.must(201, a.do("POST", fmt.Sprintf("/api/org/%v/teams", in), map[string]any{"name": name}, "Cookie", o.owner))["id"]
	}
	ops := under(o.id, "Operations")
	night, day := under(ops, "Night shift"), under(ops, "Day shift")
	role := o.role("Analyst")
	_, tom := o.trainer("tom@example.com", role)
	target := func(cookie string, team any, needs, was int) resp {
		return a.do("POST", fmt.Sprintf("/api/org/%v/targets", team), map[string]any{"roleId": role, "needs": needs, "was": was}, "Cookie", cookie)
	}
	read := func(cookie string, team any) map[string]any {
		return a.must(200, a.do("GET", fmt.Sprintf("/api/org/%v/readiness", team), nil, "Cookie", cookie))
	}
	is := func(team any, want string) {
		t.Helper()
		l := readyLine(read(o.owner, o.id), team, role)
		if got := fmt.Sprintf("certified %v, signing %v, role %v, ready %v of %v, missing %v", l["certified"], l["signing"], l["role"], l["ready"], l["needs"], l["missing"]); got != want {
			t.Errorf("team %v: %s, want %s", team, got, want)
		}
	}
	place := func(team, person any) {
		t.Helper()
		if _, got := a.several(o.owner, o.at("/people"), map[string]any{"do": "join", "targetId": team, "people": chosen(person)}); got[0]["done"] != true {
			t.Fatal(got)
		}
	}
	a.must(204, target(o.owner, night, 2, 0))
	a.must(204, target(o.owner, day, 1, 0))
	a.must(204, target(o.owner, ops, 1, 0))
	if r := target(o.owner, ops, 5, 0); r.status != 409 {
		t.Errorf("a target set on an old page: %d", r.status)
	}
	is(o.id, "certified 0, signing 0, role 0, ready 0 of 4, missing 4")

	sam, samC := o.into(role, "sam@example.com")
	sue, sueC := o.into(role, "sue@example.com")
	place(night, sam)
	place(day, sam) // in both: he fills a place in each, and one of theirs together
	place(night, sue)
	// Without a Skillbook the role asks for nothing more, so whoever has it fills a place.
	is(night, "certified 0, signing 0, role 2, ready 2 of 2, missing 0")
	is(day, "certified 0, signing 0, role 1, ready 1 of 1, missing 0")
	is(ops, "certified 0, signing 0, role 2, ready 2 of 4, missing 2")
	a.publish(tom, o.owner, role, items(2, "Basics")...)
	is(ops, "certified 0, signing 0, role 2, ready 0 of 4, missing 4")
	a.openBook(tom, samC, role, sam)
	a.openBook(tom, sueC, role, sue)
	w := a.way(tom, role, sam)
	a.must(200, a.sign(tom, role, sam, w, theirs(w, 1, 2), nil))
	a.must(204, a.onward(samC, role, "submit"))
	a.must(204, a.decideNow(o.owner, role, sam, "certify", ""))
	is(night, "certified 1, signing 1, role 0, ready 1 of 2, missing 1")
	is(ops, "certified 1, signing 1, role 0, ready 1 of 4, missing 3")
	is(o.id, "certified 1, signing 1, role 0, ready 1 of 4, missing 3")

	// Sam belongs to it and owns nothing: the sums, and no name. Another Organization reads nothing.
	if got := fmt.Sprint(read(samC, o.id)); strings.Contains(got, "@example.com") || strings.Contains(got, "owner:true") {
		t.Errorf("what a member reads: %s", got)
	}
	people, file := fmt.Sprintf("/api/org/%v/standings/page", o.id), fmt.Sprintf("/api/org/%v/standings/file", o.id)
	for _, path := range []string{people, file} {
		if r := a.do("GET", path, nil, "Cookie", samC); r.status != 403 {
			t.Errorf("a member reads %s: %d", path, r.status)
		}
		if r := a.do("GET", path, nil, "Cookie", tom); r.status != 403 {
			t.Errorf("a trainer reads %s: %d", path, r.status)
		}
	}
	for _, path := range []string{people, file, fmt.Sprintf("/api/org/%v/readiness", o.id)} {
		if r := a.do("GET", path, nil, "Cookie", other.owner); r.status != 404 {
			t.Errorf("another Organization reads %s: %d", path, r.status)
		}
	}
	if r := target(other.owner, night, 9, 2); r.status != 404 {
		t.Errorf("another Organization's Owner sets a target: %d", r.status)
	}
	if r := a.do("POST", other.at("/targets"), map[string]any{"roleId": role, "needs": 1}, "Cookie", other.owner); r.status != 404 {
		t.Errorf("a target for another Organization's role: %d", r.status)
	}
	if r := target(samC, night, 9, 2); r.status != 403 {
		t.Errorf("a member sets a target: %d", r.status)
	}

	// Who is how far, and what the file says is what the page says.
	all := a.page(o.owner, people)
	if all["total"] != 2.0 || all["counts"].(map[string]any)["stage:certified"] != 1.0 {
		t.Errorf("who is how far: %v", all)
	}
	if got := a.page(o.owner, people+"?only=stage:signing,team:"+fmt.Sprint(night)); got["found"] != 1.0 || !strings.Contains(fmt.Sprint(got), "sue@example.com") {
		t.Errorf("who has the Skillbook open in the night shift: %v", got)
	}
	a.sql("UPDATE people SET name = '=1+1' WHERE email = 'sam@example.com'")
	csv := func(cookie, query string) (int, string) {
		q, _ := http.NewRequest("GET", a.url+file+query, nil)
		q.Header.Set("Cookie", cookie)
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	code, text := csv(o.owner, "")
	if lines := strings.Split(strings.TrimSpace(text), "\n"); code != 200 || len(lines) != 3 || !strings.Contains(text, "'=1+1,sam@example.com,Analyst,,certified,0,0,2,2,1,") {
		t.Errorf("the file: %d %s", code, text)
	}
	if _, text := csv(o.owner, "?only=stage:signing"); strings.Contains(text, "sam@example.com") || !strings.Contains(text, "sue@example.com") {
		t.Errorf("the file of a filter: %s", text)
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE action = 'organization.export'"); n == 0 {
		t.Error("the files were not audited")
	}
	// Ann owns it no more.
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", o.id), map[string]any{"personId": a.personID(admin, "ann@example.com"), "owner": false}, "Cookie", admin))
	if r := a.do("GET", people, nil, "Cookie", o.owner); r.status != 403 {
		t.Errorf("an Owner who is none any more reads names: %d", r.status)
	}
	if code, text := csv(o.owner, ""); code != 403 || strings.Contains(text, "sam@") {
		t.Errorf("and makes a file: %d %s", code, text)
	}
	// Sam goes to the other Organization: this one counts him no more, and that one reads nothing of what he had here.
	a.must(204, a.do("POST", fmt.Sprintf("/api/organizations/%v/owners", o.id), map[string]any{"personId": a.personID(admin, "ann@example.com"), "owner": true}, "Cookie", admin))
	other.invites(other.owner, map[string]any{"list": "sam@example.com"})
	if got := fmt.Sprint(a.page(other.owner, other.at("/standings/page"))); strings.Contains(got, "Analyst") {
		t.Errorf("while he belongs to both, the other reads how far he is here: %s", got)
	}
	if _, got := a.several(o.owner, o.at("/people"), map[string]any{"do": "remove", "people": chosen(sam)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	is(o.id, "certified 0, signing 1, role 0, ready 0 of 4, missing 4")
	if got := fmt.Sprint(a.page(other.owner, other.at("/standings/page"))); strings.Contains(got, "sam@") || strings.Contains(got, "Analyst") {
		t.Errorf("the other Organization reads what he had here: %s", got)
	}
	if got := standingOf(a.myWay(samC, role)); got != "certified 2/2 v1" {
		t.Errorf("what he keeps himself: %s", got)
	}
}
