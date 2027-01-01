// Package org keeps Organizations, their people and their Work Roles. Reach is the one place that answers what a person may
// do in them.
package org

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// Why something here cannot be done.
var (
	// ErrNotFound is one answer for what is not there and for what is another Organization's, so nobody learns which.
	ErrNotFound   = errors.New("there is no such Organization or Work Role, or it is not yours")
	ErrOwnersOnly = errors.New("only an Owner of it, or an Admin, can do this")
	ErrYourself   = errors.New("nobody does this for themself: ask another Owner, a trainer or an Admin")
	ErrLastOwner  = errors.New("this is the last Owner of the Organization: name another first, or ask an Admin")
	ErrChanged    = errors.New("this changed meanwhile: read the page again before you decide")
	ErrNoMember   = errors.New("this person does not belong to the Organization")
	ErrNotYet     = errors.New("this person cannot do that yet: they have not used their invite, or their account is disabled")
	ErrTaken      = errors.New("that name is taken")
	ErrReason     = errors.New("give a reason: the person reads it")
	ErrNotOpen    = errors.New("you can ask for the Work Roles in use of an Organization you belong to")
)

// TextError says why a text will not do.
type TextError struct{ Reason string }

func (e *TextError) Error() string { return e.Reason }

const (
	maxName        = 80
	maxDescription = 2000
	maxReason      = 500
	maxLately      = 40
)

// Orgs works on the Organizations of the database that cat uses.
type Orgs struct {
	pool *db.DB
	cat  *catalog.Catalog
}

func New(cat *catalog.Catalog) *Orgs { return &Orgs{pool: cat.Pool(), cat: cat} }

// Asker reads the login that asks. A write asks it again in its own transaction, so a right taken away since the page was
// opened decides nothing more.
type Asker func(context.Context) (identity.Login, error)

// Reach is what a login may do in the Organizations and Work Roles. A retired Organization and an archived Work Role are in
// nobody's.
type Reach struct {
	identity.Login
	owns   map[int64]bool  // Organizations and teams, as an Owner of it or of what it is in
	trains map[int64]int64 // the Organization of each Work Role, as a trainer
}

// Reach reads what l may do now.
func (o *Orgs) Reach(ctx context.Context, l identity.Login) (Reach, error) {
	q := db.Or(ctx, o.pool)
	r := Reach{Login: l, owns: map[int64]bool{}, trains: map[int64]int64{}}
	if !l.Owner && !l.Trainer {
		return r, nil
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return r, err
	}
	live := map[int64]bool{}
	for _, x := range orgs {
		live[x.ID] = !x.RetiredAt.Valid
	}
	switch {
	case l.Owner && l.Everywhere:
		maps.Copy(r.owns, live)
	case l.Owner:
		ids, err := q.OwnedOrganizations(ctx, l.ID)
		if err != nil {
			return r, err
		}
		for _, id := range ids {
			for x := range within(orgs, id) {
				r.owns[x] = live[x]
			}
		}
	}
	switch {
	case l.Trainer && l.Everywhere:
		roles, err := q.ListWorkRoles(ctx, 0)
		if err != nil {
			return r, err
		}
		for _, w := range roles {
			if live[w.OrganizationID] && !w.ArchivedAt.Valid {
				r.trains[w.ID] = w.OrganizationID
			}
		}
	case l.Trainer:
		rows, err := q.TrainedRoles(ctx, l.ID)
		if err != nil {
			return r, err
		}
		for _, w := range rows {
			r.trains[w.ID] = w.OrganizationID
		}
	}
	return r, nil
}

// within is an Organization or team and every team in it, whatever the depth.
func within(orgs []db.Organization, id int64) map[int64]bool {
	in := map[int64]bool{id: true}
	for grew := true; grew; {
		grew = false
		for _, x := range orgs {
			if x.ParentID.Valid && in[x.ParentID.Int64] && !in[x.ID] {
				in[x.ID], grew = true, true
			}
		}
	}
	return in
}

