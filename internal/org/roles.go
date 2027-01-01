package org

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
)

// The kinds of a qualification, which is a row of work_roles either way.
const (
	workRole      = "role"
	certification = "certification"
)

// The places a person can have in a Work Role.
const (
	requested = "requested"
	active    = "active"
	declined  = "declined"
	withdrawn = "withdrawn"
	ended     = "ended"
)

// Role is a Work Role as whoever decides in it sees it.
func (o *Orgs) Role(ctx context.Context, r Reach, id int64) (api.WorkRole, error) {
	q := db.Or(ctx, o.pool)
	w, og, err := o.role(ctx, q, r, id)
	if err != nil {
		return api.WorkRole{}, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return api.WorkRole{}, err
	}
	out := api.WorkRole{ID: w.ID, OrganizationID: og.ID, Organization: og.Name, Name: w.Name, Level: levels.of(w), Levels: []api.RoleName{}, Description: w.Description, Category: w.Category, Kind: w.Kind, Archived: w.ArchivedAt.Valid, Revision: w.Revision,
		Owner: r.Runs(og.ID), People: []api.RolePerson{}, Trainers: []api.OrgFace{}}
	roles, err := q.ListWorkRoles(ctx, og.ID)
	if err != nil {
		return out, err
	}
	for _, x := range roles {
		if x.Key == w.Key && r.Answers(x) && (x.ID == id || !x.ArchivedAt.Valid) {
			out.Levels = append(out.Levels, api.RoleName{ID: x.ID, Name: levels.of(x)})
		}
	}
	trainers, err := q.ListTrainers(ctx, og.ID)
	if err != nil {
		return out, err
	}
	trains := map[int64]bool{}
	for _, t := range trainers {
		if t.WorkRoleID == id {
			trains[t.ID] = true
			out.Trainers = append(out.Trainers, face(t.ID, t.Email, t.Name, t.Avatar))
		}
	}
	people, err := q.ListRolePeople(ctx, og.ID)
	if err != nil {
		return out, err
	}
	last, err := o.lastEvents(ctx, q, og.ID, 0)
	if err != nil {
		return out, err
	}
	ways, err := o.cat.Ways(ctx, catalog.ViewerOf(r.Person), 0)
	if err != nil {
		return out, err
	}
	signed, err := books(ctx, q, id, 0)
	if err != nil {
		return out, err
	}
	in := []int64{}
	for _, p := range people {
		if p.WorkRoleID == id {
			x := api.RolePerson{OrgFace: face(p.ID, p.Email, p.Name, p.Avatar), State: p.State, Revision: p.Revision, Trainer: trains[p.ID], Last: last[at{id, p.ID}]}
			if x.Standing = standing(w, place(p), ways, signed[p.RolePersonID]); p.State == active {
				in = append(in, p.ID)
			}
			out.People = append(out.People, x)
		}
	}
	out.Pipeline = ways.Among(w, in)
	if w.BuildsOn.Valid {
		if i := slices.IndexFunc(roles, func(x db.WorkRole) bool { return x.ID == w.BuildsOn.Int64 }); i >= 0 {
			out.BuildsOn = &api.RoleName{ID: roles[i].ID, Name: levels.title(roles[i])}
		} else if on, err := q.GetWorkRole(ctx, w.BuildsOn.Int64); err != nil {
			return out, err
		} else {
			out.BuildsOn = &api.RoleName{ID: on.ID, Name: levels.title(on)}
		}
	}
	if out.Certifies, err = o.certifies(ctx, q, r, w); err != nil {
		return out, err
	}
	versions, err := q.BookVersions(ctx, id)
	if err != nil {
		return out, err
	}
	for _, v := range versions {
		if v.State == "replaced" {
			continue
		}
		b := briefOf(v)
		lines, err := linesOf(ctx, q, v.ID)
		if err != nil {
			return out, err
		}
		if b.Items = len(lines); v.State == published {
			out.Book = b
		} else {
			out.Preparing = b
		}
	}
	return out, nil
}

