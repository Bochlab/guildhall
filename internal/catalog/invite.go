package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// Inviter makes a person's invite in the transaction ctx carries, and returns the link to hand over.
type Inviter func(ctx context.Context, email string) (url string, p db.Person, err error)

// Invitation is where the people of a list go, besides getting an account.
type Invitation struct {
	ClassID        int64             // the Class they learn in, 0 for none
	OrganizationID int64             // the Organization they join, 0 for none
	Renew          bool              // also a new link for who has one that works
	Seen           map[string]string // how the Check found each, by email
}

var ErrNotYourOrganization = errors.New("only an Owner of the Organization, or an Admin, can do this")

// Invite invites the people of emails and has them learn in a Class and join an Organization, beside those they are in.
// Each is done apart: whoever cannot be, or changed since the Check, is reported and the rest goes on. Without an Inviter it
// only says what it would do. Whose invite still works gets a new link with Renew alone, and only whoever invited them, or
// an Admin, makes one: whoever holds a link gets the account. Who has an account keeps it and joins like anyone else, and
// the answer says so. It gives nobody a role.
func (c *Catalog) Invite(ctx context.Context, who Acting, emails []string, to Invitation, invite Inviter) (out []api.Invited, err error) {
	// Asked first and as a whole, so that a list for a Class that is not theirs invites nobody.
	if err := c.mayInvite(ctx, db.Or(ctx, c.pool), who, to); err != nil {
		return nil, err
	}
	for n, email := range emails {
		var i api.Invited
		if invite == nil {
			i, err = c.inviteOne(ctx, db.Or(ctx, c.pool), who, email, to, nil)
		} else {
			err = c.pool.Tx(ctx, func(tx *db.Tx) (err error) {
				i, err = c.inviteOne(db.InTx(ctx, tx), db.New(tx), who, email, to, invite)
				return err
			})
		}
		if errors.Is(err, ErrChangedMeanwhile) {
			i.Failed, i.Why, i.URL = true, err.Error(), ""
		} else if err != nil {
			if invite != nil && n > 0 { // what was made before stays, and its links show only now
				for _, e := range emails[n:] {
					out = append(out, api.Invited{Email: e, In: []string{}, Seen: to.Seen[e], Failed: true, Why: Stopped})
				}
			}
			return out, err
		}
		out = append(out, i)
	}
	return out, nil
}

// mayInvite refuses who may not put people where to says.
func (c *Catalog) mayInvite(ctx context.Context, q *db.Queries, who Acting, to Invitation) error {
	by, err := who(ctx)
	if err != nil {
		return err
	}
	if to.OrganizationID != 0 && !by.runs(to.OrganizationID) {
		return ErrNotYourOrganization
	}
	if to.ClassID == 0 {
		return nil
	}
	co, err := getClass(ctx, q, to.ClassID)
	if err != nil {
		return err
	}
	t, err := readTeachers(ctx, q)
	if err != nil {
		return err
	}
	if !t.choose(by.Person, to.ClassID) && !by.runs(co.OrganizationID.Int64) {
		return ErrNotYours
	}
	return nil
}