// up is an Organization or team, then what it is in, to the Organization on top.
func up(orgs []db.Organization, id int64) []db.Organization {
	var out []db.Organization
	for id != 0 {
		i := slices.IndexFunc(orgs, func(x db.Organization) bool { return x.ID == id })
		if i < 0 {
			break
		}
		out, id = append(out, orgs[i]), orgs[i].ParentID.Int64
	}
	return out
}

// nested puts each Organization before the teams in it, those of one place by name, with the names of what each is in.
func nested(orgs []db.Organization) (out []db.Organization, names map[int64][]string) {
	names = map[int64][]string{}
	var under func(parent int64, path []string)
	under = func(parent int64, path []string) {
		for _, x := range orgs { // by name
			if x.ParentID.Int64 == parent {
				out, names[x.ID] = append(out, x), slices.Clone(path)
				under(x.ID, append(slices.Clone(path), x.Name))
			}
		}
	}
	under(0, []string{})
	return out, names
}

// Runs reports whether they manage the Organization or team: an Owner of it or of what it is in, and an Admin.
func (r Reach) Runs(organization int64) bool { return r.owns[organization] }

// Answers reports whether they decide who gets the Work Role: whoever runs its Organization, and its trainers.
func (r Reach) Answers(w db.WorkRole) bool {
	_, trains := r.trains[w.ID]
	return r.Runs(w.OrganizationID) || trains
}

// Actor is who asks, for the Classes of their Organizations.
func (r Reach) Actor() catalog.Actor { return catalog.Actor{Person: r.Person, Runs: r.Runs} }

// Acting reads who asks and what they may do, each time it is called.
func (o *Orgs) Acting(who Asker) catalog.Acting {
	return func(ctx context.Context) (catalog.Actor, error) {
		r, err := o.now(ctx, who)
		return r.Actor(), err
	}
}

func (o *Orgs) now(ctx context.Context, who Asker) (Reach, error) {
	l, err := who(ctx)
	if err != nil {
		return Reach{}, err
	}
	return o.Reach(ctx, l)
}

// act runs f in a write transaction, with what who may do read in it.
func (o *Orgs) act(ctx context.Context, who Asker, f func(ctx context.Context, q *db.Queries, r Reach) error) error {
	return o.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		r, err := o.now(ctx, who)
		if err != nil {
			return err
		}
		return f(ctx, db.New(tx), r)
	})
}

// text trims a name, description or reason and checks that it fits.
func text(what, s string, most int, needed bool) (string, error) {
	s = strings.TrimSpace(s)
	switch n := utf8.RuneCountInString(s); {
	case needed && n == 0:
		return "", &TextError{what + " cannot be empty"}
	case n > most:
		return "", &TextError{fmt.Sprintf("%s is at most %d characters", what, most)}
	case most == maxName && strings.ContainsAny(s, "\r\n\x00"), strings.Contains(s, "\x00"):
		return "", &TextError{what + " is one line of plain text"}
	}
	return s, nil
}

func named(name, description string) (string, string, error) {
	name, err := text("A name", name, maxName, true)
	if err != nil {
		return "", "", err
	}
	description, err = text("A description", description, maxDescription, false)
	return name, description, err
}

func taken(err error) error {
	if db.IsUnique(err) {
		return ErrTaken
	}
	return err
}

func face(id int64, email, name, avatar string) api.OrgFace {
	return api.OrgFace{ID: id, Email: email, Name: name, Avatar: avatar}
}

// may is why p cannot be an Owner or a trainer yet, or nil. Whoever holds an invite link gets the account, so a right waits
// until the person has used it.
func may(p db.Person) error {
	if p.Disabled || p.Deleting || p.LmsID.Valid || p.InviteHash != nil {
		return ErrNotYet
	}
	return nil
}

