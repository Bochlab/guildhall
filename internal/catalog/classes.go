package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	ErrNoClass        = errors.New("no such Class")
	ErrClassTaken     = errors.New("another Class has that name")
	ErrNoMember       = errors.New("no such person, or they are being deleted")
	ErrNotYours       = errors.New("only an Admin, or an Instructor of a Class, chooses who is in it")
	ErrNotStaff       = errors.New("only an Instructor or an Admin can teach a Class")
	ErrNoOrganization = errors.New("no such Organization, or it is retired")
	ErrLastTeaches    = errors.New("nobody else teaches this Class: add another Instructor first")
)

const maxClassName = 80

// ClassError says why a Class name will not do.
type ClassError struct{ Reason string }

func (e *ClassError) Error() string { return e.Reason }

// className trims a name and checks it is one a Class may have.
func className(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", &ClassError{"a Class needs a name"}
	case n > maxClassName:
		return "", &ClassError{fmt.Sprintf("a Class's name is at most %d characters", maxClassName)}
	}
	return name, nil
}

// nameTaken turns a clash on the unique name into ErrClassTaken.
func nameTaken(err error) error {
	if db.IsUnique(err) {
		return ErrClassTaken
	}
	return err
}

// teachers are who teaches each Class now, by its ID.
type teachers map[int64][]api.ClassMember

func readTeachers(ctx context.Context, q *db.Queries) (teachers, error) {
	rows, err := q.ListClassInstructors(ctx)
	t := teachers{}
	for _, r := range rows {
		t[r.ClassID] = append(t[r.ClassID], api.ClassMember{ID: r.ID, Email: r.Email, Name: r.Name, Avatar: r.Avatar})
	}
	return t, err
}

// of are the Instructors of the Class.
func (t teachers) of(class int64) []api.ClassMember { return append([]api.ClassMember{}, t[class]...) }

func (t teachers) teaches(person, class int64) bool {
	return slices.ContainsFunc(t[class], func(m api.ClassMember) bool { return m.ID == person })
}

// choose reports whether p chooses who is in the Class: an Admin, and its Instructors.
func (t teachers) choose(p db.Person, class int64) bool { return p.IsAdmin || t.teaches(p.ID, class) }

// Classes lists every Class by name, each with its members, as p sees them.
func (c *Catalog) Classes(ctx context.Context, p db.Person) ([]api.Class, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListClasses(ctx)
	if err != nil {
		return nil, err
	}
	ms, err := q.ListClassMembers(ctx)
	if err != nil {
		return nil, err
	}
	t, err := readTeachers(ctx, q)
	if err != nil {
		return nil, err
	}
	heads, err := c.AssignmentHeads(ctx, true)
	if err != nil {
		return nil, err
	}
	orgs, err := q.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	org := map[int64]string{}
	for _, o := range orgs {
		org[o.ID] = o.Name
	}
	out := make([]api.Class, 0, len(rows))
	for _, r := range rows {
		co := api.Class{ID: r.ID, Name: r.Name, Yours: t.choose(p, r.ID), Instructors: t.of(r.ID), Members: []api.ClassMember{}, Assigned: []api.ClassAssignment{},
			OrganizationID: r.OrganizationID.Int64, Organization: org[r.OrganizationID.Int64]}
		for _, m := range ms {
			if m.ClassID == r.ID {
				co.Members = append(co.Members, api.ClassMember{ID: m.ID, Email: m.Email, Name: m.Name, Avatar: m.Avatar})
			}
		}
		for _, a := range heads {
			if slices.ContainsFunc(a.Classes, func(x api.AssignedClass) bool { return x.ID == r.ID }) {
				co.Assigned = append(co.Assigned, api.ClassAssignment{ID: a.ID, Kind: a.Kind, Title: a.Title, Alone: len(a.Classes) == 1 && a.Direct == 0})
			}
		}
		out = append(out, co)
	}
	return out, nil
}

// ClassNames is every Class's name by its ID.
func (c *Catalog) ClassNames(ctx context.Context) (map[int64]string, error) {
	return classNames(ctx, db.Or(ctx, c.pool))
}

