package server_test

import (
	"encoding/json"
	"fmt"
	"testing"
)

// The Arena lists the CTFs a person may take, each open, to come or over by its days for them, with their standing.
func TestTheArenaListsCTFsByTheirDays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	who := a.addPerson("learner@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	a.approvedKali(admin)
	a.publicCourse(admin, "plain", oneFlagCourse())
	a.publicCourse(admin, "always", ctfCourse())
	for slug, days := range map[string][2]string{"now": {dayFrom(-1), dayFrom(1)}, "later": {dayFrom(2), dayFrom(3)}, "over": {dayFrom(-3), dayFrom(-2)}} {
		a.privateCourse(admin, slug, ctfCourse())
		a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{person}, "opensOn": days[0], "closesOn": days[1]}))
	}
	a.privateCourse(admin, "hidden", ctfCourse())
	list := func(cookie, query string) map[string]string {
		t.Helper()
		status, cs := a.list(cookie, "/api/learn/courses"+query)
		if status != 200 {
			t.Fatalf("the list: %d", status)
		}
		out := map[string]string{}
		for _, c := range cs {
			out[c["slug"].(string)] = fmt.Sprint(c["state"], " ", or(c["opensOn"]), " ", or(c["closesOn"]), " ", c["progress"].(map[string]any)["status"])
		}
		return out
	}
	want, _ := json.Marshal(map[string]string{"always": "open - - not_started", "now": "open - " + dayFrom(1) + " not_started",
		"later": "scheduled " + dayFrom(2) + " - not_started", "over": "finished - " + dayFrom(-2) + " not_started"})
	if got, _ := json.Marshal(list(who, "?style=ctf")); string(got) != string(want) {
		t.Errorf("the Arena:\n got %s\nwant %s", got, want)
	}
	if got := list(who, "?style=course&style=exam"); len(got) != 1 || got["plain"] == "" {
		t.Errorf("Learn: %v", got)
	}
	if got := list(who, ""); len(got) != 5 {
		t.Errorf("all: %v", got)
	}
	if got := list(admin, "?style=ctf"); len(got) != 5 {
		t.Errorf("an Admin's: %v", got)
	}
	if a.viewAs(admin, "learner"); len(list(admin, "?style=ctf")) != 1 {
		t.Errorf("an Admin's as a learner: %v", list(admin, "?style=ctf"))
	}
}