// Site is what Org shows whoever asks: the Organizations and Work Roles they work with, and who waits for them.
func (o *Orgs) Site(ctx context.Context, r Reach) (api.OrgSite, error) {
	out := api.OrgSite{Organizations: []api.Organization{}, Waiting: []api.RoleRequest{}}
	all, err := o.List(ctx)
	if err != nil {
		return out, err
	}
	for _, x := range all {
		x.Owner, x.Edits = r.Runs(x.ID), r.edits(x.ParentID)
		if !x.Owner { // a trainer: the roles they train, and nothing of who else is there
			x.Roles = slices.DeleteFunc(x.Roles, func(w api.RoleBrief) bool { return r.trains[w.ID] != x.ID })
			x.People, x.Here, x.Owners = 0, 0, []api.OrgFace{}
			if len(x.Roles) == 0 {
				continue
			}
		}
		out.Organizations = append(out.Organizations, x)
	}
	out.Waiting, err = o.waiting(ctx, r, out.Organizations)
	return out, err
}

// waiting is what r may answer now, the longest wait first: who asks for a Work Role or for its Skillbook, who is to be
// certified, and each version of a Skillbook to approve. Of their own only what they may answer, as Decide says.
func (o *Orgs) waiting(ctx context.Context, r Reach, orgs []api.Organization) ([]api.RoleRequest, error) {
	out := []api.RoleRequest{}
	if len(orgs) == 0 {
		return out, nil
	}
	q := db.Or(ctx, o.pool)
	rows, err := q.ListRolePeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	kind := func(x db.ListRolePeopleRow) string {
		switch {
		case x.Deleting || x.ID == r.ID && (x.Skillbook == submitted || !r.Runs(x.OrganizationID)):
		case x.State == requested:
			return "role"
		case x.State == active && x.Skillbook == requested:
			return "skillbook"
		case x.State == active && x.Skillbook == submitted:
			return "certify"
		}
		return ""
	}
	rows = slices.DeleteFunc(rows, func(x db.ListRolePeopleRow) bool { return kind(x) == "" })
	versions, err := q.BookVersions(ctx, 0)
	if err != nil {
		return nil, err
	}
	versions = slices.DeleteFunc(versions, func(v db.BookVersionsRow) bool { return v.State != review })
	if len(rows)+len(versions) == 0 {
		return out, nil
	}
	last, err := o.lastEvents(ctx, q, 0, 0)
	if err != nil {
		return nil, err
	}
	for _, og := range orgs {
		for _, b := range og.Roles {
			if b.Archived {
				continue
			}
			w := db.WorkRole{ID: b.ID, OrganizationID: og.ID}
			one := api.RoleRequest{RoleID: b.ID, Role: titled(b.Name, b.Level), OrganizationID: og.ID, Organization: og.Name}
			for _, x := range rows {
				if x.WorkRoleID != b.ID {
					continue
				}
				k := kind(x)
				if k == "certify" {
					if may, err := o.certifies(ctx, q, r, w); err != nil {
						return nil, err
					} else if !may {
						continue
					}
				}
				e, v := last[at{b.ID, x.ID}], one
				v.Kind, v.Person, v.At, v.Reason, v.Revision = k, face(x.ID, x.Email, x.Name, x.Avatar), e.At, e.Reason, x.Revision
				out = append(out, v)
			}
			for _, x := range versions {
				if x.WorkRoleID != b.ID {
					continue
				}
				editors, err := o.editors(ctx, q, x.ID)
				if err != nil {
					return nil, err
				}
				if may, err := o.approves(ctx, q, r, w, editors); err != nil {
					return nil, err
				} else if may {
					v := one
					v.Kind, v.Person, v.At, v.Revision = "version", face(x.SentBy.Int64, x.SentEmail, x.SentName, x.SentAvatar), x.SentAt.Time, x.Revision
					out = append(out, v)
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b api.RoleRequest) int { return a.At.Compare(b.At) })
	return out, nil
}

// Waiting counts the requests whoever asks may answer.
func (o *Orgs) Waiting(ctx context.Context, l identity.Login) (int, error) {
	r, err := o.Reach(ctx, l)
	if err != nil || len(r.owns) == 0 && len(r.trains) == 0 {
		return 0, err
	}
	site, err := o.Site(ctx, r)
	return len(site.Waiting), err
}

// List is every Organization and team with its Owners and Work Roles, each before the teams in it, for an Admin.
func (o *Orgs) List(ctx context.Context) ([]api.Organization, error) {
	q := db.Or(ctx, o.pool)
	rows, err := q.ListOrganizations(ctx)
	if err != nil || len(rows) == 0 {
		return []api.Organization{}, err
	}
	people, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return nil, err
	}
	in, err := q.ListRolePeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	trainers, err := q.ListTrainers(ctx, 0)
	if err != nil {
		return nil, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return nil, err
	}
	parent := map[int64]int64{} // of the teams in use
	for _, x := range rows {
		if !x.RetiredAt.Valid {
			parent[x.ID] = x.ParentID.Int64
		}
	}
	rows, names := nested(rows)
	out := make([]api.Organization, 0, len(rows))
	for _, x := range rows {
		og := api.Organization{ID: x.ID, ParentID: x.ParentID.Int64, Within: names[x.ID], Name: x.Name, Description: x.Description, Retired: x.RetiredAt.Valid, Levels: levels.in(up(rows, x.ID)), Roles: []api.RoleBrief{}, Owners: []api.OrgFace{}}
		for _, m := range people {
			if m.OrganizationID == x.ID {
				og.People++
				if !slices.ContainsFunc(people, func(b db.ListOrganizationPeopleRow) bool { return b.ID == m.ID && parent[b.OrganizationID] == x.ID }) {
					og.Here++
				}
				if m.Owner {
					og.Owners = append(og.Owners, face(m.ID, m.Email, m.Name, m.Avatar))
				}
			}
		}
		for _, w := range roles {
			if w.OrganizationID != x.ID {
				continue
			}
			b := api.RoleBrief{ID: w.ID, Name: w.Name, Level: levels.of(w), Description: w.Description, Category: w.Category, Kind: w.Kind, Archived: w.ArchivedAt.Valid}
			for _, p := range in {
				if p.WorkRoleID == w.ID && p.State == "active" {
					b.People++
				} else if p.WorkRoleID == w.ID && p.State == "requested" {
					b.Asking++
				}
			}
			for _, t := range trainers {
				if t.WorkRoleID == w.ID {
					b.Trainers++
				}
			}
			og.Roles = append(og.Roles, b)
		}
		out = append(out, og)
	}
	return out, nil
}

// edits reports whether they make, rename and retire what is in parent: an Admin an Organization, which is in nothing, and
// whoever runs parent its teams.
func (r Reach) edits(parent int64) bool {
	if parent == 0 {
		return r.IsAdmin
	}
	return r.Runs(parent)
}

// Create makes an Organization, or with a parent a team in it, and returns its ID.
func (o *Orgs) Create(ctx context.Context, who Asker, parent int64, req api.OrganizationRequest) (id int64, err error) {
	name, description, err := named(req.Name, req.Description)
	if err != nil {
		return 0, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		if !r.edits(parent) {
			return ErrNotFound
		}
		id, err = q.CreateOrganization(ctx, db.CreateOrganizationParams{ParentID: sql.NullInt64{Int64: parent, Valid: parent != 0}, Name: name, Key: strings.ToLower(name), Description: description})
		if err != nil || parent != 0 {
			return taken(err)
		}
		return setLevels(ctx, q, id, []api.RoleName{{Name: "Basic"}, {Name: "Senior"}, {Name: "Master"}})
	})
	return id, err
}

