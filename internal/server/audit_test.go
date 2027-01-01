package server_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// auditRead reads the local audit as cookie with query (url.Values encoded), and returns the reply.
func (a *app) auditRead(cookie string, query url.Values) resp {
	a.t.Helper()
	return a.do("GET", "/api/audit?"+query.Encode(), nil, "Cookie", cookie)
}

// auditEvents is the events of an Admin's read.
func (a *app) auditEvents(cookie string, query url.Values) []map[string]any {
	a.t.Helper()
	r := a.auditRead(cookie, query)
	if r.status != 200 {
		a.t.Fatalf("read the audit: %d %v", r.status, r.body)
	}
	var out []map[string]any
	for _, e := range r.body["events"].([]any) {
		out = append(out, e.(map[string]any))
	}
	return out
}

func actions(events []map[string]any) []string {
	var out []string
	for _, e := range events {
		out = append(out, e["action"].(string))
	}
	return out
}

// find is the one event with this action, principal and target (any target when empty), or fails.
func find(t *testing.T, events []map[string]any, action, principal, target string) map[string]any {
	t.Helper()
	var got []map[string]any
	for _, e := range events {
		if e["action"] == action && e["principal"] == principal && (target == "" || e["target"] == target) {
			got = append(got, e)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%d events %s by %q in %v", len(got), action, principal, events)
	}
	return got[0]
}

// The audit keeps allowlisted events, each with its UTC time, action, principal, target, outcome and the ID of the
// request that made it (its X-Request-Id): identity, shared changes, approvals, AU launches and refusals. Only Admins
// read it; a role refusal is an event, a request with no login is not. No token, password, launch material or Ludus
// key used in the run reaches the audit's answer or the audit lines of the log.
func TestTheAuditKeepsAllowlistedEventsWithoutSecrets(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	setupToken := a.setupToken()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("teacher@example.com", false, true)

	if r := a.auditRead("", nil); r.status != 401 {
		t.Fatalf("no login: %d", r.status)
	}
	if r := a.auditRead(instructor, nil); r.status != 403 {
		t.Fatalf("Instructor: %d", r.status)
	}
	denied := a.do("POST", "/api/forge/releases/1/review/approve", map[string]any{}, "Cookie", trainee)
	if denied.status != 403 {
		t.Fatalf("Trainee approves: %d", denied.status)
	}
	const wrongPassword = "canary-wrong-password-1"
	if r := a.do("POST", "/api/login", map[string]string{"email": "Trainee@Example.com", "password": wrongPassword}); r.status != 401 {
		t.Fatalf("wrong password: %d", r.status)
	}
	v1 := a.geoAssigned(admin, "trainee@example.com")
	launched := a.launchAU(trainee, "geo", 1, nil)
	if launched.status != 201 {
		t.Fatalf("launch: %d %v", launched.status, launched.body)
	}
	reg, actor := a.regOf(0)

	// An invite link's token, and a long address (its target, kind and all, is longer than 256 bytes).
	long := strings.Repeat("a", 59) + "@" + strings.Repeat(strings.Repeat("b", 60)+".", 3) + "example.com"
	inv := a.invite(admin, long)
	_, inviteToken, _ := strings.Cut(inv.body["url"].(string), "#")
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": inviteToken, "password": adminPass}); inv.status != 201 || r.status != 200 {
		t.Fatalf("invite and accept %s: %d %d", long, inv.status, r.status)
	}
	// Text typed where the address goes, which is no address, is named invalid-input.
	const typedPassword = "canary-typed-as-email-2"
	if r := a.do("POST", "/api/login", map[string]string{"email": typedPassword, "password": "x"}); r.status != 401 {
		t.Fatalf("a login with no address: %d", r.status)
	}
	// A learner's answer, graded.
	const answer = "canary-learner-answer-3"
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	a.deployUnit(trainee, "guildhallp2", "flags")
	if r := a.submitUnit(trainee, "flags", "one", map[string]string{"fixed": answer}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}

	rel := a.releaseOf("course_id", v1)
	events := a.auditEvents(admin, nil)
	for _, e := range events {
		at, err := time.Parse(time.RFC3339Nano, e["at"].(string))
		if err != nil || !strings.HasSuffix(e["at"].(string), "Z") || time.Since(at) > time.Minute || e["correlation"] == "" {
			t.Fatalf("event time or correlation: %v", e)
		}
	}
	for _, want := range []struct{ action, principal, target, outcome string }{
		{"setup.first_admin", adminEmail, "person:" + adminEmail, "ok"},
		{"person.invite", adminEmail, "person:trainee@example.com", "ok"},
		{"person.accept_invite", "trainee@example.com", "invite", "ok"},
		{"person.update", adminEmail, "person:teacher@example.com", "ok"},
		{"access.denied", "teacher@example.com", "route:GET /api/audit", "denied"},
		{"access.denied", "trainee@example.com", "route:POST /api/forge/releases/{id}/review/{step}", "denied"},
		{"login.refused", "trainee@example.com", "login", "denied"},
		{"login.refused", "invalid-input", "login", "denied"},
		{"person.invite", adminEmail, "person:" + long, "ok"},
		{"forge.release", adminEmail, fmt.Sprintf("release:%d", rel), "ok"},
		{"forge.submit", adminEmail, fmt.Sprintf("release:%d", rel), "ok"},
		{"forge.approve", adminEmail, fmt.Sprintf("release:%d", rel), "ok"},
		{"assignment.create", adminEmail, "", "ok"},
		{"course.launch", "trainee@example.com", fmt.Sprintf("launch:%v", launched.body["id"]), "ok"},
	} {
		if e := find(t, events, want.action, want.principal, want.target); e["outcome"] != want.outcome {
			t.Errorf("%s: %v, want target %q outcome %s", want.action, e, want.target, want.outcome)
		}
	}
	if e := find(t, events, "access.denied", "trainee@example.com", ""); e["correlation"] != denied.header.Get("X-Request-Id") {
		t.Errorf("the refusal's correlation %v is not its request's X-Request-Id %q", e["correlation"], denied.header.Get("X-Request-Id"))
	}
	if e := find(t, events, "course.launch", "trainee@example.com", fmt.Sprintf("launch:%v", launched.body["id"])); e["correlation"] != launched.header.Get("X-Request-Id") {
		t.Errorf("the launch's correlation %v is not its request's X-Request-Id %q", e["correlation"], launched.header.Get("X-Request-Id"))
	}
	if !slices.Contains(actions(events), "login") {
		t.Error("no login event")
	}
	// The long target reads back by its whole value.
	if got := a.auditEvents(admin, url.Values{"target": {"person:" + long}}); len(got) != 1 || got[0]["action"] != "person.invite" {
		t.Errorf("the long target: %v", got)
	}
	if reads := a.auditEvents(admin, url.Values{"action": {"audit.read"}, "principal": {adminEmail}, "target": {"audit"}}); len(reads) == 0 {
		t.Fatal("the read is not recorded")
	}

	raw, _ := json.Marshal(events)
	var auditLines []string
	for _, l := range a.logLines("audit") {
		b, _ := json.Marshal(l)
		auditLines = append(auditLines, string(b))
	}
	for _, secret := range []string{setupToken, adminPass, wrongPassword, strings.TrimPrefix(admin, "__Host-Http-guildhall_session="), strings.TrimPrefix(trainee, "__Host-Http-guildhall_session="),
		reg, actor, fakeludus.Key, inviteToken, typedPassword, answer} {
		if strings.Contains(string(raw), secret) || strings.Contains(strings.Join(auditLines, "\n"), secret) {
			t.Errorf("%q reached the audit", secret)
		}
	}
}

