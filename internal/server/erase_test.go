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
)

func (a *app) erase(admin string, id any, email string) resp {
	a.t.Helper()
	return a.do("POST", fmt.Sprintf("/api/people/%v/erase", id), map[string]any{"email": email}, "Cookie", admin)
}

func (a *app) disable(admin string, id any) {
	a.t.Helper()
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin))
}

func (a *app) gone(email string) func() bool {
	return func() bool { return a.count("SELECT count(*) FROM people WHERE email = $1", email) == 0 }
}

// An erased person is nowhere in the database: not in their records, nor in what they made, decided or did, nor in an
// export that waits, whichever column kept them. Who learns beside them stays, the counts are of who is left, and the
// audit says that someone was erased, by whom, without the name.
func TestErasingLeavesNoName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	const email = "sam@example.com"
	sam := a.addPerson(email, false, false) // guildhallp2
	ann := a.addPerson("ann@example.com", false, false)
	id, annID := a.personID(admin, email), a.personID(admin, "ann@example.com")
	a.approvedKali(admin)
	capture := a.privateCourse(admin, "capture", ctfCourse())
	red := a.newClass(admin, "Red").body["id"]
	a.joinClass(admin, id, red)
	a.joinClass(admin, annID, red)
	a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "classIds": []any{red}})
	a.setScoreboard(admin, capture, true)
	version := a.geoAssigned(admin, email)
	l := a.started(sam, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("a statement: %d", r.status)
	}
	a.deployUnit(sam, "guildhallp2", "capture")
	unit := fmt.Sprintf("/api/people/%v", id)

	// Not before they are disabled, by the right email, with nothing under way; and never by who is no Admin.
	if r := a.erase(admin, id, email); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "disable") {
		t.Fatalf("erase somebody who can sign in: %d %v", r.status, r.body)
	}
	a.disable(admin, id)
	if r := a.erase(admin, id, "ann@example.com"); r.status != 400 {
		t.Fatalf("erase by another email: %d %v", r.status, r.body)
	}
	if r := a.erase(ann, id, email); r.status != 403 {
		t.Fatalf("a learner erases: %d %v", r.status, r.body)
	}
	if r := a.erase(admin, id, email); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "Range") {
		t.Fatalf("erase with a Range: %d %v", r.status, r.body)
	}
	if im := a.must(200, a.do("GET", unit+"/impact", nil, "Cookie", admin)); !strings.Contains(fmt.Sprint(im["eraseWaits"]), "Range") {
		t.Fatalf("the impact with a Range: %v", im)
	}
	for rid := range a.ranges(admin) {
		a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", rid), nil, "Cookie", admin)
		a.waitGone(admin, rid)
	}
	a.sql(`INSERT INTO attempts (person_id, course, unit, course_id, range_id, answers) VALUES ($1, 'capture', 'x', $2, 1, '{}')`, id, capture)
	if r := a.erase(admin, id, email); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "Submit") {
		t.Fatalf("erase with a Submit under way: %d %v", r.status, r.body)
	}
	a.sql("UPDATE attempts SET graded_at = now() WHERE person_id = $1", id)

	// Setup: everything the records may name them in besides, each column that keeps an email.
	commits := email + "\nx@example.com\n" + email
	a.sql("UPDATE assignments SET created_by = $1", email)
	a.sql("UPDATE courses SET submitted_by = $1", email)
	a.sql("UPDATE blueprints SET submitted_by = $1", email)
	asg := a.count("SELECT max(id) FROM assignments")
	a.sql("INSERT INTO exam_takes (assignment_id, person_id, ended_at, ended_by, result, signed_by) VALUES ($1, $2, now(), $3, 'passed', $3)", asg, annID, email)
	a.sql(`INSERT INTO sources (url, ref, private, commit_author, linked_by, created_by) VALUES ('https://git.example/x.git', 'main', false, $1, $2, $3)`, "Sam <Sam@Example.com>", id, email)
	a.sql(`INSERT INTO projects (kind, slug) VALUES ('course', 'theirs')`)
	pr := a.count("SELECT max(id) FROM projects")
	a.sql(`INSERT INTO revisions (project_id, number, person, email, note, commit_emails, linked_by, linked_email) VALUES ($1, 1, $2, $3, 'n', $4, $2, $3)`, pr, id, email, commits)
	a.sql(`INSERT INTO courses (slug, version, digest, title, description, style, units, submitted_by, automatic) VALUES ('theirs', 1, 'd', 'T', '', 'course', '[]', $1, false)`, email)
	spare := a.count("SELECT max(id) FROM courses")
	a.sql(`INSERT INTO releases (project_id, revision, course_id, number, digest, state, person, email, code_by, approver, approver_email) VALUES ($1, 1, $4, 1, 'd', 'replaced', $2, $3, $3, $2, $3)`, pr, id, email, spare)
	a.sql(`INSERT INTO review_comments (release_id, unit, title, path, line, about, body, email, answer, answered_by, done_by) SELECT max(id), 'u', 'U', '', 0, '', 'b', $1, 'a', $1, $1 FROM releases`, email)
	a.sql(`INSERT INTO test_runs (release_id, unit, range_id, person, email) SELECT max(id), 'u', 0, $1, $2 FROM releases`, id, email)
	a.sql(`INSERT INTO unit_reports (person_id, course_id, course, unit, title, kind, note, closed_at, closed_by, reason) VALUES ($1, $2, 'capture', 'x', 'X', 'wrong', 'n', now(), $3, 'fixed')`, annID, capture, email)
	a.sql(`INSERT INTO unit_reports (person_id, course_id, course, unit, title, kind, note) VALUES ($1, $2, 'capture', 'x', 'X', 'wrong', 'I am sam@example.com')`, id, capture)
	a.sql(`INSERT INTO audit_events (action, principal, target, outcome, correlation) VALUES ('forge.save', $1, 'project:1', 'ok', 'c')`, email+" (API key)")
	a.sql(`INSERT INTO sources (url, ref, private, commit_author, linked_by, created_by) VALUES ('https://git.example/y.git', 'main', false, 'Bo <bosam@example.com>', $1, 'ann@example.com')`, annID)
	a.sql(`INSERT INTO audit_events (action, principal, target, outcome, correlation) SELECT 'person.show_ludus_key', 'ann@example.com', 'ludus_user:' || ludus_user_id, 'ok', 'd' FROM people WHERE id = $1`, id)
	if st, _, b := a.startExport(admin, "statements", map[string]any{"person": id, "version": version}); st != 201 {
		t.Fatalf("an export of theirs: %d %s", st, b)
	}
	if im := a.must(200, a.do("GET", unit+"/impact", nil, "Cookie", admin)); im["eraseWaits"] != "" || im["revisions"] != 1.0 || im["releases"] != 1.0 || im["signOffs"] != 1.0 || im["assignments"] == 0.0 {
		t.Fatalf("what stays: %v", im)
	}
	// Their place in an Organization, what they decided there, and the name they are shown by.
	soc := a.organization(admin, "SOC", "olga@example.com")
	a.must(201, a.do("POST", soc.at("/invites"), map[string]any{"list": email + "\nann@example.com"}, "Cookie", soc.owner))
	a.must(204, a.do("POST", unit+"/name", map[string]any{"name": "Samuel Quill"}, "Cookie", admin))
	a.sql("UPDATE organization_people SET owner = true WHERE person_id = $1", id)
	a.sql("INSERT INTO work_role_trainers (work_role_id, person_id) VALUES ($1, $2)", soc.role("Analyst"), id)
	a.sql("INSERT INTO work_role_people (work_role_id, person_id, state) SELECT id, $1, 'active' FROM work_roles", id)
	a.sql("INSERT INTO work_role_people (work_role_id, person_id, state) SELECT id, $1, 'active' FROM work_roles", annID)
	a.sql("INSERT INTO work_role_events (role_person_id, kind, by_id) SELECT id, 'assigned', $1 FROM work_role_people", id)
	user := a.person(admin, id)["ludusUserID"].(string)
	actor := a.dbRows("SELECT name FROM actors WHERE person_id = $1", id)[0]

	if r := a.erase(admin, id, " SAM@example.com "); r.status != 202 {
		t.Fatalf("erase: %d %v", r.status, r.body)
	}
	eventually(t, "Sam erased", a.gone(email))
	if _, ok := a.ludus.User(user); ok {
		t.Error("their Ludus user is still there")
	}
	tables, err := a.pool.Tables(t.Context(), a.pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		for _, row := range a.dbRows("SELECT * FROM " + name) {
			if l := strings.ReplaceAll(strings.ToLower(row), "bosam@example.com", ""); strings.Contains(l, "sam@example.com") || strings.Contains(l, "sam <") || strings.Contains(l, "quill") || strings.Contains(row, actor) {
				t.Errorf("%s still holds %s", name, row)
			}
		}
	}
	if got := a.dbRows("SELECT commit_emails FROM revisions WHERE project_id = $1", pr)[0]; got != "erased person\nx@example.com\nerased person" {
		t.Errorf("the emails of their commit: %q", got)
	}
	if got := a.dbRows("SELECT p.email, e.kind, e.by_id FROM work_role_events e JOIN work_role_people r ON r.id = e.role_person_id JOIN people p ON p.id = r.person_id"); len(got) != 1 || !strings.Contains(got[0], "ann@example.com") {
		t.Errorf("Ann's record in the Work Role: %v", got)
	}
	if n := a.count("SELECT count(*) FROM sources WHERE commit_author = 'Bo <bosam@example.com>'"); n != 1 {
		t.Error("another person's commit lost its author")
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE target = 'ludus_user:' || CAST($1 AS text)", user); n != 0 {
		t.Error("the audit names their Ludus user")
	}
	if n := a.count("SELECT count(*) FROM record_exports"); n != 0 {
		t.Errorf("%d exports are kept", n)
	}

	if got := a.dbRows("SELECT person_id, closed_by FROM unit_reports"); len(got) != 1 || !strings.Contains(got[0], "erased person") {
		t.Errorf("the reports left: %v", got)
	}

	// Who is left reads right.
	if ms := members(a.classes(admin)["Red"]); ms != "ann@example.com" {
		t.Errorf("the Class: %s", ms)
	}
	grid := a.must(200, a.do("GET", fmt.Sprintf("/api/classes/%v/progress", red), nil, "Cookie", admin))
	if n := len(sliceOf(grid["members"])); n != 1 {
		t.Errorf("the Class progress has %d people", n)
	}
	if _, bs := a.boards(ann, "capture"); len(bs) != 1 || strings.Contains(bs[0], "sam") {
		t.Errorf("the Scoreboard: %v", bs)
	}
	ev := a.auditEvents(admin, url.Values{"action": {"person.erase"}})
	if len(ev) != 1 || ev[0]["principal"] != adminEmail || ev[0]["target"] != fmt.Sprintf("person:%v", id) {
		t.Errorf("the audit of it: %v", ev)
	}
	if ev := a.auditEvents(admin, url.Values{"principal": {"erased person"}}); len(ev) == 0 {
		t.Error("what they did left the audit")
	}
	a.invited(admin, email) // the email is free again
}

