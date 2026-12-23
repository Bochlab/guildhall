package catalog

import (
	"context"
	"database/sql"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// MoveCourse gives release id, its Course's Approved one, to who has not started the Course: through Assignment or
// Campaign asg, or every one when it is 0. With everyone, who started it goes on with it too, their work on the other
// release kept, but nobody who passed or has a Submit being graded: a pass earned never goes away. A started Exam sitting keeps its version always.
// Nothing else moves a person from one release to another.
func (c *Catalog) MoveCourse(ctx context.Context, id, asg int64, everyone bool, today string) (co db.Course, out api.CourseMoved, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if co, err = q.GetCourse(ctx, id); err != nil {
			return db.NoRow(err, ErrNoCourse)
		}
		if co.Status != "approved" {
			return ErrNotCurrent
		}
		p, err := project(ctx, q, 0, today)
		if err != nil {
			return err
		}
		given := map[int64]bool{} // the Assignments that give the Course and are asked for
		for _, a := range p.asg {
			if a.Kind != "course" || a.Slug != co.Slug || asg != 0 && a.ID != asg {
				continue
			}
			given[a.ID] = true
			if a.CourseID.Int64 == id {
				continue
			}
			if err := archiveBoards(ctx, q, co.Slug, a.ID); err != nil {
				return err
			}
			if err := q.GiveRelease(ctx, db.GiveReleaseParams{ID: a.ID, CourseID: sql.NullInt64{Int64: id, Valid: true}}); err != nil {
				return err
			}
		}
		steps, err := q.ListCampaignCourses(ctx)
		if err != nil {
			return err
		}
		for _, s := range steps {
			if s.Slug != co.Slug || asg != 0 && s.AssignmentID != asg {
				continue
			}
			given[s.AssignmentID] = true
			if err := q.GiveCampaignRelease(ctx, db.GiveCampaignReleaseParams{AssignmentID: s.AssignmentID, Slug: s.Slug, CourseID: id}); err != nil {
				return err
			}
		}
		if asg != 0 && !given[asg] {
			return ErrNoAssignment
		}
		if !everyone {
			return nil
		}
		reached := map[int64]bool{}
		people, err := q.ListAssignmentPeople(ctx)
		if err != nil {
			return err
		}
		for _, x := range people {
			reached[x.ID] = reached[x.ID] || given[x.AssignmentID]
		}
		grading, err := q.BeingGraded(ctx, co.Slug) // it may be a pass
		if err != nil {
			return err
		}
		for k := range p.started {
			if k.slug != co.Slug || !p.started[k] || p.given[k] == id || asg != 0 && !reached[k.person] {
				continue
			}
			if p.standing(k).Status == "passed" || slices.Contains(grading, k.person) {
				out.Kept++
				continue
			}
			if err := q.MoveStarted(ctx, db.MoveStartedParams{CourseID: id, PersonID: k.person, Slug: k.slug}); err != nil {
				return err
			}
			out.Moved++
		}
		for key, s := range p.sits {
			if s.CourseID != 0 && s.CourseID != id && given[key[0]] {
				out.Kept++
			}
		}
		return nil
	})
	return co, out, err
}