// place is a row of ListRolePeople as the place in the Work Role that it is.
func place(p db.ListRolePeopleRow) db.WorkRolePerson {
	return db.WorkRolePerson{ID: p.RolePersonID, WorkRoleID: p.WorkRoleID, PersonID: p.ID, State: p.State, Revision: p.Revision, Skillbook: p.Skillbook, QualifiedAt: p.QualifiedAt, CertifiedAt: p.CertifiedAt}
}

// role reads a Work Role that r decides in, and its Organization.
func (o *Orgs) role(ctx context.Context, q *db.Queries, r Reach, id int64) (db.WorkRole, db.Organization, error) {
	w, err := q.GetWorkRole(ctx, id)
	if err != nil {
		return w, db.Organization{}, db.NoRow(err, ErrNotFound)
	}
	if !r.Answers(w) {
		return w, db.Organization{}, ErrNotFound
	}
	og, err := q.GetOrganization(ctx, w.OrganizationID)
	return w, og, err
}

// History is each decision about one person in a Work Role, the last first.
func (o *Orgs) History(ctx context.Context, r Reach, role, person int64) ([]api.RoleEvent, error) {
	q := db.Or(ctx, o.pool)
	w, og, err := o.role(ctx, q, r, role)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListRoleEvents(ctx, db.ListRoleEventsParams{OrganizationID: og.ID, PersonID: person, Max: 10_000})
	out := []api.RoleEvent{}
	for _, e := range rows {
		if e.WorkRoleID == w.ID {
			out = append(out, api.RoleEvent{Kind: e.Kind, At: e.At.Time, Reason: e.Reason, ByEmail: e.ByEmail, ByName: e.ByName})
		}
	}
	return out, err
}

// Choices are the members of the whole Organization, for whoever puts people in the Work Role or marks its trainers. A
// trainer reads their names here and nothing else of them.
func (o *Orgs) Choices(ctx context.Context, r Reach, role int64) ([]api.PickPerson, error) {
	q := db.Or(ctx, o.pool)
	_, og, err := o.role(ctx, q, r, role)
	if err != nil {
		return nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	top := up(orgs, og.ID)
	og = top[len(top)-1]
	rows, err := q.ListOrganizationPeople(ctx, og.ID)
	out := []api.PickPerson{}
	for _, m := range rows {
		p := api.PickPerson{ID: m.ID, Email: m.Email, Name: m.Name, Avatar: m.Avatar, Classes: []string{}, Organizations: []string{og.Name}}
		switch {
		case m.Deleting:
			p.Why = "Being deleted"
		case m.Disabled:
			p.Why = "Disabled"
		}
		out = append(out, p)
	}
	return out, err
}

// CreateRole makes a Work Role in an Organization that whoever asks runs, at each level of the request or without one, and
// returns the first.
func (o *Orgs) CreateRole(ctx context.Context, who Asker, organization int64, req api.WorkRoleRequest) (id int64, err error) {
	name, description, err := named(req.Name, req.Description)
	if err != nil {
		return 0, err
	}
	category, err := categoryOf(req.Category, "")
	if err != nil {
		return 0, err
	}
	kind := cmp.Or(req.Kind, workRole)
	switch {
	case kind != workRole && kind != certification:
		return 0, &TextError{"the kind is role or certification"}
	case kind == certification && len(req.LevelIDs) > 0:
		return 0, &TextError{"a certification has no proficiency levels: whoever has it, has it"}
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		if !r.Runs(organization) {
			return ErrNotFound
		}
		orgs, err := q.ListOrganizations(ctx)
		if err != nil {
			return err
		}
		levels, err := o.levels(ctx, q)
		if err != nil {
			return err
		}
		at := []sql.NullInt64{{}}
		if len(req.LevelIDs) > 0 {
			at = nil
		}
		theirs := levels.in(up(orgs, organization))
		for _, l := range req.LevelIDs {
			if !slices.ContainsFunc(theirs, func(x api.RoleName) bool { return x.ID == l }) {
				return ErrChanged
			}
			at = append(at, sql.NullInt64{Int64: l, Valid: true})
		}
		for _, l := range at {
			made, err := q.CreateWorkRole(ctx, db.CreateWorkRoleParams{OrganizationID: organization, LevelID: l, Name: name, Key: strings.ToLower(name), Description: description, Category: category, Kind: kind})
			if err != nil {
				return taken(err)
			}
			id = cmp.Or(id, made)
		}
		return nil
	})
	return id, err
}

