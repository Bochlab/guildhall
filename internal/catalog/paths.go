package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var ErrPath = errors.New("Choose a unique Path title and at least two different Courses. Only public, published Courses can appear in Learn.")

func (c *Catalog) Paths(ctx context.Context) ([]api.PathDraft, error) {
	rows, err := db.Or(ctx, c.pool).StudyPaths(ctx)
	out := []api.PathDraft{}
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d := api.PathDraft{ID: r.ID, Revision: r.Revision}
		if err = json.Unmarshal([]byte(r.Draft), &d.Draft); err != nil {
			return nil, err
		}
		if r.Published != "" {
			if err = json.Unmarshal([]byte(r.Published), &d.Published); err != nil {
				return nil, err
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func (c *Catalog) ChangePath(ctx context.Context, d api.PathDraft, action string) (int64, error) {
	id := d.ID
	err := c.pool.Write(ctx, func(q *db.Queries) error {
		if action == "hide" {
			n, err := q.HideStudyPath(ctx, db.HideStudyPathParams{ID: id, Base: d.Revision})
			if err == nil && n != 1 {
				return ErrChangedStudy
			}
			return err
		}
		path := d.Draft
		if strings.TrimSpace(path.Title) == "" || strings.TrimSpace(path.Title) != path.Title || len(path.Title) > 160 || strings.ContainsAny(path.Title, "\r\n\x00") || len(path.Courses) < 2 || len(path.Courses) > 100 {
			return ErrPath
		}
		seen := map[string]bool{}
		for _, slug := range path.Courses {
			if seen[slug] || slug == "" || len(slug) > 200 || strings.ContainsAny(slug, "\r\n\x00") {
				return ErrPath
			}
			seen[slug] = true
		}
		rows, err := q.StudyPaths(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.ID == id {
				continue
			}
			for _, data := range []string{r.Draft, r.Published} {
				if data == "" {
					continue
				}
				var other api.StudyPath
				if err = json.Unmarshal([]byte(data), &other); err != nil {
					return err
				}
				if strings.EqualFold(path.Title, other.Title) || slices.Equal(path.Courses, other.Courses) {
					return ErrPath
				}
			}
		}
		raw, err := json.Marshal(path)
		if err != nil {
			return err
		}
		var n int64
		switch action {
		case "publish":
			public, err := q.ListPublicCourses(ctx)
			if err != nil {
				return err
			}
			for _, slug := range path.Courses {
				if !slices.Contains(public, slug) {
					return ErrPath
				}
				co, err := q.FaceCourse(ctx, slug)
				if err != nil {
					return db.NoRow(err, ErrPath)
				}
				if co.Style != "course" || co.Status != "approved" {
					return ErrPath
				}
			}
			n, err = q.PublishStudyPath(ctx, db.PublishStudyPathParams{ID: id, Base: d.Revision, Reviewed: string(raw)})
		case "save":
			if id == 0 {
				id, err = q.AddStudyPath(ctx, string(raw))
				return err
			}
			n, err = q.UpdateStudyPath(ctx, db.UpdateStudyPathParams{ID: id, Base: d.Revision, Draft: string(raw)})
		}
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrChangedStudy
		}
		return nil
	})
	return id, err
}

// AddPaths projects reviewed lists into the existing ordered tags. Resolve every
// step against the learner's open catalog before disclosing even a path title.
func (c *Catalog) AddPaths(ctx context.Context, open map[string]*api.HomeCourse) error {
	rows, err := db.Or(ctx, c.pool).VisibleStudyPaths(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		var path api.StudyPath
		if err = json.Unmarshal([]byte(row), &path); err != nil {
			return err
		}
		if slices.ContainsFunc(path.Courses, func(s string) bool { return open[s] == nil }) {
			continue
		}
		for _, item := range open {
			item.PathTags = slices.DeleteFunc(item.PathTags, func(tag string) bool {
				_, name, _ := strings.Cut(strings.TrimPrefix(tag, "path:"), ":")
				return name == path.Title
			})
		}
		for i, slug := range path.Courses {
			item := open[slug]
			item.PathTags = append(item.PathTags, fmt.Sprintf("path:%d/%d:%s", i+1, len(path.Courses), path.Title))
		}
	}
	return nil
}

// PathCourses omits grading material, media and private learner progress.
func (c *Catalog) PathCourses(ctx context.Context) ([]api.HomeCourse, error) {
	q := db.Or(ctx, c.pool)
	cs, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	public, err := q.ListPublicCourses(ctx)
	if err != nil {
		return nil, err
	}
	banners, err := q.ListCourseBanners(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.HomeCourse{}
	for _, co := range latestApproved(cs, courseFace) {
		if co.Style != "course" || co.Status != "approved" {
			continue
		}
		row := api.HomeCourse{ID: co.ID, Title: co.Title, Slug: co.Slug, Banner: slices.Contains(banners, co.ID), Status: "private"}
		if slices.Contains(public, co.Slug) {
			row.Status = "public"
			for _, tag := range co.Tags {
				if strings.HasPrefix(tag, "path:") {
					row.PathTags = append(row.PathTags, tag)
				}
			}
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b api.HomeCourse) int { return strings.Compare(a.Title, b.Title) })
	return out, nil
}
