package server_test

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// recorded are the verbs of what the engine and AUs said in session, in order.
func (a *app) recorded(session string) (out []string) {
	a.t.Helper()
	for _, s := range a.statements() {
		if s.session == session {
			out = append(out, s.verb)
		}
	}
	return out
}

// noAttempt fails when the person has an Attempt.
func (a *app) noAttempt(what string, person any) {
	a.t.Helper()
	var n int
	if err := a.pool.QueryRowContext(a.t.Context(), "SELECT count(*) FROM attempts WHERE person_id = $1", person).Scan(&n); err != nil || n != 0 {
		a.t.Fatalf("%s: %d Attempts, %v", what, n, err)
	}
}

// refusedAndEnded checks that r was refused as an action on a launch no longer open, and that the launch's session is
// over with no outcome.
func (a *app) refusedAndEnded(what string, r resp) {
	a.t.Helper()
	if r.status != 409 || r.body["code"] != "au_closed" {
		a.t.Fatalf("%s: %d %v", what, r.status, r.body)
	}
	if open := a.openLaunches(); len(open) != 0 {
		a.t.Fatalf("%s: still open: %v", what, open)
	}
	for _, s := range a.statements() {
		if slices.Contains([]string{"completed", "passed", "failed", "scored", "waived"}, s.verb) {
			a.t.Fatalf("%s: recorded %s", what, s.verb)
		}
	}
}

// A launch stays with the version it was made of: once the person is moved to another, an open activity takes nothing more, nor
// does a Submit that waited while it happened, and the next launch is in a new registration of the new version. An Exam
// sitting stays with its version instead.
func TestALaunchIsPinnedToItsCourseVersion(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (a *app, admin, trainee string, tid any) {
		a = newApp(t)
		admin = a.adminCookie()
		trainee = a.addPerson("trainee@example.com", false, false)
		return a, admin, trainee, a.personID(admin, "trainee@example.com")
	}
	next := func(files map[string]string, page string) map[string]string {
		files = maps.Clone(files)
		files[page] += "Changed.\n"
		return files
	}
	// relaunched checks that the last launch, made after the move to v2, is of v2 in a registration of its own.
	relaunched := func(a *app, v2 any) {
		a.t.Helper()
		ls := a.launches()
		first, last := ls[0], ls[len(ls)-1]
		if fmt.Sprint(last.course) != fmt.Sprint(v2) || last.course == first.course || last.reg == first.reg {
			a.t.Fatalf("the launches: %v, v2 is %v", ls, v2)
		}
	}
	t.Run("an activity", func(t *testing.T) {
		t.Parallel()
		a, admin, trainee, _ := setup(t)
		a.basicsAssigned(admin, "trainee@example.com")
		id, _ := a.playAU(trainee, "basics", 0, "")
		v2 := a.newVersion(admin, "basics", next(basicsFiles(), "intro.md"))
		a.moved(admin, v2, 0, true)
		a.refusedAndEnded("complete on v1", a.auDo(trainee, id, "complete", nil))
		a.playAU(trainee, "basics", 0, "")
		relaunched(a, v2)
	})
	t.Run("a Submit", func(t *testing.T) {
		t.Parallel()
		a, admin, trainee, tid := setup(t)
		a.flagsReady(admin, trainee)
		l := a.rangeLaunch(trainee, "flags", "one", "")
		var v2 any
		r := a.waitedSubmit(func() resp { return a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc"}) },
			func() {
				v2 = a.newVersion(admin, "flags", next(flagCourse(), "one.md"))
				a.moved(admin, v2, 0, true)
			})
		a.refusedAndEnded("the waited Submit", r)
		a.noAttempt("the waited Submit", tid)
		a.rangeLaunch(trainee, "flags", "one", "")
		relaunched(a, v2)
	})
	t.Run("an Exam sitting", func(t *testing.T) {
		t.Parallel()
		a, admin, trainee, tid := setup(t)
		v1, _ := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
		a.examUnitDeployed(trainee, "guildhallp2", "two")
		l := a.rangeLaunch(trainee, "exam", "two", "")
		if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "nope"}); r.status != 202 {
			t.Fatalf("the first Submit: %d %v", r.status, r.body)
		}
		a.moved(admin, a.newVersion(admin, "exam", next(examCourse(), "one.md")), 0, true)
		if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "abc"}); r.status != 202 {
			t.Fatalf("the second Submit, once v2 is Approved: %d %v", r.status, r.body)
		}
		if on := a.dbRows("SELECT course_id FROM attempts WHERE person_id = $1", tid); fmt.Sprint(on) != fmt.Sprintf("[%v %v]", v1, v1) {
			t.Fatalf("the Attempts are on %v, not v1 %v", on, v1)
		}
	})
}

