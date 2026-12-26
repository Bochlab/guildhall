package server_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// stillOpen is how many deliveries and generated AUs still hold a grant.
func (a *app) stillOpen() (deliveries, aus int) {
	a.t.Helper()
	if err := a.pool.QueryRowContext(a.t.Context(), `SELECT (SELECT count(*) FROM deliveries WHERE ended_at IS NULL),
		(SELECT count(*) FROM au_sessions WHERE grants <> '[]')`).Scan(&deliveries, &aus); err != nil {
		a.t.Fatal(err)
	}
	return deliveries, aus
}

// Whatever takes a person's access away ends their open publisher delivery and generated AU as it commits. Each change is
// the bare query, with nothing beside it that says so: db.Tx sees to it (db.endsAccess names the queries).
func TestEveryWayToLoseAccessEndsWhatIsOpen(t *testing.T) {
	t.Parallel()
	yesterday := db.Date{Time: time.Now().AddDate(0, 0, -3), Valid: true}
	ways := map[string]struct {
		grant string // staff, public, class, or an Assignment by name
		lose  func(ctx context.Context, q *db.Queries, person, assignment, class, geo, basics int64) error
	}{
		"staff role removed": {"staff", func(ctx context.Context, q *db.Queries, p, _, _, _, _ int64) error {
			return q.SetRoles(ctx, db.SetRolesParams{ID: p})
		}},
		"disabled": {"", func(ctx context.Context, q *db.Queries, p, _, _, _, _ int64) error {
			return q.SetRoles(ctx, db.SetRolesParams{ID: p, Disabled: true})
		}},
		"being deleted": {"", func(ctx context.Context, q *db.Queries, p, _, _, _, _ int64) error {
			return q.MarkPersonDeleting(ctx, p)
		}},
		"taken off the Assignment": {"", func(ctx context.Context, q *db.Queries, _, a, _, _, _ int64) error {
			return q.ClearAssignmentPeople(ctx, a)
		}},
		"Assignment of another Course": {"", func(ctx context.Context, q *db.Queries, _, a, _, geo, _ int64) error {
			_, err := q.UpdateAssignment(ctx, db.UpdateAssignmentParams{ID: a, Kind: "course", Slug: "other", CourseID: sql.NullInt64{Int64: geo, Valid: true}})
			return err
		}},
		"Assignment closed": {"", func(ctx context.Context, q *db.Queries, _, a, _, geo, _ int64) error {
			_, err := q.UpdateAssignment(ctx, db.UpdateAssignmentParams{ID: a, Kind: "course", Slug: "geo", CourseID: sql.NullInt64{Int64: geo, Valid: true}, ClosesOn: yesterday})
			return err
		}},
		"Assignment deleted": {"", func(ctx context.Context, q *db.Queries, _, a, _, _, _ int64) error {
			_, err := q.DeleteAssignment(ctx, a)
			return err
		}},
		"Exam ended": {"", func(ctx context.Context, q *db.Queries, p, a, _, geo, _ int64) error {
			_, err := q.EndExam(ctx, db.EndExamParams{AssignmentID: a, PersonID: p, EndedBy: "x", CourseID: sql.NullInt64{Int64: geo, Valid: true}})
			return err
		}},
		"Class deleted": {"class", func(ctx context.Context, q *db.Queries, _, _, c, _, _ int64) error {
			_, err := q.DeleteClass(ctx, c)
			return err
		}},
		"Class left": {"class", func(ctx context.Context, q *db.Queries, p, _, c, _, _ int64) error {
			_, err := q.RemoveClassPerson(ctx, db.RemoveClassPersonParams{ClassID: c, PersonID: p})
			return err
		}},
		"Class off the Assignment": {"class", func(ctx context.Context, q *db.Queries, _, a, _, _, _ int64) error {
			return q.ClearAssignmentClasses(ctx, a)
		}},
		"made Private": {"public", func(ctx context.Context, q *db.Queries, _, _, _, geo, basics int64) error {
			for _, id := range []int64{geo, basics} {
				if _, err := q.SetCoursePublic(ctx, db.SetCoursePublicParams{ID: id}); err != nil {
					return err
				}
			}
			return nil
		}},
	}
	for name, way := range ways {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, way.grant == "staff")
			person := int64(a.personID(admin, "trainee@example.com").(float64))
			geo, basics := a.geoAssigned(admin), a.basicsAssigned(admin)
			reach := map[string]any{"kind": "course", "personIds": []any{person}}
			var class int64
			switch way.grant {
			case "public":
				a.setVisibility(admin, geo, true)
				a.setVisibility(admin, basics, true)
			case "class":
				class = int64(a.newClass(admin, "Red").body["id"].(float64))
				a.joinClass(admin, person, class)
				reach = map[string]any{"kind": "course", "classIds": []any{class}}
			}
			assignments := []int64{0, 0}
			if way.grant == "" || way.grant == "class" {
				for i, slug := range []string{"geo", "basics"} {
					reach["slug"] = slug
					r := a.assign(admin, reach)
					if r.status != 201 {
						t.Fatalf("assign: %d %v", r.status, r.body)
					}
					assignments[i] = int64(r.body["id"].(float64))
				}
			}
			a.handedOver(trainee, 0)
			a.playAU(trainee, "basics", 0, "")
			if d, u := a.stillOpen(); d != 1 || u != 1 {
				t.Fatalf("before: %d deliveries and %d AUs", d, u)
			}
			// A change of something else ends nothing.
			a.write(func(q *db.Queries) error {
				return q.SetAvatar(t.Context(), db.SetAvatarParams{ID: person, Avatar: "fox"})
			})
			if d, u := a.stillOpen(); d != 1 || u != 1 {
				t.Fatalf("after another change: %d deliveries and %d AUs", d, u)
			}
			for _, asg := range assignments {
				a.write(func(q *db.Queries) error { return way.lose(t.Context(), q, person, asg, class, geo, basics) }, sql.ErrNoRows)
			}
			if d, u := a.stillOpen(); d != 0 || u != 0 {
				t.Fatalf("still open: %d deliveries and %d AUs", d, u)
			}
		})
	}
}

