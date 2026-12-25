package catalog

import (
	"context"
	"errors"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	// ErrNoHint is a hint that may not be opened: not yet, no longer, or there is none.
	ErrNoHint = errors.New("There is no hint to open here. The hints of a Check open once a Submit did not pass it")
	// ErrExamHint refuses every hint of an Exam.
	ErrExamHint = errors.New("An Exam gives no hints")
)

// AddHints puts what person may read of its Author's words after a Submit on the Range Units of co, whose Attempts are
// there: of each Check the hints they opened and how many are left, once the last Submit did not pass it; and the
// debrief once they passed the unit. An Exam gets neither, staff looking at it included.
func (c *Catalog) AddHints(ctx context.Context, person int64, co *api.LearnCourse) error {
	if co.Style == "exam" || !slices.ContainsFunc(co.Units, func(u api.LearnUnit) bool { return u.Kind == KindRange }) {
		return nil
	}
	q := db.Or(ctx, c.pool)
	r, err := q.GetCourse(ctx, co.ID)
	if err != nil {
		return db.NoRow(err, ErrNoCourse)
	}
	us, err := rangeUnits(r.Units)
	if err != nil {
		return err
	}
	opened, err := hintsOpened(ctx, q, person, co.ID)
	if err != nil {
		return err
	}
	for i := range co.Units {
		lu := &co.Units[i]
		n := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == lu.Key })
		if lu.Kind != KindRange || n < 0 {
			continue
		}
		if lu.PassedAt != nil || slices.ContainsFunc(lu.Attempts, func(a api.Attempt) bool { return a.Passed }) {
			lu.Debrief = us[n].Debrief
		}
		for j := range lu.Checks {
			k := &lu.Checks[j]
			m := slices.IndexFunc(us[n].Checks, func(x api.Check) bool { return x.Key == k.Key })
			if m < 0 {
				continue
			}
			hints := us[n].Checks[m].Hints
			k.Hints = hints[:min(opened[[2]string{lu.Key, k.Key}], len(hints))]
			if missed(lu.Attempts, k.Key) {
				k.MoreHints = len(hints) - len(k.Hints)
			}
		}
	}
	return nil
}

// missed reports whether the last Attempt, the first of list, is graded and did not pass Check key.
func missed(list []api.Attempt, key string) bool {
	if len(list) == 0 || list[0].GradedAt == nil || list[0].GivenBack {
		return false
	}
	return slices.ContainsFunc(list[0].Results, func(r api.CheckResult) bool { return r.Key == key && !r.Passed })
}

// hintsOpened is how many hints person opened in version id, by unit and Check.
func hintsOpened(ctx context.Context, q *db.Queries, person, id int64) (map[[2]string]int, error) {
	rows, err := q.HintsOpened(ctx, db.HintsOpenedParams{PersonID: person, CourseID: id})
	out := map[[2]string]int{}
	for _, x := range rows {
		out[[2]string{x.Unit, x.CheckKey}] = int(x.Opened)
	}
	return out, err
}

// OpenHint opens the next hint of a Check for person, after the shown ones of co, which AddHints filled in. It costs
// nothing. The same request again answers what it opened.
func (c *Catalog) OpenHint(ctx context.Context, person int64, co *api.LearnCourse, unit, check string, shown int) (api.OpenedHints, error) {
	if co.Style == "exam" {
		return api.OpenedHints{}, ErrExamHint
	}
	find := func() (api.OpenedHints, bool) {
		for _, u := range co.Units {
			for _, k := range u.Checks {
				if u.Key == unit && k.Key == check {
					return k.OpenedHints, true
				}
			}
		}
		return api.OpenedHints{}, false
	}
	now, ok := find()
	switch {
	case !ok:
		return now, ErrNoUnit
	case shown < len(now.Hints):
		return now, nil
	case shown > len(now.Hints), now.MoreHints == 0:
		return now, ErrNoHint
	}
	if err := db.Or(ctx, c.pool).OpenHint(ctx, db.OpenHintParams{PersonID: person, CourseID: co.ID, Unit: unit, CheckKey: check, Opened: int32(shown + 1)}); err != nil {
		return now, err
	}
	err := c.AddHints(ctx, person, co)
	now, _ = find()
	return now, err
}

// hintUses adds to units which Checks' hints person opened in version co.
func hintUses(ctx context.Context, q *db.Queries, person int64, co db.Course, units []api.TraineeUnit) error {
	opened, err := hintsOpened(ctx, q, person, co.ID)
	if err != nil || len(opened) == 0 {
		return err
	}
	us, err := rangeUnits(co.Units)
	if err != nil {
		return err
	}
	for i, u := range units {
		n := slices.IndexFunc(us, func(x api.CourseUnit) bool { return x.Key == u.Key })
		if n < 0 {
			continue
		}
		for _, k := range us[n].Checks {
			if used := opened[[2]string{u.Key, k.Key}]; used > 0 {
				units[i].Hints = append(units[i].Hints, api.HintUse{Check: k.Key, Opened: used, Of: len(k.Hints)})
			}
		}
	}
	return nil
}
