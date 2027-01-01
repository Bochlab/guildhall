package org

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/clock"
	"github.com/Bochlab/guildhall/internal/db"
)

// The states of a version of a Skillbook.
const (
	draft     = "draft"
	review    = "review"
	published = "published"
)

const (
	maxIntro = 20_000
	maxLine  = 4_000
)

// ErrEditor refuses to approve one's own change of a Skillbook.
var ErrEditor = errors.New("you changed this version, so somebody else approves it: another trainer of it or an Owner")

// book is a Skillbook as read once: its versions, the newest first, with what is needed to compare two of them.
type book struct {
	versions  []db.BookVersionsRow
	scenarios map[int64]string
}

func (o *Orgs) book(ctx context.Context, q *db.Queries, role int64) (b book, err error) {
	if b.versions, err = q.BookVersions(ctx, role); err != nil {
		return b, err
	}
	b.scenarios = map[int64]string{}
	all, err := q.ListScenarios(ctx)
	for _, x := range all {
		b.scenarios[x.ID] = x.Name
	}
	return b, err
}

// is is the version that is published, or being prepared with draft. Nil without one.
func (b book) is(state string) *db.BookVersionsRow {
	i := slices.IndexFunc(b.versions, func(v db.BookVersionsRow) bool {
		return v.State == state || state == draft && v.State == review
	})
	if i < 0 {
		return nil
	}
	return &b.versions[i]
}

// before is the version that v was made from: the last one published before it. Nil for the first.
func (b book) before(v db.BookVersionsRow) *db.BookVersionsRow {
	i := slices.IndexFunc(b.versions, func(x db.BookVersionsRow) bool { return x.Number < v.Number && x.PublishedAt.Valid })
	if i < 0 {
		return nil
	}
	return &b.versions[i]
}

