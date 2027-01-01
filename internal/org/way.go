package org

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
)

// The states of somebody's Skillbook. Certified is for good.
const (
	closed    = "closed"
	opened    = "open"
	submitted = "submitted"
	certified = "certified"
)

var (
	ErrTrainersOnly = errors.New("only a trainer of it signs: an Owner can mark somebody as a trainer")
	ErrCertify      = errors.New("only an Owner of the Organization certifies: an Admin who has to is named an Owner first")
	ErrNotSigning   = errors.New("their Skillbook is not open for signatures")
	ErrUnsigned     = errors.New("not every line item is signed: what is missing shows on the page")
	ErrNoBook       = errors.New("it has no Skillbook in use")
)

// standing is where somebody is on the way through a Work Role, from their place in it. book is how much is signed.
func standing(role db.WorkRole, at db.WorkRolePerson, ways *catalog.Ways, book db.BookStandingsRow) api.Standing {
	s := api.Standing{Skillbook: at.Skillbook, QualifiedAt: timeOf(at.QualifiedAt), CertifiedAt: timeOf(at.CertifiedAt), Signed: int(book.Signed), Items: int(book.Items), Version: int(book.Number)}
	s.Done, s.Steps = ways.Done(role, at.PersonID)
	switch {
	case at.Skillbook == certified, at.Skillbook == submitted:
		s.Stage = at.Skillbook
	case at.Skillbook == opened:
		s.Stage = "signing"
	case at.QualifiedAt.Valid:
		s.Stage = "qualified"
	case ways.Asks(role):
		s.Stage = "training"
	default:
		s.Stage = "role"
	}
	return s
}

// books are the line items each person in a Work Role has signed, by their place in it.
func books(ctx context.Context, q *db.Queries, role, person int64) (map[int64]db.BookStandingsRow, error) {
	rows, err := q.BookStandings(ctx, db.BookStandingsParams{WorkRoleID: role, PersonID: person})
	out := map[int64]db.BookStandingsRow{}
	for _, x := range rows {
		out[x.ID] = x
	}
	return out, err
}

// version is the one that counts for somebody: the one they submitted, else the one in use. Nil without a Skillbook.
func version(all []db.BookVersionsRow, at db.WorkRolePerson) *db.BookVersionsRow {
	i := slices.IndexFunc(all, func(v db.BookVersionsRow) bool {
		if at.VersionID.Valid {
			return v.ID == at.VersionID.Int64
		}
		return v.State == "published"
	})
	if i < 0 {
		return nil
	}
	return &all[i]
}

// unsigned are the line items of a version that lack a signature for what they ask.
func unsigned(lines []db.BookLinesRow, signed []db.BookSignaturesRow) (out []db.BookLinesRow) {
	for _, l := range lines {
		if !l.Removed && signature(signed, l) < 0 {
			out = append(out, l)
		}
	}
	return out
}

// signature is where in signed the one is that counts for l, or -1.
func signature(signed []db.BookSignaturesRow, l db.BookLinesRow) int {
	return slices.IndexFunc(signed, func(s db.BookSignaturesRow) bool {
		return s.ItemID == l.ItemID && s.Meaning == l.Meaning && !s.WithdrawnAt.Valid
	})
}

// Way is one person's way through a Work Role, for whoever decides in it.
func (o *Orgs) Way(ctx context.Context, r Reach, role, person int64) (api.RoleWay, error) {
	q := db.Or(ctx, o.pool)
	w, og, err := o.role(ctx, q, r, role)
	if err != nil {
		return api.RoleWay{}, err
	}
	at, err := q.GetRolePerson(ctx, db.GetRolePersonParams{WorkRoleID: role, PersonID: person})
	if err != nil {
		return api.RoleWay{}, db.NoRow(err, ErrNotFound)
	}
	p, err := q.GetPerson(ctx, person)
	if err != nil {
		return api.RoleWay{}, db.NoRow(err, ErrNotFound)
	}
	out, err := o.way(ctx, q, catalog.ViewerOf(r.Person), w, og, p, at)
	if err != nil {
		return out, err
	}
	out.Answers = true
	if live := at.State == active && !w.ArchivedAt.Valid && person != r.ID; live {
		if at.Skillbook == opened || at.Skillbook == submitted {
			if out.Signs, err = o.signs(ctx, q, r, w); err != nil {
				return out, err
			}
		}
		if at.Skillbook == submitted {
			out.Certifies, err = o.certifies(ctx, q, r, w)
		}
	}
	return out, err
}