// Filters narrow the read: an exact action or a prefix ending in ".", principal, target, outcome, correlation, a time
// window and a page size with a cursor. A bad filter is refused.
func TestTheAuditReadsFiltered(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	start := time.Now().UTC().Add(-time.Second)
	denied := a.do("GET", "/api/settings", nil, "Cookie", trainee)
	if denied.status != 403 {
		t.Fatalf("Trainee settings: %d", denied.status)
	}

	if got := actions(a.auditEvents(admin, url.Values{"principal": {"TRAINEE@example.com"}})); !slices.Equal(got, []string{"access.denied", "person.accept_invite"}) {
		t.Errorf("principal: %v", got)
	}
	if got := actions(a.auditEvents(admin, url.Values{"outcome": {"denied"}})); !slices.Equal(got, []string{"access.denied"}) {
		t.Errorf("outcome: %v", got)
	}
	if got := actions(a.auditEvents(admin, url.Values{"action": {"person."}})); !slices.Equal(got, []string{"person.accept_invite", "person.invite"}) {
		t.Errorf("prefix: %v", got)
	}
	if got := actions(a.auditEvents(admin, url.Values{"action": {"person"}})); len(got) != 0 {
		t.Errorf("an action without a dot is exact: %v", got)
	}
	if got := actions(a.auditEvents(admin, url.Values{"target": {"route:GET /api/settings"}})); !slices.Equal(got, []string{"access.denied"}) {
		t.Errorf("target: %v", got)
	}
	if got := actions(a.auditEvents(admin, url.Values{"correlation": {denied.header.Get("X-Request-Id")}})); !slices.Equal(got, []string{"access.denied"}) {
		t.Errorf("correlation: %v", got)
	}
	if got := a.auditEvents(admin, url.Values{"since": {time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}); len(got) != 0 {
		t.Errorf("since the future: %v", got)
	}
	if got := a.auditEvents(admin, url.Values{"until": {start.Add(-time.Hour).Format(time.RFC3339)}}); len(got) != 0 {
		t.Errorf("until an hour before: %v", got)
	}
	// A full page says another follows only when one does.
	all := len(a.auditEvents(admin, url.Values{"action": {"person."}}))
	page := a.auditRead(admin, url.Values{"limit": {fmt.Sprint(all)}, "action": {"person."}})
	if evs := page.body["events"].([]any); len(evs) != all || page.body["next"] != 0.0 || page.body["oldest"] == nil {
		t.Fatalf("all of them in one page: %v", page.body)
	}
	page = a.auditRead(admin, url.Values{"limit": {fmt.Sprint(all - 1)}, "action": {"person."}})
	if evs := page.body["events"].([]any); len(evs) != all-1 || page.body["next"] == 0.0 {
		t.Fatalf("one short: %v", page.body)
	}
	for _, bad := range []url.Values{{"outcome": {"maybe"}}, {"since": {"yesterday"}}, {"limit": {"501"}}, {"limit": {"0"}}, {"before": {"x"}}, {"target": {strings.Repeat("a", 301)}}} {
		if r := a.auditRead(admin, bad); r.status != 400 {
			t.Errorf("%v: %d", bad, r.status)
		}
	}
	// What the person's key did is theirs too. The key alone is found by its own name.
	a.withKey(a.key(admin), "GET", "/api/settings", "")
	for principal, want := range map[string][]string{adminEmail: {adminEmail, adminEmail + " (API key)"}, adminEmail + " (API key)": {adminEmail + " (API key)"}, "min@example.com": nil} {
		var got []string
		for _, e := range a.auditEvents(admin, url.Values{"principal": {strings.ToUpper(principal)}}) {
			got = append(got, e["principal"].(string))
		}
		if slices.Sort(got); !slices.Equal(slices.Compact(got), want) {
			t.Errorf("events of %s: by %v", principal, got)
		}
	}
}

// The audit is local and bounded: events survive a restart; past the kept number the oldest go and the answer says
// from when it holds events; paging with the cursor while new events arrive returns each kept event exactly once.
func TestTheAuditIsBoundedAndPagesExactlyOnce(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.auditKeep = 50 // and 5 refusals
	a.start()
	admin := a.adminCookie() // setup.first_admin, login
	for i := range 5 {
		a.do("POST", "/api/login", map[string]string{"email": fmt.Sprintf("nobody%d@example.com", i), "password": "wrong password here"})
	}
	a.start() // a restart keeps them
	r := a.auditRead(admin, url.Values{"action": {"login.refused"}})
	evs := r.body["events"].([]any)
	if r.status != 200 || len(evs) != 5 {
		t.Fatalf("after a restart: %d %v", r.status, r.body)
	}
	for range 60 {
		a.do("GET", "/api/records/actors", nil, "Cookie", admin)
	}
	if slices.Contains(actions(a.auditEvents(admin, nil)), "setup.first_admin") {
		t.Fatal("the oldest was kept")
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE outcome <> 'denied'"); n != 50 {
		t.Fatalf("%d events kept of 50", n)
	}
	r = a.auditRead(admin, url.Values{"limit": {"1"}})
	oldest, _ := time.Parse(time.RFC3339Nano, r.body["oldest"].(string))
	if time.Since(oldest) > time.Minute {
		t.Fatalf("oldest: %v", r.body["oldest"])
	}

	b := newApp(t)
	badmin := b.adminCookie()
	for i := range 7 {
		b.do("POST", "/api/login", map[string]string{"email": fmt.Sprintf("p%d@example.com", i), "password": "wrong password here"})
	}
	seen := map[string]int{}
	before := ""
	for n := 0; ; n++ {
		q := url.Values{"action": {"login.refused"}, "limit": {"3"}}
		if before != "" {
			q.Set("before", before)
		}
		r := b.auditRead(badmin, q)
		for _, e := range r.body["events"].([]any) {
			seen[e.(map[string]any)["principal"].(string)]++
		}
		b.do("POST", "/api/login", map[string]string{"email": fmt.Sprintf("late%d@example.com", n), "password": "wrong password here"})
		if r.body["next"] == 0.0 {
			break
		}
		before = fmt.Sprint(int64(r.body["next"].(float64)))
	}
	if len(seen) != 7 {
		t.Fatalf("paging saw %v", seen)
	}
	for p, n := range seen {
		if n != 1 || !strings.HasPrefix(p, "p") {
			t.Fatalf("paging saw %v", seen)
		}
	}
}

// Whoever is refused, signed in or not, and however often, pushes out nothing that was done: the first refusal is kept at
// once, the same one again is counted, and refusals go by a number of their own.
func TestAFloodOfRefusalsKeepsWhatWasDone(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.auditKeep = 50 // and 5 refusals
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("t@example.com", false, false)
	refuse := func() string { return a.do("GET", "/api/audit", nil, "Cookie", trainee).header.Get("X-Request-Id") }
	first := refuse()
	if evs := a.auditEvents(admin, url.Values{"action": {"access.denied"}}); len(evs) != 1 || evs[0]["principal"] != "t@example.com" || evs[0]["times"] != nil {
		t.Fatalf("the first refusal: %v", evs)
	}
	for range 99 {
		refuse()
	}
	evs := a.auditEvents(admin, url.Values{"action": {"access.denied"}})
	if len(evs) != 1 || evs[0]["times"] != 100.0 || evs[0]["last"] == nil || evs[0]["correlation"] != first {
		t.Fatalf("a hundred refusals of one kind: %v", evs)
	}
	for i := range 60 { // each under another name, so none is counted with another
		a.do("POST", "/api/login", map[string]string{"email": fmt.Sprintf("x%d@example.com", i), "password": "wrong password here"})
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE outcome = 'denied'"); n != 5 {
		t.Fatalf("%d refusals kept of 5", n)
	}
	if !slices.Contains(actions(a.auditEvents(admin, nil)), "setup.first_admin") {
		t.Fatal("refusals pushed out what was done")
	}
	a.sql("UPDATE audit_events SET at = $1", time.Now().Add(-2*time.Hour))
	refuse()
	if evs := a.auditEvents(admin, url.Values{"action": {"access.denied"}}); len(evs) != 1 || evs[0]["times"] != nil {
		t.Fatalf("a refusal hours later: %v", evs)
	}
}

// Nor does whoever signs in, launches and signs out in a loop: each is one event an hour, with how often it came. They have
// at most twenty logins at once, the newest.
func TestAFloodOfSignInsKeepsWhatWasDone(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.auditKeep = 50
	a.start()
	admin := a.adminCookie()
	first := a.addPerson("t@example.com", false, false)
	for range 25 {
		a.must(200, a.do("POST", "/api/login", map[string]string{"email": "t@example.com", "password": adminPass}))
	}
	r := a.do("POST", "/api/login", map[string]string{"email": "t@example.com", "password": adminPass})
	last := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	of := url.Values{"action": {"login"}, "principal": {"t@example.com"}}
	if evs := a.auditEvents(admin, of); len(evs) != 1 || evs[0]["times"].(float64) < 26 || evs[0]["last"] == nil {
		t.Fatalf("the sign-ins in the audit: %v", evs)
	}
	if n := a.count("SELECT count(*) FROM sessions s JOIN people p ON p.id = s.person_id WHERE p.email = 't@example.com'"); n != 20 || a.stillIn(first) || !a.stillIn(last) {
		t.Fatalf("%d logins, the first still in: %t, the last: %t", n, a.stillIn(first), a.stillIn(last))
	}
	a.sql("UPDATE audit_events SET at = $1", time.Now().Add(-2*time.Hour))
	a.must(200, a.do("POST", "/api/login", map[string]string{"email": "t@example.com", "password": adminPass}))
	if evs := a.auditEvents(admin, of); len(evs) != 2 || evs[0]["times"] != nil {
		t.Fatalf("a sign-in hours later: %v", evs)
	}
}

// Identity events: a refused setup, sign-in through SSO and its refusal, a refused invite, a password change and its
// refusal, revoke-all, a disable and logout are each kept once with their outcome.
func TestTheAuditKeepsIdentityEvents(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	if r := a.do("POST", "/api/setup", map[string]string{"token": "WRONGWRONGWRONGWRONGWRONGW", "email": adminEmail, "password": adminPass}); r.status != 403 {
		t.Fatalf("wrong setup token: %d", r.status)
	}
	admin := a.adminCookie()
	if _, c := a.sso(idp, map[string]any{"email": "pat@example.com"}); c == "" {
		t.Fatal("sso sign-in failed")
	}
	if _, c := a.sso(idp, map[string]any{"email": "eve@elsewhere.com"}); c != "" {
		t.Fatal("sso outside the domain signed in")
	}
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": "not-an-invite", "password": "long enough password"}); r.status != 403 {
		t.Fatalf("bad invite: %d", r.status)
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	if r := a.do("POST", "/api/me/password", map[string]string{"current": "not the password", "password": "another long password"}, "Cookie", trainee); r.status != 403 {
		t.Fatalf("wrong current password: %d", r.status)
	}
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": "another long password"}, "Cookie", trainee); r.status != 204 {
		t.Fatalf("password change: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("revoke all: %d", r.status)
	}
	id := a.personID(admin, "trainee@example.com")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("disable: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/logout", nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("logout: %d", r.status)
	}
	events := a.auditEvents(a.mustLogin(adminEmail, adminPass), nil)
	for _, want := range []struct{ action, principal, target, outcome string }{
		{"setup.refused", "", "setup", "denied"},
		{"login.oidc", "pat@example.com", "sso", "ok"},
		{"login.oidc_refused", "", "sso", "denied"},
		{"person.accept_invite_refused", "", "invite", "denied"},
		{"person.change_password_refused", "trainee@example.com", "password", "denied"},
		{"person.change_password", "trainee@example.com", "password", "ok"},
		{"sessions.revoke_all", adminEmail, "sessions", "ok"},
		{"person.update", adminEmail, "person:trainee@example.com", "ok"},
		{"logout", adminEmail, "login", "ok"},
	} {
		if e := find(t, events, want.action, want.principal, want.target); e["outcome"] != want.outcome {
			t.Errorf("%s: %v", want.action, e)
		}
	}
}

// auditFor is the events of one request, by its X-Request-Id, as an Admin reads them.
func (a *app) auditFor(admin string, r resp) []map[string]any {
	a.t.Helper()
	return a.auditEvents(admin, url.Values{"correlation": {r.header.Get("X-Request-Id")}})
}

// Ending an Exam is kept per sitting: two people on one Assignment are two targets.
func TestTheAuditTellsExamSittingsApart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("one@example.com", false, false)
	a.addPerson("two@example.com", false, false)
	one, two := a.personID(admin, "one@example.com"), a.personID(admin, "two@example.com")
	a.approvedKali(admin)
	a.privateCourse(admin, "exam", examCourse())
	r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{one, two}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
	if r.status != 201 {
		t.Fatalf("assign the Exam: %d %v", r.status, r.body)
	}
	asg := r.body["id"]
	for _, p := range []any{one, two} {
		if r := a.endExam(admin, asg, p); r.status/100 != 2 {
			t.Fatalf("end %v: %d %v", p, r.status, r.body)
		}
	}
	events := a.auditEvents(admin, url.Values{"action": {"exam.end"}})
	for _, p := range []any{one, two} {
		find(t, events, "exam.end", adminEmail, fmt.Sprintf("sitting:%v/person:%v", asg, p))
	}
}