// show is a version with what each line item in it is beside the version before.
func (o *Orgs) show(ctx context.Context, q *db.Queries, b book, v db.BookVersionsRow) (*api.BookVersion, error) {
	out := &api.BookVersion{BookBrief: *briefOf(v), Intro: v.Intro, Revision: v.Revision, Lines: []api.BookLine{}, Returned: v.Returned}
	lines, err := q.BookLines(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	was, last := map[int64]db.BookLinesRow{}, b.before(v)
	if last != nil {
		if was, err = linesOf(ctx, q, last.ID); err != nil {
			return nil, err
		}
		out.NewIntro = last.Intro != v.Intro
	}
	for _, l := range lines {
		x := api.BookLine{ID: l.ItemID, Section: l.Section, Text: l.Text, Meaning: int(l.Meaning), ScenarioID: l.ScenarioID.Int64, Scenario: b.scenarios[l.ScenarioID.Int64], Revision: l.Revision}
		if last != nil {
			x.Change = change(l, was)
		}
		if x.Change != "" {
			x.ByEmail, x.ByName, x.Reason = l.ByEmail, l.ByName, l.Reason
			if old, ok := was[l.ItemID]; ok && (old.Text != l.Text || old.ScenarioID != l.ScenarioID) {
				x.Was = cmp.Or(old.Text, b.scenarios[old.ScenarioID.Int64])
			}
			out.Changes++
		}
		if !l.Removed {
			out.Items++
		}
		out.Lines = append(out.Lines, x)
	}
	if last == nil {
		out.Changes = out.Items
	} else if out.NewIntro {
		out.Changes++
	}
	return out, nil
}

// linesOf are the line items in use in a version.
func linesOf(ctx context.Context, q *db.Queries, version int64) (map[int64]db.BookLinesRow, error) {
	rows, err := q.BookLines(ctx, version)
	out := map[int64]db.BookLinesRow{}
	for _, l := range rows {
		if !l.Removed {
			out[l.ItemID] = l
		}
	}
	return out, err
}

// change is what a line item is beside the version before, was, and empty when it is the same.
func change(l db.BookLinesRow, was map[int64]db.BookLinesRow) string {
	old, ok := was[l.ItemID]
	switch {
	case l.Removed:
		return "removed"
	case !ok:
		return "new"
	case l.Meaning != old.Meaning:
		return "asks"
	case l.Text != old.Text:
		return "words"
	case l.Section != old.Section, l.Reason != "":
		return "moved"
	}
	return ""
}

// Skillbook is that of a Work Role: the version in use for everybody in its Organization, and for whoever decides in the
// role the one being prepared, with what publishing it means.
func (o *Orgs) Skillbook(ctx context.Context, r Reach, role int64) (api.Skillbook, error) {
	q := db.Or(ctx, o.pool)
	w, og, err := o.reads(ctx, q, r, role)
	if err != nil {
		return api.Skillbook{}, err
	}
	levels, err := o.levels(ctx, q)
	if err != nil {
		return api.Skillbook{}, err
	}
	out := api.Skillbook{ID: w.ID, OrganizationID: og.ID, Organization: og.Name, Name: w.Name, Level: levels.of(w), Kind: w.Kind, Archived: w.ArchivedAt.Valid, Answers: r.Answers(w), Owner: r.Runs(og.ID), Versions: []api.BookBrief{}}
	b, err := o.book(ctx, q, role)
	if err != nil {
		return out, err
	}
	for _, v := range b.versions {
		if !v.PublishedAt.Valid {
			continue
		}
		x := *briefOf(v)
		if !out.Answers {
			x.ByEmail, x.ByName = "", ""
		}
		out.Versions = append(out.Versions, x)
	}
	if v := b.is(published); v != nil {
		if out.Published, err = o.show(ctx, q, b, *v); err != nil {
			return out, err
		}
		plain(out.Published, out.Answers)
	}
	v := b.is(draft)
	if v == nil || !out.Answers {
		return out, nil
	}
	if out.Preparing, err = o.show(ctx, q, b, *v); err != nil {
		return out, err
	}
	editors, err := o.editors(ctx, q, v.ID)
	if err != nil {
		return out, err
	}
	out.Preparing.Editors = editors
	if out.Preparing.Approve, err = o.approves(ctx, q, r, w, editors); err != nil {
		return out, err
	} else if !out.Preparing.Approve {
		out.Preparing.Why = ErrEditor.Error()
	}
	out.Preparing.Impact, err = o.impact(ctx, q, w.ID, out.Preparing)
	return out, err
}

// plain is a version in use as itself: without what the version before had and it has not.
func plain(v *api.BookVersion, answers bool) {
	v.Lines = slices.DeleteFunc(v.Lines, func(l api.BookLine) bool { return l.Change == "removed" })
	for i := range v.Lines {
		l := &v.Lines[i]
		l.Change, l.Was, l.ByEmail, l.ByName, l.Reason = "", "", "", "", ""
	}
	v.Changes, v.NewIntro = 0, false
	if !answers {
		v.ByEmail, v.ByName = "", ""
	}
}

// BookVersion is one version that was published, with what it changed in the one before. Who suggested it and why is for
// those who decide in the Work Role.
func (o *Orgs) BookVersion(ctx context.Context, r Reach, role int64, number int) (api.BookVersion, error) {
	q := db.Or(ctx, o.pool)
	w, _, err := o.reads(ctx, q, r, role)
	if err != nil {
		return api.BookVersion{}, err
	}
	b, err := o.book(ctx, q, role)
	if err != nil {
		return api.BookVersion{}, err
	}
	i := slices.IndexFunc(b.versions, func(v db.BookVersionsRow) bool { return int(v.Number) == number && v.PublishedAt.Valid })
	if i < 0 {
		return api.BookVersion{}, ErrNotFound
	}
	out, err := o.show(ctx, q, b, b.versions[i])
	if err != nil {
		return api.BookVersion{}, err
	}
	if !r.Answers(w) {
		out.ByEmail, out.ByName = "", ""
		for i := range out.Lines {
			out.Lines[i].ByEmail, out.Lines[i].ByName, out.Lines[i].Reason = "", "", ""
		}
	}
	return *out, nil
}

// reads is a Work Role for whoever may read its Skillbook: those who decide in it, the members of its Organization and
// whoever ever had to do with it.
func (o *Orgs) reads(ctx context.Context, q *db.Queries, r Reach, id int64) (db.WorkRole, db.Organization, error) {
	w, err := q.GetWorkRole(ctx, id)
	if err != nil {
		return w, db.Organization{}, db.NoRow(err, ErrNotFound)
	}
	if !r.Answers(w) {
		at, err := stands(ctx, q, id, r.ID)
		if err != nil {
			return w, db.Organization{}, err
		}
		if at.ID == 0 {
			if err := o.belongs(ctx, q, w.OrganizationID, r.ID); errors.Is(err, ErrNoMember) || err == nil && w.ArchivedAt.Valid {
				return w, db.Organization{}, ErrNotFound
			} else if err != nil {
				return w, db.Organization{}, err
			}
		}
	}
	og, err := q.GetOrganization(ctx, w.OrganizationID)
	return w, og, err
}

func (o *Orgs) editors(ctx context.Context, q *db.Queries, version int64) ([]api.OrgFace, error) {
	rows, err := q.BookEditors(ctx)
	out := []api.OrgFace{}
	for _, e := range rows {
		if e.VersionID == version {
			out = append(out, face(e.ID, e.Email, e.Name, e.Avatar))
		}
	}
	return out, err
}

// approves reports whether r may approve a version: whoever decides in the Work Role and changed none of it. An Owner who is
// the only one there may approve their own, as nobody else could.
func (o *Orgs) approves(ctx context.Context, q *db.Queries, r Reach, w db.WorkRole, editors []api.OrgFace) (bool, error) {
	if !slices.ContainsFunc(editors, func(e api.OrgFace) bool { return e.ID == r.ID }) {
		return r.Answers(w), nil
	}
	if owns, err := o.certifies(ctx, q, r, w); err != nil || !owns {
		return false, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return false, err
	}
	people, err := q.ListOrganizationPeople(ctx, 0)
	if err != nil {
		return false, err
	}
	over := up(orgs, w.OrganizationID)
	return !slices.ContainsFunc(people, func(m db.ListOrganizationPeopleRow) bool {
		return m.Owner && m.ID != r.ID && !m.Disabled && !m.Deleting && !m.Invited && slices.ContainsFunc(over, func(x db.Organization) bool { return x.ID == m.OrganizationID })
	}), nil
}

// impact is what publishing v means for the people in a Work Role.
func (o *Orgs) impact(ctx context.Context, q *db.Queries, role int64, v *api.BookVersion) (*api.BookImpact, error) {
	out := &api.BookImpact{}
	people, err := q.BookPeople(ctx, role)
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		switch p.Skillbook {
		case opened:
			out.Partway++
		case submitted:
			out.Submitted++
		case certified:
			out.Certified++
		}
	}
	signed, err := q.PartwaySignatures(ctx, role)
	if err != nil {
		return nil, err
	}
	for _, l := range v.Lines {
		switch l.Change {
		case "new":
			out.Signatures += out.Partway
		case "asks":
			for _, s := range signed {
				if s.ItemID == l.ID && int(s.Meaning) == l.Meaning-1 {
					out.Signatures++
				}
			}
		}
	}
	return out, nil
}

