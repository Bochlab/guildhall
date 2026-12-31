package identity

import (
	"context"
	"errors"
	"slices"

	"github.com/Bochlab/guildhall/internal/db"
)

// A person with more than one role may work in one of them. The choice belongs to the login, not to the person, and only
// takes rights away: login is the one place that applies it, so every guard, list and event stream follows. An API key
// is no login and keeps its person's rights.
const (
	Learner    = "learner"
	Instructor = "instructor"
	Author     = "author"
	Trainer    = "trainer"
	Owner      = "owner"
	Admin      = "admin"
)

// ErrNotTheirRole refuses a switch to a role the person does not have.
var ErrNotTheirRole = errors.New("you do not have that role")

// Login is a live login.
type Login struct {
	Person          // with the rights of ViewAs only
	Roles  []string // what they hold, whatever ViewAs is
	ViewAs string   // the role they work in now; empty for all their rights together

	// Owner and Trainer say whether they work in an Organization or a Work Role now. Which ones, package org asks.
	Owner, Trainer bool
	// Member is whoever belongs to an Organization, and so may look at its people and teams, in whatever role they work.
	Member bool
	// Everywhere is an Admin, who works as Owner in every Organization and as Trainer in every Work Role.
	Everywhere bool
}

// RolesOf is what p holds, everyone being a learner. An Admin may do what each of the others may, so holds them all: owns
// and trains say whether there is an Organization or Work Role for them.
func RolesOf(p Person, owns, trains bool) []string {
	out := []string{Learner}
	for _, x := range []struct {
		role string
		has  bool
	}{{Instructor, p.IsInstructor || p.IsAdmin}, {Author, p.IsAuthor || p.IsAdmin}, {Trainer, trains}, {Owner, owns}, {Admin, p.IsAdmin}} {
		if x.has {
			out = append(out, x.role)
		}
	}
	return out
}

// Session returns the live login of a session token, or ErrNoSession.
func (id *Identity) Session(ctx context.Context, token string) (Login, error) {
	if token == "" {
		return Login{}, ErrNoSession
	}
	return id.login(ctx, id.hash(token))
}

func (id *Identity) login(ctx context.Context, key []byte) (Login, error) {
	row, err := db.Or(ctx, id.pool).GetSessionPerson(ctx, db.GetSessionPersonParams{TokenHash: key, Now: db.At(id.now())})
	if err != nil {
		return Login{}, db.NoRow(err, ErrNoSession)
	}
	l := Login{Person: row.Person, Roles: RolesOf(row.Person, row.Owns, row.Trains), ViewAs: row.ViewAs, Owner: row.Owns, Trainer: row.Trains, Member: row.Belongs, Everywhere: row.Person.IsAdmin}
	if l.ViewAs == "" {
		return l, nil
	}
	if !slices.Contains(l.Roles, l.ViewAs) { // taken from them since: that gives none of the others back
		l.ViewAs = Learner
	}
	if l.ViewAs != Admin { // an Admin may do all, so works with all
		l.IsAdmin, l.IsInstructor, l.IsAuthor = false, l.ViewAs == Instructor, l.ViewAs == Author
		l.Owner, l.Trainer = l.ViewAs == Owner, l.ViewAs == Trainer
	}
	return l, nil
}

// WorkAs has the login of token work in one role of its person, or with role empty in all of them.
func (id *Identity) WorkAs(ctx context.Context, token, role string) (Login, error) {
	l, err := id.Session(ctx, token)
	if err != nil {
		return Login{}, err
	}
	if role != "" && !slices.Contains(l.Roles, role) {
		return Login{}, ErrNotTheirRole
	}
	if err := id.q.SetViewAs(ctx, db.SetViewAsParams{TokenHash: id.hash(token), ViewAs: role}); err != nil {
		return Login{}, err
	}
	return id.Session(ctx, token)
}