// Nor does anything else an account does in a loop: past the kept number, whoever has the most events loses their oldest.
func TestAnAccountPushesOnlyItsOwnEventsOut(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.auditKeep = 20
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("t@example.com", false, false)
	before := a.auditEvents(admin, url.Values{"principal": {adminEmail}})
	is, next := adminPass, "another good password"
	for range 30 {
		r := a.do("POST", "/api/me/password", map[string]string{"current": is, "password": next}, "Cookie", trainee)
		if r.status != 204 {
			t.Fatalf("change the password: %d %v", r.status, r.body)
		}
		is, next = next, is
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE outcome <> 'denied'"); n != 20 {
		t.Fatalf("%d events kept of 20", n)
	}
	if now := a.auditEvents(admin, url.Values{"principal": {adminEmail}}); len(now) < len(before) {
		t.Fatalf("the Admin's events: %v, before %v", now, before)
	}
}

// auditOverview is an Admin's read of what a search finds in sums.
func (a *app) auditOverview(cookie string, query url.Values) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("GET", "/api/audit/overview?"+query.Encode(), nil, "Cookie", cookie))
}

// counted is a list of counts as "key=events", in its order.
func counted(list any) []string {
	var out []string
	for _, c := range sliceOf(list) {
		c := c.(map[string]any)
		out = append(out, fmt.Sprint(c["key"], "=", c["events"]))
	}
	return out
}

