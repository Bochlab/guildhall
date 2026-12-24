package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// inviteList sends a list, and returns the people it names by email.
func (a *app) inviteList(cookie string, req map[string]any) (resp, map[string]map[string]any) {
	a.t.Helper()
	r := a.do("POST", "/api/invites", req, "Cookie", cookie)
	out := map[string]map[string]any{}
	people, _ := r.body["people"].([]any)
	for _, p := range people {
		out[p.(map[string]any)["email"].(string)] = p.(map[string]any)
	}
	return r, out
}

// accept uses an invite's link, and says how that went.
func (a *app) accept(url any) int {
	a.t.Helper()
	_, token, _ := strings.Cut(fmt.Sprint(url), "#")
	return a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass}).status
}

// A class comes in with one request: a Check says who is new, who is known and which lines are wrong and changes nothing;
// the invite then makes each new person once, with a link, in the Class. The same list again makes nobody and ends no link.
func TestAWholeClassIsInvitedFromAList(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	for _, e := range []string{"free@example.com", "taken@example.com"} {
		a.addPerson(e, false, false)
	}
	soc, other := a.must(201, a.newClass(ina, "SOC"))["id"], a.must(201, a.newClass(ivo, "Other"))["id"]
	a.joinClass(admin, a.personID(admin, "taken@example.com"), other)
	list := "name,email\nFree,free@example.com\nTaken,taken@example.com\nNobody,\n"
	for i := range 30 {
		list += fmt.Sprintf("Person %d,new%d@example.com\n", i, i)
	}
	before := len(a.people(admin))

	r, ps := a.inviteList(ina, map[string]any{"list": list, "classId": soc, "check": true})
	if r.status != 200 || len(ps) != 32 || r.body["expiresAt"] != nil || fmt.Sprint(r.body["wrong"]) != "[map[line:4 text:Nobody, why:no email address]]" {
		t.Fatalf("the check: %d %v", r.status, r.body)
	}
	if n := len(a.people(admin)); n != before || members(a.classes(admin)["SOC"]) != "" {
		t.Fatalf("the check changed something: %d people, were %d", n, before)
	}
	same := func(p map[string]any, state string, link, joins bool) {
		t.Helper()
		if p["state"] != state || p["link"] != link || p["joins"] != joins || (p["why"] != nil) != (state == "account" && !joins) {
			t.Errorf("%v: want %s, link %v, joins %v", p, state, link, joins)
		}
	}
	for _, check := range []bool{true, false} {
		if !check {
			r, ps = a.inviteList(ina, map[string]any{"list": list, "classId": soc})
		}
		same(ps["new7@example.com"], "new", true, true)
		same(ps["free@example.com"], "account", false, true)
		same(ps["taken@example.com"], "account", false, false)
		if ps["taken@example.com"]["was"] != "Other" {
			t.Errorf("where they are: %v", ps["taken@example.com"])
		}
	}
	if r.status != 201 || r.body["expiresAt"] == nil || len(a.people(admin)) != before+30 {
		t.Fatalf("the invite: %d, %d people", r.status, len(a.people(admin)))
	}
	if in := strings.Split(members(a.classes(admin)["SOC"]), ","); len(in) != 31 || slices.Contains(in, "taken@example.com") {
		t.Fatalf("in the Class: %v", in)
	}
	links := map[any]bool{}
	for _, p := range ps {
		if p["url"] != nil {
			links[p["url"]] = true
		}
	}
	if len(links) != 30 {
		t.Fatalf("%d links for 30 people", len(links))
	}

	// The same list again: nobody new, and the links handed out go on working.
	_, again := a.inviteList(ina, map[string]any{"list": list, "classId": soc})
	same(again["new7@example.com"], "open", false, false)
	if len(a.people(admin)) != before+30 || a.accept(ps["new7@example.com"]["url"]) != 200 {
		t.Fatal("a second try made someone twice or ended a link")
	}
	// Asked for new links, the old ones end. One that ran out is made new without asking.
	_, renewed := a.inviteList(ina, map[string]any{"list": "new8@example.com", "renew": true})
	if a.accept(ps["new8@example.com"]["url"]) != 403 || a.accept(renewed["new8@example.com"]["url"]) != 200 {
		t.Fatal("a renewed link")
	}
	a.sql("UPDATE people SET invite_expires_at = $1 WHERE email = $2", time.Now().Add(-time.Hour), "new9@example.com")
	_, late := a.inviteList(ina, map[string]any{"list": "new9@example.com"})
	same(late["new9@example.com"], "expired", true, false)
	if a.accept(late["new9@example.com"]["url"]) != 200 {
		t.Fatal("the link in the place of one that ran out")
	}

	// Refused as a whole, nobody is invited.
	for name, c := range map[string]struct {
		req  map[string]any
		want int
	}{
		"another's Class": {map[string]any{"list": "x@example.com", "classId": other}, 403},
		"no Class":        {map[string]any{"list": "x@example.com", "classId": 999999}, 404},
		"too many":        {map[string]any{"list": manyEmails(201)}, 400},
	} {
		if r, _ := a.inviteList(ina, c.req); r.status != c.want {
			t.Errorf("%s: %d %v, want %d", name, r.status, r.body, c.want)
		}
	}
	if n := len(a.people(admin)); n != before+30 {
		t.Fatalf("a refused list invited someone: %d", n)
	}
}

