package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	ErrCampaignReviewer  = errors.New("only an Admin or an Instructor of this Class outside its learner roster may review this Campaign")
	ErrNoCampaignRubric  = errors.New("this Campaign has no rubric")
	ErrCampaignRubricSet = errors.New("this Campaign already has a rubric")
	ErrPortfolioMoved    = errors.New("this portfolio changed since you opened it. Reload it before saving")
	ErrPortfolioClosed   = errors.New("this Campaign is closed for submissions today")
	ErrPortfolioReleased = errors.New("ask an Instructor to return this mark to draft before editing the portfolio")
	ErrPortfolioEmpty    = errors.New("feedback can be released after the learner submits a portfolio")
)

// CampaignRubric returns the rubric of a Campaign, if one has been attached.
func (c *Catalog) CampaignRubric(ctx context.Context, viewer db.Person, id int64) (api.CampaignPortfolio, error) {
	var out api.CampaignPortfolio
	err := c.pool.Snapshot(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if err := campaignReviewer(ctx, q, viewer, id); err != nil {
			return err
		}
		var err error
		out.Rubric, err = readCampaignRubric(ctx, q, id)
		return err
	})
	return out, err
}

func campaignReviewer(ctx context.Context, q *db.Queries, viewer db.Person, id int64) error {
	allowed, err := q.CampaignReviewAccess(ctx, db.CampaignReviewAccessParams{AssignmentID: id, Admin: viewer.IsAdmin, Viewer: viewer.ID})
	if err != nil {
		return db.NoRow(err, ErrNoAssignment)
	}
	if !allowed.Valid || !allowed.Bool {
		return ErrCampaignReviewer
	}
	return nil
}

func readCampaignRubric(ctx context.Context, q *db.Queries, id int64) (*api.CampaignRubric, error) {
	data, err := q.GetCampaignRubric(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rubric api.CampaignRubric
	if err := json.Unmarshal([]byte(data), &rubric); err != nil {
		return nil, err
	}
	return &rubric, nil
}

// AttachCampaignRubric attaches an immutable rubric and records the staff action with it.
func (c *Catalog) AttachCampaignRubric(ctx context.Context, viewer db.Person, id int64, rubric api.CampaignRubric, record func(context.Context, *db.Queries) error) error {
	return c.pool.Write(ctx, func(q *db.Queries) error {
		if err := campaignReviewer(ctx, q, viewer, id); err != nil {
			return err
		}
		slugs, err := q.CampaignCourseSlugs(ctx, id)
		if err != nil {
			return err
		}
		if err := validateRubric(rubric, slugs); err != nil {
			return &AssignmentError{err.Error()}
		}
		if err := checkRubricUnits(ctx, q, rubric); err != nil {
			return err
		}
		data, err := json.Marshal(rubric)
		if err != nil {
			return err
		}
		n, err := q.AttachCampaignRubric(ctx, db.AttachCampaignRubricParams{AssignmentID: id, Rubric: string(data)})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrCampaignRubricSet
		}
		return record(ctx, q)
	})
}

// checkRubricUnits validates against approved releases. Scoring respects a learner’s retained release.
func checkRubricUnits(ctx context.Context, q *db.Queries, rubric api.CampaignRubric) error {
	byCourse := map[string][]api.CourseUnit{}
	for _, section := range rubric.Sections {
		for _, criterion := range section.Criteria {
			if criterion.Source == "manual" {
				continue
			}
			us, ok := byCourse[criterion.Course]
			if !ok {
				id, err := q.ApprovedCourse(ctx, criterion.Course)
				if errors.Is(err, sql.ErrNoRows) {
					return &AssignmentError{fmt.Sprintf("no approved release of Course %q for automatic marking", criterion.Course)}
				}
				if err != nil {
					return err
				}
				co, err := q.GetCourse(ctx, id)
				if err != nil {
					return err
				}
				us, err = units(co)
				if err != nil {
					return err
				}
				byCourse[criterion.Course] = us
			}
			i := slices.IndexFunc(us, func(unit api.CourseUnit) bool {
				return unit.Key == criterion.Unit && unit.Kind == criterion.Source
			})
			switch {
			case i < 0:
				return &AssignmentError{fmt.Sprintf("Course %q has no %s unit %q for criterion %q", criterion.Course, criterion.Source, criterion.Unit, criterion.Key)}
			case criterion.Source == KindRange && us[i].MoveOn == MoveOnNotApplicable:
				return &AssignmentError{fmt.Sprintf("Course %q Range Unit %q is optional practice and cannot be scored for criterion %q", criterion.Course, criterion.Unit, criterion.Key)}
			}
		}
	}
	return nil
}

// portfolioOf reads a current class member's portfolio. Its first revision is zero until someone saves it.
func portfolioOf(ctx context.Context, q *db.Queries, assignment, person int64) (api.CampaignPortfolio, error) {
	var out api.CampaignPortfolio
	var err error
	out.Rubric, err = readCampaignRubric(ctx, q, assignment)
	if err != nil || out.Rubric == nil {
		return out, err
	}
	row, err := q.GetCampaignPortfolio(ctx, db.GetCampaignPortfolioParams{AssignmentID: assignment, PersonID: person})
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Text, out.Revision = row.Submission, int(row.Revision)
	out.SharedFeedback = row.SharedFeedback
	if err := json.Unmarshal([]byte(row.PreviousMark), &out.Previous); err != nil {
		return out, err
	}
	err = json.Unmarshal([]byte(row.Mark), &out.Mark)
	return out, err
}

