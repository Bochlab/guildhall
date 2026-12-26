package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// CourseReach counts who a release or a retirement of Course version id reaches, and who worked on that version
// itself, never on another version of the Course. It names each Campaign that holds the Course, at its
// position, with its current members who have no completion receipt, and warns when the change leaves that position
// with no live Course.
func (c *Catalog) CourseReach(ctx context.Context, id int64, today string) (api.CourseReach, error) {
	q := db.Or(ctx, c.pool)
	var out api.CourseReach
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return out, db.NoRow(err, ErrNoCourse)
	}
	p, err := project(ctx, q, 0, today)
	if err != nil {
		return out, err
	}
	asgs, err := q.ListAssignments(ctx)
	if err != nil {
		return out, err
	}
	for _, a := range asgs {
		if a.Kind == "course" && a.Slug == co.Slug {
			out.Assignments++
		}
	}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return out, err
	}
	for _, x := range people {
		if x.Deleting || len(p.reach[taker{x.ID, co.Slug}]) == 0 {
			continue
		}
		out.Assigned++
	}
	n, err := q.CourseVersionWorkers(ctx, id)
	if err != nil {
		return out, err
	}
	out.Worked = int(n)
	return out, campaignReach(ctx, q, co, asgs, people, &out)
}

// campaignReach adds to out the Campaigns that hold Course version co's Course and their unfinished members.
func campaignReach(ctx context.Context, q *db.Queries, co db.Course, asgs []db.Assignment, people []db.Person, out *api.CourseReach) error {
	out.Campaigns = []api.ReachCampaign{}
	steps, err := q.ListCampaignCourses(ctx)
	if err != nil {
		return err
	}
	classes, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return err
	}
	receipts, err := q.ListCampaignReceipts(ctx, sql.NullInt64{})
	if err != nil {
		return err
	}
	done := map[[2]int64]bool{}
	for _, r := range receipts {
		done[[2]int64{r.PersonID, r.AssignmentID}] = true
	}
	unfinished := map[int64]bool{}
	for _, a := range asgs {
		if a.Kind != "campaign" {
			continue
		}
		i := slices.IndexFunc(steps, func(s db.CampaignCourse) bool { return s.AssignmentID == a.ID && s.Slug == co.Slug })
		if i < 0 {
			continue
		}
		rc := api.ReachCampaign{ID: a.ID, Title: a.Title, Position: int(steps[i].Position)}
		for _, c := range classes {
			if c.AssignmentID != a.ID {
				continue
			}
			for _, p := range people {
				if slices.Contains(in[p.ID], c.ID) && !p.Deleting && !done[[2]int64{p.ID, a.ID}] {
					rc.Unfinished++
					unfinished[p.ID] = true
				}
			}
		}
		if co.Status == "approved" {
			rc.Gap = fmt.Sprintf("Retiring it leaves Course %d of this Campaign with no published release. It stays required: only who started it can finish the Campaign, until a new release of it is published.", rc.Position)
		}
		out.Campaigns = append(out.Campaigns, rc)
	}
	out.Unfinished = len(unfinished)
	return nil
}
