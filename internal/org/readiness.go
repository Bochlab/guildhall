package org

import (
	"cmp"
	"context"
	"maps"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

const maxNeeds = 10_000

// stood is everybody in a Work Role in use, with how far they are in it. Whoever cannot sign in is not there.
type stood struct {
	held db.ListRolePeopleRow
	api.Standing
}

// ready reports whether they fill a place: certified or, while the role has no Skillbook in use, with nothing more to do.
func (s stood) ready() bool {
	return s.Stage == certified || s.Version == 0 && (s.Stage == "role" || s.Stage == "qualified")
}

func (o *Orgs) stood(ctx context.Context, r Reach, w whole) ([]stood, error) {
	q := db.Or(ctx, o.pool)
	ways, err := o.cat.Ways(ctx, catalog.ViewerOf(r.Person), 0)
	if err != nil {
		return nil, err
	}
	signed, err := books(ctx, q, 0, 0)
	if err != nil {
		return nil, err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return nil, err
	}
	use := map[int64]db.WorkRole{}
	for _, x := range roles {
		if !x.ArchivedAt.Valid {
			use[x.ID] = x
		}
	}
	var out []stood
	for _, h := range w.held {
		if role, ok := use[h.WorkRoleID]; ok && !w.out[h.ID] {
			out = append(out, stood{h, standing(role, place(h), ways, signed[h.RolePersonID])})
		}
	}
	return out, nil
}

func (w whole) ready(id int64) api.ReadyRole {
	x := w.known[id]
	return api.ReadyRole{RoleName: x.RoleName, Level: x.Level, Rank: x.Rank, Kind: x.Kind}
}

// Readiness is what an Organization or team and each team in it has and needs, in sums, for everybody in the Organization.
// A level counts for itself: who is certified as a Senior fills no place for a Basic.
func (o *Orgs) Readiness(ctx context.Context, r Reach, organization int64) (api.Readiness, error) {
	out := api.Readiness{ID: organization, Roles: []api.ReadyRole{}, Teams: []api.ReadyTeam{}}
	w, err := o.whole(ctx, r)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(w.list, func(x api.Organization) bool { return x.ID == organization })
	if i < 0 || !w.shows(r, w.list[i]) {
		return out, ErrNotFound
	}
	out.Name = w.list[i].Name
	people, err := o.stood(ctx, r, w)
	if err != nil {
		return out, err
	}
	rows, err := db.Or(ctx, o.pool).ListTargets(ctx)
	if err != nil {
		return out, err
	}
	under := within(w.orgs, organization)
	live := map[int64]bool{}
	for _, x := range w.list {
		live[x.ID] = under[x.ID] && !x.Retired
	}
	archived, used, own := map[int64]bool{}, map[int64]bool{}, map[at]int{}
	for _, x := range w.list {
		for _, b := range x.Roles {
			archived[b.ID] = b.Archived
		}
	}
	for _, t := range rows {
		if live[t.OrganizationID] && !archived[t.WorkRoleID] {
			own[at{t.WorkRoleID, t.OrganizationID}], used[t.WorkRoleID] = int(t.Needs), true
		}
	}
	for _, p := range people {
		used[p.held.WorkRoleID] = used[p.held.WorkRoleID] || w.is[in{organization, p.held.ID}]
	}
	for _, x := range w.list { // in the order of the chart, and of a role its lowest level first
		for _, b := range x.Roles {
			if used[b.ID] {
				out.Roles = append(out.Roles, w.ready(b.ID))
			}
		}
	}
	slices.SortStableFunc(out.Roles, func(a, b api.ReadyRole) int {
		return cmp.Or(cmp.Compare(b.Kind, a.Kind), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Rank, b.Rank))
	})
	// The teams in a team count first: w.list has each after what it is in.
	lines, filled, covered := map[at]api.ReadyLine{}, map[at]int{}, map[at]int{}
	for j := len(w.list) - 1; j >= 0; j-- {
		x := w.list[j]
		if !live[x.ID] {
			continue
		}
		for _, role := range out.Roles {
			k := at{role.ID, x.ID}
			l := api.ReadyLine{RoleID: role.ID, Own: own[k], Needs: own[k]}
			below, under, all := 0, 0, 0
			for _, y := range w.list {
				if y.ParentID == x.ID && live[y.ID] {
					l.Needs += lines[at{role.ID, y.ID}].Needs
					below += filled[at{role.ID, y.ID}]
					under += covered[at{role.ID, y.ID}]
				}
			}
			for _, p := range people {
				if p.held.WorkRoleID != role.ID || !w.is[in{x.ID, p.held.ID}] {
					continue
				}
				all++
				if p.ready() {
					l.Ready++
				}
				switch p.Stage {
				case "role":
					l.Role++
				case "training":
					l.Training++
				case "qualified":
					l.Qualified++
				case "signing":
					l.Signing++
				case submitted:
					l.Submitted++
				case certified:
					l.Certified++
				}
			}
			// Somebody in two teams fills one place in what both are in.
			filled[k] = min(below+l.Own, l.Ready)
			l.Missing = l.Needs - filled[k]
			// The same with those on the way: who is too many in one team covers no place of another.
			covered[k] = min(under+l.Own, all)
			l.Coming = covered[k] - filled[k]
			lines[k] = l
		}
	}
	for _, x := range w.list {
		if !live[x.ID] {
			continue
		}
		t := api.ReadyTeam{RoleName: api.RoleName{ID: x.ID, Name: x.Name}, ParentID: x.ParentID, Within: x.Within, Owner: r.Runs(x.ID), Counts: []api.ReadyLine{}}
		for _, m := range w.members {
			if m.OrganizationID == x.ID && !w.out[m.ID] {
				t.People++
			}
		}
		for _, role := range out.Roles {
			t.Counts = append(t.Counts, lines[at{role.ID, x.ID}])
		}
		out.Teams = append(out.Teams, t)
	}
	return out, nil
}

