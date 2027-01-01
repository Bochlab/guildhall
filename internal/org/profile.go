package org

import (
	"context"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Profile is somebody in the Organizations whoever asks looks at: where they are and which qualifications they have, as the
// chart has it. How far they are in one is told to them and to whoever decides in it, and to nobody else.
func (o *Orgs) Profile(ctx context.Context, r Reach, person int64) (api.OrgProfile, error) {
	out := api.OrgProfile{Places: []api.ProfileTeam{}, Roles: []api.ProfileRole{}}
	w, err := o.whole(ctx, r)
	if err != nil {
		return out, err
	}
	for _, x := range w.list {
		if !w.shows(r, x) || w.out[person] && !r.Runs(x.ID) {
			continue
		}
		i := slices.IndexFunc(w.members, func(m db.ListOrganizationPeopleRow) bool { return m.OrganizationID == x.ID && m.ID == person })
		if i < 0 {
			continue
		}
		m := w.members[i]
		out.OrgFace, out.Disabled = face(m.ID, m.Email, m.Name, m.Avatar), w.out[person]
		if m.Owner || w.right(x.ID, person) {
			out.Places = append(out.Places, api.ProfileTeam{RoleName: api.RoleName{ID: x.ID, Name: x.Name}, Within: x.Within, Owner: m.Owner})
		}
	}
	if out.ID == 0 {
		return out, ErrNotFound
	}
	people, err := o.stood(ctx, r, w)
	if err != nil {
		return out, err
	}
	for _, x := range w.list {
		if !w.shows(r, x) || w.out[person] && !r.Runs(x.ID) {
			continue
		}
		for _, b := range x.Roles {
			if b.Archived || !slices.ContainsFunc(w.held, func(h db.ListRolePeopleRow) bool { return h.WorkRoleID == b.ID && h.ID == person }) {
				continue
			}
			p := api.ProfileRole{ChartRole: w.known[b.ID], Category: b.Category, Organization: x.Name, Steps: len(x.Levels)}
			_, trains := r.trains[b.ID]
			p.Opens = trains || r.Runs(x.ID)
			if i := slices.IndexFunc(people, func(s stood) bool { return s.held.WorkRoleID == b.ID && s.held.ID == person }); i >= 0 && (p.Opens || person == r.ID) {
				p.Standing = &people[i].Standing
			}
			out.Roles = append(out.Roles, p)
		}
	}
	return out, nil
}