// LearnWay is the way of whoever asks through a Work Role they have to do with or can ask for.
func (o *Orgs) LearnWay(ctx context.Context, p db.Person, role int64) (api.RoleWay, error) {
	q := db.Or(ctx, o.pool)
	w, err := q.GetWorkRole(ctx, role)
	if err != nil {
		return api.RoleWay{}, db.NoRow(err, ErrNotFound)
	}
	og, err := q.GetOrganization(ctx, w.OrganizationID)
	if err != nil {
		return api.RoleWay{}, err
	}
	at, err := stands(ctx, q, role, p.ID)
	if err != nil {
		return api.RoleWay{}, err
	}
	member := o.member(ctx, q, w.OrganizationID, p.ID)
	if member != nil && !errors.Is(member, ErrNoMember) {
		return api.RoleWay{}, member
	}
	inUse := !w.ArchivedAt.Valid && !og.RetiredAt.Valid
	if at.ID == 0 && (member != nil || !inUse) {
		return api.RoleWay{}, ErrNotFound
	}
	out, err := o.way(ctx, q, catalog.ViewerOf(p), w, og, p, at)
	if err != nil {
		return out, err
	}
	out.Open = member == nil && inUse && at.State != active && at.State != requested
	out.AskBook, out.Submit = next(at, inUse, out.Standing)
	return out, nil
}

// next says whether somebody can ask for the Skillbook of a Work Role they are in, or submit it.
func next(at db.WorkRolePerson, inUse bool, s api.Standing) (ask, submit bool) {
	in := at.State == active && inUse && s.Version > 0
	return in && at.Skillbook == closed, in && at.Skillbook == opened && s.Signed == s.Items
}

func (o *Orgs) way(ctx context.Context, q *db.Queries, reader catalog.Viewer, w db.WorkRole, og db.Organization, p db.Person, at db.WorkRolePerson) (api.RoleWay, error) {
	out := api.RoleWay{ID: w.ID, OrganizationID: og.ID, Organization: og.Name, Name: w.Name, Kind: w.Kind, Description: w.Description, Archived: w.ArchivedAt.Valid || og.RetiredAt.Valid,
		Person: face(p.ID, p.Email, p.Name, p.Avatar), State: at.State, Revision: at.Revision, Items: []api.BookItem{}, Trainers: []api.OrgFace{}, History: []api.RoleEvent{}}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return out, err
	}
	out.Level = levels.of(w)
	ways, err := o.cat.Ways(ctx, reader, p.ID)
	if err != nil {
		return out, err
	}
	out.Pipeline = ways.Of(w, p.ID)
	done, err := books(ctx, q, w.ID, p.ID)
	if err != nil {
		return out, err
	}
	at.PersonID = p.ID
	out.Standing = standing(w, at, ways, done[at.ID])
	if out.BuildsOn, err = o.buildsOn(ctx, q, levels, w, p.ID); err != nil {
		return out, err
	}
	trainers, err := q.ListTrainers(ctx, og.ID)
	if err != nil {
		return out, err
	}
	for _, t := range trainers {
		if t.WorkRoleID == w.ID && t.ID != p.ID && !t.Disabled && !t.Deleting {
			out.Trainers = append(out.Trainers, face(t.ID, t.Email, t.Name, t.Avatar))
		}
	}
	if at.ID != 0 {
		rows, err := q.ListRoleEvents(ctx, db.ListRoleEventsParams{OrganizationID: og.ID, PersonID: p.ID, Max: 10_000})
		if err != nil {
			return out, err
		}
		for _, e := range rows {
			if e.WorkRoleID == w.ID {
				out.History = append(out.History, api.RoleEvent{Kind: e.Kind, At: e.At.Time, Reason: e.Reason, ByEmail: e.ByEmail, ByName: e.ByName})
			}
		}
		if at.Skillbook == opened {
			out.Returned = sentBack(out.History)
		}
	}
	all, err := q.BookVersions(ctx, w.ID)
	if err != nil {
		return out, err
	}
	v := version(all, at)
	if v == nil {
		return out, nil
	}
	lines, err := q.BookLines(ctx, v.ID)
	if err != nil {
		return out, err
	}
	signed, err := q.BookSignatures(ctx, at.ID)
	if err != nil {
		return out, err
	}
	out.VersionID, out.Intro, out.Standing.Version = v.ID, v.Intro, int(v.Number)
	for _, l := range lines {
		if l.Removed {
			continue
		}
		x := api.BookItem{ID: l.ItemID, Section: l.Section, Text: l.Text, Meaning: int(l.Meaning), ScenarioID: l.ScenarioID.Int64}
		if l.ScenarioID.Valid {
			x.Scenario, x.Runs = ways.Scenario(l.ScenarioID.Int64), ways.Runs(p.ID, l.ScenarioID.Int64)
		}
		counts := signature(signed, l)
		for i, s := range signed {
			if s.ItemID != l.ItemID {
				continue
			}
			if i == counts {
				given := signedBy(s)
				x.Signature = &given
			} else {
				x.Before = append(x.Before, signedBy(s))
			}
		}
		out.Items = append(out.Items, x)
	}
	out.Standing.Items = len(out.Items)
	return out, nil
}

