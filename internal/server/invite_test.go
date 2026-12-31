package server_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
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
	list := "name,email\nFree,free@example.com\nTaken,taken@example.com\nNobody,\nIna,ina@example.com\n"
	for i := range 30 {
		list += fmt.Sprintf("Person %d,new%d@example.com\n", i, i)
	}
	before := len(a.people(admin))

	r, ps := a.inviteList(ina, map[string]any{"list": list, "classId": soc, "check": true})
	if r.status != 200 || len(ps) != 33 || r.body["expiresAt"] != nil || fmt.Sprint(r.body["wrong"]) != "[map[line:4 text:Nobody, why:no email address]]" {
		t.Fatalf("the check: %d %v", r.status, r.body)
	}
	if n := len(a.people(admin)); n != before || members(a.classes(admin)["SOC"]) != "" {
		t.Fatalf("the check changed something: %d people, were %d", n, before)
	}
	same := func(p map[string]any, state string, link, joins bool) {
		t.Helper()
		if p["state"] != state || p["link"] != link || p["joins"] != joins || p["why"] != nil {
			t.Errorf("%v: want %s, link %v, joins %v", p, state, link, joins)
		}
	}
	for _, check := range []bool{true, false} {
		if !check {
			r, ps = a.inviteList(ina, map[string]any{"list": list, "classId": soc})
		}
		same(ps["new7@example.com"], "new", true, true)
		same(ps["free@example.com"], "account", false, true)
		same(ps["taken@example.com"], "account", false, true) // in another's Class, which they keep
		if fmt.Sprint(ps["taken@example.com"]["in"]) != "[Other]" {
			t.Errorf("where they are: %v", ps["taken@example.com"])
		}
		if p := ps["ina@example.com"]; p["joins"] != false || p["why"] != "They teach this Class." {
			t.Errorf("who teaches the Class: %v", p)
		}
	}
	if r.status != 201 || r.body["expiresAt"] == nil || len(a.people(admin)) != before+30 {
		t.Fatalf("the invite: %d, %d people", r.status, len(a.people(admin)))
	}
	if in := strings.Split(members(a.classes(admin)["SOC"]), ","); len(in) != 32 || members(a.classes(admin)["Other"]) != "taken@example.com" {
		t.Fatalf("in the Class: %v, in the other: %v", in, a.classes(admin)["Other"])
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
	// Whoever holds a link gets the account, so another Instructor makes no new one: not while it works, nor once it ran out.
	refused := func(state string) {
		t.Helper()
		if _, ps := a.inviteList(ivo, map[string]any{"list": "typo@example.com", "renew": true}); ps["typo@example.com"]["state"] != state ||
			ps["typo@example.com"]["renews"] != false || ps["typo@example.com"]["link"] != false || ps["typo@example.com"]["url"] != nil {
			t.Errorf("a new link for another's %s invite: %v", state, ps)
		}
	}
	refused("open")
	a.sql("UPDATE people SET invite_expires_at = $1 WHERE email = $2", time.Now().Add(-time.Hour), "typo@example.com")
	refused("expired")
	link = a.must(201, a.invite(admin, "typo@example.com"))["url"] // an Admin's new link leaves it Ina's
	a.sql("UPDATE people SET disabled = true WHERE email = $1", "typo@example.com")
	if p := a.must(201, a.invite(ina, "typo@example.com")); p["state"] != "disabled" || p["link"] != false {
		t.Errorf("a link that would not work: %v", p)
	}
	a.sql("UPDATE people SET disabled = false WHERE email = $1", "typo@example.com")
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
	// The job that removes them writes its own line, before or after.
	if l := a.auditOf("person.take_back_invite"); len(l) != 1 || l[0]["person"] != "typo@example.com" || l[0]["actor"] != "ina@example.com" {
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

// Someone may use their invite at the very moment it is renewed or taken back. They then have an account like any other:
// the rest of the list still goes through, and nothing removes them.
func TestAnInviteUsedMeanwhileStays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	class := int64(a.must(201, a.newClass(admin, "SOC"))["id"].(float64))
	a.must(201, a.invite(admin, "ana@example.com"))
	q := db.New(a.pool)
	boss, err := q.GetPersonByEmail(t.Context(), adminEmail)
	if err != nil {
		t.Fatal(err)
	}
	late := func(_ context.Context, email string) (string, db.Person, error) {
		if email == "ana@example.com" {
			return "", db.Person{}, identity.ErrHasAccount
		}
		return "", db.Person{}, fmt.Errorf("nobody else is on the list: %s", email)
	}
	got, err := catalog.New(a.pool, nil, nil).Invite(t.Context(), catalog.As(boss), []string{"ana@example.com"}, catalog.Invitation{ClassID: class, Renew: true}, late)
	if err != nil || len(got) != 1 || got[0].State != "account" || got[0].Link || !got[0].Joins || members(a.classes(admin)["SOC"]) != "ana@example.com" {
		t.Fatalf("renewed: %v %+v", err, got)
	}
	a.addPerson("ben@example.com", false, false)
	ben := int64(a.personID(admin, "ben@example.com").(float64))
	a.write(func(q *db.Queries) error {
		if n, err := q.MarkInvitedDeleting(t.Context(), ben); err != nil || n != 0 {
			return fmt.Errorf("taken back: %d %w", n, err)
		}
		return nil
	})
}

// Whom an Instructor invited and the Classes they made are no learning records: the Instructor can go, and both stay.
func TestAnInstructorWhoInvitedAClassCanBeDeleted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina := a.addPerson("ina@example.com", false, true)
	class := a.must(201, a.newClass(ina, "SOC"))["id"]
	if r, _ := a.inviteList(ina, map[string]any{"list": "ana@example.com", "classId": class}); r.status != 201 {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}
	id := a.personID(admin, "ina@example.com")
	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", id), map[string]any{}, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	eventually(t, "she is gone", func() bool {
		return !slices.ContainsFunc(a.people(admin), func(p map[string]any) bool { return p["email"] == "ina@example.com" })
	})
	if members(a.classes(admin)["SOC"]) != "ana@example.com" {
		t.Fatal("the Class or who is in it went with her")
	}
}

