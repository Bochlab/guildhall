package server_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// foundIn is what a search in a long list says: how many it finds of how many, and what name reads of each row it sends.
func (a *app) foundIn(cookie, path string, name func(map[string]any) string) string {
	a.t.Helper()
	p := a.page(cookie, path)
	if x, ok := p["ranges"].(map[string]any); ok {
		p = x
	}
	var names []string
	for _, x := range p["items"].([]any) {
		names = append(names, name(x.(map[string]any)))
	}
	return fmt.Sprintf("%v of %v: %s", p["found"], p["total"], strings.Join(names, " "))
}

// The long lists come in pages, and the search and the filters of them are the server's.
func TestTheLongListsComeInPages(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	a.approvedCourse(admin)
	instructor := a.addPerson("teacher@example.com", false, true)
	soc := a.must(201, a.newClass(admin, "Night shift"))["id"]
	var ids []any
	for i := range 60 {
		email := fmt.Sprintf("p%02d@example.com", i)
		a.sql(`INSERT INTO people (email, password_hash) VALUES ($1, '')`, email)
		ids = append(ids, a.personID(admin, email))
	}
	a.joinClass(admin, ids[7].(float64), soc)

	email := func(p map[string]any) string { return p["email"].(string) }
	if p := a.page(admin, "/api/people/page"); len(p["items"].([]any)) != 50 || p["found"] != 62.0 || p["total"] != 62.0 {
		t.Fatalf("the first page of people: %d of %v", len(p["items"].([]any)), p["found"])
	}
	for path, want := range map[string]string{
		"/api/people/page?search=%20P0&limit=2":  "10 of 62: p00@example.com p01@example.com",
		"/api/people/page?search=night+shift":    "1 of 62: p07@example.com",
		"/api/people/page?search=instructor":     "1 of 62: teacher@example.com",
		"/api/people/page?search=nobody":         "0 of 62: ",
		"/api/people/page?only=x&search=p59":     "1 of 62: p59@example.com",
		"/api/people/page?limit=0":               "62 of 62: ",
		"/api/people/page?limit=-1&search=p59":   "1 of 62: p59@example.com",
		"/api/people/page?search=%25&limit=1000": "0 of 62: ",
	} {
		if got := a.foundIn(instructor, path, email); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}

	// What is over has a filter of its own, and a row says how many people it reaches, not who they are.
	a.must(201, a.assign(admin, map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": ids[:3], "dueOn": dayFrom(-1)}))
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "good", "classIds": []any{soc}}))
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "good", "personIds": ids[4:5], "opensOn": dayFrom(-9), "closesOn": dayFrom(-1)}))
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "good", "personIds": ids[5:6], "opensOn": dayFrom(3)}))
	row := func(x map[string]any) string {
		as := x["assignment"].(map[string]any)
		if len(as["people"].([]any)) != 0 {
			t.Errorf("a row lists its people: %v", as["people"])
		}
		return fmt.Sprintf("%v/%v/%v/%v", as["slug"], x["people"], x["pastDue"], x["email"])
	}
	kali, linux := "kali-desktop/3/3/<nil>", "good/1/0/"
	for path, want := range map[string]string{
		"/api/assignments/page?only=current":             "3 of 4: " + linux + "p05@example.com " + linux + "p07@example.com " + kali,
		"/api/assignments/page?only=closed":              "1 of 4: " + linux + "p04@example.com",
		"/api/assignments/page?search=P02":               "1 of 4: " + kali,
		"/api/assignments/page?search=range+design":      "1 of 4: " + kali,
		"/api/assignments/page?search=night":             "1 of 4: " + linux + "p07@example.com",
		"/api/assignments/page?search=p04&only=current":  "0 of 4: ",
		"/api/assignments/page?search=good&limit=1":      "3 of 4: " + linux + "p05@example.com",
		"/api/assignments/page?search=admin&only=closed": "1 of 4: " + linux + "p04@example.com",
	} {
		if got := a.foundIn(instructor, path, row); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	if c := a.page(admin, "/api/assignments/page?search=nothing")["counts"]; fmt.Sprint(c) != "map[closed:1 current:3]" {
		t.Errorf("the filters count %v, whatever is searched for", c)
	}
	for _, c := range a.classes(admin) {
		if got := fmt.Sprint(c["assigned"]); !strings.Contains(got, "alone:true") {
			t.Errorf("what is assigned to the Class alone: %s", got)
		}
	}

	// Each Course and Range design is there once, whatever its versions.
	again := goodCourse()
	again["one.md"] = "Do it again."
	a.writeCourse("good", again)
	a.must(200, a.submitCourse(admin, "good"))
	shown := func(x map[string]any) string {
		return fmt.Sprintf("%v/%v/%t", x["shown"].(map[string]any)["slug"], x["shown"].(map[string]any)["status"], x["newer"] != nil)
	}
	for path, want := range map[string]string{
		"/api/blueprints/page?only=approved":             "1 of 7: kali-desktop/approved/false",
		"/api/blueprints/page?only=candidate&search=AD-": "1 of 7: ad-basic/candidate/false",
		"/api/blueprints/page?only=retired":              "0 of 7: ",
		"/api/courses/page?search=release+coming":        "1 of 1: good/approved/true",
		"/api/courses/page?published=1&search=approved":  "1 of 1: good/approved/true",
	} {
		if got := a.foundIn(instructor, path, shown); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	if r := a.page(admin, "/api/courses/page")["items"].([]any)[0].(map[string]any)["ranks"]; fmt.Sprint(r) == "map[]" {
		t.Errorf("a Course's Range Units have no Rank")
	}

	// Everyone's Ranges are an Admin's page. The list each person reads on every page is of their own, an Admin's too.
	a.launch(instructor, map[string]any{"blueprintId": a.publishedDesign(admin, "kali-desktop")["id"]})
	owner := func(x map[string]any) string { return x["owner"].(string) }
	if got := a.foundIn(admin, "/api/ranges/page?search=teacher", owner); got != "1 of 2: teacher@example.com" {
		t.Errorf("everyone's Ranges: %q", got)
	}
	if _, own := a.list(admin, "/api/ranges"); len(own) != 1 || own[0]["owner"] != adminEmail { // the test of the design's release
		t.Errorf("an Admin's own Ranges: %v", own)
	}

	// A page may follow what it shows of a list: what is written about the rest is no news to it.
	news := a.events("/api/events?on="+url.QueryEscape("/api/people/page?search=p0&limit=50"), admin)
	if m := <-news; !strings.Contains(m, "search=p0") {
		t.Fatalf("a page of a list: %s", m)
	}
	time.Sleep(1500 * time.Millisecond)
	a.joinClass(admin, ids[40].(float64), soc)
	quiet(t, news, 5*time.Second)
	a.joinClass(admin, ids[3].(float64), soc)
	select {
	case <-news:
	case <-time.After(10 * time.Second):
		t.Fatal("a page is not told of a change to what it shows")
	}
}