// sentBack is the last time a Skillbook came back from an Owner, while nothing was decided since. history is the last first.
func sentBack(history []api.RoleEvent) *api.RoleEvent {
	if len(history) > 0 && history[0].Kind == "returned" {
		return &history[0]
	}
	return nil
}

func signedBy(s db.BookSignaturesRow) api.Signature {
	out := api.Signature{ID: s.ID, At: s.SignedAt.Time, ByEmail: s.ByEmail, ByName: s.ByName, ByAvatar: s.ByAvatar, Note: s.Note, SimulationID: s.SimulationID.Int64, Simulation: s.Simulation}
	if s.WithdrawnAt.Valid {
		out.WithdrawnAt, out.WithdrawnEmail, out.WithdrawnName, out.Reason = &s.WithdrawnAt.Time, s.WithdrawnEmail, s.WithdrawnName, s.WithdrawnReason
	}
	return out
}

// buildsOn is the Work Role a certification usually stands on, and whether somebody has it at that level or above. It is told
// to whoever certifies and refuses nothing.
func (o *Orgs) buildsOn(ctx context.Context, q *db.Queries, levels levels, w db.WorkRole, person int64) (*api.BuildsOn, error) {
	if !w.BuildsOn.Valid {
		return nil, nil
	}
	on, err := q.GetWorkRole(ctx, w.BuildsOn.Int64)
	if err != nil {
		return nil, err
	}
	out := &api.BuildsOn{RoleName: api.RoleName{ID: on.ID, Name: levels.title(on)}}
	held, err := q.RolesOf(ctx, person)
	if err != nil {
		return nil, err
	}
	for _, h := range held {
		if h.State != active {
			continue
		}
		x, err := q.GetWorkRole(ctx, h.WorkRoleID)
		if err != nil {
			return nil, err
		}
		out.Has = out.Has || x.OrganizationID == on.OrganizationID && x.Key == on.Key && levels.place(x) >= levels.place(on)
	}
	return out, nil
}

// signs reports whether r is ticked as a trainer of w and works as one now. To run the Organization, or to be an Admin, signs
// nothing.
func (o *Orgs) signs(ctx context.Context, q *db.Queries, r Reach, w db.WorkRole) (bool, error) {
	if _, ok := r.trains[w.ID]; !ok {
		return false, nil
	}
	return q.TrainsRole(ctx, db.TrainsRoleParams{WorkRoleID: w.ID, PersonID: r.ID})
}

// certifies reports whether r is an Owner of the Organization of w, or of what that is in, and works as one now. An Admin is
// not by being one.
func (o *Orgs) certifies(ctx context.Context, q *db.Queries, r Reach, w db.WorkRole) (bool, error) {
	if !r.Runs(w.OrganizationID) {
		return false, nil
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return false, err
	}
	own, err := q.OwnedOrganizations(ctx, r.ID)
	return slices.ContainsFunc(up(orgs, w.OrganizationID), func(x db.Organization) bool { return slices.Contains(own, x.ID) }), err
}

// turn is a change of somebody's Skillbook, kept with who made it, when and why. In a Tx.
func (o *Orgs) turn(ctx context.Context, q *db.Queries, at db.WorkRolePerson, was, to, kind string, by, base int64, reason string, on sql.NullInt64) error {
	now := db.At(clock.Now())
	args := db.SetSkillbookParams{ID: at.ID, Base: base, Was: was, Skillbook: to, VersionID: on}
	if to == certified {
		args.CertifiedAt = now
	}
	if n, err := q.SetSkillbook(ctx, args); err != nil {
		return err
	} else if n == 0 {
		return ErrChanged
	}
	return q.AddRoleEvent(ctx, db.AddRoleEventParams{RolePersonID: at.ID, Kind: kind, ByID: sql.NullInt64{Int64: by, Valid: true}, At: now, Reason: reason})
}

