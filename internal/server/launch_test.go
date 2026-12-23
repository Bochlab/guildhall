package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// geoAssigned approves the geology import (three AUs, no Range Unit) as the Course "geo", assigns it to the people
// with these emails, and returns the version's ID.
func (a *app) geoAssigned(admin string, emails ...string) int64 {
	a.t.Helper()
	a.writeCourse("geo", map[string]string{"cmi5.zip": geologyZip(a.t)})
	id := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve geo: %d %v", r.status, r.body)
	}
	if len(emails) > 0 {
		var ids []any
		for _, e := range emails {
			ids = append(ids, a.personID(admin, e))
		}
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": ids}); r.status != 201 {
			a.t.Fatalf("assign geo: %d %v", r.status, r.body)
		}
	}
	return id
}

// launchAU asks to launch AU index of the Course slug; body is the request, nil for the defaults.
func (a *app) launchAU(cookie, slug string, index int, body any) resp {
	a.t.Helper()
	req := map[string]any{"cookiesApart": true} // as a current browser says
	if m, ok := body.(map[string]any); ok {
		maps.Copy(req, m)
	}
	r := a.do("POST", fmt.Sprintf("/api/learn/courses/%s/aus/%d/launch", slug, index), req, "Cookie", cookie)
	if u, _ := r.body["url"].(string); u != "" {
		a.launchers.Store(u, cookie)
	}
	return r
}

