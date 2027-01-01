package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Missing are those of slugs that a Path in Learn cannot have: Courses that are not both published and Public. It names each
// by its title in the ready-made content.
func (c *Catalog) Missing(ctx context.Context, q *db.Queries, slugs []string) ([]string, error) {
	out := []string{}
	public, err := q.ListPublicCourses(ctx)
	if err != nil {
		return nil, err
	}
	for _, slug := range slugs {
		co, err := q.FaceCourse(ctx, slug)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err != nil || co.Style != "course" || co.Status != "approved" || !slices.Contains(public, slug) {
			out = append(out, c.ReadyTitle(slug))
		}
	}
	return out, nil
}

// ReadyTitle is the title of a ready-made Course.
func (c *Catalog) ReadyTitle(slug string) string {
	if x := c.readyMadeOf(KindCourse, slug); x != nil {
		return x.title
	}
	return slug
}

// ExamplePath is a published Path of Public Courses for an example: the one that has these already, or a new one under a title
// that is free. In a Tx.
func ExamplePath(ctx context.Context, q *db.Queries, title string, courses []string) (int64, error) {
	rows, err := q.StudyPaths(ctx)
	if err != nil {
		return 0, err
	}
	taken := map[string]bool{}
	for _, r := range rows {
		for _, data := range []string{r.Published, r.Draft} {
			var p api.StudyPath
			if data == "" {
				continue
			} else if err := json.Unmarshal([]byte(data), &p); err != nil {
				return 0, err
			}
			if slices.Equal(p.Courses, courses) && data == r.Published && r.PublishedAt.Valid {
				return r.ID, nil
			}
			taken[strings.ToLower(p.Title)] = true
		}
	}
	path := api.StudyPath{Title: title, Courses: courses}
	for n := 2; taken[strings.ToLower(path.Title)]; n++ {
		path.Title = fmt.Sprintf("%s %d", title, n)
	}
	raw, err := json.Marshal(path)
	if err != nil {
		return 0, err
	}
	id, err := q.AddStudyPath(ctx, string(raw))
	if err != nil {
		return 0, err
	}
	n, err := q.PublishStudyPath(ctx, db.PublishStudyPathParams{ID: id, Base: 1, Reviewed: string(raw)})
	if err == nil && n != 1 {
		err = ErrChangedStudy
	}
	return id, err
}

// ExampleScenario makes a Scenario for an example from a graded activity of the Course in use, or returns 0 when that has no
// such activity any more. In a Tx.
func ExampleScenario(ctx context.Context, q *db.Queries, course string, x api.Scenario) (int64, error) {
	co, err := q.FaceCourse(ctx, course)
	if err != nil {
		return 0, db.NoRow(err, nil)
	}
	u, err := FindUnit(co.Units, x.Unit)
	if err != nil {
		return 0, nil
	}
	b, err := q.CourseDesign(ctx, db.CourseDesignParams{CourseID: co.ID, Slug: u.Blueprint})
	if err != nil {
		return 0, db.NoRow(err, nil)
	}
	x.CourseID, x.BlueprintID = co.ID, b.ID
	id, err := newScenario(ctx, q, x)
	if errors.Is(err, ErrScenario) {
		return 0, nil
	}
	return id, err
}