// A Course retired, by hand or by its next release, takes nothing from who started it, whichever way they got it: what
// they have open stays open, and they launch its Range Unit, Submit and pass. Nobody new starts it.
func TestWhoStartedARetiredCourseFinishesIt(t *testing.T) {
	t.Parallel()
	for name, way := range map[string]struct{ kind, end string }{
		"Campaign": {"campaign", "retired"}, "Campaign, new release": {"campaign", "replaced"},
		"Assignment": {"course", "retired"}, "Assignment, new release": {"course", "replaced"},
		"public": {"public", "retired"}, "public, new release": {"public", "replaced"},
		"Campaign, retired, then a new release": {"campaign", "retired, replaced"}, "Assignment, retired, then a new release": {"course", "retired, replaced"},
		"public, retired, then a new release": {"public", "retired, replaced"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			sam, late := a.addPerson("sam@example.com", false, false), a.addPerson("late@example.com", false, false)
			people := []any{a.personID(admin, "sam@example.com"), a.personID(admin, "late@example.com")}
			a.approvedKali(admin)
			a.privateCourse(admin, "after", quizCourse("After"))
			id := a.privateCourse(admin, "work", mixqCourse())
			switch way.kind {
			case "campaign":
				soc := a.newClass(admin, "SOC").body["id"]
				for _, p := range people {
					a.joinClass(admin, p, soc)
				}
				a.must(201, a.assign(admin, map[string]any{"kind": "campaign", "title": "Work", "goal": "Do it.", "courses": []any{"work", "after"}, "classIds": []any{soc}}))
			case "course":
				a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "work", "personIds": people}))
			default:
				a.setVisibility(admin, id, true)
			}
			a.playAU(sam, "work", a.auIndex(sam, "work", "practice"), "")
			var newer any
			if strings.HasPrefix(way.end, "retired") {
				a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", id), map[string]any{}, "Cookie", admin))
			}
			if strings.HasSuffix(way.end, "replaced") {
				newer = a.newVersion(admin, "work", quizCourse("Other work"))
			}
			if _, open := a.stillOpen(); open != 1 {
				t.Fatalf("%d activities open", open)
			}
			a.answerAU(sam, "work", "practice", "x")
			a.deployUnit(sam, "guildhallp2", "work")
			a.graded(sam, "work", map[string]string{"fixed": "abc"})
			if c := a.learn(sam, "work").body; c["id"] != id || c["passedAt"] == nil {
				t.Fatalf("finished: %v", c)
			}
			if way.kind == "campaign" {
				if got := stepsView(a.campaignOn(sam)); !strings.HasPrefix(got, "1: 1 ") || strings.HasSuffix(got, " L") {
					t.Fatalf("the Campaign: %s", got)
				}
			}
			// Someone new starts the release they were given, unless it was retired, else the newest one.
			on := id
			if way.kind == "public" {
				on = newer
			}
			if way.end == "replaced" || on != nil && way.kind == "public" {
				if a.playAU(late, "work", a.auIndex(late, "work", "practice"), ""); fmt.Sprint(a.learn(late, "work").body["id"]) != fmt.Sprint(on) {
					t.Fatalf("someone new is on release %v, not %v", a.learn(late, "work").body["id"], on)
				}
				return
			}
			if l, u := a.launchAU(late, "work", 0, nil), a.launchUnit(late, "work", "one"); l.status < 400 || u.status < 400 {
				t.Fatalf("someone new started it: %d %v, %d %v", l.status, l.body, u.status, u.body)
			}
			if n := a.count("SELECT count(*) FROM registrations r JOIN courses c ON c.id = r.course_id WHERE c.slug = 'work' AND r.person_id = $1", people[1]); n != 0 {
				t.Fatalf("someone new has %d registrations", n)
			}
		})
	}
}