// launchState is a launch as its owner reads it.
func (a *app) launchState(cookie string, id any) resp {
	a.t.Helper()
	return a.do("GET", fmt.Sprintf("/api/learn/launches/%v", id), nil, "Cookie", cookie)
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// A Trainee's launch records what the server chose: the version, the AU asked for, an opaque actor that is not their
// email, a registration UUID, the mode and a return to the Course page. The browser gets the launch and its handoff;
// nothing reaches Ludus.
func TestALaunchSendsTheServerChosenIdentity(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1 := a.geoAssigned(admin, "trainee@example.com")
	before := len(a.ludus.Calls())
	r := a.launchAU(trainee, "geo", 1, nil)
	if r.status != 201 || r.body["state"] != "active" || r.body["mode"] != "Normal" || r.body["au"] != 1.0 || r.body["courseId"] != float64(v1) {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	// The browser gets the handoff on the publisher site.
	// Its fields by name, and the url by its shape: the random host and token are not searched for words.
	if fields := slices.Sorted(maps.Keys(r.body)); !slices.Equal(fields, []string{"au", "courseId", "id", "launchMethod", "mode", "state", "url"}) {
		t.Fatalf("the launch answer's fields: %v", fields)
	}
	if u, _ := r.body["url"].(string); !handoffRE.MatchString(u) {
		t.Fatalf("the launch's url: %q", u)
	}
	raw, _ := json.Marshal(r.body)
	if reg, _ := a.regOf(0); leaks(string(raw), reg) != "" {
		t.Fatalf("the launch answer names the registration: %s", raw)
	}
	ls := a.launches()
	if len(ls) != 1 {
		t.Fatalf("%d launches", len(ls))
	}
	l := ls[0]
	if l.course != v1 || l.au != 1 || l.mode != "Normal" || !uuidRE.MatchString(l.reg) || !uuidRE.MatchString(l.actor) || !uuidRE.MatchString(l.session) {
		t.Fatalf("the launch %+v", l)
	}
	said := a.statementsOf("launched")
	b, _ := json.Marshal(said[0].body)
	if acct := said[0].body["actor"].(map[string]any)["account"].(map[string]any); len(said) != 1 || acct["homePage"] != "https://guildhall.invalid/person" ||
		acct["name"] != l.actor || strings.Contains(string(b), "trainee") {
		t.Fatalf("launched: %s", b)
	}
	if got := a.launchState(trainee, r.body["id"]); got.status != 200 || got.body["state"] != "active" {
		t.Fatalf("the launch read back: %d %v", got.status, got.body)
	}
	// Review on request, the same registration.
	if r := a.launchAU(trainee, "geo", 0, map[string]any{"mode": "Review"}); r.status != 201 || r.body["mode"] != "Review" {
		t.Fatalf("Review: %d %v", r.status, r.body)
	}
	if ls := a.launches(); ls[1].mode != "Review" || ls[1].reg != l.reg || ls[1].au != 0 {
		t.Fatalf("the Review launch: %+v", ls[1])
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("launching made %d Ludus calls", n)
	}
}

// regOf is the registration and actor name of the n-th launch, from 0.
func (a *app) regOf(n int) (reg, actor string) {
	a.t.Helper()
	ls := a.launches()
	if n >= len(ls) {
		a.t.Fatalf("launch %d of %d", n, len(ls))
	}
	return ls[n].reg, ls[n].actor
}

// registrations is how many registrations Guildhall holds.
func (a *app) registrations() (n int) {
	a.t.Helper()
	if err := a.pool.QueryRowContext(context.Background(), "SELECT count(*) FROM registrations").Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// One registration per person and version: every AU, Review, an Assignment through a Class beside a direct one, and
// a restart of Guildhall continue it with the same actor. Another Trainee has their own actor and registration. Once moved
// to a new version, their next launch starts a fresh registration with the same actor.
func TestOneRegistrationPerPersonAndVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com", "other@example.com")
	c := a.newClass(admin, "Blue")
	a.joinClass(admin, a.personID(admin, "trainee@example.com"), c.body["id"])
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "classIds": []any{c.body["id"]}}); r.status != 201 {
		t.Fatalf("assign the Class: %d %v", r.status, r.body)
	}
	for _, x := range []struct {
		au   int
		mode string
	}{{0, ""}, {2, ""}, {1, "Review"}} {
		if r := a.launchAU(trainee, "geo", x.au, map[string]any{"mode": x.mode}); r.status != 201 {
			t.Fatalf("launch AU %d: %d %v", x.au, r.status, r.body)
		}
	}
	a.start()
	if r := a.launchAU(trainee, "geo", 0, nil); r.status != 201 {
		t.Fatalf("launch after a restart: %d %v", r.status, r.body)
	}
	reg, actor := a.regOf(0)
	for n := 1; n < 4; n++ {
		if r, ac := a.regOf(n); r != reg || ac != actor {
			t.Fatalf("launch %d: registration %s actor %s, want %s %s", n, r, ac, reg, actor)
		}
	}
	if r := a.launchAU(other, "geo", 0, nil); r.status != 201 {
		t.Fatalf("the other Trainee: %d %v", r.status, r.body)
	}
	if r, ac := a.regOf(4); r == reg || ac == actor {
		t.Fatalf("two people share a registration or actor: %s %s", r, ac)
	}
	// A new version starts fresh: a new registration, the same actor.
	z := zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>new</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(2)"})
	a.writeCourse("geo", map[string]string{"cmi5.zip": z})
	v2 := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.moved(admin, v2, 0, true)
	if r := a.launchAU(trainee, "geo", 0, nil); r.status != 201 || r.body["courseId"] != float64(v2) {
		t.Fatalf("launch v2: %d %v", r.status, r.body)
	}
	if r, ac := a.regOf(5); r == reg || ac != actor {
		t.Fatalf("v2: registration %s actor %s; v1 had %s %s", r, ac, reg, actor)
	}
	if n := a.registrations(); n != 3 {
		t.Fatalf("%d registrations, want 3", n)
	}
}