// categoryOf is the category a request names, or was when it names none.
func categoryOf(asked *string, was string) (string, error) {
	if asked == nil {
		return was, nil
	}
	return text("A category", strings.Join(strings.Fields(*asked), " "), maxName, false)
}

// ChangeRole edits a Work Role, archives it or brings it back, and says whether that changed. A new name, description or
// category is that of its other levels too. Everybody's place in it and its history stay.
func (o *Orgs) ChangeRole(ctx context.Context, who Asker, id int64, req api.WorkRoleRequest) (turned bool, err error) {
	name, description, err := named(req.Name, req.Description)
	if err != nil {
		return false, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, id)
		if err != nil {
			return err
		}
		if !r.Runs(w.OrganizationID) {
			return ErrOwnersOnly
		}
		category, err := categoryOf(req.Category, w.Category)
		if err != nil {
			return err
		}
		since := w.ArchivedAt
		if turned = since.Valid != req.Archived; turned {
			since = db.Time{Time: clock.Now(), Valid: req.Archived}
		}
		n, err := q.ChangeWorkRole(ctx, db.ChangeWorkRoleParams{ID: id, Base: req.Revision, Name: name, Key: strings.ToLower(name), Description: description, Category: category, ArchivedAt: since})
		if err == nil && n == 0 {
			err = ErrChanged
		}
		if err == nil && (name != w.Name || description != w.Description || category != w.Category) {
			err = q.RenameWorkRoles(ctx, db.RenameWorkRolesParams{ID: id, OrganizationID: w.OrganizationID, Was: w.Key, Name: name, Key: strings.ToLower(name), Description: description, Category: category})
		}
		return taken(err)
	})
	return turned, err
}

// SetTrainer ticks a member as a trainer of a Work Role, or unticks them. Whoever runs the Organization or trains the role
// ticks, a trainer never themself, and only whoever runs the Organization unticks. It says whether anything changed, and for whom.
func (o *Orgs) SetTrainer(ctx context.Context, who Asker, role int64, req api.TrainerRequest) (p db.Person, changed bool, err error) {
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, role)
		switch {
		case err != nil:
			return err
		case !req.Trains && !r.Runs(w.OrganizationID):
			return ErrOwnersOnly
		case req.Trains && req.PersonID == r.ID && !r.Runs(w.OrganizationID):
			return ErrYourself
		case req.Trains && w.ArchivedAt.Valid:
			return ErrNotFound
		}
		if p, err = q.GetPerson(ctx, req.PersonID); err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		if !req.Trains {
			n, err := q.RemoveTrainer(ctx, db.RemoveTrainerParams{WorkRoleID: role, PersonID: p.ID})
			changed = n > 0
			return err
		}
		if err := o.belongs(ctx, q, w.OrganizationID, p.ID); err != nil {
			return err
		}
		if err := may(p); err != nil {
			return err
		}
		n, err := q.AddTrainer(ctx, db.AddTrainerParams{WorkRoleID: role, PersonID: p.ID})
		changed = n > 0
		return err
	})
	return p, changed, err
}

func (o *Orgs) member(ctx context.Context, q *db.Queries, organization, person int64) error {
	_, err := q.GetOrganizationPerson(ctx, db.GetOrganizationPersonParams{OrganizationID: organization, PersonID: person})
	return db.NoRow(err, ErrNoMember)
}

// belongs asks whether a person is in the Organization that a team is in, in whichever team: its qualifications are open to
// everybody in it.
func (o *Orgs) belongs(ctx context.Context, q *db.Queries, team, person int64) error {
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return err
	}
	path := up(orgs, team)
	if len(path) == 0 {
		return ErrNoMember
	}
	return o.member(ctx, q, path[len(path)-1].ID, person)
}