// What a trainer wrote and signed counts on when they are erased, and nothing says any more who it was.
func TestWhatAnErasedTrainerSignedStays(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	role := soc.role("Analyst")
	tomID, tom := soc.trainer("tom@example.com", role)
	_, tia := soc.trainer("tia@example.com", role)
	sam, samC := soc.into(role, "sam@example.com")
	a.publish(tom, soc.owner, role, items(2, "Basics")...)
	a.publish(tia, tom, role, items(1, "More")...)
	a.openBook(tom, samC, role, sam)
	way := a.way(tom, role, sam)
	a.must(200, a.sign(tom, role, sam, way, theirs(way, 1, 2), nil))
	w := a.way(tom, role, sam)
	first := sliceOf(w["items"])[0].(map[string]any)["signature"].(map[string]any)["id"]
	a.must(204, a.do("POST", fmt.Sprintf("/api/work-roles/%v/people/%v/signatures/%v/withdraw", role, sam, first), map[string]any{"reason": "Too early."}, "Cookie", tom))
	a.must(204, a.suggest(tom, role, showing(a.book(tom, role)), items(1, "Later")...))
	a.must(204, a.judge(tom, role, "send", showing(a.book(tom, role)), ""))

	a.must(204, a.do("POST", fmt.Sprintf("/api/people/%v/name", tomID), map[string]any{"name": "Thomas Quill"}, "Cookie", admin))
	a.disable(admin, tomID)
	if r := a.erase(admin, tomID, "tom@example.com"); r.status != 202 {
		t.Fatalf("erase: %d %v", r.status, r.body)
	}
	eventually(t, "Tom erased", a.gone("tom@example.com"))
	tables, err := a.pool.Tables(t.Context(), a.pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		for _, row := range a.dbRows("SELECT * FROM " + name) {
			if l := strings.ToLower(row); strings.Contains(l, "tom@example.com") || strings.Contains(l, "quill") {
				t.Errorf("%s still holds %s", name, row)
			}
		}
	}
	for who, w := range map[string]map[string]any{"a trainer": a.way(tia, role, sam), "Sam": a.myWay(samC, role)} {
		if got := standingOf(w); got != "open 1/3 v2" {
			t.Errorf("%s reads %s", who, got)
		}
		if s := sliceOf(w["items"])[1].(map[string]any)["signature"].(map[string]any); s["byEmail"] != "" || s["at"] == "" {
			t.Errorf("%s reads a signature by %v", who, s)
		}
	}
	// What Tom sent waits on, and whoever changed none of it approves it. A member reads which version is in use.
	a.must(204, a.judge(tia, role, "publish", showing(a.book(tia, role)), ""))
	if got := a.must(200, a.do("GET", fmt.Sprintf("/api/work-roles/%v/holders/page", role), nil, "Cookie", samC))["book"]; got != 3.0 {
		t.Errorf("the version in use: %v", got)
	}
}

