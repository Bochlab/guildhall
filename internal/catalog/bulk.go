package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// maxChosen is how many people one change may name.
const maxChosen = 200

var (
	ErrTooManyChosen = fmt.Errorf("choose between 1 and %d people", maxChosen)
	// ErrChangedMeanwhile leaves somebody alone who is no longer as the page showed them.
	ErrChangedMeanwhile = errors.New("this changed since you looked. Read the line again, then retry it")
)

// Actor is who changes other people: their own rights, and the Organizations they run now.
type Actor struct {
	db.Person
	Runs func(organization int64) bool // nil when they act as staff alone
}

func (a Actor) runs(organization int64) bool {
	return organization != 0 && a.Runs != nil && a.Runs(organization)
}

// Acting reads who acts and what they may do now. A change of several people asks it again for each of them, in the
// transaction that changes them, so a right taken away halfway stops the rest.
type Acting func(context.Context) (Actor, error)

// As is an Acting of somebody whose rights were just read.
func As(p db.Person) Acting {
	return func(context.Context) (Actor, error) { return Actor{Person: p}, nil }
}

// Refusal is an error in words meant for whoever asked.
type Refusal interface {
	error
	Refusal()
}

type refusal string

func (r refusal) Error() string { return string(r) }
func (refusal) Refusal()        {}

// Refuse is why a person cannot be changed as asked.
func Refuse(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

// One plans what becomes of one person: the line to show, and what makes it so. It has no apply when nothing changes.
type One func(ctx context.Context, q *db.Queries, by Actor, p db.Person) (line api.Change, apply func() error, err error)

// Each has one change every person of req, each in a transaction of their own, or with Check only says what it would do.
// What a person's line says of now is compared with what the page showed: whoever changed since is left alone and
// reported, as is whoever cannot be changed. An error ends it for all, such as a right that is gone. When some were done
// before it, the lines say so and the rest are marked as failed (Stopped).
func (c *Catalog) Each(ctx context.Context, who Acting, req api.ChangeRequest, one One) ([]api.Change, error) {
	out, people, seen := []api.Change{}, []api.Chosen{}, map[int64]bool{}
	for _, x := range req.People {
		if !seen[x.ID] {
			seen[x.ID] = true
			people = append(people, x)
		}
	}
	if len(people) == 0 || len(people) > maxChosen {
		return out, ErrTooManyChosen
	}
	for i, x := range people {
		var line api.Change
		do := func(ctx context.Context, q *db.Queries) error {
			by, err := who(ctx)
			if err != nil {
				return err
			}
			p, err := q.GetPerson(ctx, x.ID)
			if err != nil {
				return db.NoRow(err, ErrNoMember)
			}
			var apply func() error
			line, apply, err = one(ctx, q, by, p)
			line.ID, line.Email, line.Name, line.Avatar, line.Changes = p.ID, p.Email, p.Name, p.Avatar, apply != nil
			if err != nil || req.Check {
				return err
			}
			if x.Seen != "" && x.Seen != line.Seen {
				return ErrChangedMeanwhile
			}
			if apply == nil {
				return nil
			}
			if err := apply(); err != nil {
				return err
			}
			line.Done = true
			return nil
		}
		var err error
		if req.Check {
			err = do(ctx, db.Or(ctx, c.pool))
		} else {
			err = c.pool.Tx(ctx, func(tx *db.Tx) error { return do(db.InTx(ctx, tx), db.New(tx)) })
		}
		var no Refusal
		if errors.Is(err, ErrNoMember) { // one answer for whoever is not there and whoever is not theirs to know of
			line = api.Change{}
		}
		switch {
		case err == nil:
		case errors.Is(err, ErrNoMember), errors.Is(err, ErrChangedMeanwhile), errors.As(err, &no):
			line.ID, line.Done, line.Failed, line.Refused, line.Why = x.ID, false, !req.Check, true, err.Error()
			line.Changes = line.Changes && errors.Is(err, ErrChangedMeanwhile) // that one can be tried again
		default:
			if slices.ContainsFunc(out, func(l api.Change) bool { return l.Done }) {
				for _, y := range people[i:] {
					out = append(out, api.Change{ID: y.ID, Seen: y.Seen, Changes: true, Failed: true, Why: Stopped})
				}
			}
			return out, err
		}
		out = append(out, line)
	}
	return out, nil
}

// Stopped is what the line of a person says who was not reached, as something ended the change for all.
const Stopped = "Not done: the change stopped before this person. Retry it."

// Learners has each person of req learn in the Class, or with learns false no more. Whoever teaches it is left out: an
// Instructor of the Class says so apart (SetInstructor). known says whom an actor who runs an Organization may choose.
func (c *Catalog) Learners(ctx context.Context, who Acting, class int64, learns bool, req api.ChangeRequest, known func(context.Context, *db.Queries, db.Person) error) ([]api.Change, error) {
	return c.Each(ctx, who, req, func(ctx context.Context, q *db.Queries, by Actor, p db.Person) (api.Change, func() error, error) {
		co, err := getClass(ctx, q, class)
		if err != nil {
			return api.Change{}, nil, err
		}
		t, err := readTeachers(ctx, q)
		if err != nil {
			return api.Change{}, nil, err
		}
		if !t.choose(by.Person, class) && !by.runs(co.OrganizationID.Int64) {
			return api.Change{}, nil, ErrNotYours
		}
		if known != nil {
			if err := known(ctx, q, p); err != nil {
				return api.Change{}, nil, err
			}
		}
		in, err := q.LearnsIn(ctx, db.LearnsInParams{ClassID: class, PersonID: p.ID})
		if err != nil {
			return api.Change{}, nil, err
		}
		word := map[bool]string{true: "Learns in " + co.Name, false: "Not in " + co.Name}
		line := api.Change{Now: word[in], Then: word[learns], Seen: fmt.Sprintf("class:%d:%v", class, in)}
		teaches := t.teaches(p.ID, class)
		if teaches {
			line.Now, line.Seen = "Teaches "+co.Name, line.Seen+":teaches"
		}
		switch {
		case in == learns:
			line.Then, line.Why = line.Now, map[bool]string{true: "Already in it.", false: "Not in it."}[in]
			return line, nil, nil
		case !learns:
			return line, func() error { _, err := leave(ctx, q, p.ID, class); return err }, nil
		case teaches:
			line.Then = line.Now
			return line, nil, Refuse("They teach this Class.")
		case p.LmsID.Valid:
			line.Then = line.Now
			return line, nil, Refuse("They come from another LMS and cannot be in a Class.")
		case p.Deleting:
			line.Then = line.Now
			return line, nil, Refuse("They are being deleted.")
		}
		return line, func() error { _, err := join(ctx, q, p, class); return err }, nil
	})
}