// Decide approves or declines what a person asked for, or ends their Work Role, and decides about their Skillbook
// (decideBook). Whoever runs the Organization answers what they asked for themself, and nobody says of themself how they did.
func (o *Orgs) Decide(ctx context.Context, who Asker, role, person int64, decision string, req api.RoleDecision) (p db.Person, err error) {
	reason, err := text("A reason", req.Reason, maxReason, false)
	if err != nil {
		return p, err
	}
	from, to, kind := requested, active, "approved"
	switch decision {
	case "approve", "qualify", "open-skillbook", "decline-skillbook", "certify", "return":
	case "decline":
		to, kind = declined, "declined"
	case "end":
		from, to, kind = active, ended, "ended"
	default:
		return p, ErrNotFound
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, role)
		switch {
		case err != nil:
			return err
		case decision == "end" && !r.Runs(w.OrganizationID):
			return ErrOwnersOnly
		case person == r.ID && !(r.Runs(w.OrganizationID) && slices.Contains(ownAnswers, decision)):
			return ErrYourself
		case reason == "" && (decision == "decline" || decision == "end"):
			return ErrReason
		}
		if p, err = q.GetPerson(ctx, person); err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		at, err := q.GetRolePerson(ctx, db.GetRolePersonParams{WorkRoleID: role, PersonID: person})
		if err != nil {
			return db.NoRow(err, ErrChanged)
		}
		if decision != "approve" && decision != "decline" && decision != "end" {
			return o.decideBook(ctx, q, r, w, at, decision, req, reason)
		}
		if at.State != from || at.Revision != req.Revision {
			return ErrChanged
		}
		if decision == "approve" {
			if err := o.belongs(ctx, q, w.OrganizationID, person); err != nil {
				return err
			}
		}
		return o.move(ctx, q, at, to, kind, r.ID, reason)
	})
	return p, err
}

// ownAnswers are the decisions that let somebody begin or stop, which whoever runs the Organization also takes for themself.
// Qualified by hand, sent back and certified say how somebody did: another person says that.
var ownAnswers = []string{"approve", "decline", "end", "open-skillbook", "decline-skillbook"}

// move gives a person another place in a Work Role and keeps who decided it, when and why. In a Tx.
func (o *Orgs) move(ctx context.Context, q *db.Queries, at db.WorkRolePerson, to, kind string, by int64, reason string) error {
	if at.ID == 0 {
		id, err := q.AddRolePerson(ctx, db.AddRolePersonParams{WorkRoleID: at.WorkRoleID, PersonID: at.PersonID, State: to})
		if err != nil {
			return err
		}
		at.ID = id
	} else if n, err := q.SetRolePersonState(ctx, db.SetRolePersonStateParams{ID: at.ID, State: to, Base: at.Revision}); err != nil {
		return err
	} else if n == 0 {
		return ErrChanged
	}
	if err := q.AddRoleEvent(ctx, db.AddRoleEventParams{RolePersonID: at.ID, Kind: kind, ByID: sql.NullInt64{Int64: by, Valid: true}, At: db.At(clock.Now()), Reason: reason}); err != nil || to != active {
		return err
	}
	return catalog.RecordQualified(ctx, q, at.PersonID, at.WorkRoleID) // with what they did before
}

// stands is a person's place in a Work Role, with an ID of 0 when they never had to do with it.
func stands(ctx context.Context, q *db.Queries, role, person int64) (db.WorkRolePerson, error) {
	at, err := q.GetRolePerson(ctx, db.GetRolePersonParams{WorkRoleID: role, PersonID: person})
	if errors.Is(err, sql.ErrNoRows) {
		return db.WorkRolePerson{WorkRoleID: role, PersonID: person}, nil
	}
	return at, err
}

