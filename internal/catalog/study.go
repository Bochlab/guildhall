package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// StartCourse pins the exact release whose instructions were requested. A start earns no credit.
func (c *Catalog) StartCourse(ctx context.Context, who func(context.Context) (Viewer, error), slug string, id int64) error {
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		v, err := who(ctx)
		if err != nil {
			return err
		}
		co, err := c.LearnCourse(ctx, v, slug)
		if err != nil {
			return err
		}
		if co.ID != id || co.Style != "course" || co.State != "open" || co.Retired || NextIn(&co, nil) == nil {
			return ErrNoCourse
		}
		q := db.New(tx)
		if err = q.StartRelease(ctx, db.StartReleaseParams{PersonID: v.ID, ID: id}); err != nil {
			return err
		}
		return q.BeginCourse(ctx, db.BeginCourseParams{PersonID: v.ID, CourseID: id})
	})
}

// ActiveCourses shares the roster projection across all courses. Only people with work can appear.
func (c *Catalog) ActiveCourses(ctx context.Context, viewer db.Person, today string) ([]api.ActiveCourse, error) {
	q := db.Or(ctx, c.pool)
	p, err := project(ctx, q, 0, today)
	if err != nil {
		return nil, err
	}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	classes, err := classNames(ctx, q)
	if err != nil {
		return nil, err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return nil, err
	}
	byID := map[int64]api.CourseTrainee{}
	for _, x := range people {
		if !x.Deleting {
			byID[x.ID] = api.CourseTrainee{ID: x.ID, Email: x.Email, Name: x.Name, Avatar: x.Avatar, Classes: in.names(x.ID, classes)}
		}
	}
	held, err := q.ListHeldRanges(ctx)
	if err != nil {
		return nil, err
	}
	states := map[taker]map[string]string{}
	if len(held) > 0 {
		allowed, err := ReachedRanges(ctx, q, viewer, 0)
		if err != nil {
			return nil, err
		}
		for _, r := range held {
			if r.Course == "" || r.Exam || !allowed(r.ID) {
				continue
			}
			k := taker{r.PersonID, r.Course}
			if states[k] == nil {
				states[k] = map[string]string{}
			}
			states[k][r.Unit] = r.State
		}
	}
	missed, err := q.ListTries(ctx)
	if err != nil {
		return nil, err
	}
	tries := make(map[db.ListTriesRow]int, len(missed))
	for _, m := range missed {
		tries[db.ListTriesRow{PersonID: m.PersonID, Course: m.Course, Unit: m.Unit}] = int(m.Tries)
	}
	titles := map[int64]map[string]string{}
	out := []api.ActiveCourse{}
	for k := range p.worked {
		t, ok := byID[k.person]
		if !ok {
			continue
		}
		face := p.face[k.slug]
		if face.Style != "course" {
			continue
		}
		m := p.staff(k.person, face)
		if m.Status != "in_progress" {
			continue
		}
		t.Assigned = len(p.reach[k]) > 0
		t.Version = m.version.Version
		t.CourseStanding = m.CourseStanding
		if a, ok := p.work(k.person, m.version, m.sitting); ok {
			t.Attempts = int(a.Attempts)
			if a.LastAt.Valid {
				t.LastActivity = &a.LastAt.Time
			}
		}
		row := api.ActiveCourse{CourseTrainee: t, Slug: k.slug, Title: m.version.Title, CourseID: m.version.ID}
		if titles[row.CourseID] == nil {
			us, err := units(m.version)
			if err != nil {
				return nil, err
			}
			titles[row.CourseID] = map[string]string{}
			for _, u := range us {
				titles[row.CourseID][u.Key] = u.Title
			}
		}
		for _, u := range m.units {
			if !u.satisfied {
				row.NextUnit = titles[row.CourseID][u.key]
				row.RangeState = states[k][u.key]
				row.Tries = tries[db.ListTriesRow{PersonID: k.person, Course: k.slug, Unit: u.key}]
				break
			}
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b api.ActiveCourse) int {
		if a.LastActivity != nil && b.LastActivity != nil {
			if n := b.LastActivity.Compare(*a.LastActivity); n != 0 {
				return n
			}
		}
		return cmp.Or(cmp.Compare(a.Email, b.Email), cmp.Compare(a.Slug, b.Slug))
	})
	return out, nil
}

var ErrChangedStudy = errors.New("This changed since you opened it. Reload and review the latest version.")

func guideCourse(ctx context.Context, q *db.Queries, id int64) (db.Course, error) {
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return co, db.NoRow(err, ErrNoCourse)
	}
	if !co.ApprovedAt.Valid || co.Style == "exam" {
		return co, ErrNoCourse
	}
	return co, nil
}

func (c *Catalog) Guide(ctx context.Context, id int64) (api.InstructorGuide, error) {
	q := db.Or(ctx, c.pool)
	g := api.InstructorGuide{Items: []api.GuideItem{}}
	co, err := guideCourse(ctx, q, id)
	if err != nil {
		return g, err
	}
	notes, err := q.GuideNotes(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return g, err
	}
	g.Revision, g.Notes = notes.Revision, notes.Notes
	us, err := units(co)
	if err != nil {
		return g, err
	}
	g.Items = guideItems(co.Slug, us)
	return g, nil
}

func (c *Catalog) WriteGuide(ctx context.Context, id, base int64, notes string) error {
	return c.pool.Write(ctx, func(q *db.Queries) error {
		if _, err := guideCourse(ctx, q, id); err != nil {
			return err
		}
		current, err := q.GuideNotes(ctx, id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current.Revision != base {
			return ErrChangedStudy
		}
		n, err := q.WriteGuide(ctx, db.WriteGuideParams{CourseID: id, Base: base, Notes: notes})
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrChangedStudy
		}
		return nil
	})
}