// Change renames an Organization or team, or retires it with every team in it or brings those back, and says whether that
// changed. A retired one is nobody's to work in, and keeps its people and records.
func (o *Orgs) Change(ctx context.Context, who Asker, id int64, req api.OrganizationRequest) (turned bool, err error) {
	name, description, err := named(req.Name, req.Description)
	if err != nil {
		return false, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		was, err := q.GetOrganization(ctx, id)
		if err != nil {
			return db.NoRow(err, ErrNotFound)
		}
		if !r.edits(was.ParentID.Int64) { // nor whoever runs a team in one that is retired
			return ErrNotFound
		}
		if _, err := q.ChangeOrganization(ctx, db.ChangeOrganizationParams{ID: id, Name: name, Key: strings.ToLower(name), Description: description}); err != nil {
			return taken(err)
		}
		if turned = was.RetiredAt.Valid != req.Retired; !turned {
			return nil
		}
		orgs, err := q.ListOrganizations(ctx)
		if err != nil {
			return err
		}
		in, now := within(orgs, id), db.Time{Time: clock.Now(), Valid: req.Retired}
		for _, x := range orgs { // a team that was retired before stays so when the rest comes back
			if !in[x.ID] || req.Retired == x.RetiredAt.Valid || !req.Retired && !x.RetiredAt.Time.Equal(was.RetiredAt.Time) {
				continue
			}
			if _, err := q.RetireOrganization(ctx, db.RetireOrganizationParams{ID: x.ID, RetiredAt: now}); err != nil {
				return err
			}
		}
		return nil
	})
	return turned, err
}