// Learn is the Work Roles of a person and those of their Organizations, in whichever team, which they can ask for.
func (o *Orgs) Learn(ctx context.Context, person db.Person) (api.LearnRoles, error) {
	out := api.LearnRoles{Organizations: []string{}, Roles: []api.LearnRole{}}
	q := db.Or(ctx, o.pool)
	belongs, err := q.OrganizationsOf(ctx, person.ID)
	if err != nil {
		return out, err
	}
	theirs := map[int64]bool{} // the teams they are in
	for _, x := range belongs {
		theirs[x.ID] = true
		out.Organizations = append(out.Organizations, x.Name)
	}
	held, err := q.RolesOf(ctx, person.ID)
	if err != nil || len(belongs)+len(held) == 0 {
		return out, err
	}
	ways, err := o.cat.Ways(ctx, catalog.ViewerOf(person), person.ID)
	if err != nil {
		return out, err
	}
	signed, err := books(ctx, q, 0, person.ID)
	if err != nil {
		return out, err
	}
	last, err := o.lastEvents(ctx, q, 0, person.ID)
	if err != nil {
		return out, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return out, err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return out, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return out, err
	}
	all, err := q.BookVersions(ctx, 0)
	if err != nil {
		return out, err
	}
	in := map[int64]bool{} // all of the Organizations they are in
	for _, og := range orgs {
		path := up(orgs, og.ID)
		in[og.ID] = theirs[path[len(path)-1].ID] && !og.RetiredAt.Valid
	}
	orgs, names := nested(orgs)
	for _, og := range orgs {
		for _, w := range roles {
			if w.OrganizationID != og.ID {
				continue
			}
			x := api.LearnRole{ID: w.ID, Name: w.Name, Level: levels.of(w), Kind: w.Kind, Description: w.Description, Category: w.Category, Team: og.Name, Yours: theirs[og.ID], Organization: strings.Join(append(names[og.ID], og.Name), ", "), Archived: w.ArchivedAt.Valid || og.RetiredAt.Valid}
			if i := slices.IndexFunc(held, func(h db.WorkRolePerson) bool { return h.WorkRoleID == w.ID }); i >= 0 {
				x.State, x.Revision = held[i].State, held[i].Revision
				if e, ok := last[at{w.ID, person.ID}]; ok {
					x.Last = &e
				}
				if x.State == active {
					s := standing(w, held[i], ways, signed[held[i].ID])
					x.Standing = &s
					x.AskBook, x.Submit = next(held[i], !x.Archived, s)
					x.Returned = held[i].Skillbook == opened && x.Last != nil && x.Last.Kind == "returned"
				}
			}
			x.Open = in[og.ID] && !x.Archived && x.State != active && x.State != requested
			if x.Open {
				_, x.Steps = ways.Done(w, person.ID)
				x.Book = slices.ContainsFunc(all, func(v db.BookVersionsRow) bool { return v.WorkRoleID == w.ID && v.State == "published" })
			}
			if x.State != "" || x.Open {
				out.Roles = append(out.Roles, x)
			}
		}
	}
	return out, nil
}

// Ask has a person ask for a Work Role, or with step withdraw takes that back, and go on with its Skillbook (askBook). To ask
// twice is to ask once.
func (o *Orgs) Ask(ctx context.Context, who Asker, role int64, step string, req api.RoleDecision) (changed bool, err error) {
	reason, err := text("A reason", req.Reason, maxReason, false)
	if err != nil {
		return false, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, err := q.GetWorkRole(ctx, role)
		if err != nil {
			return db.NoRow(err, ErrNotOpen)
		}
		at, err := stands(ctx, q, role, r.ID)
		if err != nil {
			return err
		}
		if step == "withdraw" {
			if at.State != requested || at.Revision != req.Revision {
				return ErrChanged
			}
			changed = true
			return o.move(ctx, q, at, withdrawn, "withdrawn", r.ID, reason)
		}
		og, err := q.GetOrganization(ctx, w.OrganizationID)
		if err != nil {
			return err
		}
		if w.ArchivedAt.Valid || og.RetiredAt.Valid {
			return ErrNotOpen
		}
		switch step {
		case "ask":
		case "ask-skillbook", "withdraw-skillbook", "submit":
			changed = true
			return o.askBook(ctx, q, w, at, step, req, reason)
		default:
			return ErrNotOpen
		}
		if err := o.belongs(ctx, q, w.OrganizationID, r.ID); err != nil {
			return db.NoRow(err, ErrNotOpen)
		}
		switch {
		case at.State == requested:
			return nil
		case at.State == active || at.Revision != req.Revision:
			return ErrChanged
		}
		changed = true
		return o.move(ctx, q, at, requested, "requested", r.ID, reason)
	})
	if errors.Is(err, ErrNoMember) {
		err = ErrNotOpen
	}
	return changed, err
}

