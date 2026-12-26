package catalog

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	ErrNotebookViewer  = errors.New("the signed-in account changed since this notebook was opened")
	ErrNotebookChanged = errors.New("this notebook or its Course version changed since it was opened")
)

// CourseNotebook resolves the login, visible Course release, and private draft from one snapshot.
func (c *Catalog) CourseNotebook(ctx context.Context, who func(context.Context) (Viewer, error), slug string) (api.CourseNotebook, error) {
	var out api.CourseNotebook
	err := c.pool.Snapshot(ctx, func(tx *db.Tx) error {
		var err error
		out, err = c.courseNotebook(db.InTx(ctx, tx), who, slug, nil)
		return err
	})
	return out, err
}

// SaveCourseNotebook checks the login, access, Course version and revision in the same transaction as the save.
func (c *Catalog) SaveCourseNotebook(ctx context.Context, who func(context.Context) (Viewer, error), slug string, draft api.CourseNotebook) error {
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		current, err := c.courseNotebook(ctx, who, slug, &draft.Viewer)
		if err != nil {
			return err
		}
		if draft.Version != current.Version || draft.Revision != current.Revision {
			return ErrNotebookChanged
		}
		return db.New(tx).SaveCourseNotebook(ctx, db.SaveCourseNotebookParams{
			CourseID: current.Version, PersonID: current.Viewer, Notes: draft.Notes, Report: draft.Report,
		})
	})
}

func (c *Catalog) courseNotebook(ctx context.Context, who func(context.Context) (Viewer, error), slug string, expectedViewer *int64) (api.CourseNotebook, error) {
	var draft api.CourseNotebook
	v, err := who(ctx)
	switch {
	case err != nil:
		return draft, err
	case expectedViewer != nil && *expectedViewer != v.ID:
		return draft, ErrNotebookViewer
	case v.LMS:
		return draft, ErrNoCourse
	}
	acc, err := c.accessWithCampaignRecords(ctx, v, false)
	if err != nil {
		return draft, err
	}
	if !acc.see("course", slug) {
		return draft, ErrNoCourse
	}
	q := db.Or(ctx, c.pool)
	proj, err := acc.standing(ctx, q)
	if err != nil {
		return draft, err
	}
	// Learn chooses from released faces and uses the learner's release outside an Exam.
	face, ok := proj.face[slug]
	if !ok || face.Style == "exam" {
		return draft, ErrNoCourse
	}
	co, _ := proj.release(taker{v.ID, slug})
	if co.Style != "course" {
		return draft, ErrNoCourse
	}
	draft.Viewer, draft.Version = v.ID, co.ID
	row, err := q.GetCourseNotebook(ctx, db.GetCourseNotebookParams{CourseID: co.ID, PersonID: v.ID})
	if errors.Is(err, sql.ErrNoRows) {
		return draft, nil
	}
	draft.Revision, draft.Notes, draft.Report = row.Revision, row.Notes, row.Report
	return draft, err
}