// Switching AUs ends the earlier launch: one launch is active, with the one open session.
func TestSwitchingAUsEndsTheEarlierLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	first := a.launchAU(trainee, "geo", 0, nil)
	second := a.launchAU(trainee, "geo", 2, nil)
	if first.status != 201 || second.status != 201 {
		t.Fatalf("launches: %v %v", first.body, second.body)
	}
	if r := a.launchState(trainee, first.body["id"]); r.body["state"] != "ended" {
		t.Fatalf("the first launch: %v", r.body)
	}
	if r := a.launchState(trainee, second.body["id"]); r.body["state"] != "active" {
		t.Fatalf("the second launch: %v", r.body)
	}
	if open := a.openLaunches(); len(open) != 1 || open[0].au != 2 {
		t.Fatalf("the open sessions: %+v", open)
	}
}

// Eight tabs launch at once: they take turns in one registration, and exactly one launch, the latest, is active.
func TestRacingTabsLeaveOneActiveLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	const tabs = 8
	results := make(chan resp, tabs)
	for i := 0; i < tabs; i++ {
		go func() {
			results <- a.launchAU(trainee, "geo", i%3, nil)
		}()
	}
	var ids []any
	for i := 0; i < tabs; i++ {
		r := <-results
		if r.status != 201 {
			t.Fatalf("a tab: %d %v", r.status, r.body)
		}
		ids = append(ids, r.body["id"])
	}
	ls := a.launches()
	if len(ls) != tabs || a.registrations() != 1 {
		t.Fatalf("%d launches, %d registrations", len(ls), a.registrations())
	}
	for _, l := range ls {
		if l.reg != ls[0].reg {
			t.Fatalf("two registrations: %s %s", l.reg, ls[0].reg)
		}
	}
	active := 0
	for _, id := range ids {
		if a.launchState(trainee, id).body["state"] == "active" {
			active++
		}
	}
	if open := a.openLaunches(); active != 1 || len(open) != 1 || open[0] != ls[tabs-1] {
		t.Fatalf("%d active launches, open %+v, latest %+v", active, open, ls[tabs-1])
	}
	if n := len(a.statementsOf("abandoned")); n != tabs-1 {
		t.Fatalf("%d sessions abandoned", n)
	}
}

// Each Exam sitting has its own registration: a retake through a new Assignment does not continue the first sitting's.
// Between them, with the first sitting's day over, nothing launches.
func TestEachExamSittingHasItsOwnRegistration(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	a.examAssigned(admin, tid, dayFrom(0), dayFrom(0))
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 201 {
		t.Fatalf("launch in the first sitting: %d %v", r.status, r.body)
	}
	a.advance(24 * time.Hour)
	made := len(a.launches())
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 409 {
		t.Fatalf("launch after the sitting's day: %d %v", r.status, r.body)
	}
	if n := len(a.launches()); n != made {
		t.Fatalf("a refused launch was made: %d, had %d", n, made)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(1), "closesOn": dayFrom(2)}); r.status != 201 {
		t.Fatalf("assign the retake: %d %v", r.status, r.body)
	}
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 201 {
		t.Fatalf("launch in the retake: %d %v", r.status, r.body)
	}
	first, actor := a.regOf(0)
	if second, ac := a.regOf(1); second == first || ac != actor {
		t.Fatalf("the retake: registration %s actor %s; the first sitting %s %s", second, ac, first, actor)
	}
}

// A sitting ended early, then signed off, while its window is still open launches nothing; a retake through a new
// Assignment then has its own registration with the same actor.
func TestAnEndedOrSignedOffSittingLaunchesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	_, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 201 {
		t.Fatalf("launch in the sitting: %d %v", r.status, r.body)
	}
	if r := a.endExam(admin, asg, tid); r.status/100 != 2 {
		t.Fatalf("end the sitting: %d %v", r.status, r.body)
	}
	made := len(a.launches())
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 409 {
		t.Fatalf("launch in the ended sitting: %d %v", r.status, r.body)
	}
	if r := a.signOff(admin, asg, tid, "failed", ""); r.status != 204 {
		t.Fatalf("sign off: %d %v", r.status, r.body)
	}
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 409 {
		t.Fatalf("launch in the signed-off sitting: %d %v", r.status, r.body)
	}
	if n := len(a.launches()); n != made {
		t.Fatalf("a refused launch was made: %d, had %d", n, made)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign the retake: %d %v", r.status, r.body)
	}
	if r := a.launchAU(trainee, "exam", 0, nil); r.status != 201 {
		t.Fatalf("launch in the retake: %d %v", r.status, r.body)
	}
	first, actor := a.regOf(0)
	if second, ac := a.regOf(1); second == first || ac != actor {
		t.Fatalf("the retake: registration %s actor %s; the first sitting %s %s", second, ac, first, actor)
	}
}