// The same Submit sent many times at once is one Attempt, the answer to each, also when it is an Exam's last.
func TestTheSameSubmitSentAtOnceIsOneAttempt(t *testing.T) {
	t.Parallel()
	for _, slug := range []string{"flags", "exam"} {
		t.Run(slug, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			key, answers := "one", map[string]string{"fixed": "answer-abc"}
			if slug == "exam" {
				a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
				a.examUnitDeployed(trainee, "guildhallp2", "one")
				key, answers = "one", map[string]string{"fixed": "abc"}
			} else {
				a.flagsReady(admin, trainee)
			}
			l := a.rangeLaunch(trainee, slug, key, "")
			a.holdGrades() // a grade ends an ordinary launch, and the test is of the Submits alone
			act := newAction()
			got := make(chan resp, 6)
			for range cap(got) {
				go func() { got <- a.submitOn(trainee, l, act, answers) }()
			}
			ids := map[any]bool{}
			for range cap(got) {
				r := <-got
				if r.status != 202 {
					t.Errorf("a Submit: %d %v", r.status, r.body)
				}
				ids[r.body["id"]] = true
			}
			var n int
			if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM attempts WHERE person_id = $1", tid).Scan(&n); err != nil || n != 1 || len(ids) != 1 {
				t.Fatalf("%d Attempts, answered as %v, %v", n, ids, err)
			}
			if slug == "exam" {
				if used := a.examUnit(trainee, "one")["submitsUsed"]; used != 1.0 {
					t.Fatalf("Submits used: %v", used)
				}
			}
		})
	}
}

// An activity of an Exam opens only in its sitting: not before its open day, and one left open past the close day
// takes nothing more and ends.
func TestAnExamActivityIsOpenOnlyInItsSitting(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.examAssigned(admin, a.personID(admin, "trainee@example.com"), dayFrom(1), dayFrom(1))
	if r := a.launchAU(trainee, "exam", 0, nil); r.status/100 != 4 {
		t.Fatalf("a launch before the open day: %d %v", r.status, r.body)
	}
	if n := len(a.launches()); n != 0 {
		t.Fatalf("%d launches before the open day", n)
	}
	a.offset.Store(int64(24 * time.Hour))
	id, start := a.playAU(trainee, "exam", 0, "")
	if start.status != 200 {
		t.Fatalf("start in the sitting: %d %v", start.status, start.body)
	}
	a.offset.Store(int64(48 * time.Hour))
	a.refusedAndEnded("complete past the close day", a.auDo(trainee, id, "complete", nil))
	if r := a.launchAU(trainee, "exam", 0, nil); r.status/100 != 4 {
		t.Fatalf("a launch past the close day: %d %v", r.status, r.body)
	}
}