// Ludus being away stops no erasure: it waits, says so, and ends once Ludus answers. Meanwhile the account cannot be enabled.
func TestErasingWaitsForLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	sam := a.addPerson("sam@example.com", false, false)
	id := a.personID(admin, "sam@example.com")
	a.passOne(sam, "guildhallp2", "one-flag")
	for rid := range a.ranges(admin) {
		a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", rid), nil, "Cookie", admin)
		a.waitGone(admin, rid)
	}
	a.disable(admin, id)
	reached, release := a.ludus.HoldRequest("DELETE", "/api/v2/user/guildhallp2")
	defer release()
	a.must(202, a.erase(admin, id, "sam@example.com"))
	a.awaitHold(reached, nil)
	if p := a.person(admin, id); p["deleting"] != true || p["erasing"] != true {
		t.Fatalf("while Ludus answers nothing: %v", p)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{}, "Cookie", admin); r.status != 409 {
		t.Fatalf("enable somebody who is being erased: %d %v", r.status, r.body)
	}
	a.must(202, a.erase(admin, id, "sam@example.com")) // again, should the first have given up
	release()
	eventually(t, "Sam erased", a.gone("sam@example.com"))
	if n := a.count("SELECT count(*) FROM attempts"); n != 0 {
		t.Fatalf("%d Attempts are left", n)
	}
}