// What a change checks is what is in progress: a launch that another one replaced has no access left to lose.
func TestOnlyLaunchesInProgressAreChecked(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	for range 3 {
		a.handedOver(trainee, 0)
	}
	live, err := db.New(a.pool).LiveGrants(t.Context())
	if err != nil || len(live) != 1 {
		t.Fatalf("%d launches checked: %v", len(live), err)
	}
}

// write runs f in a write transaction; allowed errors roll it back and pass.
func (a *app) write(f func(*db.Queries) error, allowed ...error) {
	a.t.Helper()
	err := a.pool.Write(a.t.Context(), f)
	for _, ok := range allowed {
		if err == ok {
			return
		}
	}
	if err != nil {
		a.t.Fatal(err)
	}
}

// The Admin group's member who left it loses what staff access opened at the next sign-in. A sign-in that changes
// nothing asks nothing about access.
func TestASignInThatTakesAdminEndsWhatItOpened(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "corp.test", AdminGroup: "admins"})
	admin := a.adminCookie()
	a.geoAssigned(admin)
	a.basicsAssigned(admin)
	in := map[string]any{"email": "boss@corp.test", "groups": []string{"admins"}}
	boss := a.ssoCookie(idp, in)
	a.handedOver(boss, 0)
	a.playAU(boss, "basics", 0, "")
	a.queries.take()
	a.ssoCookie(idp, in)
	if n := a.queries.take(); n["LiveGrants"] != 0 {
		t.Errorf("a sign-in as before read the live grants")
	}
	if d, u := a.stillOpen(); d != 1 || u != 1 {
		t.Fatalf("after a sign-in as before: %d deliveries and %d AUs", d, u)
	}
	a.ssoCookie(idp, map[string]any{"email": "boss@corp.test"})
	if d, u := a.stillOpen(); d != 0 || u != 0 {
		t.Fatalf("still open: %d deliveries and %d AUs", d, u)
	}
}

// What a change reads to end lost access does not grow with the people who have something open.
func TestEndingLostAccessReadsAFixedNumberOfTimes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	var emails, cookies []string
	for i := range 12 {
		emails = append(emails, fmt.Sprintf("p%d@example.com", i))
		cookies = append(cookies, a.addPerson(emails[i], false, false))
	}
	a.geoAssigned(admin, emails...)
	for _, c := range cookies {
		a.handedOver(c, 0)
	}
	a.queries.take()
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, emails[0])), map[string]any{"isInstructor": false}, "Cookie", admin); r.status != 200 {
		t.Fatal(r)
	}
	n := a.queries.take()
	if n["LiveGrants"] != 1 {
		t.Fatalf("the change read the live grants %d times", n["LiveGrants"])
	}
	for name, k := range n {
		if k >= len(cookies) {
			t.Errorf("%s ran %d times with %d deliveries open", name, k, len(cookies))
		}
	}
}

// An Assignment holds people to its release until it closes. Of several, the newest release counts.
func TestAClosedAssignmentHoldsNobodyToItsRelease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	sam := a.addPerson("sam@example.com", false, false)
	day := func(d int) string { return a.rg.Now().Local().AddDate(0, 0, d).Format(time.DateOnly) }
	assign := func(closes string) {
		t.Helper()
		a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "work", "personIds": []any{a.personID(admin, "sam@example.com")}, "closesOn": closes}))
	}
	is := func(when string, want any) {
		t.Helper()
		if got := a.learn(sam, "work").body["id"]; fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: on release %v, not %v", when, got, want)
		}
	}
	a.approvedKali(admin)
	first := a.privateCourse(admin, "work", quizCourse("One"))
	assign(day(3))
	second := a.newVersion(admin, "work", quizCourse("Two"))
	is("a newer release", first)
	assign(day(1))
	is("two Assignments", second)
	third := a.newVersion(admin, "work", quizCourse("Three"))
	is("a third release", second)
	a.advance(48 * time.Hour)
	is("the second closed", first)
	a.setVisibility(admin, third, true)
	a.advance(48 * time.Hour)
	is("all closed, and it is public", third)
}
