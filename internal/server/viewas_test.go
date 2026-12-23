package server_test

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/server"
)

func (a *app) viewAs(cookie, role string) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("POST", "/api/view-as", map[string]string{"role": role}, "Cookie", cookie))
}

// whoami is what /api/me says of the rights of who asks.
func (a *app) whoami(header, value string) string {
	a.t.Helper()
	m := a.must(200, a.do("GET", "/api/me", nil, header, value))
	return fmt.Sprintf("%v as %q: %v", m["roles"], m["viewAs"], m["sites"])
}

const everything = `[learner instructor author admin] as "": [learn arena teach forge admin]`

// all is a person with every role, and a second login of theirs.
func (a *app) all(email string) (cookie, second string) {
	a.t.Helper()
	cookie = a.addPerson(email, true, true)
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", true, email)
	return cookie, a.signIn(email)
}

func (a *app) signIn(email string) string {
	a.t.Helper()
	r := a.do("POST", "/api/login", map[string]string{"email": email, "password": adminPass})
	a.must(200, r)
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
}

// In a role a person is refused every route that role is refused, by the same table, and nothing but that login changes.
func TestARoleOpensWhatThatRoleMayAndNoMore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	cookie, other := a.all("all@example.com")
	key := a.key(cookie)
	hole := regexp.MustCompile(`\{[^}]*\}`)
	for role, sites := range map[string]string{"learner": "[learn arena]", "instructor": "[learn arena teach]", "author": "[learn arena forge]"} {
		m := a.viewAs(cookie, role)
		if m["isAdmin"] != false || m["isInstructor"] != (role == "instructor") || m["isAuthor"] != (role == "author") {
			t.Errorf("rights as %s: %v", role, m)
		}
		if got, want := a.whoami("Cookie", cookie), fmt.Sprintf("[learner instructor author admin] as %q: %s", role, sites); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
		for _, route := range server.Routes() {
			if strings.Fields(rights[route])[slices.Index(roles, role)] != "x" {
				continue
			}
			method, path, ok := strings.Cut(route, " ")
			if !ok {
				method, path = "GET", route
			}
			if r := a.do(method, hole.ReplaceAllString(path, "1"), nil, "Cookie", cookie); r.status != 403 {
				t.Errorf("%s as %s: %d %v", route, role, r.status, r.body)
			}
		}
		if got := a.whoami("Cookie", other); got != everything {
			t.Errorf("the other login: %s", got)
		}
		if got := a.whoami("Authorization", "Bearer "+key); got != everything {
			t.Errorf("the API key: %s", got)
		}
	}
	if m := a.viewAs(cookie, "admin"); m["isAdmin"] != true || len(m["sites"].([]any)) != 5 {
		t.Errorf("as admin: %v", m)
	}
	if a.viewAs(cookie, ""); a.whoami("Cookie", cookie) != everything {
		t.Errorf("back again: %s", a.whoami("Cookie", cookie))
	}
	// It ends with the login.
	a.viewAs(cookie, "learner")
	a.must(204, a.do("POST", "/api/logout", nil, "Cookie", cookie))
	if a.stillIn(cookie) || a.whoami("Cookie", a.signIn("all@example.com")) != everything {
		t.Error("a new sign-in does not start with all rights")
	}
}

func TestNobodySwitchesToARoleTheyDoNotHave(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	who := a.addPerson("instructor@example.com", false, true)
	a.viewAs(who, "learner")
	was := a.whoami("Cookie", who)
	for _, role := range []string{"admin", "author", "Admin", "staff"} {
		if r := a.do("POST", "/api/view-as", map[string]string{"role": role}, "Cookie", who); r.status != 400 {
			t.Errorf("as %s: %d %v", role, r.status, r.body)
		}
	}
	if got := a.whoami("Cookie", who); got != was {
		t.Errorf("a refused switch changed %s to %s", was, got)
	}
	// A role taken away while they work in it leaves a learner, and gives back no other role by itself.
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", true, "instructor@example.com")
	a.viewAs(who, "instructor")
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "instructor@example.com")), map[string]any{"isAuthor": true}, "Cookie", admin))
	if got := a.whoami("Cookie", who); got != `[learner author] as "learner": [learn arena]` {
		t.Errorf("the role is gone: %s", got)
	}
}

// An Admin without the other roles may still work in each of them.
func TestAnAdminWorksInAnyRole(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	if got := a.whoami("Cookie", admin); got != everything {
		t.Errorf("an Admin: %s", got)
	}
	for role, sites := range map[string]string{"instructor": "[learn arena teach]", "author": "[learn arena forge]"} {
		if m := a.viewAs(admin, role); fmt.Sprint(m["sites"]) != sites || m["isAdmin"] != false {
			t.Errorf("as %s: %v", role, m)
		}
	}
}