// A key that ends while its person is being erased leaves no name of their Ludus user in the audit.
func TestAKeyThatEndsWhileItsPersonIsErasedLeavesNoName(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	staff := a.addPerson("staff@example.com", false, true)
	id := a.personID(admin, "staff@example.com")
	user := a.ludusUser(staff)
	reached, release := a.ludus.HoldRequest("GET", "/api/v2/user/apikey")
	defer release()
	a.disable(admin, id) // the key ends, and Ludus takes its time
	a.awaitHold(reached, nil)
	a.must(202, a.erase(admin, id, "staff@example.com"))
	release()
	eventually(t, "the person erased", a.gone("staff@example.com"))
	if ev := a.auditEvents(admin, url.Values{"action": {"person.end_ludus_key"}}); len(ev) != 1 || ev[0]["target"] != "ludus_user:"+db.Erased {
		t.Fatalf("the end of the key in the audit: %v", ev)
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE target = $1", "ludus_user:"+user); n != 0 {
		t.Fatalf("%d events still name the Ludus user", n)
	}
}

// Whom the second-person rule no longer knows, as they were erased, does not get past it with a new account: what they
// helped to make takes an Admin.
func TestAnErasedMakersReleaseTakesAnAdmin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.secondPerson(true)
	a.writeCourse("pages", pages("# One\n"))
	rel := a.must(200, a.submitCourse(ann, "pages"))
	id := a.personID(admin, "ann@example.com")
	a.disable(admin, id)
	a.must(202, a.erase(admin, id, "ann@example.com"))
	eventually(t, "Ann erased", a.gone("ann@example.com"))
	again := a.author("ann@example.com")
	if r := a.approve(again, rel["id"], ""); r.status != 403 {
		t.Fatalf("Ann's new account approves Ann's work: %d %v", r.status, r.body)
	}
	if v := a.release(again, rel["id"]); v["whyNot"] == "" || v["submittedBy"] != db.Erased {
		t.Fatalf("the page: %v", v)
	}
	a.must(200, a.approve(admin, rel["id"], ""))
}

