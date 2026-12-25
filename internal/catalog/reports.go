package catalog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// How much learners may report: characters in a note or a reason, and open reports by one person on one unit, by one
// person on one Course, and by everyone on one Course.
const (
	maxReport     = 500
	maxUnitOpen   = 3
	maxPersonOpen = 20
	maxCourseOpen = 500
)

var (
	ErrReport       = errors.New("Say whether it is unclear, wrong or out of date, and write up to 500 characters")
	ErrReportReason = errors.New("Say why you close it, in up to 500 characters")
	ErrReportsFull  = errors.New("There are many open reports here already. Its Author reads those first, so try again later")
	ErrExamReport   = errors.New("An Exam takes reports once an Instructor signed it off")
	ErrNoReport     = errors.New("This report is closed already, or it is gone")
)

// plainLine is s as one line of text, and whether it is one: up to 500 characters, none of them a control or a format
// character, such as those that turn the direction of the text around them.
func plainLine(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	return s, utf8.ValidString(s) && utf8.RuneCountInString(s) <= maxReport &&
		!strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}

// Report keeps what person says is wrong with a unit of co, a Course they may take, in the version they had open: the
// one of today or an earlier one. The same report again, as after a lost answer, is kept once.
func (c *Catalog) Report(ctx context.Context, person int64, co api.LearnCourse, unit string, req api.UnitReport) error {
	note, ok := plainLine(req.Note)
	if !ok || !slices.Contains([]string{"unclear", "wrong", "outdated"}, req.Kind) {
		return ErrReport
	}
	if co.Style == "exam" && (co.Exam == nil || co.Exam.State != "passed" && co.Exam.State != "failed") {
		return ErrExamReport
	}
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		v, err := q.GetCourse(ctx, req.Version)
		if err != nil {
			return db.NoRow(err, ErrNoUnit)
		}
		us, err := Units(v.Units)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == unit })
		if v.Slug != co.Slug || v.ID != co.ID && !v.ApprovedAt.Valid || i < 0 {
			return ErrNoUnit
		}
		same, err := q.SameReport(ctx, db.SameReportParams{PersonID: person, CourseID: v.ID, Unit: unit, Kind: req.Kind, Note: note})
		if err != nil || same {
			return err
		}
		n, err := q.OpenReports(ctx, db.OpenReportsParams{PersonID: person, Unit: unit, Course: v.Slug})
		if err != nil {
			return err
		}
		if n.Here >= maxUnitOpen || n.Theirs >= maxPersonOpen || n.Every >= maxCourseOpen {
			return ErrReportsFull
		}
		return q.AddReport(ctx, db.AddReportParams{PersonID: person, CourseID: v.ID, Course: v.Slug, Unit: unit, Title: us[i].Title, Kind: req.Kind, Note: note})
	})
}

// Reports is what learners reported on Course project id. It names nobody.
func (c *Catalog) Reports(ctx context.Context, id int64) (api.LearnerReports, error) {
	out := api.LearnerReports{Open: []api.LearnerReport{}, Closed: []api.LearnerReport{}}
	q := db.Or(ctx, c.pool)
	pr, _, err := projectOf(ctx, q, id)
	if err != nil || pr.Kind != KindCourse {
		return out, err
	}
	for _, list := range []*[]api.LearnerReport{&out.Open, &out.Closed} {
		rows, err := q.ListReports(ctx, db.ListReportsParams{Course: pr.Slug, Closed: list == &out.Closed})
		if err != nil {
			return out, err
		}
		for _, r := range rows {
			x := api.LearnerReport{ID: r.ID, Unit: r.Unit, Title: r.Title, Version: r.Version, Kind: r.Kind, Note: r.Note, At: r.CreatedAt.Time, ClosedBy: r.ClosedBy, Reason: r.Reason}
			if r.ClosedAt.Valid {
				x.ClosedAt = &r.ClosedAt.Time
			}
			*list = append(*list, x)
		}
	}
	return out, nil
}

// CloseReport closes a report on Course project id, with why.
func (c *Catalog) CloseReport(ctx context.Context, by string, id, report int64, reason string) error {
	reason, ok := plainLine(reason)
	if !ok || reason == "" {
		return ErrReportReason
	}
	q := db.Or(ctx, c.pool)
	pr, _, err := projectOf(ctx, q, id)
	if err != nil {
		return err
	}
	if pr.Kind != KindCourse {
		return ErrNoReport
	}
	n, err := q.CloseReport(ctx, db.CloseReportParams{ID: report, Course: pr.Slug, ClosedBy: by, Reason: reason})
	if err == nil && n == 0 {
		err = ErrNoReport
	}
	return err
}