// SetTarget says how many people a team needs in a Work Role besides the teams in it, by whoever runs the team. It blocks
// nothing.
func (o *Orgs) SetTarget(ctx context.Context, who Asker, organization int64, req api.TargetRequest) error {
	if req.Needs < 0 || req.Needs > maxNeeds {
		return &TextError{"a team needs between 0 and 10,000 people"}
	}
	return o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		if !r.Runs(organization) {
			return ErrNotFound
		}
		w, err := q.GetWorkRole(ctx, req.RoleID)
		if err != nil {
			return db.NoRow(err, ErrNotFound)
		}
		orgs, err := q.ListOrganizations(ctx)
		if err != nil {
			return err
		}
		mine, theirs := up(orgs, organization), up(orgs, w.OrganizationID)
		if w.ArchivedAt.Valid || mine[len(mine)-1].ID != theirs[len(theirs)-1].ID {
			return ErrNotFound
		}
		rows, err := q.ListTargets(ctx)
		if err != nil {
			return err
		}
		was := 0
		for _, t := range rows {
			if t.OrganizationID == organization && t.WorkRoleID == w.ID {
				was = int(t.Needs)
			}
		}
		switch {
		case was != req.Was:
			return ErrChanged
		case req.Needs == 0:
			return q.ClearTarget(ctx, db.ClearTargetParams{OrganizationID: organization, WorkRoleID: w.ID})
		}
		return q.SetTarget(ctx, db.SetTargetParams{OrganizationID: organization, WorkRoleID: w.ID, Needs: int32(req.Needs)})
	})
}

// Standings is who in an Organization or team is how far in each Work Role they have, for whoever runs it: first who waits
// longest.
func (o *Orgs) Standings(ctx context.Context, r Reach, organization int64) ([]api.PersonStanding, error) {
	if !r.Runs(organization) {
		return nil, ErrNotFound
	}
	w, err := o.whole(ctx, r)
	if err != nil {
		return nil, err
	}
	people, err := o.stood(ctx, r, w)
	if err != nil {
		return nil, err
	}
	last, err := o.lastEvents(ctx, db.Or(ctx, o.pool), 0, 0)
	if err != nil {
		return nil, err
	}
	under := within(w.orgs, organization)
	near := maps.Clone(under) // and what it is in, whose roles its people have too
	for _, x := range up(w.orgs, organization) {
		near[x.ID] = true
	}
	out := []api.PersonStanding{}
	for _, p := range people {
		if !near[p.held.OrganizationID] || !w.is[in{organization, p.held.ID}] {
			continue
		}
		x := api.PersonStanding{OrgFace: face(p.held.ID, p.held.Email, p.held.Name, p.held.Avatar), Role: w.ready(p.held.WorkRoleID), Teams: []api.RoleName{}, Standing: p.Standing, Since: last[at{p.held.WorkRoleID, p.held.ID}].At}
		for _, y := range w.list {
			if under[y.ID] && y.ID != organization && !y.Retired && w.is[in{y.ID, p.held.ID}] {
				x.Teams = append(x.Teams, api.RoleName{ID: y.ID, Name: y.Name})
			}
		}
		out = append(out, x)
	}
	slices.SortStableFunc(out, func(a, b api.PersonStanding) int { return a.Since.Compare(b.Since) })
	return out, nil
}