// Losing access ends an open activity and an open Range Unit, and access given back does not revive it: its next action
// is refused and ends its session, and a new launch goes on.
func TestAccessGivenBackDoesNotReviveALaunch(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"taken off the Assignment", "Course made Private", "disabled"} {
		for _, back := range []bool{false, true} {
			if how == "disabled" && !back {
				continue // there is no login to act with
			}
			t.Run(fmt.Sprintf("%s, back %v", how, back), func(t *testing.T) {
				t.Parallel()
				a := newApp(t)
				admin := a.adminCookie()
				trainee := a.addPerson("trainee@example.com", false, false)
				tid := a.personID(admin, "trainee@example.com")
				other := a.personID(admin, func() string { a.addPerson("other@example.com", false, false); return "other@example.com" }())
				a.flagsReady(admin, trainee) // Public
				a.basicsAssigned(admin)
				flags, basics := a.courseVersions(admin, "flags")[0]["id"], a.courseVersions(admin, "basics")[0]["id"]
				change := map[string]func(on bool){
					"Course made Private": func(on bool) { a.setVisibility(admin, flags, on); a.setVisibility(admin, basics, on) },
					"disabled": func(on bool) {
						if r := a.do("POST", fmt.Sprintf("/api/people/%v", tid), map[string]any{"disabled": !on}, "Cookie", admin); r.status != 200 {
							t.Fatalf("disabled %v: %d %v", !on, r.status, r.body)
						}
					},
				}[how]
				if how == "taken off the Assignment" {
					a.setVisibility(admin, flags, false)
					asg := map[string]any{}
					for _, slug := range []string{"flags", "basics"} {
						r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{tid, other}})
						if r.status != 201 {
							t.Fatalf("assign: %d %v", r.status, r.body)
						}
						asg[slug] = r.body["id"]
					}
					change = func(on bool) {
						ids := []any{other}
						if on {
							ids = append(ids, tid)
						}
						for slug, id := range asg {
							if r := a.do("POST", fmt.Sprintf("/api/assignments/%v", id), map[string]any{"kind": "course", "slug": slug, "personIds": ids}, "Cookie", admin); r.status/100 != 2 {
								t.Fatalf("edit the Assignment: %d %v", r.status, r.body)
							}
						}
					}
				} else {
					a.setVisibility(admin, basics, true)
				}
				page, _ := a.playAU(trainee, "basics", 0, "")
				unit := a.rangeLaunch(trainee, "flags", "one", "")
				change(false)
				if back {
					change(true)
				}
				if how == "disabled" {
					trainee = "__Host-Http-guildhall_session=" + sessionCookie(t, <-a.loginAsync("trainee@example.com", adminPass)).Value
				}
				if r := a.auDo(trainee, page, "complete", nil); r.status != 409 || r.body["code"] != "au_closed" {
					t.Fatalf("complete: %d %v", r.status, r.body)
				}
				a.refusedAndEnded("the Submit", a.submitOn(trainee, unit, newAction(), map[string]string{"fixed": "answer-abc"}))
				a.noAttempt("the Submit", tid)
				if !back {
					return
				}
				id, _ := a.playAU(trainee, "basics", 0, "")
				if r := a.auDo(trainee, id, "complete", nil); r.status != 200 {
					t.Fatalf("complete on a new launch: %d %v", r.status, r.body)
				}
				if r := a.submitOn(trainee, a.rangeLaunch(trainee, "flags", "one", ""), newAction(), map[string]string{"fixed": "answer-abc"}); r.status != 202 {
					t.Fatalf("a Submit on a new launch: %d %v", r.status, r.body)
				}
			})
		}
	}
}

const (
	cmi5Category = "https://w3id.org/xapi/cmi5/context/categories/cmi5"
	sessionExt   = "https://w3id.org/xapi/cmi5/context/extensions/sessionid"
)