// Several changes several people of an Organization at once, or with Check says what that would do (catalog.Each).
func (o *Orgs) Several(ctx context.Context, who Asker, organization int64, req api.ChangeRequest) ([]api.Change, error) {
	reason, err := text("A reason", req.Reason, maxReason, false)
	if err != nil {
		return nil, err
	}
	run := func(one func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error)) ([]api.Change, error) {
		return o.cat.Each(ctx, o.Acting(who), req, func(ctx context.Context, q *db.Queries, _ catalog.Actor, p db.Person) (api.Change, func() error, error) {
			r, err := o.now(ctx, who)
			if err == nil && !r.Runs(organization) {
				err = ErrNotFound
			}
			if err == nil {
				err = o.knows(ctx, q, r, p)
			}
			if err != nil {
				return api.Change{}, nil, err
			}
			line, apply, err := one(ctx, q, r, p)
			for _, x := range []error{ErrYourself, ErrLastOwner, ErrNoMember, ErrNotYet} { // about this one person: the others go on
				if errors.Is(err, x) {
					err = catalog.Refuse("%s", x)
				}
			}
			return line, apply, err
		})
	}
	switch req.Do {
	case "learn", "unlearn":
		out, err := o.cat.Learners(ctx, o.Acting(who), req.TargetID, req.Do == "learn", req, func(ctx context.Context, q *db.Queries, p db.Person) error {
			co, err := q.GetClass(ctx, req.TargetID)
			if err != nil {
				return db.NoRow(err, ErrNotFound)
			}
			if in, err := o.inside(ctx, q, organization); err != nil || !in[co.OrganizationID.Int64] {
				return cmp.Or(err, ErrNotFound)
			}
			if r, err := o.now(ctx, who); err != nil {
				return err
			} else if err := o.knows(ctx, q, r, p); err != nil {
				return err
			}
			if req.Do == "unlearn" { // who learns in a Class of theirs need not belong
				return nil
			}
			if err := o.member(ctx, q, organization, p.ID); errors.Is(err, ErrNoMember) {
				return catalog.Refuse("%s", err)
			} else {
				return err
			}
		})
		if errors.Is(err, catalog.ErrNotYours) { // nor is it said that there is such a Class
			err = ErrNotFound
		}
		return out, err
	case "assign":
		return run(func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error) {
			return o.assign(ctx, q, r, organization, req.TargetID, p, reason)
		})
	case "add":
		return run(func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error) {
			return o.add(ctx, q, r, organization, p)
		})
	case "join":
		return run(func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error) {
			return o.join(ctx, q, organization, req.TargetID, p)
		})
	case "move":
		return run(func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error) {
			return o.transfer(ctx, q, r, organization, req.TargetID, p)
		})
	case "own", "disown", "remove":
		return run(func(ctx context.Context, q *db.Queries, r Reach, p db.Person) (api.Change, func() error, error) {
			return o.place(ctx, q, r, organization, p, req.Do)
		})
	}
	return nil, ErrNotFound
}