// decideBook answers for somebody's Skillbook: opens it or declines, records them as Qualified, certifies or sends it back.
// Nobody does so for themself, which Decide asked. In a Tx.
func (o *Orgs) decideBook(ctx context.Context, q *db.Queries, r Reach, w db.WorkRole, at db.WorkRolePerson, decision string, req api.RoleDecision, reason string) error {
	if at.State != active || at.Revision != req.Revision || w.ArchivedAt.Valid {
		return ErrChanged
	}
	if reason == "" && decision != "open-skillbook" && decision != "certify" {
		return ErrReason
	}
	none := sql.NullInt64{}
	switch decision {
	case "open-skillbook":
		if all, err := q.BookVersions(ctx, w.ID); err != nil {
			return err
		} else if version(all, at) == nil {
			return ErrNoBook
		}
		return o.turn(ctx, q, at, requested, opened, "book_opened", r.ID, req.Revision, reason, none)
	case "decline-skillbook":
		return o.turn(ctx, q, at, requested, closed, "book_declined", r.ID, req.Revision, reason, none)
	case "qualify":
		now := db.At(clock.Now())
		if n, err := q.Qualify(ctx, db.QualifyParams{ID: at.ID, At: now}); err != nil {
			return err
		} else if n == 0 {
			return ErrChanged
		}
		return q.AddRoleEvent(ctx, db.AddRoleEventParams{RolePersonID: at.ID, Kind: "qualified", ByID: sql.NullInt64{Int64: r.ID, Valid: true}, At: now, Reason: reason})
	}
	if may, err := o.certifies(ctx, q, r, w); err != nil {
		return err
	} else if !may {
		return ErrCertify
	}
	if at.Skillbook != submitted {
		return ErrChanged
	}
	if decision == "return" {
		return o.turn(ctx, q, at, submitted, opened, "returned", r.ID, req.Revision, reason, none)
	}
	lines, err := q.BookLines(ctx, at.VersionID.Int64)
	if err != nil {
		return err
	}
	signed, err := q.BookSignatures(ctx, at.ID)
	if err != nil {
		return err
	}
	if len(unsigned(lines, signed)) > 0 {
		return ErrUnsigned
	}
	return o.turn(ctx, q, at, submitted, certified, "certified", r.ID, req.Revision, reason, at.VersionID)
}

// askBook has somebody ask for the Skillbook of a Work Role they are in, take that back, or submit it once every line item is
// signed. In a Tx.
func (o *Orgs) askBook(ctx context.Context, q *db.Queries, w db.WorkRole, at db.WorkRolePerson, step string, req api.RoleDecision, reason string) error {
	if at.State != active || at.Revision != req.Revision {
		return ErrChanged
	}
	none := sql.NullInt64{}
	if step == "withdraw-skillbook" {
		return o.turn(ctx, q, at, requested, closed, "book_withdrawn", at.PersonID, req.Revision, reason, none)
	}
	all, err := q.BookVersions(ctx, w.ID)
	if err != nil {
		return err
	}
	v := version(all, at)
	if v == nil {
		return ErrNoBook
	}
	if step == "ask-skillbook" {
		return o.turn(ctx, q, at, closed, requested, "book_requested", at.PersonID, req.Revision, reason, none)
	}
	if v.ID != req.VersionID {
		return ErrChanged
	}
	lines, err := q.BookLines(ctx, v.ID)
	if err != nil {
		return err
	}
	signed, err := q.BookSignatures(ctx, at.ID)
	if err != nil {
		return err
	}
	if len(unsigned(lines, signed)) > 0 {
		return ErrUnsigned
	}
	return o.turn(ctx, q, at, opened, submitted, "submitted", at.PersonID, req.Revision, reason, sql.NullInt64{Int64: v.ID, Valid: true})
}