// gradedStatement checks s as the cmi5 statement of a grade of Course version's AU: its verb, result and score, its
// registration and session, the publisher's AU ID in its grouping, and exactly the categories want.
func (a *app) gradedStatement(admin string, version any, s said, verb string, success bool, score map[string]any, want ...string) {
	a.t.Helper()
	bad := func(what string, got any) {
		a.t.Helper()
		a.t.Fatalf("the %s statement's %s: %v\n%s", verb, what, got, mustJSON(s.body))
	}
	au := a.do("GET", fmt.Sprintf("/api/courses/%v/package", version), nil, "Cookie", admin).body["manifest"].(map[string]any)["aus"].([]any)[s.au].(map[string]any)
	if s.verb != verb || !strings.HasPrefix(fmt.Sprint(get(s.body, "verb", "id")), "http") || verbOf(get(s.body, "verb", "id").(string)) != verb {
		bad("verb", get(s.body, "verb", "id"))
	}
	if s.body["id"] != s.id || s.body["version"] != "1.0.3" || s.body["stored"] == nil || s.body["timestamp"] == nil || s.body["authority"] == nil {
		bad("envelope", s.body)
	}
	if get(s.body, "actor", "objectType") != "Agent" || get(s.body, "actor", "account", "homePage") != "https://guildhall.invalid/person" || get(s.body, "actor", "account", "name") == "" {
		bad("actor", s.body["actor"])
	}
	if get(s.body, "result", "success") != success || !jsonEqual(get(s.body, "result", "score"), score) {
		bad("result", s.body["result"])
	}
	if len(s.reg) != 36 || get(s.body, "context", "registration") != s.reg {
		bad("registration", get(s.body, "context", "registration"))
	}
	if len(s.session) != 36 || get(s.body, "context", "extensions", sessionExt) != s.session {
		bad("session", get(s.body, "context", "extensions"))
	}
	if g := ids(get(s.body, "context", "contextActivities", "grouping")); !slices.Contains(g, au["id"].(string)) {
		bad("grouping", g)
	}
	cats := ids(get(s.body, "context", "contextActivities", "category"))
	slices.Sort(cats)
	slices.Sort(want)
	if !slices.Equal(cats, want) {
		bad("categories", cats)
	}
}