// assign plans to give p a Work Role without a request. Whoever runs its Organization does so, for themself too.
func (o *Orgs) assign(ctx context.Context, q *db.Queries, r Reach, organization, role int64, p db.Person, reason string) (api.Change, func() error, error) {
	w, og, err := o.role(ctx, q, r, role)
	if err != nil {
		return api.Change{}, nil, err
	}
	in, err := o.inside(ctx, q, organization)
	if err != nil {
		return api.Change{}, nil, err
	}
	if !in[w.OrganizationID] || w.ArchivedAt.Valid {
		return api.Change{}, nil, ErrNotFound
	}
	at, err := stands(ctx, q, role, p.ID)
	if err != nil {
		return api.Change{}, nil, err
	}
	words := map[string]string{"": "Not in this role", requested: "Asks for it", active: "In the role", declined: "Declined", withdrawn: "Took back a request", ended: "Ended"}
	line := api.Change{Now: words[at.State], Then: words[at.State], Seen: fmt.Sprintf("role:%d:%s:%d", role, at.State, at.Revision)}
	if at.State == active {
		line.Why = "Has it already."
		return line, nil, nil
	}
	if err := o.belongs(ctx, q, w.OrganizationID, p.ID); errors.Is(err, ErrNoMember) {
		return line, nil, catalog.Refuse("They are not in the Organization of %s. Add them to it first.", og.Name)
	} else if err != nil {
		return line, nil, err
	}
	if p.Deleting || p.Disabled {
		return line, nil, ErrNotYet
	}
	line.Then = words[active]
	return line, func() error { return o.move(ctx, q, at, active, "assigned", r.ID, reason) }, nil
}

// inside is an Organization or team with every team in it.
func (o *Orgs) inside(ctx context.Context, q *db.Queries, organization int64) (map[int64]bool, error) {
	orgs, err := q.ListOrganizations(ctx)
	return within(orgs, organization), err
}

// join plans to put p, who belongs to the Organization, in one of its teams, and so in those the team is in.
func (o *Orgs) join(ctx context.Context, q *db.Queries, organization, team int64, p db.Person) (api.Change, func() error, error) {
	in, err := o.inside(ctx, q, organization)
	if err != nil {
		return api.Change{}, nil, err
	}
	t, err := q.GetOrganization(ctx, team)
	if err != nil || !in[team] || team == organization || t.RetiredAt.Valid {
		return api.Change{}, nil, db.NoRow(cmp.Or(err, ErrNotFound), ErrNotFound)
	}
	if err := o.member(ctx, q, organization, p.ID); err != nil {
		return api.Change{Now: "Does not belong here", Then: "Does not belong here"}, nil, err
	}
	err = o.member(ctx, q, team, p.ID)
	if err != nil && !errors.Is(err, ErrNoMember) {
		return api.Change{}, nil, err
	}
	word := map[bool]string{true: "In " + t.Name, false: "Not in " + t.Name}
	line := api.Change{Now: word[err == nil], Then: word[true], Seen: fmt.Sprintf("team:%d:%v", team, err == nil)}
	switch {
	case err == nil:
		line.Why = "Already in it."
		return line, nil, nil
	case p.Deleting:
		line.Then = line.Now
		return line, nil, catalog.Refuse("They are being deleted.")
	}
	return line, func() error { return catalog.Enter(ctx, q, team, p.ID) }, nil
}

// transfer plans to put p in another team of the Organization and take them out of where they are: organization, and what
// that is in up to where both teams meet. What they have there and above stays.
func (o *Orgs) transfer(ctx context.Context, q *db.Queries, r Reach, organization, team int64, p db.Person) (api.Change, func() error, error) {
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return api.Change{}, nil, err
	}
	to, from := up(orgs, team), db.Organization{}
	if !r.Runs(team) {
		return api.Change{}, nil, ErrNotFound
	}
	path := up(orgs, organization)
	for i, x := range path {
		if slices.ContainsFunc(to, func(y db.Organization) bool { return y.ID == x.ID }) {
			break
		}
		from = x
		if i == len(path)-1 { // to another Organization, where people are invited
			return api.Change{}, nil, ErrNotFound
		}
	}
	if from.ID == 0 { // a team in this one, which nobody leaves for it
		return o.join(ctx, q, organization, team, p)
	}
	if !r.Runs(from.ID) {
		return api.Change{}, nil, ErrNotFound
	}
	line := api.Change{Now: "Not in " + path[0].Name, Then: "Not in " + path[0].Name}
	if err := o.member(ctx, q, organization, p.ID); err != nil {
		return line, nil, err
	}
	line.Now, line.Then = "In "+path[0].Name, "In "+path[0].Name
	if p.Deleting {
		return line, nil, catalog.Refuse("They are being deleted.")
	}
	leaves, leave, err := o.place(ctx, q, r, from.ID, p, "remove")
	if err != nil {
		return line, nil, err
	}
	line.Then, line.Why, line.Seen = "In "+to[0].Name+", not in "+from.Name, leaves.Why, fmt.Sprintf("move:%d:%d:%s", organization, team, leaves.Seen)
	return line, func() error {
		if err := leave(); err != nil {
			return err
		}
		return catalog.Enter(ctx, q, team, p.ID)
	}, nil
}