// Sign signs line items of somebody's Skillbook, by a trainer of the Work Role and never for themself, and says how many
// were not signed yet. It is for the version the page showed and for what each item asked there.
func (o *Orgs) Sign(ctx context.Context, who Asker, role, person int64, req api.SignRequest) (n int, p db.Person, err error) {
	note, err := text("A note", req.Note, maxReason, false)
	if err != nil {
		return 0, p, err
	}
	if len(req.Items) == 0 || len(req.Items) > maxItems {
		return 0, p, &TextError{"choose what they showed you"}
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		n = 0
		at, w, err := o.signing(ctx, q, r, role, person)
		if err != nil {
			return err
		}
		if p, err = q.GetPerson(ctx, person); err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		all, err := q.BookVersions(ctx, w.ID)
		if err != nil {
			return err
		}
		v := version(all, at)
		if v == nil || v.ID != req.VersionID {
			return ErrChanged
		}
		lines, err := q.BookLines(ctx, v.ID)
		if err != nil {
			return err
		}
		var run *api.PipelineRun
		var ways *catalog.Ways
		if req.SimulationID != 0 || slices.ContainsFunc(lines, func(l db.BookLinesRow) bool {
			return l.ScenarioID.Valid && slices.ContainsFunc(req.Items, func(x api.SignItem) bool { return x.ID == l.ItemID })
		}) {
			if ways, err = o.cat.Ways(ctx, catalog.ViewerOf(p), p.ID); err != nil {
				return err
			}
			if run = ways.Run(p.ID, req.SimulationID); run == nil || !run.Took || run.State != "live" && run.State != "ended" {
				return &TextError{"sign a Simulation on a run of it in which they had a Range"}
			}
		}
		now := db.At(clock.Now())
		for _, x := range req.Items {
			i := slices.IndexFunc(lines, func(l db.BookLinesRow) bool { return l.ItemID == x.ID && !l.Removed })
			if i < 0 || int(lines[i].Meaning) != x.Meaning {
				return ErrChanged
			}
			if s := lines[i].ScenarioID; s.Valid && !ways.Same(s.Int64, run.ScenarioID) {
				return &TextError{"that run is of another Scenario"}
			}
			added, err := q.SignItem(ctx, db.SignItemParams{RolePersonID: at.ID, ItemID: x.ID, Meaning: lines[i].Meaning, SignedBy: sql.NullInt64{Int64: r.ID, Valid: true}, SignedAt: now, Note: note,
				SimulationID: sql.NullInt64{Int64: req.SimulationID, Valid: req.SimulationID != 0}})
			if err != nil {
				return err
			}
			n += int(added)
		}
		if n > 0 && at.Skillbook == submitted { // what the Owner looks at is another one now
			return q.TouchRolePerson(ctx, at.ID)
		}
		return nil
	})
	return n, p, err
}

// Withdraw takes back a signature given by mistake, until the person is certified. The row stays, with who and why.
func (o *Orgs) Withdraw(ctx context.Context, who Asker, role, person, id int64, req api.WithdrawRequest) (p db.Person, err error) {
	reason, err := text("A reason", req.Reason, maxReason, false)
	if err == nil && reason == "" {
		err = ErrReason
	}
	if err != nil {
		return p, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		at, _, err := o.signing(ctx, q, r, role, person)
		if err != nil {
			return err
		}
		if p, err = q.GetPerson(ctx, person); err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		if n, err := q.WithdrawSignature(ctx, db.WithdrawSignatureParams{ID: id, RolePersonID: at.ID, At: db.At(clock.Now()), ByID: sql.NullInt64{Int64: r.ID, Valid: true}, Reason: reason}); err != nil {
			return err
		} else if n == 0 {
			return ErrChanged
		}
		if at.Skillbook == submitted {
			return q.TouchRolePerson(ctx, at.ID)
		}
		return nil
	})
	return p, err
}

// signing is somebody's place in a Work Role, for a trainer of it who may sign or withdraw there now. In a Tx.
func (o *Orgs) signing(ctx context.Context, q *db.Queries, r Reach, role, person int64) (at db.WorkRolePerson, w db.WorkRole, err error) {
	if w, _, err = o.role(ctx, q, r, role); err != nil {
		return at, w, err
	}
	if person == r.ID {
		return at, w, ErrYourself
	}
	if may, err := o.signs(ctx, q, r, w); err != nil {
		return at, w, err
	} else if !may {
		return at, w, ErrTrainersOnly
	}
	if at, err = q.GetRolePerson(ctx, db.GetRolePersonParams{WorkRoleID: role, PersonID: person}); err != nil {
		return at, w, db.NoRow(err, ErrNotSigning)
	}
	if at.State != active || at.Skillbook != opened && at.Skillbook != submitted {
		return at, w, ErrNotSigning
	}
	return at, w, nil
}