// An invite is the word of whoever made it: it works while they may still invite, and whoever invites the person again
// takes it over.
func TestAnInviteEndsWithTheRightToInvite(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ina := a.addPerson("ina@example.com", false, true)
	id := a.personID(admin, "ina@example.com")
	token := func(cookie, email string) string {
		_, token, _ := strings.Cut(a.must(201, a.invite(cookie, email))["url"].(string), "#")
		return token
	}
	accept := func(token string) int {
		return a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass}).status
	}
	ana, ben := token(ina, "ana@example.com"), token(ina, "ben@example.com")
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": false}, "Cookie", admin))
	if s := accept(ana); s != 403 {
		t.Fatalf("an invite of someone who is no Instructor any more: %d", s)
	}
	if s := accept(token(admin, "ana@example.com")); s != 200 {
		t.Fatalf("the Admin's invite of the same person: %d", s)
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": true, "disabled": true}, "Cookie", admin))
	if s := accept(ben); s != 403 {
		t.Fatalf("an invite of someone disabled: %d", s)
	}
	// Another Instructor makes the link again without being asked to renew it, and it is theirs from then on.
	joe := a.addPerson("joe@example.com", false, true)
	r, _ := a.inviteList(joe, map[string]any{"list": "ben@example.com"})
	made := a.must(201, r)["people"].([]any)[0].(map[string]any)
	_, ben, _ = strings.Cut(fmt.Sprint(made["url"]), "#")
	if s := accept(ben); made["state"] != "expired" || s != 200 {
		t.Fatalf("the next Instructor's invite of the same person: %d %v", s, made)
	}
}

// A link works for 14 days, or as many as whoever makes it asks for, up to 30.
func TestAnInviteLastsAsLongAsAsked(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	for days, want := range map[any]int{nil: 14, 1: 1, 30: 30} {
		req := map[string]any{"list": fmt.Sprintf("d%d@example.com", want)}
		if days != nil {
			req["days"] = days
		}
		r, _ := a.inviteList(admin, req)
		at, err := time.Parse(time.RFC3339, fmt.Sprint(r.body["expiresAt"]))
		if off := time.Until(at) - time.Duration(want)*24*time.Hour; r.status != 201 || err != nil || off.Abs() > 2*time.Hour { // a clock change is an hour
			t.Errorf("%v days: %d, until %v", days, r.status, r.body["expiresAt"])
		}
	}
	for _, days := range []int{-1, 31} {
		if r, _ := a.inviteList(admin, map[string]any{"list": "no@example.com", "days": days}); r.status != 400 || !strings.Contains(fmt.Sprint(r.body["error"]), "1 to 30 days") {
			t.Errorf("%d days: %d %v", days, r.status, r.body)
		}
	}
}