// SetOwner names a person an Owner, who joins the Organization with it, or takes that away. The last Owner of an Organization
// who can sign in stays unless an Admin says so. It says whether anything changed, and for whom.
func (o *Orgs) SetOwner(ctx context.Context, who Asker, organization, person int64, owner bool) (p db.Person, changed bool, err error) {
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		if _, err := q.GetOrganization(ctx, organization); err != nil {
			return db.NoRow(err, ErrNotFound)
		}
		if !r.Runs(organization) && !r.IsAdmin {
			return ErrNotFound
		}
		if p, err = q.GetPerson(ctx, person); err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		m, err := q.GetOrganizationPerson(ctx, db.GetOrganizationPersonParams{OrganizationID: organization, PersonID: person})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		member := err == nil
		if owner && !member && !r.IsAdmin { // an Owner adds people by their invite, and learns of no others
			return ErrNoMember
		}
		if m.Owner == owner {
			return nil
		}
		if err := o.own(ctx, q, r, organization, p, owner); err != nil {
			return err
		}
		changed = true
		return nil
	})
	return p, changed, err
}

// own makes p, or makes them no more, an Owner. In a Tx.
func (o *Orgs) own(ctx context.Context, q *db.Queries, r Reach, organization int64, p db.Person, owner bool) error {
	if owner {
		if err := may(p); err != nil {
			return err
		}
		if err := catalog.Enter(ctx, q, organization, p.ID); err != nil {
			return err
		}
	} else if err := o.notLast(ctx, q, r, organization, p); err != nil {
		return err
	}
	_, err := q.SetOwner(ctx, db.SetOwnerParams{OrganizationID: organization, PersonID: p.ID, Owner: owner})
	return err
}

// notLast refuses to take away the last Owner of an Organization who can sign in, unless an Admin does it. A team can be
// without: whoever runs what it is in runs it.
func (o *Orgs) notLast(ctx context.Context, q *db.Queries, r Reach, organization int64, p db.Person) error {
	if r.IsAdmin || p.Disabled || p.Deleting {
		return nil
	}
	if og, err := q.GetOrganization(ctx, organization); err != nil || og.ParentID.Valid {
		return err
	}
	if n, err := q.CountOwners(ctx, organization); err != nil || n > 1 {
		return err
	}
	return ErrLastOwner
}

// at is a person in a Work Role.
type at struct{ role, person int64 }

func (o *Orgs) lastEvents(ctx context.Context, q *db.Queries, organization, person int64) (map[at]api.RoleEvent, error) {
	rows, err := q.LastRoleEvents(ctx, db.LastRoleEventsParams{OrganizationID: organization, PersonID: person})
	out := map[at]api.RoleEvent{}
	for _, e := range rows {
		out[at{e.WorkRoleID, e.PersonID}] = api.RoleEvent{Kind: e.Kind, At: e.At.Time, Reason: e.Reason, ByEmail: e.ByEmail, ByName: e.ByName}
	}
	return out, err
}