// An export goes once its day is over though nobody starts another: no longer served at once, and out of the database
// soon after, so no later backup holds it. Until then an Admin finds it in the list and downloads it whole.
func TestAnExportIsListedDownloadedAndGoesAfterItsDay(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	version := a.geoAssigned(admin, "sam@example.com")
	l := a.started(sam, 0)
	if r := a.put(l, l.stmt("initialized", l.activity, true, nil)); r.status != 204 {
		t.Fatalf("a statement: %d", r.status)
	}
	st, x, b := a.startExport(admin, "statements", map[string]any{"person": a.personID(admin, "sam@example.com"), "version": version})
	if st != 201 {
		t.Fatalf("start: %d %s", st, b)
	}
	if _, all := a.list(admin, "/api/records/exports"); len(all) != 1 || all[0]["id"] != float64(x.ID) || all[0]["total"] != float64(x.Total) {
		t.Fatalf("the list: %v", all)
	}
	file := fmt.Sprintf("/api/records/exports/%d/file", x.ID)
	st, b = a.rawGet(file, admin)
	lines := slices.Collect(strings.Lines(string(b)))
	if st != 200 || len(lines) != x.Total || !json.Valid([]byte(lines[0])) {
		t.Fatalf("the file: %d %s", st, b)
	}
	for i, item := range a.pagesOf(admin, x, 1) {
		if strings.TrimSpace(lines[i]) != string(item) {
			t.Fatalf("line %d is not item %d: %s", i, i, lines[i])
		}
	}
	a.advance(24*time.Hour + time.Minute)
	admin = a.signIn(adminEmail)
	if st, _ := a.rawGet(file, admin); st != 404 {
		t.Fatalf("a day later: %d", st)
	}
	a.start()
	eventually(t, "the export deleted", func() bool { return a.count("SELECT count(*) FROM record_export_items") == 0 })
}

// Someone removed between the reading of an export and its writing is not in it.
func TestAnExportHoldsNobodyRemovedWhileItWasRead(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	a.geoAssigned(admin, "sam@example.com")
	a.started(sam, 0)
	id := a.personID(admin, "sam@example.com")
	if _, x, _ := a.startExport(admin, "results", nil); x.Total == 0 {
		t.Fatal("Sam has no results to export")
	}
	reached, release := a.holdQuery("turn")
	total := make(chan int, 1)
	go func() {
		_, x, _ := a.startExport(admin, "results", nil)
		total <- x.Total
	}()
	<-reached // read, and waiting to write
	a.sql("DELETE FROM people WHERE id = $1", id)
	release()
	if n := <-total; n != 0 {
		t.Fatalf("the export holds %d results of someone who is gone", n)
	}
}