// CreateClass makes a Class that actor teaches, and returns its ID and the name it was given, trimmed. It may belong to an
// Organization that actor runs.
func (c *Catalog) CreateClass(ctx context.Context, actor Actor, name string, organization int64) (int64, string, error) {
	name, err := className(name)
	if err != nil {
		return 0, "", err
	}
	if organization != 0 && !actor.runs(organization) {
		return 0, "", ErrNotYourOrganization
	}
	var id int64
	err = c.pool.Write(ctx, func(q *db.Queries) (err error) {
		if id, err = q.CreateClass(ctx, db.CreateClassParams{Name: name, Key: strings.ToLower(name), OrganizationID: sql.NullInt64{Int64: organization, Valid: organization != 0}}); err != nil {
			return err
		}
		_, err = q.AddClassInstructor(ctx, db.AddClassInstructorParams{ClassID: id, PersonID: actor.ID})
		return err
	})
	return id, name, nameTaken(err)
}

// RenameClass renames the Class id and gives it to an Organization, 0 for none and nil for the one it has. It returns the
// Class as it is and as it was.
func (c *Catalog) RenameClass(ctx context.Context, id int64, name string, organization *int64) (is, was db.Class, err error) {
	if name, err = className(name); err != nil {
		return is, was, err
	}
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if was, err = getClass(ctx, q, id); err != nil {
			return err
		}
		is = was
		is.Name, is.Key = name, strings.ToLower(name)
		if organization != nil {
			is.OrganizationID = sql.NullInt64{Int64: *organization, Valid: *organization != 0}
			if o, err := q.GetOrganization(ctx, *organization); *organization != 0 && (err != nil || o.RetiredAt.Valid) {
				return db.NoRow(cmp.Or(err, sql.ErrNoRows), ErrNoOrganization)
			}
		}
		_, err = q.RenameClass(ctx, db.RenameClassParams{ID: id, Name: is.Name, Key: is.Key, OrganizationID: is.OrganizationID})
		return err
	})
	return is, was, nameTaken(err)
}

// DeleteClass deletes the Class id and returns its name. Its Assignments no longer reach its members
// through it; their other Classes, what they did and the Ranges they hold stay.
func (c *Catalog) DeleteClass(ctx context.Context, id int64) (string, error) {
	var name string
	err := c.pool.Write(ctx, func(q *db.Queries) (err error) {
		if name, err = q.DeleteClass(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return ErrNoClass
		}
		return err
	})
	return name, err
}

// getClass returns the Class id, or ErrNoClass.
func getClass(ctx context.Context, q *db.Queries, id int64) (db.Class, error) {
	co, err := q.GetClass(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return co, ErrNoClass
	}
	return co, err
}

// Place is what became of one person in a Class, for the audit line: whether they learn in it and teach it now, and
// whether they did before.
type Place struct {
	Email                            string // the person's
	Learns, Learned, Teaches, Taught bool
}

// SetLearner has the person learn in the Class id, or no more. Their other Classes stay as they are, and only this one's
// people are actor's to choose. Nobody learns in a Class they teach: they stop teaching it.
func (c *Catalog) SetLearner(ctx context.Context, actor db.Person, id, person int64, learns bool) (Place, error) {
	var m Place
	// The join and the receipts its prior work earns commit together, or neither does.
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		t, p, err := placing(ctx, q, actor, id, person)
		if err != nil {
			return err
		}
		m = Place{Email: p.Email, Learns: learns}
		if !learns {
			m.Learned, err = leave(ctx, q, p.ID, id)
			return err
		}
		if m.Taught, err = stopTeaching(ctx, q, t, actor, p.ID, id); err != nil {
			return err
		}
		m.Learned, err = join(ctx, q, p, id)
		return err
	})
	return m, err
}

// placing reads who teaches each Class, and the person whose place in the Class id actor, who must choose its people,
// changes.
func placing(ctx context.Context, q *db.Queries, actor db.Person, id, person int64) (teachers, db.Person, error) {
	if _, err := getClass(ctx, q, id); err != nil {
		return nil, db.Person{}, err
	}
	t, err := readTeachers(ctx, q)
	if err != nil {
		return nil, db.Person{}, err
	}
	if !t.choose(actor, id) {
		return nil, db.Person{}, ErrNotYours
	}
	p, err := q.GetPerson(ctx, person)
	return t, p, db.NoRow(err, ErrNoMember)
}