// ChangeBook suggests changes to the Skillbook of a Work Role. They gather in the one version being prepared, which the first
// of them begins. What the page showed has to be what there is, line item by line item.
func (o *Orgs) ChangeBook(ctx context.Context, who Asker, role int64, req api.BookChanges) error {
	if len(req.Changes) == 0 && req.Intro == nil || len(req.Changes) > maxItems {
		return &TextError{"suggest between one and 500 changes"}
	}
	return o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, role)
		if err != nil {
			return err
		}
		if w.ArchivedAt.Valid {
			return ErrNotFound
		}
		b, err := o.book(ctx, q, role)
		if err != nil {
			return err
		}
		now, next := b.is(published), b.is(draft)
		switch {
		case now == nil && next == nil && req.VersionID == 0:
		case now != nil && req.VersionID == now.ID, next != nil && req.VersionID == next.ID:
		default:
			return ErrChanged
		}
		if req.Intro != nil {
			intro, err := text("The introduction", *req.Intro, maxIntro, false)
			if err != nil {
				return err
			}
			if on := cmp.Or(next, now); on != nil && (on.ID != req.VersionID || on.Revision != req.Revision) {
				return ErrChanged
			}
			*req.Intro = intro
		}
		p := preparing{q: q, role: role, by: r.ID}
		if p.was, err = linesOf(ctx, q, idOf(now)); err != nil {
			return err
		}
		if p.version = idOf(next); next == nil {
			number, intro := int32(1), ""
			if now != nil {
				intro = now.Intro
			}
			for _, v := range b.versions {
				number = max(number, v.Number+1)
			}
			if p.version, err = q.PrepareBook(ctx, db.PrepareBookParams{WorkRoleID: role, Number: number, Intro: intro}); err != nil {
				return err
			}
			if now != nil {
				if err := q.CopyBookLines(ctx, db.CopyBookLinesParams{ToVersion: p.version, FromVersion: now.ID}); err != nil {
					return err
				}
			}
		}
		if p.lines, err = q.BookLines(ctx, p.version); err != nil {
			return err
		}
		if req.Intro != nil {
			if err := q.SetBookIntro(ctx, db.SetBookIntroParams{ID: p.version, Intro: *req.Intro}); err != nil {
				return err
			}
		}
		for _, c := range req.Changes {
			if err := p.change(ctx, c); err != nil {
				return err
			}
		}
		if len(p.lines) > maxItems {
			return &TextError{"a Skillbook has at most 500 line items"}
		}
		for i, l := range p.lines {
			if err := q.PlaceBookLine(ctx, db.PlaceBookLineParams{VersionID: p.version, ItemID: l.ItemID, Position: int32(i + 1)}); err != nil {
				return err
			}
		}
		if err := q.DropLooseItems(ctx, role); err != nil {
			return err
		}
		if err := q.AddBookEditor(ctx, db.AddBookEditorParams{VersionID: p.version, PersonID: r.ID}); err != nil {
			return err
		}
		return q.TouchBook(ctx, p.version)
	})
}