// Every graded result is a valid cmi5 statement in Guildhall's own store. A grade in its open session is that session's
// passed or failed, a cmi5 defined statement with the moveOn category. One no session takes (an Exam's sign-off, a grade
// after the unit counts) is a cmi5 allowed statement, scored, with a session ID and without the cmi5 category, and a
// pass that makes the unit count is waived with both.
func TestEveryGradedResultIsAValidCmi5Statement(t *testing.T) {
	t.Parallel()
	const fact = "https://guildhall.invalid/xapi/assessment"
	round := func(points, total any) float64 { return math.Round(points.(float64)/total.(float64)*1e4) / 1e4 }
	// inSession checks the outcome of launch l and that its session is a whole one.
	inSession := func(a *app, admin string, version, l any, at map[string]any, verb string, verbs ...string) {
		a.t.Helper()
		var session string
		for _, x := range a.launches() {
			if float64(x.id) == l {
				session = x.session
			}
		}
		if got := a.recorded(session); !slices.Equal(slices.DeleteFunc(got, func(v string) bool { return v == "satisfied" }), verbs) {
			a.t.Fatalf("the session's statements: %v, want %v", got, verbs)
		}
		i := slices.IndexFunc(a.statements(), func(s said) bool { return s.session == session && s.verb == verb })
		s := a.statements()[i]
		a.gradedStatement(admin, version, s, verb, verb == "passed", map[string]any{"scaled": round(at["points"], at["total"])}, cmi5Category, moveOnCategory)
		if d, _ := get(s.body, "result", "duration").(string); s.lms || !strings.HasPrefix(d, "PT") {
			a.t.Fatalf("the outcome's duration %q, lms %v", d, s.lms)
		}
	}
	t.Run("a Range Unit", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		admin := a.adminCookie()
		trainee := a.addPerson("trainee@example.com", false, false)
		root := a.flagsReady(admin, trainee)
		version := a.courseVersions(admin, "flags")[0]["id"]
		right := map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}
		submit := func(answers map[string]string) (any, map[string]any) {
			l := a.rangeLaunch(trainee, "flags", "one", "")
			if r := a.submitOn(trainee, l, newAction(), answers); r.status != 202 {
				t.Fatalf("submit: %d %v", r.status, r.body)
			}
			return l, a.delivered(trainee, l)
		}
		l, at := submit(map[string]string{"fixed": "answer-abc"})
		inSession(a, admin, version, l, at, "failed", "launched", "initialized", "failed", "terminated")
		l, at = submit(right)
		inSession(a, admin, version, l, at, "passed", "launched", "initialized", "completed", "passed", "terminated")
		_, at = submit(right) // the unit counts already
		f := a.statementsOf("scored")
		if len(f) != 1 || len(a.statementsOf("waived")) != 0 {
			t.Fatalf("scored %v, waived %v", f, a.statementsOf("waived"))
		}
		a.gradedStatement(admin, version, f[0], "scored", true,
			map[string]any{"scaled": round(at["points"], at["total"]), "raw": at["points"], "min": 0, "max": at["total"]}, fact)
	})
	t.Run("a CTF flag", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		admin := a.adminCookie()
		alice := a.addPerson("alice@example.com", false, false)
		a.approvedKali(admin)
		version := a.privateCourse(admin, "capture", ctfCourse())
		a.setScoreboard(admin, version, true)
		if r := a.assign(admin, map[string]any{"kind": "course", "slug": "capture", "personIds": []any{a.personID(admin, "alice@example.com")}}); r.status != 201 {
			t.Fatalf("assign: %d %v", r.status, r.body)
		}
		a.deployUnit(alice, "guildhallp2", "capture")
		l := a.rangeLaunch(alice, "capture", "one", "")
		if r := a.submitOn(alice, l, newAction(), map[string]string{"small": "abc"}); r.status != 202 {
			t.Fatalf("submit: %d %v", r.status, r.body)
		}
		at := a.delivered(alice, l)
		if at["points"] != 10.0 || at["total"] != 30.0 {
			t.Fatalf("the Attempt: %v", at)
		}
		inSession(a, admin, version, l, at, "passed", "launched", "initialized", "completed", "passed", "terminated")
		if got := a.ranked(admin, "capture", nil, nil); len(got) != 1 || !strings.HasPrefix(got[0], "1 alice@example.com 10 ") {
			t.Fatalf("the Scoreboard: %v", got)
		}
	})
	for _, result := range []string{"passed", "failed"} {
		t.Run("an Exam signed off "+result, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			version, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
			a.examTaken(admin, trainee, version, tid)
			if r := a.signOff(admin, asg, tid, result, ""); r.status != 204 {
				t.Fatalf("sign off: %d %v", r.status, r.body)
			}
			_, f := a.signed()
			w := a.statementsOf("waived")
			if len(f) != 2 || result == "passed" && len(w) != 2 || result == "failed" && len(w) != 0 {
				t.Fatalf("scored %v, waived %v", f, w)
			}
			for i, score := range []map[string]any{{"scaled": 1, "raw": 10, "min": 0, "max": 10}, {"scaled": 0, "raw": 0, "min": 0, "max": 10}} {
				a.gradedStatement(admin, version, f[i], "scored", i == 0, score, fact)
			}
			for i, s := range w {
				a.gradedStatement(admin, version, s, "waived", true, nil, cmi5Category, moveOnCategory)
				if get(s.body, "result", "completion") != true || s.au != f[i].au || s.reg != f[i].reg {
					t.Fatalf("the waiver: %v, of %v", s, f[i])
				}
			}
		})
	}
}