func rosterCampaign(ctx context.Context, q *db.Queries, assignment, person int64) (db.Assignment, error) {
	a, err := q.CampaignRosterAssignment(ctx, db.CampaignRosterAssignmentParams{AssignmentID: assignment, PersonID: person})
	return a, db.NoRow(err, ErrNotOnAssignment)
}

// CampaignPortfolio reads a whole review in one snapshot. Staff see up-to-date evidence until the mark is released.
func (c *Catalog) CampaignPortfolio(ctx context.Context, viewer db.Person, assignment, person int64, staff bool) (api.CampaignPortfolio, error) {
	var out api.CampaignPortfolio
	err := c.pool.Snapshot(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if staff {
			if err := campaignReviewer(ctx, q, viewer, assignment); err != nil {
				return err
			}
		} else if viewer.ID != person {
			return ErrNotOnAssignment
		}
		if _, err := rosterCampaign(ctx, q, assignment, person); err != nil {
			return err
		}
		var err error
		out, err = portfolioOf(ctx, q, assignment, person)
		if !staff {
			out.Previous = nil
		}
		if err != nil || out.Rubric == nil || out.Mark != nil && out.Mark.Released {
			return err
		}
		if !staff {
			out.Mark = nil
			return nil
		}
		var input api.MarkingRequest
		if draft := out.Mark; draft != nil {
			input.Marks, input.Gates, input.Feedback = draft.Marks, draft.Gates, draft.Feedback
		}
		automatic, err := automaticMarks(ctx, q, person, *out.Rubric)
		if err != nil {
			return err
		}
		mark, err := markPortfolio(*out.Rubric, input, automatic)
		if err != nil {
			return err
		}
		out.Mark = &mark
		return nil
	})
	return out, err
}

func portfolioText(text string) error {
	if strings.TrimSpace(text) == "" {
		return &AssignmentError{"enter some portfolio text before submitting"}
	}
	if utf8.RuneCountInString(text) > 32000 {
		return &AssignmentError{"portfolio text is limited to 32000 characters"}
	}
	if strings.ContainsRune(text, 0) {
		return &AssignmentError{"portfolio text cannot contain a null character"}
	}
	return nil
}

// SubmitCampaignPortfolio replaces the learner's text and clears the draft mark in the same write.
func (c *Catalog) SubmitCampaignPortfolio(ctx context.Context, assignment, person int64, input api.PortfolioRequest) error {
	return c.pool.Write(ctx, func(q *db.Queries) error {
		a, err := rosterCampaign(ctx, q, assignment, person)
		if err != nil {
			return err
		}
		current, err := portfolioOf(ctx, q, assignment, person)
		if err != nil {
			return err
		}
		if current.Rubric == nil {
			return ErrNoCampaignRubric
		}
		if !open(dayOf(a.OpensOn), dayOf(a.ClosesOn), c.Now().Local().Format(time.DateOnly)) {
			return ErrPortfolioClosed
		}
		if input.Revision != current.Revision {
			return ErrPortfolioMoved
		}
		if current.Mark != nil && current.Mark.Released {
			return ErrPortfolioReleased
		}
		if err := portfolioText(input.Text); err != nil {
			return err
		}
		return q.SaveCampaignPortfolio(ctx, db.SaveCampaignPortfolioParams{
			AssignmentID: assignment, PersonID: person, Submission: input.Text, Mark: "null", SharedFeedback: current.SharedFeedback,
		})
	})
}

// MarkCampaignPortfolio saves the staff inputs for a draft, or a snapshot of the calculated result on release.
func (c *Catalog) MarkCampaignPortfolio(ctx context.Context, viewer db.Person, assignment, person int64, input api.MarkingRequest, record func(context.Context, *db.Queries) error) error {
	return c.pool.Write(ctx, func(q *db.Queries) error {
		if err := campaignReviewer(ctx, q, viewer, assignment); err != nil {
			return err
		}
		if _, err := rosterCampaign(ctx, q, assignment, person); err != nil {
			return err
		}
		current, err := portfolioOf(ctx, q, assignment, person)
		if err != nil {
			return err
		}
		if current.Rubric == nil {
			return ErrNoCampaignRubric
		}
		if input.Revision != current.Revision {
			return ErrPortfolioMoved
		}
		if input.Release && current.Mark != nil && current.Mark.Released {
			return ErrPortfolioReleased
		}
		if input.ShareFeedback {
			if input.Release || current.Mark != nil && current.Mark.Released || strings.TrimSpace(input.Feedback) == "" {
				return &AssignmentError{"share non-empty feedback from an open draft"}
			}
			current.SharedFeedback = c.Now().UTC().Format(time.RFC3339) + " · " + input.Feedback
		}
		if (input.Release || input.ShareFeedback) && strings.TrimSpace(current.Text) == "" {
			return ErrPortfolioEmpty
		}
		automatic, err := automaticMarks(ctx, q, person, *current.Rubric)
		if err != nil {
			return err
		}
		mark, err := markPortfolio(*current.Rubric, input, automatic)
		if err != nil {
			return &AssignmentError{err.Error()}
		}
		if !input.Release {
			mark = api.CampaignMark{Marks: input.Marks, Gates: input.Gates, Feedback: input.Feedback}
		}
		data, err := json.Marshal(mark)
		if err != nil {
			return err
		}
		var released db.Time
		if input.Release {
			released = db.At(c.Now())
		}
		if err := q.SaveCampaignPortfolio(ctx, db.SaveCampaignPortfolioParams{
			ReleasedAt:   released,
			AssignmentID: assignment, PersonID: person, Submission: current.Text, Mark: string(data), SharedFeedback: current.SharedFeedback,
		}); err != nil {
			return err
		}
		return record(ctx, q)
	})
}