// Whoever sat an Exam does not sign it off, in no role of theirs, unless the install does without a second person.
func TestNobodySignsOffTheirOwnExam(t *testing.T) {
	t.Parallel()
	for _, second := range []bool{true, false} {
		t.Run(fmt.Sprint("a second person: ", second), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			own, _ := a.all("own@example.com") // guildhallp2
			other := a.addPerson("other@example.com", false, true)
			person := a.personID(admin, "own@example.com")
			course, asg := a.examAssigned(admin, person, dayFrom(0), dayFrom(1))
			a.secondPerson(second)
			a.viewAs(own, "learner")
			a.examTaken(admin, own, course, person)
			if r := a.signOff(own, asg, person, "passed", ""); r.status != 403 {
				t.Fatalf("as a learner: %d %v", r.status, r.body)
			}
			if !second {
				a.viewAs(own, "instructor")
				if why := a.must(200, a.review(own, asg, person))["whyNot"]; why != nil {
					t.Errorf("the page says %v", why)
				}
				if told := a.must(200, a.review(own, asg, person))["couldRead"]; told != "is an Admin and could read this Exam's answers" {
					t.Errorf("about their own Exam the page says %v", told)
				}
				a.must(204, a.signOff(own, asg, person, "passed", ""))
				return
			}
			for _, role := range []string{"instructor", "admin", ""} {
				a.viewAs(own, role)
				if why := fmt.Sprint(a.must(200, a.review(own, asg, person))["whyNot"]); !strings.Contains(why, "you sat this Exam") {
					t.Errorf("the page as %q says %s", role, why)
				}
				for _, result := range []string{"passed", "failed"} {
					if r := a.signOff(own, asg, person, result, ""); r.status != 403 || !strings.Contains(fmt.Sprint(r.body["error"]), "you sat this Exam") {
						t.Errorf("%s as %q: %d %v", result, role, r.status, r.body)
					}
				}
			}
			if why := a.must(200, a.review(other, asg, person))["whyNot"]; why != nil {
				t.Errorf("another Instructor reads %v", why)
			}
			a.must(204, a.signOff(other, asg, person, "passed", "Well done"))
			// They read what was decided in every role of theirs: in a staff role beside the Exam as all staff see it.
			for role, field := range map[string]string{"learner": "exam", "author": "exam", "instructor": "signed", "admin": "signed", "": "signed"} {
				a.viewAs(own, role)
				c := a.must(200, a.do("GET", "/api/learn/courses/exam", nil, "Cookie", own))
				if said, _ := c[field].(map[string]any); said["note"] != "Well done" || (c["exam"] == nil) != (field == "signed") || (c["signed"] == nil) != (field == "exam") {
					t.Errorf("as %q the Exam's page says %v and %v", role, c["exam"], c["signed"])
				}
			}
			if c := a.must(200, a.do("GET", "/api/learn/courses/exam", nil, "Cookie", other)); c["signed"] != nil {
				t.Errorf("the signer's own page says %v", c["signed"])
			}
		})
	}
}

// Staff may sit an Exam and read its answers in between, in more ways than Guildhall could close. So whoever signs it off is
// told, and the audit keeps that they were.
func TestTheSignerIsToldThatStaffCouldReadTheAnswers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	maya := a.addPerson("maya@example.com", false, true) // guildhallp2
	a.addPerson("plain@example.com", false, false)
	other := a.addPerson("other@example.com", false, true)
	person, plain := a.personID(admin, "maya@example.com"), a.personID(admin, "plain@example.com")
	course, asg := a.examAssigned(admin, person, dayFrom(0), dayFrom(1))
	asg2 := a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{plain}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}))["id"]
	a.secondPerson(true)

	// As a learner she answers wrong, reads the answer as an Instructor, and passes as a learner.
	a.viewAs(maya, "learner")
	a.examUnitDeployed(maya, "guildhallp2", "one")
	a.examUnitDeployed(maya, "guildhallp2", "two")
	a.must(202, a.submitUnit(maya, "exam", "two", map[string]string{"fixed": "nope"}))
	a.viewAs(maya, "instructor")
	eventually(t, "her own Attempt with what was expected", func() bool {
		return strings.Contains(fmt.Sprint(a.traineeUnits(maya, course, person)), "expected:abc")
	})
	a.viewAs(maya, "learner")
	for _, unit := range []string{"two", "one"} {
		a.must(202, a.submitUnit(maya, "exam", unit, map[string]string{"fixed": "abc"}))
	}
	a.endExam(admin, asg2, plain)

	const told = "is an Instructor and could read this Exam's answers"
	if got := a.must(200, a.review(other, asg, person))["couldRead"]; got != told {
		t.Errorf("the review says %v", got)
	}
	if got, ok := a.must(200, a.review(other, asg2, plain))["couldRead"]; ok {
		t.Errorf("a learner's review says %v", got)
	}
	_, list := a.reviews(other)
	if len(list) != 2 {
		t.Fatalf("the queue: %v", list)
	}
	for _, r := range list {
		if want := map[any]any{person: told, plain: nil}[r["personId"]]; r["couldRead"] != want {
			t.Errorf("the queue says %v of %v", r["couldRead"], r["email"])
		}
	}
	eventually(t, "the sign-off", func() bool { return a.signOff(other, asg, person, "passed", "").status == 204 })
	a.must(204, a.signOff(other, asg2, plain, "failed", ""))
	events := a.auditEvents(admin, url.Values{"action": {"exam.signoff"}}) // the last first
	if len(events) != 2 || events[1]["reason"] != "the person "+told || events[0]["reason"] != nil {
		t.Errorf("the audit: %v", events)
	}
}

