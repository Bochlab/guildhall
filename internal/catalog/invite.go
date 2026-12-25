package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// Inviter makes a person's invite in the transaction ctx carries, and returns the link to hand over.
type Inviter func(ctx context.Context, email string) (url string, p db.Person, err error)

// Invite invites the people of emails and puts them in the Class classID, or in none when it is 0, all of them or, on an
// error, nobody. Without an Inviter it only says what it would do. Whose invite still works gets a new link with renew
// alone, and only whoever invited them, or an Admin, makes one: whoever holds a link gets the account. Who has an account, or is in a Class actor does not choose for, is left as they are, and the answer says so.
// It also returns the name of the Class.
func (c *Catalog) Invite(ctx context.Context, actor db.Person, emails []string, classID int64, renew bool, invite Inviter) (out []api.Invited, class string, err error) {
	do := func(ctx context.Context, q *db.Queries) error {
		classes, err := q.ListClasses(ctx)
		if err != nil {
			return err
		}
		byID := map[int64]db.Class{}
		for _, co := range classes {
			byID[co.ID] = co
		}
		t, err := readTeachers(ctx, q)
		if err != nil {
			return err
		}
		if _, ok := byID[classID]; classID != 0 && !ok {
			return ErrNoClass
		} else if classID != 0 && !t.choose(actor, classID) {
			return ErrNotYours
		}
		class = byID[classID].Name
		for _, email := range emails {
			p, err := q.GetPersonByEmail(ctx, email)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			from := byID[p.ClassID.Int64]
			i := api.Invited{Email: email, State: inviteState(p, time.Now()), Was: from.Name}
			ended := false // with the right to invite of whoever made it: then it is anyone's to make again
			if i.State == "open" || i.State == "expired" {
				by, err := q.GetPerson(ctx, p.InvitedBy.Int64)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if ended = by.Disabled || by.Deleting || !by.IsAdmin && !by.IsInstructor; ended {
					i.State = "expired"
				}
			}
			i.Renews = (i.State == "open" || i.State == "expired") && (ended || InviteOf(actor, p))
			i.Link = i.State == "new" || i.Renews && (i.State == "expired" || renew)
			i.Joins = classID != 0 && classID != from.ID
			switch {
			case i.State == "deleting":
				i.Joins, i.Why = false, "They are being deleted. Invite them again once they are gone."
			case i.Joins && p.LmsID.Valid:
				i.Joins, i.Why = false, "They come from another LMS and cannot be in a Class."
			case i.Joins && from.ID != 0 && !t.choose(actor, from.ID):
				i.Joins, i.Why = false, "They stay in "+from.Name+". An Admin, or an Instructor of that Class, can move them."
			case i.Joins && t.teaches(p.ID, classID):
				i.Joins, i.Why = false, "They teach this Class."
			}
			if invite != nil && i.Link {
				made, by, err := invite(ctx, email)
				if errors.Is(err, identity.ErrHasAccount) { // they used their invite since it was read
					i.State, i.Link, i.Renews = "account", false, false
				} else if err != nil {
					return err
				} else {
					i.URL, p = made, by
				}
			}
			if invite != nil && i.Joins {
				if err := join(ctx, q, p, classID); err != nil {
					return err
				}
			}
			out = append(out, i)
		}
		return nil
	}
	if invite == nil {
		err = do(ctx, db.New(c.pool))
		return out, class, err
	}
	err = c.pool.Tx(ctx, func(tx *db.Tx) error { return do(db.InTx(ctx, tx), db.New(tx)) })
	return out, class, err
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
