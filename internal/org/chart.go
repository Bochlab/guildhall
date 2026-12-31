package org

import (
	"cmp"
	"context"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Chart is every Organization whoever asks belongs to, whole, with who is where: for an Admin all of them. To look at it
// takes no right in it, so it holds nothing that only those who run it read.
func (o *Orgs) Chart(ctx context.Context, r Reach) (api.OrgChart, error) {
	out := api.OrgChart{Teams: []api.ChartTeam{}}
	q := db.Or(ctx, o.pool)
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return out, err
	}
	members, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return out, err
	}
	type in struct{ team, person int64 }
	mine, is := map[int64]bool{}, map[in]bool{} // the Organizations to show, and who is in what
	for _, m := range members {
		is[in{m.OrganizationID, m.ID}] = true
		if path := up(orgs, m.OrganizationID); m.ID == r.ID && !slices.ContainsFunc(path, func(x db.Organization) bool { return x.RetiredAt.Valid }) {
			mine[path[len(path)-1].ID] = true
		}
	}
	list, err := o.List(ctx)
	if err != nil {
		return out, err
	}
	held, err := q.ListRolePeople(ctx, 0)
	if err != nil {
		return out, err
	}
	// The qualifications of each person, by the Organization that has them, the highest level first.
	type place struct{ top, person int64 }
	roles, known := map[place][]api.ChartRole{}, map[int64]api.ChartRole{}
	for _, x := range list {
		for _, w := range x.Roles {
			rank := slices.IndexFunc(x.Levels, func(l api.RoleName) bool { return w.Level != "" && l.Name == w.Level }) + 1
			known[w.ID] = api.ChartRole{RoleName: api.RoleName{ID: w.ID, Name: w.Name}, Kind: w.Kind, Level: w.Level, Rank: rank}
		}
	}
	for _, h := range held {
		if path := up(orgs, h.OrganizationID); h.State == "active" {
			at := place{path[len(path)-1].ID, h.ID}
			roles[at] = append(roles[at], known[h.WorkRoleID])
		}
	}
	for _, l := range roles {
		slices.SortStableFunc(l, func(a, b api.ChartRole) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(a.Name, b.Name))
		})
	}
	everywhere := r.Everywhere && (r.Owner || r.Trainer)
	for _, x := range list {
		path := up(orgs, x.ID)
		if top := path[len(path)-1]; x.Retired || !everywhere && !mine[top.ID] {
			continue
		}
		t := api.ChartTeam{Organization: x, Right: []api.ChartPerson{}}
		t.Owner = r.Runs(x.ID)
		t.Roles = slices.DeleteFunc(slices.Clone(x.Roles), func(w api.RoleBrief) bool { return w.Archived })
		for i := range t.Roles {
			t.Roles[i].Asking, t.Roles[i].Trainers = 0, 0
		}
		for _, m := range members {
			if m.OrganizationID != x.ID || m.Disabled || m.Deleting {
				continue
			}
			below := slices.ContainsFunc(orgs, func(y db.Organization) bool {
				return y.ParentID.Int64 == x.ID && !y.RetiredAt.Valid && is[in{y.ID, m.ID}]
			})
			if below {
				continue
			}
			p := api.ChartPerson{OrgFace: face(m.ID, m.Email, m.Name, m.Avatar), Owner: m.Owner, Invited: m.Invited && t.Owner, Roles: []api.ChartRole{}}
			p.Roles = append(p.Roles, roles[place{path[len(path)-1].ID, m.ID}]...)
			t.Right = append(t.Right, p)
		}
		slices.SortStableFunc(t.Right, func(a, b api.ChartPerson) int {
			if a.Owner == b.Owner {
				return 0
			} else if a.Owner {
				return -1
			}
			return 1
		})
		out.Teams = append(out.Teams, t)
	}
	return out, nil
}