// A staff role counts from the Exam's first launch on, also once it is lost, and so does a hand in the Exam. What the
// signer was told stays.
func TestTheSignerIsToldOfRolesLostAndOfItsMakers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	maker := a.author("maker@example.com")
	a.privateCourse(maker, "exam", examCourse())
	id := map[string]any{"maker": a.personID(admin, "maker@example.com")}
	for _, who := range []string{"before", "during", "committer", "after"} {
		a.addPerson(who+"@example.com", false, false)
		id[who] = a.personID(admin, who+"@example.com")
	}
	a.sql("UPDATE revisions SET commit_emails = $1", "someone@example.com\ncommitter@example.com")
	instructor := func(who string, is bool) {
		a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id[who]), map[string]any{"isInstructor": is}, "Cookie", admin))
	}
	instructor("maker", false)
	instructor("before", true)
	instructor("before", false)
	asg := a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": slices.Collect(maps.Values(id)), "opensOn": dayFrom(0), "closesOn": dayFrom(1)}))["id"]
	for who := range id {
		a.endExam(admin, asg, id[who])
	}
	instructor("during", true)
	instructor("during", false)
	a.must(204, a.signOff(admin, asg, id["after"], "failed", ""))
	instructor("after", true)
	for who, want := range map[string]any{
		"maker": "helped to make this Exam and could read its answers", "committer": "helped to make this Exam and could read its answers",
		"during": "was an Instructor during this Exam and could read its answers", "before": nil, "after": nil,
	} {
		if got := a.must(200, a.review(admin, asg, id[who]))["couldRead"]; got != want {
			t.Errorf("%s: %v, want %v", who, got, want)
		}
	}
	a.must(204, a.signOff(admin, asg, id["during"], "failed", ""))
	if got := a.must(200, a.review(admin, asg, id["during"]))["couldRead"]; got != "was an Instructor during this Exam and could read its answers" {
		t.Errorf("signed off: %v", got)
	}
}

// The one Admin works as a learner, changes nobody's roles there, and has the way back.
func TestTheLastAdminIsNotLockedOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	self := fmt.Sprintf("/api/people/%v", a.personID(admin, adminEmail))
	a.viewAs(admin, "learner")
	if r := a.do("POST", self, map[string]any{}, "Cookie", admin); r.status != 403 {
		t.Fatalf("as a learner: %d %v", r.status, r.body)
	}
	a.viewAs(admin, "admin")
	if r := a.do("POST", self, map[string]any{}, "Cookie", admin); r.status != 409 {
		t.Fatalf("their own role: %d %v", r.status, r.body)
	}
	a.viewAs(admin, "learner")
	if m := a.viewAs(admin, ""); m["isAdmin"] != true {
		t.Fatalf("back: %v", m)
	}
}

