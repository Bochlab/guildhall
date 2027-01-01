package org

import (
	"context"
	"fmt"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// finds says whom r may find by name, to add them: an Admin everybody, and an Owner whoever is in an Organization they run
// something of, and whoever is in none. Of somebody else they hear nothing: an invite with the whole email reaches them too.
func (o *Orgs) finds(ctx context.Context, q *db.Queries, r Reach) (func(person int64) bool, []db.ListOrganizationPeopleRow, error) {
	members, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return nil, nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, nil, err
	}
	top := func(id int64) int64 { path := up(orgs, id); return path[len(path)-1].ID }
	near := map[int64]bool{} // the Organizations they run, or run a team of
	for id, runs := range r.owns {
		if runs {
			near[top(id)] = true
		}
	}
	elsewhere := map[int64]bool{}
	for _, m := range members {
		if !near[top(m.OrganizationID)] {
			elsewhere[m.ID] = true
		}
	}
	for _, m := range members {
		if near[top(m.OrganizationID)] {
			delete(elsewhere, m.ID)
		}
	}
	return func(person int64) bool { return r.Everywhere || !elsewhere[person] }, members, nil
}

// knows refuses, as if there were nobody, a person of whom r may not know: who is elsewhere, and learns in no Class of theirs.
func (o *Orgs) knows(ctx context.Context, q *db.Queries, r Reach, p db.Person) error {
	may, _, err := o.finds(ctx, q, r)
	if err != nil || may(p.ID) {
		return err
	}
	in, err := q.ClassesOf(ctx, p.ID)
	if err != nil {
		return err
	}
	classes, err := q.ListClasses(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(classes, func(c db.Class) bool { return slices.Contains(in, c.ID) && r.Runs(c.OrganizationID.Int64) }) {
		return nil
	}
	return catalog.ErrNoMember
}

// Accounts are the people with an account whom r may add to the Organization or team, and who is in it already.
func (o *Orgs) Accounts(ctx context.Context, r Reach, organization int64) ([]api.PickPerson, error) {
	out := []api.PickPerson{}
	if !r.Runs(organization) {
		return out, ErrNotFound
	}
	q := db.Or(ctx, o.pool)
	may, members, err := o.finds(ctx, q, r)
	if err != nil {
		return out, err
	}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return out, err
	}
	for _, p := range people {
		if p.Deleting || p.LmsID.Valid || !may(p.ID) {
			continue
		}
		x := api.PickPerson{ID: p.ID, Email: p.Email, Name: p.Name, Avatar: p.Avatar, Classes: []string{}, Organizations: []string{}, Invited: p.InviteHash != nil}
		if slices.ContainsFunc(members, func(m db.ListOrganizationPeopleRow) bool { return m.OrganizationID == organization && m.ID == p.ID }) {
			x.Why = "In it already"
		} else if p.Disabled {
			x.Why = "Disabled"
		}
		out = append(out, x)
	}
	return out, nil
}

// add plans to have p, who has an account, belong to the Organization or team, and so to all that the team is in.
func (o *Orgs) add(ctx context.Context, q *db.Queries, r Reach, organization int64, p db.Person) (api.Change, func() error, error) {
	og, err := q.GetOrganization(ctx, organization)
	if err != nil {
		return api.Change{}, nil, err
	}
	_, members, err := o.finds(ctx, q, r)
	if err != nil {
		return api.Change{}, nil, err
	}
	in := slices.ContainsFunc(members, func(m db.ListOrganizationPeopleRow) bool { return m.OrganizationID == organization && m.ID == p.ID })
	word := map[bool]string{true: "In " + og.Name, false: "Not in " + og.Name}
	line := api.Change{Now: word[in], Then: word[in], Seen: fmt.Sprintf("add:%d:%v", organization, in)}
	switch {
	case in:
		line.Why = "Already in it."
		return line, nil, nil
	case p.Deleting || p.Disabled || p.LmsID.Valid:
		return line, nil, catalog.Refuse("Their account is disabled, or is not from here.")
	}
	line.Then = word[true]
	return line, func() error { return catalog.Enter(ctx, q, organization, p.ID) }, nil
}