// SetInstructor has the person teach the Class id, or teach it no more. actor must choose who is in it. Whoever learned in
// it teaches it instead. The last one who teaches it stays, unless an Admin says so.
func (c *Catalog) SetInstructor(ctx context.Context, actor db.Person, id, person int64, teaches bool) (Place, error) {
	var m Place
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		t, p, err := placing(ctx, q, actor, id, person)
		if err != nil {
			return err
		}
		m = Place{Email: p.Email, Teaches: teaches, Taught: t.teaches(person, id)}
		if !teaches {
			m.Taught, err = stopTeaching(ctx, q, t, actor, person, id)
			return err
		}
		if p.Disabled || p.Deleting || !p.IsAdmin && !p.IsInstructor {
			return ErrNotStaff
		}
		if m.Learned, err = leave(ctx, q, person, id); err != nil {
			return err
		}
		_, err = q.AddClassInstructor(ctx, db.AddClassInstructorParams{ClassID: id, PersonID: person})
		return err
	})
	return m, err
}

// stopTeaching takes the person off who teaches the Class, and says whether they were on it, also while disabled or without
// the role. Only an Admin, who chooses for every Class, may leave it with no Instructor.
func stopTeaching(ctx context.Context, q *db.Queries, t teachers, actor db.Person, person, class int64) (bool, error) {
	if !actor.IsAdmin && t.teaches(person, class) && len(t[class]) == 1 {
		return false, ErrLastTeaches
	}
	n, err := q.RemoveClassInstructor(ctx, db.RemoveClassInstructorParams{ClassID: class, PersonID: person})
	return n > 0, err
}

// join has p learn in the Class, records what their prior work completes there, and says whether they were in it already.
// Nobody learns in a Class they teach, so one who taught it before they lost the role does not teach it again when they get
// it back.
func join(ctx context.Context, q *db.Queries, p db.Person, class int64) (bool, error) {
	if p.Deleting || p.LmsID.Valid {
		return false, ErrNoMember
	}
	if _, err := q.RemoveClassInstructor(ctx, db.RemoveClassInstructorParams{ClassID: class, PersonID: p.ID}); err != nil {
		return false, err
	}
	n, err := q.AddClassPerson(ctx, db.AddClassPersonParams{ClassID: class, PersonID: p.ID})
	if err != nil || n == 0 || p.InviteHash != nil { // whoever has never signed in has no work yet
		return n == 0, err
	}
	return false, recordReceipts(ctx, q, p.ID, localDay())
}

// leave has the person learn in the Class no more, and says whether they did.
func leave(ctx context.Context, q *db.Queries, person, class int64) (bool, error) {
	n, err := q.RemoveClassPerson(ctx, db.RemoveClassPersonParams{ClassID: class, PersonID: person})
	return n > 0, err
}

// members are the IDs of the Classes each person learns in.
type members map[int64][]int64

func readMembers(ctx context.Context, q *db.Queries) (members, error) {
	rows, err := q.ListClassMembers(ctx)
	out := members{}
	for _, r := range rows {
		out[r.ID] = append(out[r.ID], r.ClassID)
	}
	return out, err
}

// ClassIDs are the Classes each person learns in.
func (c *Catalog) ClassIDs(ctx context.Context) (map[int64][]int64, error) {
	return readMembers(ctx, db.Or(ctx, c.pool))
}

// ClassesOf are the Classes one person learns in.
func (c *Catalog) ClassesOf(ctx context.Context, person int64) ([]int64, error) {
	return db.Or(ctx, c.pool).ClassesOf(ctx, person)
}

// names are the names of the person's Classes, in order, from the names of every Class.
func (m members) names(person int64, class map[int64]string) []string {
	out := []string{}
	for _, id := range m[person] {
		out = append(out, class[id])
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return out
}