func idOf(v *db.BookVersionsRow) int64 {
	if v == nil {
		return 0
	}
	return v.ID
}

// preparing is a version while somebody changes it: its lines in order, and was, those of the version in use.
type preparing struct {
	q                 *db.Queries
	role, version, by int64
	lines             []db.BookLinesRow
	was               map[int64]db.BookLinesRow
}

func (p *preparing) change(ctx context.Context, c api.BookChange) error {
	section, err := text("A section", strings.Join(strings.Fields(c.Section), " "), maxName, false)
	if err != nil {
		return err
	}
	words, err := text("A line item", c.Text, maxLine, c.ScenarioID == 0 && !c.Removed && !c.Undo)
	if err != nil {
		return err
	}
	reason, err := text("A reason", c.Reason, maxReason, false)
	if err != nil {
		return err
	}
	if reason == "" && len(p.was) > 0 && !c.Undo {
		return &TextError{"give a reason: whoever approves reads it"}
	}
	by, scenario := sql.NullInt64{Int64: p.by, Valid: true}, sql.NullInt64{Int64: c.ScenarioID, Valid: c.ScenarioID != 0}
	i, l := len(p.lines), db.BookLinesRow{ItemID: c.ID}
	if c.ID != 0 {
		if i = slices.IndexFunc(p.lines, func(x db.BookLinesRow) bool { return x.ItemID == c.ID }); i < 0 || p.lines[i].Revision != c.Revision {
			return ErrChanged
		}
		l = p.lines[i]
	}
	old, had := p.was[c.ID]
	if (c.Removed || c.Undo) && !had { // what the version in use never had is gone
		if c.ID == 0 {
			return ErrChanged
		}
		p.lines = slices.Delete(p.lines, i, i+1)
		return p.q.DropBookLine(ctx, db.DropBookLineParams{VersionID: p.version, ItemID: c.ID})
	}
	if scenario.Valid && scenario != l.ScenarioID {
		if err := catalog.Schedulable(ctx, p.q, c.ScenarioID); err != nil {
			return err
		}
	}
	switch from := l.Section; {
	case c.Undo:
		l.Section, l.Text, l.Meaning, l.ScenarioID, l.Removed, l.Position, l.ChangedBy, l.Reason = old.Section, old.Text, old.Meaning, old.ScenarioID, false, old.Position, sql.NullInt64{}, ""
	case c.Removed:
		l.Removed, l.ChangedBy, l.Reason = true, by, reason
	case c.ID == 0:
		if l.ItemID, err = p.q.AddBookItem(ctx, p.role); err != nil {
			return err
		}
		l.Section, l.Text, l.Meaning, l.ScenarioID, l.ChangedBy, l.Reason = section, words, 1, scenario, by, reason
		if err := p.q.AddBookLine(ctx, db.AddBookLineParams{VersionID: p.version, ItemID: l.ItemID, Section: section, Text: words, ScenarioID: scenario, ChangedBy: by, Reason: reason}); err != nil {
			return err
		}
		p.lines = append(p.lines, l)
		if c.Before == nil {
			c.Before = new(int64)
		}
		return p.place(l, *c.Before)
	default:
		l.Section, l.Text, l.ScenarioID, l.Removed, l.ChangedBy, l.Reason = section, words, scenario, false, by, reason
		if had {
			l.Meaning = old.Meaning
			if c.Asks || scenario != old.ScenarioID {
				l.Meaning++
			}
		}
		if from != section && c.Before == nil {
			c.Before = new(int64)
		}
	}
	if err := p.q.ChangeBookLine(ctx, db.ChangeBookLineParams{VersionID: p.version, ItemID: l.ItemID, Section: l.Section, Text: l.Text, Meaning: l.Meaning, ScenarioID: l.ScenarioID, Removed: l.Removed, ChangedBy: l.ChangedBy, Reason: l.Reason}); err != nil {
		return err
	}
	p.lines[i] = l
	p.lines[i].Revision++
	if c.Undo {
		p.restore(i)
		return nil
	}
	if c.Before == nil {
		return nil
	}
	return p.place(l, *c.Before)
}

