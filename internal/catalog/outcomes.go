package catalog

import (
	"context"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// Outcomes is what the person's publisher AUs of Course slug reported, on the version they take: only an AU's own
// defined statements count, never an interaction. Completion, success and score are kept apart from the satisfaction the
// standing counts. It is read when a learner asks, on the Course page and as they return from an AU's window,
// never on a list. In an Exam nothing is shown: publisher results are never assessed and its results wait for review.
func (c *Catalog) Outcomes(ctx context.Context, v Viewer, slug string) (api.AUOutcomes, error) {
	out := api.AUOutcomes{AUs: []api.AUOutcome{}}
	q := db.Or(ctx, c.pool)
	cs, err := c.learn(ctx, v, slug)
	if err != nil {
		return out, err
	}
	if len(cs) == 0 {
		return out, ErrNoCourse
	}
	co := cs[0]
	out.Version = co.ID
	if co.Exam != nil {
		return out, nil
	}
	pubs, err := c.publisherAUs(ctx, q, co.ID)
	if err != nil || len(pubs) == 0 {
		return out, err
	}
	keys := map[int]string{}
	aus := []int32{}
	for _, p := range pubs {
		keys[p.index], aus = p.id, append(aus, int32(p.index))
	}
	p, err := c.playable(ctx, q, co.ID)
	if err != nil {
		return out, err
	}
	type seen struct {
		o              api.AUOutcome
		success, score time.Time
	}
	by := map[int]*seen{}
	rows, err := q.PersonStatements(ctx, db.PersonStatementsParams{PersonID: v.ID, CourseID: co.ID, Aus: nText(db.In(aus))})
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		e := p.event(r, nil)
		if r.Lms || e.Class != "au" || r.Sitting != 0 {
			continue
		}
		i := int(r.AuIndex)
		s := by[i]
		if s == nil {
			s = &seen{o: api.AUOutcome{AU: i, Key: keys[i]}}
			by[i] = s
		}
		switch e.Verb {
		case cmi5.VerbCompleted:
			s.o.Completed = true
		case cmi5.VerbPassed, cmi5.VerbFailed:
			if e.At.After(s.success) {
				ok := e.Verb == cmi5.VerbPassed
				s.o.Passed, s.success = &ok, e.At
			}
		}
		if e.Score != nil && (s.score.IsZero() || e.At.After(s.score)) {
			s.o.Score, s.score = e.Score, e.At
		}
		if s.o.At == nil || e.At.After(*s.o.At) {
			at := e.At
			s.o.At = &at
		}
	}
	for _, p := range pubs {
		if s := by[p.index]; s != nil {
			out.AUs = append(out.AUs, s.o)
		}
	}
	return out, nil
}