// place plans to make p an Owner or no more, or to take them out of the Organization or team and every team
// in it. Whoever leaves a team leaves that alone. Whoever leaves the Organization trains none of its Work Roles, and the ones
// they have or ask for end; their Classes, seats, grades and what they have elsewhere stay.
func (o *Orgs) place(ctx context.Context, q *db.Queries, r Reach, organization int64, p db.Person, do string) (api.Change, func() error, error) {
	m, err := q.GetOrganizationPerson(ctx, db.GetOrganizationPersonParams{OrganizationID: organization, PersonID: p.ID})
	if err != nil {
		return api.Change{Now: "Does not belong here", Then: "Does not belong here"}, nil, db.NoRow(err, ErrNoMember)
	}
	word := map[bool]string{true: "Owner", false: "Member"}
	line := api.Change{Now: word[m.Owner], Then: word[do == "own"], Seen: fmt.Sprintf("member:%v", m.Owner)}
	if do != "remove" {
		if m.Owner == (do == "own") {
			line.Then, line.Why = line.Now, "Nothing changes."
			return line, nil, nil
		}
		if do == "own" {
			err = may(p)
		} else {
			err = o.notLast(ctx, q, r, organization, p)
		}
		if err != nil {
			line.Then = line.Now
			return line, nil, err
		}
		return line, func() error { return o.own(ctx, q, r, organization, p, do == "own") }, nil
	}
	og, err := q.GetOrganization(ctx, organization)
	if err != nil {
		return line, nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return line, nil, err
	}
	in := within(orgs, organization)
	line.Then = "Leaves " + og.Name
	if m.Owner {
		if err := o.notLast(ctx, q, r, organization, p); err != nil {
			line.Then = line.Now
			return line, nil, err
		}
	}
	held, roles, err := o.held(ctx, q, in)
	if err != nil {
		return line, nil, err
	}
	if og.ParentID.Valid { // the qualifications of a team are open to everybody in the Organization
		held = nil
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return line, nil, err
	}
	var ends []db.WorkRole
	for _, w := range roles {
		if slices.ContainsFunc(held, func(h db.ListRolePeopleRow) bool {
			return h.ID == p.ID && h.WorkRoleID == w.ID && (h.State == active || h.State == requested)
		}) {
			ends = append(ends, w)
			line.Seen += fmt.Sprintf(":%d", w.ID)
		}
	}
	if len(ends) > 0 {
		names := make([]string, len(ends))
		for i, w := range ends {
			names[i] = levels.title(w)
		}
		line.Why = "Also ends " + strings.Join(names, ", ") + ". The record stays."
	}
	return line, func() error {
		for _, w := range ends {
			at, err := stands(ctx, q, w.ID, p.ID)
			if err != nil {
				return err
			}
			if err := o.move(ctx, q, at, ended, "ended", r.ID, "Left "+og.Name); err != nil {
				return err
			}
		}
		for id := range in {
			if !og.ParentID.Valid {
				if _, err := q.RemoveOrganizationTrainer(ctx, db.RemoveOrganizationTrainerParams{PersonID: p.ID, OrganizationID: id}); err != nil {
					return err
				}
			}
			if _, err := q.RemoveOrganizationPerson(ctx, db.RemoveOrganizationPersonParams{OrganizationID: id, PersonID: p.ID}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}
