package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Inviter makes a person's invite in the transaction ctx carries, and returns the link to hand over.
type Inviter func(ctx context.Context, email string) (url string, p db.Person, err error)

// Invite invites the people of emails and puts them in the Class classID, or in none when it is 0, all of them or, on an
// error, nobody. Without an Inviter it only says what it would do. Whose invite still works gets a new link with renew
// alone. Who has an account, or is in a Class actor does not choose for, is left as they are, and the answer says so.
func (c *Catalog) Invite(ctx context.Context, actor db.Person, emails []string, classID int64, renew bool, invite Inviter) ([]api.Invited, error) {
	var out []api.Invited
	do := func(ctx context.Context, q *db.Queries) error {
		classes, err := q.ListClasses(ctx)
		if err != nil {
			return err
		}
		byID := map[int64]db.Class{}
		for _, co := range classes {
			byID[co.ID] = co
		}
		if to, ok := byID[classID]; classID != 0 && !ok {
			return ErrNoClass
		} else if classID != 0 && !choosesFor(actor, to) {
			return ErrNotYours
		}
		for _, email := range emails {
			p, err := q.GetPersonByEmail(ctx, email)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			from := byID[p.ClassID.Int64]
			i := api.Invited{Email: email, State: inviteState(p, time.Now()), Was: from.Name}
			i.Link = i.State == "new" || i.State == "expired" || i.State == "open" && renew
			i.Joins = classID != 0 && classID != from.ID
			switch {
			case i.State == "deleting":
				i.Joins, i.Why = false, "They are being deleted. Invite them again once they are gone."
			case i.Joins && p.LmsID.Valid:
				i.Joins, i.Why = false, "They come from another LMS and cannot be in a Class."
			case i.Joins && from.ID != 0 && !choosesFor(actor, from):
				i.Joins, i.Why = false, "They stay in "+from.Name+". An Admin, or whoever made that Class, can move them."
			}
			if invite != nil && i.Link {
				if i.URL, p, err = invite(ctx, email); err != nil {
					return err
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
		err := do(ctx, db.New(c.pool))
		return out, err
	}
	err := c.pool.Tx(ctx, func(tx *db.Tx) error { return do(db.InTx(ctx, tx), db.New(tx)) })
	return out, err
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
	case p.InviteExpiresAt.Time.After(now):
		return "open"
	}
	return "expired"
}
