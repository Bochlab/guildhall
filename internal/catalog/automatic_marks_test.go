package catalog

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

func TestAutomaticMarksUseCurrentNativeGrades(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	js := func(v any) []byte {
		t.Helper()
		b, err := json.Marshal(v)
		must(err)
		return b
	}
	pool, err := db.Open(ctx, "", t.TempDir())
	must(err)
	defer pool.Close()
	must(pool.Migrate(ctx))
	q := db.New(pool)
	learner, err := q.CreatePerson(ctx, db.CreatePersonParams{Email: "learner@example.com"})
	must(err)
	other, err := q.CreatePerson(ctx, db.CreatePersonParams{Email: "other@example.com"})
	must(err)

	weight := 2
	units := []api.CourseUnit{
		{Kind: KindRange, Key: "practice", Checks: []api.Check{{Kind: "flag", Key: "a", Points: 2}, {Kind: "state", Key: "b", Points: 1}}},
		{Kind: KindRange, Key: "missing"},
		{Kind: KindRange, Key: "technical", Checks: []api.Check{{Kind: "state", Key: "a", Points: 2}, {Kind: "state", Key: "b", Points: 1}}},
		{Kind: KindQuiz, Key: "quiz", Questions: []api.Question{{Key: "a", Weight: &weight}, {Key: "b"}}},
	}
	manifest := Manifest{AUs: []PackageAU{{Index: 0, Key: "practice", Kind: KindRange}, {Index: 1, Key: "quiz", Kind: KindQuiz}}}
	const slug = "course"
	addCourse := func() int64 {
		t.Helper()
		c, err := q.InsertCourse(ctx, db.InsertCourseParams{Slug: slug, Style: "course", Units: js(units)})
		must(err)
		_, err = q.ApproveCourse(ctx, c.ID)
		must(err)
		must(q.InsertCoursePackage(ctx, db.InsertCoursePackageParams{
			CourseID: c.ID, Source: "folder", Zip: []byte{}, Manifest: js(manifest), ActivityKey: fmt.Sprint(c.ID),
		}))
		return c.ID
	}
	oldCourse := addCourse()
	_, err = q.RetireCourse(ctx, oldCourse)
	must(err)
	course := addCourse()

	rangeGrade := func(person, version int64, unit string, points int32, passed, back, pending bool, reason string) {
		t.Helper()
		a, err := q.InsertAttempt(ctx, db.InsertAttemptParams{
			PersonID: person, CourseID: version, Course: slug, Unit: unit, Answers: db.JSON(`{}`),
		})
		must(err)
		if pending {
			return
		}
		_, err = q.GradeAttempt(ctx, db.GradeAttemptParams{ID: a.ID, Points: points, Total: 3, Passed: passed, GivenBack: back,
			Results: js([]api.CheckResult{{Key: "a", Passed: points >= 2}, {Key: "b", Passed: points == 3, Reason: reason}}),
		})
		must(err)
	}
	rangeGrade(learner.ID, oldCourse, "practice", 3, true, false, false, "")
	rangeGrade(other.ID, course, "practice", 3, true, false, false, "")
	rangeGrade(learner.ID, course, "practice", 2, false, false, false, "")
	rangeGrade(learner.ID, course, "practice", 3, true, true, false, "")
	rangeGrade(learner.ID, course, "practice", 3, true, false, true, "")
	rangeGrade(learner.ID, course, "technical", 2, false, false, false, "The VM could not be reached.")
	rangeGrade(learner.ID, course, "practice", 3, false, false, false, "")

	code := "registration"
	must(q.AddRegistration(ctx, db.AddRegistrationParams{PersonID: learner.ID, CourseID: course, Code: code}))
	regID, err := q.FindRegistration(ctx, db.FindRegistrationParams{PersonID: learner.ID, CourseID: course})
	must(err)
	activity := cmi5Course(manifest, fmt.Sprint(course)).AUs[1].ID
	quizGrade := func(session, mode string, passed, failed, a, b bool) {
		t.Helper()
		state := db.JSON(js(cmi5.Session{ID: session, AU: 1, Mode: mode, Completed: true, Passed: passed, Failed: failed}))
		id, err := q.AddLaunch(ctx, db.AddLaunchParams{RegistrationID: regID, AuIndex: 1, Mode: mode, Session: state})
		must(err)
		must(q.AddAUSession(ctx, db.AddAUSessionParams{LaunchID: id, Grants: db.Strings{}}))
		score := 0.67
		if a && b {
			score = 1
		}
		must(q.SaveAUSession(ctx, db.SaveAUSessionParams{
			LaunchID: id, State: db.JSON(`{}`), Score: sql.NullFloat64{Float64: score, Valid: passed || failed},
		}))
		for i, answer := range []bool{a, b} {
			key := []string{"a", "b"}[i]
			body := map[string]any{
				"object":  map[string]string{"id": activity + "/questions/" + key},
				"result":  map[string]bool{"success": answer},
				"context": map[string]any{"extensions": map[string]string{cmi5.By: "au"}},
			}
			must(q.AddStatement(ctx, db.AddStatementParams{ID: session + key, RegistrationID: regID, Session: session,
				AuIndex: 1, Verb: cmi5.VerbAnswered, Body: string(js(body)), StoredAt: db.At(time.Now()), ContextRegistration: code,
			}))
		}
		must(q.SaveLaunch(ctx, db.SaveLaunchParams{ID: id, Session: state, Over: true}))
	}
	quizGrade("graded", cmi5.Normal, false, true, true, false)
	quizGrade("review", cmi5.Review, true, false, true, true)
	quizGrade("ungraded", cmi5.Normal, false, false, true, true)

	rubric := api.CampaignRubric{Sections: []api.RubricSection{{Criteria: []api.RubricCriterion{
		{Key: "range", Course: slug, Unit: "practice", Source: KindRange, Max: 7, Required: true},
		{Key: "quiz", Course: slug, Unit: "quiz", Source: KindQuiz, Max: 7, Required: true},
		{Key: "wrong-source", Course: slug, Unit: "quiz", Source: KindRange, Max: 7},
		{Key: "missing", Course: slug, Unit: "missing", Source: KindRange, Max: 7},
		{Key: "technical", Course: slug, Unit: "technical", Source: KindRange, Max: 7},
		{Key: "manual", Course: slug, Unit: "practice", Source: "manual", Max: 7},
	}}}}
	got, err := automaticMarks(ctx, q, learner.ID, rubric)
	must(err)
	want := map[string]float64{"range": (float64(2) / 3) * 7, "quiz": (float64(2) / 3) * 7}
	if !maps.Equal(got, want) {
		t.Fatalf("automatic marks = %v, want %v", got, want)
	}

	rangeGrade(learner.ID, course, "practice", 3, true, false, false, "")
	got, err = automaticMarks(ctx, q, learner.ID, rubric)
	must(err)
	want["range"] = 7
	if !maps.Equal(got, want) {
		t.Fatalf("automatic marks after passing the range = %v, want %v", got, want)
	}
	_, err = q.RetireCourse(ctx, course)
	must(err)
	got, err = automaticMarks(ctx, q, learner.ID, rubric)
	must(err)
	if len(got) != 0 {
		t.Fatalf("automatic marks on a retired Course = %v, want none", got)
	}

	t.Run("new approval keeps the learner's release", func(t *testing.T) {
		_, err := q.BringBackCourse(ctx, course)
		must(err)
		must(q.StartRelease(ctx, db.StartReleaseParams{PersonID: learner.ID, ID: course}))
		must(q.ReplaceLiveCourse(ctx, slug))
		newer := addCourse()

		got, err := automaticMarks(ctx, q, learner.ID, rubric)
		must(err)
		if !maps.Equal(got, want) {
			t.Fatalf("automatic marks after approving release %d with the learner still on %d = %v, want %v", newer, course, got, want)
		}
	})
}