func (c *Catalog) inviteOne(ctx context.Context, q *db.Queries, who Acting, email string, to Invitation, invite Inviter) (api.Invited, error) {
	i := api.Invited{Email: email, In: []string{}}
	if err := c.mayInvite(ctx, q, who, to); err != nil {
		return i, err
	}
	by, err := who(ctx)
	if err != nil {
		return i, err
	}
	p, err := q.GetPersonByEmail(ctx, email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return i, err
	}
	classes, err := q.ListClasses(ctx)
	if err != nil {
		return i, err
	}
	in, err := q.ClassesOf(ctx, p.ID)
	if err != nil {
		return i, err
	}
	t, err := readTeachers(ctx, q)
	if err != nil {
		return i, err
	}
	if to.OrganizationID != 0 && p.ID != 0 {
		_, err := q.GetOrganizationPerson(ctx, db.GetOrganizationPersonParams{OrganizationID: to.OrganizationID, PersonID: p.ID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return i, err
		}
		i.Member = err == nil
	}
	for _, co := range classes { // an Owner reads nothing of the Classes of others
		if slices.Contains(in, co.ID) && (to.OrganizationID == 0 || by.runs(co.OrganizationID.Int64)) {
			i.In = append(i.In, co.Name)
		}
	}
	if to.OrganizationID == 0 || i.Member {
		i.Name = p.Name
	}
	i.State = inviteState(p, time.Now())
	if i.Member {
		i.ID = p.ID
	}
	ended := false // with the right to invite of whoever made it: then it is anyone's to make again
	if i.State == "open" || i.State == "expired" {
		holds, err := q.MayStillInvite(ctx, p.InvitedBy.Int64)
		if err != nil {
			return i, err
		}
		if ended = !holds; ended {
			i.State = "expired"
		}
	}
	i.Renews = (i.State == "open" || i.State == "expired") && (ended || InviteOf(by.Person, p))
	i.Link = i.State == "new" || i.Renews && (i.State == "expired" || to.Renew)
	i.Joins = to.ClassID != 0 && !slices.Contains(in, to.ClassID)
	i.Enters = to.OrganizationID != 0 && !i.Member
	switch {
	case i.State == "deleting":
		i.Joins, i.Enters, i.Why = false, false, "They are being deleted. Invite them again once they are gone."
	case (i.Joins || i.Enters) && p.LmsID.Valid:
		i.Joins, i.Enters, i.Why = false, false, map[bool]string{true: "They come from another LMS and cannot be in a Class.", false: "They come from another LMS and cannot join an Organization."}[to.OrganizationID == 0]
	case i.Joins && t.teaches(p.ID, to.ClassID):
		i.Joins, i.Why = false, "They teach this Class."
	}
	i.Seen = fmt.Sprintf("%s:%v:%v:%s", i.State, i.Member, slices.Contains(in, to.ClassID), strings.Join(i.In, "/"))
	if invite == nil {
		return i, nil
	}
	if was, ok := to.Seen[email]; ok && was != i.Seen {
		return i, ErrChangedMeanwhile
	}
	if i.Link {
		made, got, err := invite(ctx, email)
		if errors.Is(err, identity.ErrHasAccount) { // they used their invite since it was read
			i.State, i.Link, i.Renews = "account", false, false
		} else if err != nil {
			return i, err
		} else {
			i.URL, p = made, got
		}
	}
	if i.Enters {
		if err := Enter(ctx, q, to.OrganizationID, p.ID); err != nil {
			return i, err
		}
		i.ID = p.ID
	}
	if i.Joins {
		if _, err := join(ctx, q, p, to.ClassID); err != nil {
			return i, err
		}
	}
	return i, nil
}

// Enter has a person belong to an Organization or a team, and so to all that the team is in.
func Enter(ctx context.Context, q *db.Queries, organization, person int64) error {
	for organization != 0 {
		o, err := q.GetOrganization(ctx, organization)
		if err != nil {
			return db.NoRow(err, ErrNoOrganization)
		}
		if _, err := q.AddOrganizationPerson(ctx, db.AddOrganizationPersonParams{OrganizationID: o.ID, PersonID: person}); err != nil {
			return err
		}
		organization = o.ParentID.Int64
	}
	return nil
}

// InviteOf reports whether actor may take back p's invite, or make a new link for it: an Admin, and whoever invited them.
func InviteOf(actor, p db.Person) bool {
	return actor.IsAdmin || p.InvitedBy.Valid && p.InvitedBy.Int64 == actor.ID
}

// inviteState is how the person of an email stands: new when there is none.
func inviteState(p db.Person, now time.Time) string {
	switch {
	case p.ID == 0:
		return "new"
	case p.Deleting:
		return "deleting"
	case p.InviteHash == nil:
		return "account"
	case p.Disabled:
		return "disabled"
	case p.InviteExpiresAt.Time.After(now):
		return "open"
	}
	return "expired"
}