// Page is what an Owner reads of their Organization or team besides its people, with that of the teams in it.
func (o *Orgs) Page(ctx context.Context, r Reach, organization int64) (api.OrgPage, error) {
	out := api.OrgPage{ID: organization, Classes: []api.OrgClass{}, Lately: []api.RoleEvent{}, Retired: []api.RetiredTeam{}}
	if !r.Runs(organization) {
		return out, ErrNotFound
	}
	q := db.Or(ctx, o.pool)
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return out, err
	}
	in := within(orgs, organization)
	for _, x := range orgs {
		up := slices.IndexFunc(orgs, func(o db.Organization) bool { return o.ID == x.ParentID.Int64 })
		if x.RetiredAt.Valid && up >= 0 && in[orgs[up].ID] && !orgs[up].RetiredAt.Valid { // what is in a retired one comes back with it
			out.Retired = append(out.Retired, api.RetiredTeam{ID: x.ID, Name: x.Name, Description: x.Description, In: orgs[up].Name})
		}
	}
	classes, _, err := o.classes(ctx, q, in)
	if err != nil {
		return out, err
	}
	out.Classes = append(out.Classes, classes...)
	people, roles, err := o.held(ctx, q, in)
	if err != nil {
		return out, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return out, err
	}
	var events []db.ListRoleEventsRow
	for id := range in {
		rows, err := q.ListRoleEvents(ctx, db.ListRoleEventsParams{OrganizationID: id, Max: maxLately})
		if err != nil {
			return out, err
		}
		events = append(events, rows...)
	}
	slices.SortFunc(events, func(a, b db.ListRoleEventsRow) int { return cmp.Compare(b.ID, a.ID) })
	events = events[:min(len(events), maxLately)]
	for _, e := range events {
		v := api.RoleEvent{Kind: e.Kind, At: e.At.Time, Reason: e.Reason, ByEmail: e.ByEmail, ByName: e.ByName}
		if i := slices.IndexFunc(people, func(p db.ListRolePeopleRow) bool { return p.ID == e.PersonID }); i >= 0 {
			f := face(people[i].ID, people[i].Email, people[i].Name, people[i].Avatar)
			v.Person = &f
		}
		if i := slices.IndexFunc(roles, func(w db.WorkRole) bool { return w.ID == e.WorkRoleID }); i >= 0 {
			v.Role = &api.RoleName{ID: roles[i].ID, Name: levels.title(roles[i])}
		}
		out.Lately = append(out.Lately, v)
	}
	return out, nil
}