// A grade or a sign-off whose statement cannot be kept keeps nothing at all: no pass, XP, Scoreboard points or signed
// result without its statement. Tried again once it can, it is recorded once.
func TestAResultAndItsStatementCommitTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	tid := a.personID(admin, "trainee@example.com")
	version, asg := a.examAssigned(admin, tid, dayFrom(0), dayFrom(1))
	a.examTaken(admin, trainee, version, tid)
	a.publicCourse(admin, "one-flag", oneFlagCourse())
	learner := a.addPerson("learner@example.com", false, false)
	a.deployUnit(learner, "guildhallp3", "one-flag")
	l := a.rangeLaunch(learner, "one-flag", "one", "")
	stop := a.failQuery("AddStatement", "disk full")
	kept := a.kept()
	if r := a.signOff(admin, asg, tid, "passed", ""); r.status != 500 {
		t.Fatalf("a sign-off whose statement cannot be kept: %d %v", r.status, r.body)
	}
	if r := a.submitOn(learner, l, newAction(), map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	eventually(t, "the grade tried and put off", func() bool {
		return a.count("SELECT count(*) FROM jobs WHERE kind = 'grade' AND error <> ''") > 0
	})
	var records, passes, graded int
	if err := a.pool.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM exam_records), (SELECT count(*) FROM unit_passes),
		(SELECT count(*) FROM attempts WHERE course = 'one-flag' AND graded_at IS NOT NULL)`).Scan(&records, &passes, &graded); err != nil {
		t.Fatal(err)
	}
	if a.kept() != kept || records+passes+graded != 0 || a.xp(trainee) != 0 || a.xp(learner) != 0 || a.review(admin, asg, tid).body["signedAt"] != nil {
		t.Fatalf("kept without a statement: %d signed results, %d passes, %d grades, XP %v", records, passes, graded, a.xp(trainee))
	}
	stop()
	a.sql("UPDATE jobs SET run_at = $1", db.At(time.Now()))
	a.delivered(learner, l)
	if r := a.signOff(admin, asg, tid, "passed", ""); r.status != 204 {
		t.Fatalf("sign off again: %d %v", r.status, r.body)
	}
	if p, w := a.statementsOf("passed"), a.statementsOf("waived"); len(p) != 1 || len(w) != 2 || a.xp(trainee) != 20 || a.xp(learner) != 10 {
		t.Fatalf("passed %d, waived %d, XP %v and %v", len(p), len(w), a.xp(trainee), a.xp(learner))
	}
}

// A person's statements stay theirs when another person takes their email address.
func TestARecordStaysWithItsPersonWhenTheEmailIsUsedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	first := a.addPerson("carol@example.com", false, false)
	firstID := a.personID(admin, "carol@example.com")
	version := a.basicsAssigned(admin, "carol@example.com")
	a.setVisibility(admin, version, true)
	id, _ := a.playAU(first, "basics", 0, "")
	a.auDo(first, id, "complete", nil)
	of := func(person any) (out []string) {
		_, items := a.exported(admin, "statements", map[string]any{"person": person}, 50)
		for _, s := range items {
			out = append(out, s.ID)
		}
		return out
	}
	hers := of(firstID)
	a.sql("UPDATE people SET email = 'carol.before@example.com' WHERE id = $1", firstID)
	second := a.addPerson("carol@example.com", false, false)
	secondID := a.personID(admin, "carol@example.com")
	if got := of(secondID); len(got) != 0 || len(hers) == 0 {
		t.Fatalf("the second person starts with %v; the first had %v", got, hers)
	}
	a.playAU(second, "basics", 0, "")
	theirs := of(secondID)
	if got := of(firstID); !slices.Equal(got, hers) || len(theirs) == 0 || slices.ContainsFunc(theirs, func(s string) bool { return slices.Contains(hers, s) }) {
		t.Fatalf("the first person's %v, were %v; the second's %v", got, hers, theirs)
	}
	for person, n := range map[any]int{firstID: len(hers), secondID: len(theirs)} {
		got := 0
		for _, e := range a.timelineOf(admin, version, person, 50) {
			if e["kind"] == "statement" {
				got++
			}
		}
		if got != n {
			t.Fatalf("person %v's Timeline has %d statements, want %d", person, got, n)
		}
	}
	if l := a.launches(); l[0].actor == l[1].actor {
		t.Fatalf("one actor for two people: %v", l)
	}
}

// Reading Service health changes nothing: it only selects, and asks Ludus only to read.
func TestReadingServiceHealthChangesNothing(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.sweep = time.Hour
	a.start()
	admin := a.adminCookie()
	writes := func() int {
		a.queries.mu.Lock()
		defer a.queries.mu.Unlock()
		return a.queries.writes
	}
	before, calls := writes(), len(a.ludus.Calls())
	for range 2 {
		a.healthRead(admin)
	}
	if after := writes(); after != before {
		t.Fatalf("%d writes by reading health", after-before)
	}
	for _, c := range a.ludus.Calls()[calls:] {
		if c.Method != "GET" {
			t.Fatalf("health asked Ludus %s %s", c.Method, c.Path)
		}
	}
}