// A launch the person may not make is not made: not signed in, a Private Course not assigned to them, an Assignment not
// open yet or closed, a retired Course, an Exam before its day, an AU the package does not have, a mode cmi5 does not
// know. An Assignment that closes today and one through a Class do launch. Nobody reads another person's launch.
func TestClosedAccessMakesNoLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	people := map[string]string{}
	for _, p := range []string{"unassigned", "early", "late", "today", "class", "retired", "exam"} {
		people[p] = a.addPerson(p+"@example.com", false, false)
	}
	a.geoAssigned(admin)
	id := func(p string) any { return a.personID(admin, p+"@example.com") }
	for p, days := range map[string][2]string{"early": {dayFrom(1), dayFrom(2)}, "late": {dayFrom(-3), dayFrom(-1)}, "today": {dayFrom(-3), dayFrom(0)}} {
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{id(p)}, "opensOn": days[0], "closesOn": days[1]}); r.status != 201 {
			t.Fatalf("assign %s: %d %v", p, r.status, r.body)
		}
	}
	c := a.newClass(admin, "Blue")
	a.joinClass(admin, id("class"), c.body["id"])
	a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "classIds": []any{c.body["id"]}})
	a.writeCourse("old", map[string]string{"cmi5.zip": geologyZip(t)})
	old := a.submitFolder(admin, "old")
	a.approveCourse(admin, old)
	a.assign(admin, map[string]any{"kind": "course", "slug": "old", "personIds": []any{id("retired")}})
	if r := a.do("POST", fmt.Sprintf("/api/courses/%d/retire", old), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	a.examAssigned(admin, id("exam"), dayFrom(1), dayFrom(1))
	mine := a.launchAU(people["today"], "geo", 0, nil)
	if mine.status != 201 {
		t.Fatalf("an Assignment closing today: %d %v", mine.status, mine.body)
	}
	if r := a.launchAU(people["class"], "geo", 0, nil); r.status != 201 {
		t.Fatalf("an Assignment through a Class: %d %v", r.status, r.body)
	}
	ludus, made := len(a.ludus.Calls()), len(a.launches())
	for _, c := range []struct {
		name, who, slug string
		au              int
		body            map[string]any
		status          int
	}{
		{"not signed in", "", "geo", 0, nil, 401},
		{"unassigned", "unassigned", "geo", 0, nil, 404},
		{"not open yet", "early", "geo", 0, nil, 409},
		{"closed", "late", "geo", 0, nil, 409},
		{"retired", "retired", "old", 0, nil, 409},
		{"an Exam before its day", "exam", "exam", 0, nil, 409},
		{"no such AU", "today", "geo", 3, nil, 404},
		{"an unknown mode", "today", "geo", 0, map[string]any{"mode": "Normal "}, 400},
	} {
		if r := a.launchAU(people[c.who], c.slug, c.au, c.body); r.status != c.status {
			t.Fatalf("%s: %d %v", c.name, r.status, r.body)
		}
	}
	for _, path := range []string{"/api/learn/courses/geo/aus/-1/launch", "/api/learn/courses/geo/aus/x/launch"} {
		if r := a.do("POST", path, map[string]any{}, "Cookie", people["today"]); r.status != 404 {
			t.Fatalf("%s: %d %v", path, r.status, r.body)
		}
	}
	if n := len(a.launches()); n != made {
		t.Fatalf("refused launches were made: %d, had %d", n, made)
	}
	if r := a.launchState(people["class"], mine.body["id"]); r.status != 404 {
		t.Fatalf("another person's launch: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Calls()) - ludus; n != 0 {
		t.Fatalf("%d Ludus calls", n)
	}
}

// Access is checked again once the launch has its turn, with the person as they are then: an Assignment removed, an
// unassigned Instructor's role taken away, the person disabled, or their Assignment's last day over while the launch
// waits refuses it, and nothing is recorded.
func TestAccessLostWhileALaunchWaitsRefusesIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		instructor bool
		closes     string // the Assignment's last day, "" for none
		change     func(a *app, admin string, person, asg any)
		status     int
	}{
		"Assignment removed": {false, "", func(a *app, admin string, _, asg any) {
			if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg), nil, "Cookie", admin); r.status != 204 {
				a.t.Fatalf("remove the Assignment: %d %v", r.status, r.body)
			}
		}, 404},
		"Instructor no more": {true, "", func(a *app, admin string, person, _ any) {
			if r := a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"isInstructor": false}, "Cookie", admin); r.status != 200 {
				a.t.Fatalf("take the Instructor role: %d %v", r.status, r.body)
			}
		}, 404},
		"disabled": {false, "", func(a *app, admin string, person, _ any) {
			if r := a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
				a.t.Fatalf("disable: %d %v", r.status, r.body)
			}
		}, 401},
		// Nothing was started yet, so it is no Course they may go on with.
		"Course retired": {false, "", func(a *app, admin string, _, _ any) {
			vs := a.courseVersions(admin, "geo")
			a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", vs[len(vs)-1]["id"]), map[string]any{}, "Cookie", admin))
		}, 409},
		"last day over": {false, dayFrom(0), func(a *app, _ string, _, _ any) { a.advance(24 * time.Hour) }, 409},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := noSweepApp(t)
			admin := a.adminCookie()
			cookie := a.addPerson("someone@example.com", false, c.instructor)
			person := a.personID(admin, "someone@example.com")
			a.geoAssigned(admin)
			var asg any
			if !c.instructor {
				body := map[string]any{"kind": "course", "slug": "geo", "personIds": []any{person}}
				if c.closes != "" {
					body["opensOn"], body["closesOn"] = dayFrom(-1), c.closes
				}
				r := a.assign(admin, body)
				if r.status != 201 {
					t.Fatalf("assign: %d %v", r.status, r.body)
				}
				asg = r.body["id"]
			}
			reached, release := a.holdQuery("turn")
			done := make(chan resp, 1)
			go func() { done <- a.launchAU(cookie, "geo", 0, nil) }()
			<-reached
			c.change(a, admin, person, asg)
			release()
			if r := <-done; r.status != c.status {
				t.Fatalf("the waiting launch: %d %v", r.status, r.body)
			}
			if ls := a.launches(); len(ls) != 0 {
				t.Fatalf("the refused launch was made: %v", ls)
			}
		})
	}
}

// A class launches at once, each person in their own registration: every launch goes through, none waiting
// forever for a connection or its turn to write.
func TestAClassLaunchingAtOnceIsServed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	var cookies, emails []string
	for i := range 6 {
		e := fmt.Sprintf("t%d@example.com", i)
		cookies, emails = append(cookies, a.addPerson(e, false, false)), append(emails, e)
	}
	a.geoAssigned(admin, emails...)
	results := make(chan resp, len(cookies))
	for _, c := range cookies {
		go func() { results <- a.launchAU(c, "geo", 0, nil) }()
	}
	for range cookies {
		select {
		case r := <-results:
			if r.status != 201 {
				t.Fatalf("a launch: %d %v", r.status, r.body)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("launches are stuck")
		}
	}
	if n := a.registrations(); n != len(cookies) {
		t.Fatalf("%d registrations", n)
	}
}