// RunItems are the line items a Simulation stands for in the Skillbooks of whoever had a Range in it, in the Work Roles r
// trains.
func (o *Orgs) RunItems(ctx context.Context, r Reach, simulation int64) ([]api.RunItem, error) {
	out := []api.RunItem{}
	if len(r.trains) == 0 {
		return out, nil
	}
	q := db.Or(ctx, o.pool)
	ways, err := o.cat.Ways(ctx, catalog.ViewerOf(r.Person), 0)
	if err != nil {
		return nil, err
	}
	people, err := q.ListRolePeople(ctx, 0)
	if err != nil {
		return nil, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		run := ways.Run(p.ID, simulation)
		if run == nil || !run.Took || p.ID == r.ID || p.State != active || p.Skillbook != opened && p.Skillbook != submitted {
			continue
		}
		w, err := q.GetWorkRole(ctx, p.WorkRoleID)
		if err != nil {
			return nil, err
		}
		if may, err := o.signs(ctx, q, r, w); err != nil {
			return nil, err
		} else if !may {
			continue
		}
		all, err := q.BookVersions(ctx, w.ID)
		if err != nil {
			return nil, err
		}
		at, err := q.GetRolePerson(ctx, db.GetRolePersonParams{WorkRoleID: w.ID, PersonID: p.ID})
		if err != nil {
			return nil, err
		}
		v := version(all, at)
		if v == nil {
			continue
		}
		lines, err := q.BookLines(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		signed, err := q.BookSignatures(ctx, at.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			if !l.Removed && l.ScenarioID.Valid && ways.Same(l.ScenarioID.Int64, run.ScenarioID) {
				out = append(out, api.RunItem{Person: face(p.ID, p.Email, p.Name, p.Avatar), RoleID: w.ID, Role: levels.title(w), VersionID: v.ID, SignItem: api.SignItem{ID: l.ItemID, Meaning: int(l.Meaning)},
					Section: l.Section, Text: cmp.Or(l.Text, ways.Scenario(l.ScenarioID.Int64)), Signed: signature(signed, l) >= 0})
			}
		}
	}
	return out, nil
}

// Pipeline gives a Work Role what it asks before Qualified, by whoever runs its Organization.
func (o *Orgs) Pipeline(ctx context.Context, who Asker, role int64, req api.PipelineRequest) error {
	if len(req.ScenarioIDs) > maxSteps {
		return &TextError{"choose fewer Simulations"}
	}
	return o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, role)
		switch {
		case err != nil:
			return err
		case !r.Runs(w.OrganizationID):
			return ErrOwnersOnly
		}
		if req.BuildsOn != 0 {
			on, err := q.GetWorkRole(ctx, req.BuildsOn)
			if err != nil {
				return db.NoRow(err, ErrNotFound)
			}
			if w.Kind != certification || on.Kind != workRole || !r.Answers(on) && req.BuildsOn != w.BuildsOn.Int64 {
				return ErrNotFound
			}
		}
		changed, err := catalog.SetPipeline(ctx, q, w, req)
		if err == nil && !changed {
			err = ErrChanged
		}
		return err
	})
}

// Choices of a pipeline: the Paths and Scenarios an Owner may see.
func (o *Orgs) PipelineChoices(ctx context.Context, r Reach) (api.PipelineChoices, error) {
	return o.cat.PipelineChoices(ctx, catalog.ViewerOf(r.Person))
}

const (
	maxSteps = 50
	maxItems = 500
)

// place is how far up the level of a Work Role is, and -1 without one.
func (l levels) place(w db.WorkRole) int64 {
	if i := slices.IndexFunc(l, func(x db.ProficiencyLevel) bool { return w.LevelID.Valid && x.ID == w.LevelID.Int64 }); i >= 0 {
		return l[i].Place
	}
	return -1
}

func timeOf(t db.Time) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func briefOf(v db.BookVersionsRow) *api.BookBrief {
	return &api.BookBrief{ID: v.ID, Number: int(v.Number), State: v.State, PublishedAt: timeOf(v.PublishedAt), ByEmail: v.ByEmail, ByName: v.ByName}
}