// held are the places of people in the Work Roles of the Organizations and teams in, and these roles.
func (o *Orgs) held(ctx context.Context, q *db.Queries, in map[int64]bool) ([]db.ListRolePeopleRow, []db.WorkRole, error) {
	people, err := q.ListRolePeople(ctx, 0)
	if err != nil {
		return nil, nil, err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	return slices.DeleteFunc(people, func(p db.ListRolePeopleRow) bool { return !in[p.OrganizationID] }),
		slices.DeleteFunc(roles, func(w db.WorkRole) bool { return !in[w.OrganizationID] }), err
}

// classes are the Classes the Organizations and teams in own, by name, and who learns in each.
func (o *Orgs) classes(ctx context.Context, q *db.Queries, in map[int64]bool) ([]api.OrgClass, []db.ListClassMembersRow, error) {
	rows, err := q.ListClasses(ctx)
	if err != nil {
		return nil, nil, err
	}
	out, own := []api.OrgClass{}, map[int64]bool{}
	for _, c := range rows {
		if c.OrganizationID.Valid && in[c.OrganizationID.Int64] {
			out, own[c.ID] = append(out, api.OrgClass{ID: c.ID, Name: c.Name}), true
		}
	}
	if len(out) == 0 {
		return out, nil, nil
	}
	ms, err := q.ListClassMembers(ctx)
	ms = slices.DeleteFunc(ms, func(m db.ListClassMembersRow) bool { return !own[m.ClassID] })
	for i := range out {
		for _, m := range ms {
			if m.ClassID == out[i].ID {
				out[i].Learners++
			}
		}
	}
	return out, ms, err
}

// People are the members of an Organization and whoever only learns in one of its Classes, by email.
func (o *Orgs) People(ctx context.Context, r Reach, organization int64) ([]api.OrgPerson, error) {
	if !r.Runs(organization) {
		return nil, ErrNotFound
	}
	q := db.Or(ctx, o.pool)
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	in := within(orgs, organization)
	members, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	classes, learners, err := o.classes(ctx, q, in)
	if err != nil {
		return nil, err
	}
	// With what they have in the roles further up, which whoever runs a team reads and does not change.
	near, above := maps.Clone(in), map[int64]string{}
	for _, x := range up(orgs, organization)[1:] {
		near[x.ID], above[x.ID] = true, x.Name
	}
	held, roles, err := o.held(ctx, q, near)
	if err != nil {
		return nil, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return nil, err
	}
	name, level := map[int64]string{}, map[int64]string{}
	for _, w := range roles {
		name[w.ID], level[w.ID] = levels.title(w), levels.of(w)
	}
	out, where := make([]api.OrgPerson, 0, len(members)), map[int64]int{}
	add := func(p api.OrgPerson) int {
		if i, ok := where[p.ID]; ok {
			return i
		}
		p.Teams, p.Roles, p.Trains, p.Classes = []api.RoleName{}, []api.PersonRole{}, []api.RoleName{}, []api.OrgClass{}
		where[p.ID] = len(out)
		out = append(out, p)
		return len(out) - 1
	}
	for _, m := range members {
		if m.OrganizationID != organization {
			continue
		}
		add(api.OrgPerson{OrgFace: face(m.ID, m.Email, m.Name, m.Avatar), Member: true, Owner: m.Owner, Invited: m.Invited, Disabled: m.Disabled, Deleting: m.Deleting})
	}
	orgs, _ = nested(orgs)
	for _, x := range orgs {
		for _, m := range members {
			if i, ok := where[m.ID]; ok && m.OrganizationID == x.ID && in[x.ID] && x.ID != organization && !x.RetiredAt.Valid {
				out[i].Teams = append(out[i].Teams, api.RoleName{ID: x.ID, Name: x.Name})
			}
		}
	}
	for _, c := range classes {
		for _, m := range learners {
			if m.ClassID == c.ID {
				i := add(api.OrgPerson{OrgFace: face(m.ID, m.Email, m.Name, m.Avatar), Deleting: m.Deleting})
				out[i].Classes = append(out[i].Classes, api.OrgClass{ID: c.ID, Name: c.Name})
			}
		}
	}
	for _, h := range held {
		if i, ok := where[h.ID]; ok && (h.State == "active" || h.State == "requested") {
			out[i].Roles = append(out[i].Roles, api.PersonRole{RoleName: api.RoleName{ID: h.WorkRoleID, Name: name[h.WorkRoleID]}, Level: level[h.WorkRoleID], State: h.State, From: above[h.OrganizationID], Revision: h.Revision})
		}
	}
	trainers, err := q.ListTrainers(ctx, 0)
	if err != nil {
		return nil, err
	}
	for _, t := range trainers {
		if i, ok := where[t.ID]; ok && in[t.OrganizationID] {
			out[i].Trains = append(out[i].Trains, api.RoleName{ID: t.WorkRoleID, Name: name[t.WorkRoleID]})
		}
	}
	slices.SortStableFunc(out, func(a, b api.OrgPerson) int { return cmp.Compare(a.Email, b.Email) })
	return out, nil
}
