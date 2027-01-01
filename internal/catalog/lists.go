package catalog

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// AssignmentHead is what an Assignment is found by, read without anybody's progress.
type AssignmentHead struct {
	ID                               int64
	Kind, Style, Slug, Title, MadeBy string
	ClosesOn                         string
	Classes                          []api.AssignedClass
	// People are the addresses of everyone it reaches, and Direct how many of them it names, where that is asked for.
	People []string
	Direct int
}

// AssignmentHeads lists every Assignment, newest first, with whom it reaches only when withPeople: that is the long part.
func (c *Catalog) AssignmentHeads(ctx context.Context, withPeople bool) ([]AssignmentHead, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListAssignments(ctx)
	if err != nil {
		return nil, err
	}
	var people []db.ListAssignmentPeopleRow
	if withPeople {
		if people, err = q.ListAssignmentPeople(ctx); err != nil {
			return nil, err
		}
	}
	classes, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return nil, err
	}
	courses, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	designs, err := q.ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	course, design := map[int64]db.Course{}, latestApproved(designs, blueprintFace)
	for _, x := range courses {
		course[x.ID] = x
	}
	at := make(map[int64]int, len(rows))
	out := make([]AssignmentHead, len(rows))
	for i, r := range rows {
		at[r.ID] = i
		h := AssignmentHead{ID: r.ID, Kind: r.Kind, Slug: r.Slug, MadeBy: r.CreatedBy, ClosesOn: dayOf(r.ClosesOn)}
		switch r.Kind {
		case "campaign":
			h.Title = r.Title
		case "course":
			h.Title, h.Style = course[r.CourseID.Int64].Title, course[r.CourseID.Int64].Style
		default:
			h.Title = design[r.Slug].Name
		}
		h.Title = cmp.Or(h.Title, r.Slug)
		out[i] = h
	}
	for _, x := range classes {
		if i, ok := at[x.AssignmentID]; ok { // none, when it was made since
			out[i].Classes = append(out[i].Classes, api.AssignedClass{ID: x.ID, Name: x.Name})
		}
	}
	for _, x := range people {
		if i, ok := at[x.AssignmentID]; ok {
			out[i].People = append(out[i].People, x.Email)
			if x.Direct {
				out[i].Direct++
			}
		}
	}
	return out, nil
}

// AssignmentRows are the Assignments ids as their list shows them, newest first.
func (c *Catalog) AssignmentRows(ctx context.Context, viewer db.Person, today string, ids []int64) ([]api.AssignmentRow, error) {
	out := make([]api.AssignmentRow, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	list, err := c.assignments(ctx, viewer, today, ids...)
	for _, a := range list {
		row := api.AssignmentRow{People: len(a.People)}
		if len(a.People) == 1 {
			row.Email = a.People[0].Email
		}
		for _, p := range a.People {
			if p.DoneAt != nil {
				row.Done++
			}
			if p.PastDue {
				row.PastDue++
			}
		}
		a.People = []api.AssignedPerson{}
		row.Assignment = a
		out = append(out, row)
	}
	return out, err
}

// CourseRows lists every Course that has a release once, by slug. published: only what is or was live.
func (c *Catalog) CourseRows(ctx context.Context, published bool) ([]api.CourseRow, error) {
	list, err := c.Courses(ctx)
	if err != nil {
		return nil, err
	}
	designs, err := db.Or(ctx, c.pool).ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	rank, design := map[string]string{}, map[string]db.Blueprint{}
	for _, b := range designs {
		if b.Status == "approved" {
			rank[b.Slug], design[b.Slug] = b.Rank.String, b
		}
	}
	versions, err := db.Or(ctx, c.pool).ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	tags := map[int64][]string{}
	for _, v := range versions {
		tags[v.ID] = v.Tags
	}
	banners, err := db.Or(ctx, c.pool).ListCourseBanners(ctx)
	if err != nil {
		return nil, err
	}
	out, titles := []api.CourseRow{}, map[string]int{}
	for _, e := range oneEach(list, func(x api.Course) (string, int64, string) { return x.Slug, x.ID, x.Status }) {
		if published && e.shown.Status == "candidate" {
			continue
		}
		row := api.CourseRow{Shown: e.shown, Newer: e.newer, Ranks: map[string]string{}, Banner: slices.Contains(banners, e.shown.ID), Tags: append([]string{}, tags[e.shown.ID]...)}
		for _, u := range e.shown.Units {
			if b, ok := design[u.Blueprint]; ok && u.Kind == KindRange && row.Design == nil {
				look := api.Blueprint{Slug: b.Slug, RangeConfig: b.RangeConfig}
				if err := describe(&look); err != nil {
					return nil, fmt.Errorf("Range design %s: %w", b.Slug, err)
				}
				row.Design = &api.CourseDesign{ID: b.ID, Banner: b.Banner != nil, Tags: append([]string{}, b.Tags...), VMs: look.VMs}
			}
			if r := rank[u.Blueprint]; u.Kind == KindRange && r != "" {
				row.Ranks[u.Blueprint] = r
			}
		}
		titles[row.Shown.Title]++
		out = append(out, row)
	}
	for i := range out {
		out[i].Twin = titles[out[i].Shown.Title] > 1
	}
	return out, nil
}

// DesignRows lists every Range design that has a release once, by name.
func (c *Catalog) DesignRows(ctx context.Context) ([]api.DesignRow, error) {
	list, err := c.Blueprints(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.DesignRow{}
	for _, e := range oneEach(list, func(x api.Blueprint) (string, int64, string) { return x.Slug, x.ID, x.Status }) {
		out = append(out, api.DesignRow{Shown: e.shown, Newer: e.newer, Waits: e.waits})
	}
	return out, nil
}

// listed is one thing out of all its versions: the one that matters (the Approved one, else the newest Candidate, else
// the newest of the rest), a Candidate newer than that Approved one, and whether any version waits for review.
type listed[T any] struct {
	shown T
	newer *T
	waits bool
}

// oneEach groups versions by slug, in the order the slugs first appear. Newer means a higher ID.
func oneEach[T any](rows []T, of func(T) (slug string, id int64, status string)) []listed[T] {
	at, groups := map[string]int{}, [][]T{}
	for _, r := range rows {
		slug, _, _ := of(r)
		i, ok := at[slug]
		if !ok {
			i, at[slug] = len(groups), len(groups)
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], r)
	}
	out := make([]listed[T], len(groups))
	for i, versions := range groups {
		newest := map[string]*T{} // by status, and of all under ""
		put := func(status string, v *T) {
			if was := newest[status]; was != nil {
				_, a, _ := of(*was)
				if _, b, _ := of(*v); b < a {
					return
				}
			}
			newest[status] = v
		}
		for j := range versions {
			_, _, status := of(versions[j])
			put(status, &versions[j])
			put("", &versions[j])
		}
		approved, candidate := newest["approved"], newest["candidate"]
		e := listed[T]{waits: candidate != nil}
		if approved != nil && candidate != nil {
			_, a, _ := of(*approved)
			if _, b, _ := of(*candidate); b > a {
				e.newer = candidate
			}
		}
		e.shown = *cmp.Or(approved, candidate, newest[""])
		out[i] = e
	}
	return out
}
