package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

type nativeMark struct {
	fraction float64
	passed   bool
}

// automaticMarks fills the criteria tied to graded work on the learner's release of each Course.
func automaticMarks(ctx context.Context, q *db.Queries, personID int64, r api.CampaignRubric) (map[string]float64, error) {
	out := map[string]float64{}
	courses := map[string][]api.RubricCriterion{}
	for _, s := range r.Sections {
		for _, c := range s.Criteria {
			if c.Source == KindQuiz || c.Source == KindRange {
				courses[c.Course] = append(courses[c.Course], c)
			}
		}
	}
	if len(courses) == 0 {
		return out, nil
	}
	releases, err := q.ListPersonReleases(ctx, db.ListPersonReleasesParams{
		FromPerson: personID, ToPerson: personID, Today: localDay(),
	})
	if err != nil {
		return nil, err
	}
	// As in the progress projection, later rows take precedence, with the started release last.
	bySlug := map[string]db.ListPersonReleasesRow{}
	for _, release := range releases {
		bySlug[release.Slug] = release
	}
	for slug, criteria := range courses {
		release := bySlug[slug]
		id := release.CourseID
		if id == 0 {
			id, err = q.ApprovedCourse(ctx, slug)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		co, err := q.GetCourse(ctx, id)
		if err != nil {
			return nil, err
		}
		if co.Status == "retired" && release.Rule != ruleStarted {
			continue
		}
		units, err := Units(co.Units)
		if err != nil {
			return nil, err
		}
		wanted := map[string]api.CourseUnit{}
		hasRange, hasQuiz := false, false
		for _, c := range criteria {
			i := slices.IndexFunc(units, func(u api.CourseUnit) bool { return u.Key == c.Unit && u.Kind == c.Source })
			if i >= 0 && (c.Source != KindRange || units[i].MoveOn != MoveOnNotApplicable) {
				wanted[c.Unit] = units[i]
				hasRange = hasRange || c.Source == KindRange
				hasQuiz = hasQuiz || c.Source == KindQuiz
			}
		}
		marks := map[string][]nativeMark{}
		if hasRange {
			if err := automaticRangeMarks(ctx, q, personID, co, wanted, marks); err != nil {
				return nil, err
			}
		}
		if hasQuiz {
			if err := automaticQuizMarks(ctx, q, personID, co.ID, wanted, marks); err != nil {
				return nil, err
			}
		}
		for _, c := range criteria {
			if wanted[c.Unit].Kind != c.Source {
				continue
			}
			best := -1.0
			for _, mark := range marks[c.Unit] {
				if c.Required && !mark.passed && mark.fraction == 1 {
					continue // only a native pass may satisfy a required criterion
				}
				best = max(best, mark.fraction)
			}
			if best >= 0 {
				out[c.Key] = best * float64(c.Max)
			}
		}
	}
	return out, nil
}

func automaticRangeMarks(ctx context.Context, q *db.Queries, personID int64, co db.Course, wanted map[string]api.CourseUnit, marks map[string][]nativeMark) error {
	rows, err := q.ListAttempts(ctx, db.ListAttemptsParams{PersonID: personID, Course: co.Slug})
	if err != nil {
		return err
	}
	for _, r := range rows {
		a := r.Attempt
		u := wanted[a.Unit]
		if u.Kind != KindRange || a.CourseID != co.ID || a.AssignmentID.Valid || !a.GradedAt.Valid || a.GivenBack ||
			a.Total <= 0 || a.Points < 0 || a.Points > a.Total {
			continue
		}
		var checks []struct {
			Reason string
		}
		if err := json.Unmarshal(a.Results, &checks); err != nil {
			return err
		}
		// The Range grader records a missing answer as a measured zero. Other reasons mean a Check was not compared.
		if len(checks) != len(u.Checks) || slices.ContainsFunc(checks, func(check struct{ Reason string }) bool {
			return check.Reason != "" && check.Reason != "No answer was given."
		}) {
			continue
		}
		marks[a.Unit] = append(marks[a.Unit], nativeMark{float64(a.Points) / float64(a.Total), a.Passed})
	}
	return nil
}

func automaticQuizMarks(ctx context.Context, q *db.Queries, personID, version int64, wanted map[string]api.CourseUnit, marks map[string][]nativeMark) error {
	pk, err := q.GetCoursePackage(ctx, version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	var manifest Manifest
	if err := json.Unmarshal(pk.Manifest, &manifest); err != nil {
		return err
	}
	quizzes := map[int]api.CourseUnit{}
	var indices []int32
	for _, au := range manifest.AUs {
		if u := wanted[au.Key]; au.Kind == KindQuiz && u.Kind == KindQuiz {
			quizzes[au.Index] = u
			indices = append(indices, int32(au.Index))
		}
	}
	if len(indices) == 0 {
		return nil
	}

	launches, err := q.PersonVersionLaunches(ctx, db.PersonVersionLaunchesParams{PersonID: personID, CourseID: version})
	if err != nil {
		return err
	}
	statements, err := q.PersonStatements(ctx, db.PersonStatementsParams{PersonID: personID, CourseID: version, Aus: nText(db.In(indices))})
	if err != nil {
		return err
	}
	// The native quiz's displayed score is rounded. Its per-question statements retain the original results.
	answers := map[string]map[string]bool{}
	for _, s := range statements {
		if s.Sitting != 0 || s.Verb != cmi5.VerbAnswered {
			continue
		}
		var answer struct {
			Object  struct{ ID string }
			Result  struct{ Success *bool }
			Context struct{ Extensions map[string]json.RawMessage }
		}
		if err := json.Unmarshal([]byte(s.Body), &answer); err != nil {
			return err
		}
		if answer.Result.Success == nil || string(answer.Context.Extensions[cmi5.By]) != `"au"` {
			continue
		}
		if answers[s.Session] == nil {
			answers[s.Session] = map[string]bool{}
		}
		answers[s.Session][answer.Object.ID] = *answer.Result.Success
	}

	course := cmi5Course(manifest, pk.ActivityKey)
	for _, l := range launches {
		index := int(l.AuIndex)
		u, quiz := quizzes[index]
		if !quiz || l.Mode != cmi5.Normal || l.Sitting != 0 {
			continue
		}
		var s cmi5.Session
		if err := json.Unmarshal(l.Session, &s); err != nil {
			return err
		}
		results := answers[s.ID]
		// Completion is reported once per registration. A retry has its own
		// pass or fail and question evidence without another completion.
		if s.AU != index || s.Passed == s.Failed || len(results) != len(u.Questions) {
			continue
		}
		prefix := course.AUs[index].ID + "/questions/"
		earned, total := 0, 0
		for _, question := range u.Questions {
			right, recorded := results[prefix+url.PathEscape(question.Key)]
			if !recorded {
				total = 0
				break
			}
			weight := 1
			if question.Weight != nil {
				weight = *question.Weight
			}
			if right {
				earned += weight
			}
			total += weight
		}
		if total > 0 {
			marks[u.Key] = append(marks[u.Key], nativeMark{float64(earned) / float64(total), s.Passed})
		}
	}
	return nil
}
