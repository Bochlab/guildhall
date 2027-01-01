package org

import (
	"cmp"
	"context"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// whole is every Organization with who is in what and holds which qualifications, as read once.
type whole struct {
	orgs    []db.Organization
	list    []api.Organization
	members []db.ListOrganizationPeopleRow
	held    []db.ListRolePeopleRow
	is      map[in]bool
	mine    map[int64]bool          // the Organizations whoever asks belongs to
	roles   map[in][]api.ChartRole  // by the Organization that has them, the highest level first
	known   map[int64]api.ChartRole // each qualification
	out     map[int64]bool          // who cannot sign in: only those who decide about them read of them
}

// in is a person in a team, or in the Organization over it.
type in struct{ team, person int64 }

func (o *Orgs) whole(ctx context.Context, r Reach) (w whole, err error) {
	w = whole{is: map[in]bool{}, mine: map[int64]bool{}, roles: map[in][]api.ChartRole{}, known: map[int64]api.ChartRole{}, out: map[int64]bool{}}
	q := db.Or(ctx, o.pool)
	if w.orgs, err = q.ListOrganizations(ctx); err != nil {
		return w, err
	}
	if w.members, err = q.ListOrganizationPeople(ctx, 0); err != nil {
		return w, err
	}
	if w.list, err = o.List(ctx); err != nil {
		return w, err
	}
	if w.held, err = q.ListRolePeople(ctx, 0); err != nil {
		return w, err
	}
	for _, m := range w.members {
		w.is[in{m.OrganizationID, m.ID}] = true
		w.out[m.ID] = m.Disabled || m.Deleting
		if path := up(w.orgs, m.OrganizationID); m.ID == r.ID && !slices.ContainsFunc(path, func(x db.Organization) bool { return x.RetiredAt.Valid }) {
			w.mine[path[len(path)-1].ID] = true
		}
	}
	for _, x := range w.list {
		for _, b := range x.Roles {
			rank := slices.IndexFunc(x.Levels, func(l api.RoleName) bool { return b.Level != "" && l.Name == b.Level }) + 1
			w.known[b.ID] = api.ChartRole{RoleName: api.RoleName{ID: b.ID, Name: b.Name}, Kind: b.Kind, Level: b.Level, Rank: rank}
		}
	}
	w.held = slices.DeleteFunc(w.held, func(h db.ListRolePeopleRow) bool { return h.State != active })
	for _, h := range w.held {
		at := in{w.top(h.OrganizationID), h.ID}
		w.roles[at] = append(w.roles[at], w.known[h.WorkRoleID])
	}
	for _, l := range w.roles {
		slices.SortStableFunc(l, func(a, b api.ChartRole) int {
			return cmp.Or(cmp.Compare(b.Rank, a.Rank), cmp.Compare(a.Name, b.Name))
		})
	}
	return w, nil
}

// top is the Organization a team is in, or itself.
func (w whole) top(id int64) int64 {
	path := up(w.orgs, id)
	return path[len(path)-1].ID
}

// shows reports whether whoever asks looks at x: their own Organization, whole, and for an Admin each.
func (w whole) shows(r Reach, x api.Organization) bool {
	return !x.Retired && (r.Everywhere && (r.Owner || r.Trainer) || w.mine[w.top(x.ID)])
}

// right reports whether a person is in a team and in none of the teams in it.
func (w whole) right(team, person int64) bool {
	return w.is[in{team, person}] && !slices.ContainsFunc(w.orgs, func(y db.Organization) bool {
		return y.ParentID.Int64 == team && !y.RetiredAt.Valid && w.is[in{y.ID, person}]
	})
}

// Chart is every Organization whoever asks belongs to, whole, with who is where: for an Admin all of them. To look at it
// takes no right in it, so it holds nothing that only those who run it read.
func (o *Orgs) Chart(ctx context.Context, r Reach) (api.OrgChart, error) {
	out := api.OrgChart{Teams: []api.ChartTeam{}}
	w, err := o.whole(ctx, r)
	if err != nil {
		return out, err
	}
	for _, x := range w.list {
		if !w.shows(r, x) {
			continue
		}
		t := api.ChartTeam{Organization: x, Right: []api.ChartPerson{}}
		t.Owner = r.Runs(x.ID)
		t.Roles = slices.DeleteFunc(slices.Clone(x.Roles), func(b api.RoleBrief) bool { return b.Archived })
		for i := range t.Roles {
			t.Roles[i].Asking, t.Roles[i].Trainers = 0, 0
			for _, h := range w.held {
				if h.WorkRoleID == t.Roles[i].ID && w.out[h.ID] {
					t.Roles[i].People-- // as many as its page names
				}
			}
		}
		for _, m := range w.members {
			if m.OrganizationID != x.ID || w.out[m.ID] || !w.right(x.ID, m.ID) {
				continue
			}
			p := api.ChartPerson{OrgFace: face(m.ID, m.Email, m.Name, m.Avatar), Owner: m.Owner, Invited: m.Invited && t.Owner, Roles: []api.ChartRole{}}
			p.Roles = append(p.Roles, w.roles[in{w.top(x.ID), m.ID}]...)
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

// Holders is who has a qualification, at each of its levels, for everybody in the Organization: what Chart shows, by the
// qualification. An archived one opens only for those who answer for it, who also read of whoever cannot sign in.
func (o *Orgs) Holders(ctx context.Context, r Reach, id int64) (api.Holders, []api.Holder, error) {
	var out api.Holders
	role, err := db.Or(ctx, o.pool).GetWorkRole(ctx, id)
	if err != nil {
		return out, nil, db.NoRow(err, ErrNotFound)
	}
	w, err := o.whole(ctx, r)
	if err != nil {
		return out, nil, err
	}
	i := slices.IndexFunc(w.list, func(x api.Organization) bool { return x.ID == role.OrganizationID })
	answers := r.Answers(role)
	if i < 0 || !w.shows(r, w.list[i]) || role.ArchivedAt.Valid && !answers {
		return out, nil, ErrNotFound
	}
	x := w.list[i]
	out = api.Holders{ID: id, OrganizationID: x.ID, Organization: x.Name, Name: role.Name, Description: role.Description, Category: role.Category, Kind: role.Kind,
		Archived: role.ArchivedAt.Valid, Answers: answers, Steps: len(x.Levels), Levels: []api.HolderLevel{}, Teams: []api.HolderTeam{}}
	books, err := db.Or(ctx, o.pool).BookVersions(ctx, id)
	if err != nil {
		return out, nil, err
	}
	if v := version(books, db.WorkRolePerson{}); v != nil {
		out.Book = int(v.Number)
	}
	top, people := w.top(x.ID), []api.Holder{}
	for _, b := range x.Roles {
		if b.Name != role.Name || b.Archived && b.ID != id {
			continue
		}
		l := api.HolderLevel{ID: b.ID, Name: b.Level, Rank: w.known[b.ID].Rank}
		for _, h := range w.held {
			if h.WorkRoleID != b.ID || w.out[h.ID] && !(b.ID == id && answers || r.Runs(x.ID)) {
				continue
			}
			l.People++
			p := api.Holder{OrgFace: face(h.ID, h.Email, h.Name, h.Avatar), Role: w.known[b.ID], Disabled: w.out[h.ID], Teams: []api.RoleName{}, Others: []api.ChartRole{}}
			for _, y := range w.list {
				if !y.Retired && w.top(y.ID) == top && w.right(y.ID, h.ID) {
					p.Teams = append(p.Teams, api.RoleName{ID: y.ID, Name: y.Name})
				}
			}
			for _, other := range w.roles[in{top, h.ID}] {
				if other.Name != role.Name {
					p.Others = append(p.Others, other)
				}
			}
			people = append(people, p)
		}
		out.Levels = append(out.Levels, l)
	}
	for _, y := range w.list {
		if y.Retired || y.ID == top || w.top(y.ID) != top {
			continue
		}
		t := api.HolderTeam{ID: y.ID, Name: y.Name, Within: y.Within}
		for _, p := range people {
			if w.is[in{y.ID, p.ID}] {
				t.People++
				t.Has = append(t.Has, p.ID)
			}
		}
		if t.People > 0 {
			out.Teams = append(out.Teams, t)
		}
	}
	return out, people, nil
}