func manyEmails(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "many%d@example.com\n", i)
	}
	return b.String()
}

// Whoever made an invite takes it back while nobody has used it, and nobody else but an Admin does.
func TestAnInviteIsTakenBackByWhoMadeIt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina, ivo := a.addPerson("ina@example.com", false, true), a.addPerson("ivo@example.com", false, true)
	link := a.must(201, a.invite(ina, "typo@example.com"))["url"]
	a.must(201, a.invite(ina, "used@example.com"))
	used := a.must(201, a.invite(ina, "used@example.com"))["url"]
	a.must(201, a.invite(ina, "admins@example.com"))
	a.must(201, a.invite(ivo, "typo@example.com")) // a new link leaves it Ina's
	take := func(cookie, email string) int {
		return a.do("POST", fmt.Sprintf("/api/invites/%v/delete", a.personID(admin, email)), nil, "Cookie", cookie).status
	}
	yours := func(cookie, email string) any { return a.person(cookie, a.personID(admin, email))["yourInvite"] }
	if yours(ina, "typo@example.com") != true || yours(ivo, "typo@example.com") != false || yours(admin, "typo@example.com") != true {
		t.Error("whose invite it is")
	}
	if a.accept(used) != 200 || yours(ina, "used@example.com") != false {
		t.Error("a used invite")
	}
	if s := take(ivo, "typo@example.com"); s != 403 {
		t.Errorf("by another Instructor: %d", s)
	}
	if s := take(ina, "used@example.com"); s != 409 {
		t.Errorf("once used: %d", s)
	}
	if s := take(admin, "used@example.com"); s != 409 {
		t.Errorf("once used, by an Admin: %d", s)
	}
	if r := a.do("POST", "/api/invites/999999/delete", nil, "Cookie", ina); r.status != 404 {
		t.Errorf("nobody: %d", r.status)
	}
	if s := take(ina, "typo@example.com"); s != 202 {
		t.Fatalf("by who made it: %d", s)
	}
	if l := a.lastAudit(); l["action"] != "person.take_back_invite" || l["person"] != "typo@example.com" || l["actor"] != "ina@example.com" {
		t.Errorf("audit line: %v", l)
	}
	if s := take(admin, "admins@example.com"); s != 202 {
		t.Errorf("by an Admin: %d", s)
	}
	eventually(t, "they are gone", func() bool {
		return !slices.ContainsFunc(a.people(admin), func(p map[string]any) bool {
			return p["email"] == "typo@example.com" || p["email"] == "admins@example.com"
		})
	})
	if a.accept(link) == 200 {
		t.Error("the link of an invite taken back still works")
	}
}