// An Admin who takes a Course as a learner reads what a learner reads, and reaches only what reaches them.
func TestAnAdminAsALearnerSeesWhatALearnerSees(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "state", stateCourse())
	a.privateCourse(admin, "hidden", oneFlagCourse())

	course := func(cookie string) string { _, b, _ := a.raw("GET", "/api/learn/courses/state", cookie); return b }
	if !strings.Contains(course(admin), "systemctl is-active ssh") {
		t.Fatal("an Admin does not see the Checks' commands")
	}
	open := func() map[string]any {
		t.Helper()
		c := a.learn(admin, "hidden").body
		return a.must(201, a.do("POST", "/api/learn/courses/hidden/aus/0/launch", map[string]any{"version": c["id"], "unit": "one"}, "Cookie", admin))
	}
	start := func(l map[string]any) int {
		return a.do("POST", fmt.Sprintf("/api/learn/launches/%v/start", l["id"]), nil, "Cookie", admin).status
	}
	if s := start(open()); s != 200 {
		t.Fatalf("an Admin starts an activity: %d", s)
	}
	left := open()
	a.viewAs(admin, "learner")
	if s := start(left); s != 409 {
		t.Errorf("an activity a learner could not open goes on: %d", s)
	}
	if got, want := course(admin), course(learner); got != want || strings.Contains(got, "systemctl") {
		t.Errorf("as a learner they read\n%s\nand a learner\n%s", got, want)
	}
	if s := a.learn(admin, "hidden").status; s != 404 {
		t.Errorf("a Private Course nobody gave them: %d", s)
	}
	theirs := a.must(202, a.launchUnit(learner, "state", "one"))["id"]
	if r := a.do("GET", fmt.Sprintf("/api/ranges/%v", theirs), nil, "Cookie", admin); r.status != 404 {
		t.Errorf("a learner's Range: %d", r.status)
	}
	a.viewAs(admin, "")
	a.must(200, a.do("GET", fmt.Sprintf("/api/ranges/%v", theirs), nil, "Cookie", admin))
}

// Whoever made a release is its maker in every role, and an Admin who works as an Author lets no code onto the host.
func TestASwitchIsNoWayAroundTheReview(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	maker, _ := a.all("maker@example.com")
	second, _ := a.all("second@example.com")
	a.secondPerson(true)
	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	a.viewAs(maker, "author")
	rel := a.must(200, a.submit(maker, "box"))
	for _, role := range []string{"author", "admin", ""} {
		a.viewAs(maker, role)
		if r := a.approve(maker, rel["id"], "E"); r.status != 403 {
			t.Errorf("the maker approves it as %q: %d %v", role, r.status, r.body)
		}
	}
	a.viewAs(second, "author")
	if why := fmt.Sprint(a.release(second, rel["id"])["whyNot"]); !strings.Contains(why, "an Admin approves it") {
		t.Errorf("what the page says to an Author: %s", why)
	}
	for _, step := range []string{"code", "approve"} {
		if r := a.step(second, rel["id"], step, map[string]any{"digest": rel["digest"], "rank": "E", "reason": "seen"}); r.status != 403 {
			t.Errorf("%s as an Author: %d %v", step, r.status, r.body)
		}
	}
	if n := len(a.ludus.Installs()); n != 0 {
		t.Errorf("%d installs", n)
	}
	a.viewAs(second, "admin")
	a.must(200, a.approve(second, rel["id"], "E"))
}

// A stream ends when its login works in another role, so the browser opens one that follows what it may read now.
func TestAStreamEndsWithTheRoleItBeganIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie, other := a.adminCookie(), a.adminLogin()
	ends := func(ch <-chan string) {
		t.Helper()
		for late := time.After(10 * time.Second); ; {
			select {
			case _, ok := <-ch:
				if !ok {
					return
				}
			case <-late:
				t.Fatal("the stream goes on")
			}
		}
	}
	mine, his := a.events("/api/events?on=/api/waiting", cookie), a.events("/api/events?on=/api/waiting", other)
	if m := <-mine; strings.Contains(m, "403") {
		t.Fatalf("an Admin: %s", m)
	}
	<-his
	a.viewAs(cookie, "learner")
	ends(mine)
	mine = a.events("/api/events?on=/api/waiting", cookie)
	if m := <-mine; !strings.Contains(m, `"tag":"403"`) {
		t.Fatalf("a learner: %s", m)
	}
	a.viewAs(cookie, "")
	ends(mine)
	quiet(t, his, time.Second)
}

// A Preview they began waits for them while they look as a learner.
func TestAPreviewOutlivesASwitch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("pages", pages("# One\n"))
	a.must(200, a.upload(admin, "courses/pages"))
	at := "/api/previews/" + a.must(201, a.pvStart(admin, "pages"))["id"].(string)
	a.viewAs(admin, "learner")
	if r := a.do("GET", at, nil, "Cookie", admin); r.status != 403 {
		t.Fatalf("as a learner: %d", r.status)
	}
	a.viewAs(admin, "")
	a.must(200, a.do("GET", at, nil, "Cookie", admin))
}