// place puts a line in front of another of its section, or with 0 at the end of the section, a new one at the end of all.
func (p *preparing) place(l db.BookLinesRow, before int64) error {
	if before == l.ItemID {
		return ErrChanged
	}
	i := slices.IndexFunc(p.lines, func(x db.BookLinesRow) bool { return x.ItemID == l.ItemID })
	l = p.lines[i]
	p.lines = slices.Delete(p.lines, i, i+1)
	to := len(p.lines)
	for j, x := range p.lines {
		if x.Section == l.Section && (before == 0 || before == x.ItemID) {
			to = j
			if before != 0 {
				break
			}
			to++
		} else if before != 0 && before == x.ItemID {
			return ErrChanged
		}
	}
	if before != 0 && (to == len(p.lines) || p.lines[to].ItemID != before) {
		return ErrChanged
	}
	p.lines = slices.Insert(p.lines, to, l)
	return nil
}

// restore puts a line back where the version in use has it: where the fewest lines of its section stand on the wrong side.
func (p *preparing) restore(i int) {
	l := p.lines[i]
	p.lines = slices.Delete(p.lines, i, i+1)
	first, last, wrong := -1, -1, 0
	for j, x := range p.lines {
		if x.Section != l.Section {
			continue
		}
		if first < 0 {
			first = j
		}
		last = j
		if old, had := p.was[x.ItemID]; had && old.Position < l.Position {
			wrong++ // as it stands behind the first place
		}
	}
	to, least := first, wrong
	for j := first; j <= last && first >= 0; j++ {
		if old, had := p.was[p.lines[j].ItemID]; p.lines[j].Section != l.Section || !had {
			continue
		} else if old.Position < l.Position {
			wrong--
		} else {
			wrong++
		}
		if wrong < least {
			to, least = j+1, wrong
		}
	}
	if first < 0 {
		to = len(p.lines)
	}
	p.lines = slices.Insert(p.lines, to, l)
}

// DecideBook sends the version being prepared to be approved, sends it back with a reason, publishes or drops it. To publish
// takes somebody who changed none of it (approves), and signs, copies or takes back nothing.
func (o *Orgs) DecideBook(ctx context.Context, who Asker, role int64, decision string, req api.BookDecision) (number int, err error) {
	reason, err := text("A reason", req.Reason, maxReason, false)
	if err != nil {
		return 0, err
	}
	err = o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		w, _, err := o.role(ctx, q, r, role)
		if err != nil {
			return err
		}
		b, err := o.book(ctx, q, role)
		if err != nil {
			return err
		}
		v := b.is(draft)
		if v == nil || v.ID != req.VersionID || v.Revision != req.Revision || w.ArchivedAt.Valid {
			return ErrChanged
		}
		number = int(v.Number)
		shown, err := o.show(ctx, q, b, *v)
		if err != nil {
			return err
		}
		editors, err := o.editors(ctx, q, v.ID)
		if err != nil {
			return err
		}
		now := db.At(clock.Now())
		by := sql.NullInt64{Int64: r.ID, Valid: true}
		var n int64
		switch decision {
		case "send":
			if shown.Changes == 0 || shown.Items == 0 {
				return &TextError{"there is nothing to approve: suggest a change, and keep one line item at least"}
			}
			n, err = q.MoveBook(ctx, db.MoveBookParams{ID: v.ID, Base: v.Revision, Was: draft, State: review, SentAt: now, SentBy: by})
		case "return":
			if reason == "" {
				return &TextError{"give a reason: whoever changed it reads it"}
			}
			n, err = q.MoveBook(ctx, db.MoveBookParams{ID: v.ID, Base: v.Revision, Was: review, State: draft, Returned: reason})
		case "drop":
			if !r.Runs(w.OrganizationID) && (len(editors) != 1 || editors[0].ID != r.ID) {
				return ErrOwnersOnly
			}
			if n, err = q.DropBook(ctx, db.DropBookParams{ID: v.ID, Base: v.Revision}); err == nil && n > 0 {
				err = q.DropLooseItems(ctx, role)
			}
		case "publish":
			if may, err := o.approves(ctx, q, r, w, editors); err != nil {
				return err
			} else if !may {
				return ErrEditor
			}
			if shown.Items == 0 {
				return &TextError{"a Skillbook keeps one line item at least"}
			}
			if v.State != review {
				return ErrChanged
			}
			if err := q.ReplaceBook(ctx, role); err != nil {
				return err
			}
			n, err = q.PublishBook(ctx, db.PublishBookParams{ID: v.ID, Base: v.Revision, At: now, ByID: by})
		default:
			return ErrNotFound
		}
		if err == nil && n == 0 {
			err = ErrChanged
		}
		return err
	})
	return number, err
}