// An Admin finds an event by words in who, what, to what and why, by the names of today, and with a typing mistake.
func TestTheAuditIsSearchedByWords(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "Harbor Security", "olive@example.com")
	role := soc.role("Host Analyst")
	sam, samC := soc.into(role, "sam@example.com")
	a.must(204, a.do("POST", fmt.Sprintf("/api/people/%v/name", sam), map[string]any{"name": "Sam Reyes"}, "Cookie", admin))
	refused := a.do("GET", "/api/settings", nil, "Cookie", samC)

	for text, want := range map[string]string{
		"reyes refused":  "access.denied", // the name of who did it, and how it ended
		"host analyst":   "role.create",   // what it was done to, which the audit keeps as a number
		"ANALYST  Host":  "role.create",   // in any order and case
		"rename sam":     "",              // each word has to be there
		"api/settings":   "access.denied", // part of what it was done to
		"reyes accepted": "person.accept_invite",
		"harbor create":  "organization.create", // what happened
		"qualification":  "role.create",         // the word pages use for it
	} {
		got := actions(a.auditEvents(admin, url.Values{"q": {text}}))
		if want == "" && len(got) != 0 || want != "" && !slices.Contains(got, want) {
			t.Errorf("%q finds %v, not %s", text, got, want)
		}
		if n := a.auditOverview(admin, url.Values{"q": {text}})["total"]; n != float64(len(got)) {
			t.Errorf("%q: %v events in sums, %d read", text, n, len(got))
		}
	}
	if got := actions(a.auditEvents(admin, url.Values{"q": {refused.header.Get("X-Request-Id")}})); !slices.Equal(got, []string{"access.denied"}) {
		t.Errorf("its request finds %v", got)
	}

	right, wrong := a.auditOverview(admin, url.Values{"q": {"reyes"}}), a.auditOverview(admin, url.Values{"q": {"reyse"}})
	if right["total"] == 0.0 || right["total"] != wrong["total"] {
		t.Errorf("misspelled: %v events, and %v", wrong["total"], right["total"])
	}
	if got := fmt.Sprint(wrong["meant"]); got != "[map[as:[reyes] word:reyse]]" || len(sliceOf(right["meant"])) != 0 {
		t.Errorf("taken for: %s, and %v", got, right["meant"])
	}
	if o := a.auditOverview(admin, url.Values{"q": {"oilve@example.com"}}); o["total"] != a.auditOverview(admin, url.Values{"q": {"olive@example.com"}})["total"] || o["total"] == 0.0 {
		t.Errorf("a misspelled email finds %v, taken for %v", o["total"], o["meant"])
	}
	if got := actions(a.auditEvents(admin, url.Values{"q": {"reyse refusd"}})); !slices.Equal(got, []string{"access.denied"}) {
		t.Errorf("two mistakes find %v", got)
	}
	if r := a.auditRead(admin, url.Values{"q": {strings.Repeat("a", 301)}}); r.status != 400 {
		t.Errorf("a long search: %d", r.status)
	}

	e := a.auditEvents(admin, url.Values{"q": {"reyes refused"}})[0]
	if e["who"] != "Sam Reyes" || e["what"] != "Access: denied" || e["to"] != "route GET /api/settings" {
		t.Errorf("in words: %v", e)
	}

	// Its pages hold each event once, and say when there is no more.
	var ids []any
	for before := ""; ; {
		r := a.auditRead(admin, url.Values{"q": {"example.com"}, "limit": {"3"}, "before": {before}})
		for _, e := range sliceOf(r.body["events"]) {
			ids = append(ids, e.(map[string]any)["id"])
		}
		if before = fmt.Sprint(int64(r.body["next"].(float64))); before == "0" {
			break
		}
	}
	all := a.auditEvents(admin, url.Values{"q": {"example.com"}, "limit": {"500"}})
	// Reading the audit is counted with the first read.
	if len(ids) != len(all) || len(ids) < 6 {
		t.Errorf("%d events in pages, %d at once", len(ids), len(all))
	}
}

// Each filter says how many events it would leave while the others stay, and the bars add up to what is found.
func TestTheAuditIsCountedByTimeAndFilter(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam, kim := a.addPerson("sam@example.com", false, false), a.addPerson("kim@example.com", false, false)
	for _, path := range []string{"/api/settings", "/api/people", "/api/audit"} {
		a.do("GET", path, nil, "Cookie", sam)
	}
	a.do("GET", "/api/settings", nil, "Cookie", kim)
	a.sql("UPDATE audit_events SET at = $1, last_at = $1 WHERE principal = 'kim@example.com' AND outcome = 'denied'", db.At(time.Now().Add(-50*time.Hour)))

	o := a.auditOverview(admin, url.Values{"action": {"access."}})
	if got := counted(o["people"]); !slices.Equal(got, []string{"sam@example.com=3", "kim@example.com=1"}) {
		t.Errorf("people: %v", got)
	}
	if got := counted(o["outcomes"]); !slices.Equal(got, []string{"denied=4"}) {
		t.Errorf("outcomes: %v", got)
	}
	if kinds := counted(o["kinds"]); len(kinds) < 2 || !slices.Contains(kinds, "access.=4") {
		t.Errorf("the kinds do not count each other: %v", kinds)
	}
	o = a.auditOverview(admin, url.Values{"action": {"access."}, "principal": {"KIM@example.com"}})
	if got := counted(o["people"]); o["total"] != 1.0 || !slices.Equal(got, []string{"sam@example.com=3", "kim@example.com=1"}) {
		t.Errorf("one person: %v of %v", o["total"], got)
	}

	sum := func(o map[string]any) (n float64, first time.Time) {
		for _, b := range sliceOf(o["bars"]) {
			b := b.(map[string]any)
			n += b["ok"].(float64) + b["denied"].(float64) + b["failed"].(float64)
			if first.IsZero() {
				first, _ = time.Parse(time.RFC3339, b["at"].(string))
			}
		}
		return n, first
	}
	since := time.Now().Add(-60 * time.Hour).UTC()
	o = a.auditOverview(admin, url.Values{"action": {"access."}, "since": {since.Format(time.RFC3339)}, "zone": {"-300"}})
	if n, first := sum(o); n != 4 || o["total"] != 4.0 || first.After(since) || o["step"] != 3600.0 || len(sliceOf(o["bars"])) > 90 {
		t.Errorf("bars: %v events from %v, %v seconds each, %v in all", n, first, o["step"], o["total"])
	}
	// A narrower time leaves the older one out.
	o = a.auditOverview(admin, url.Values{"action": {"access."}, "since": {time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}})
	if n, _ := sum(o); n != 3 || o["total"] != 3.0 {
		t.Errorf("the last hour: %v in bars of %v", n, o["total"])
	}
	// Days begin where the reader is.
	o = a.auditOverview(admin, url.Values{"since": {time.Now().Add(-40 * 24 * time.Hour).UTC().Format(time.RFC3339)}, "zone": {"-300"}})
	if _, first := sum(o); o["step"] != 86400.0 || first.Hour() != 5 {
		t.Errorf("a day of %v seconds begins at %v", o["step"], first)
	}
	if r := a.do("GET", "/api/audit/overview?zone=900", nil, "Cookie", admin); r.status != 400 {
		t.Errorf("a zone that is none: %d", r.status)
	}
}
