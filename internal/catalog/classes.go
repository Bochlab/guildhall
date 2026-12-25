package catalog

import (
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
	ErrNoClass     = errors.New("no such Class")
	ErrClassTaken  = errors.New("another Class has that name")
	ErrNoMember    = errors.New("no such person, or they are being deleted")
	ErrNotYours    = errors.New("only an Admin, or an Instructor of a Class, chooses who is in it")
	ErrNotStaff    = errors.New("only an Instructor or an Admin can teach a Class")
	ErrLastTeaches = errors.New("nobody else teaches this Class: add another Instructor first")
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
		t[r.ClassID] = append(t[r.ClassID], api.ClassMember{ID: r.ID, Email: r.Email, Avatar: r.Avatar})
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
	out := make([]api.Class, 0, len(rows))
	for _, r := range rows {
		co := api.Class{ID: r.ID, Name: r.Name, Yours: t.choose(p, r.ID), Instructors: t.of(r.ID), Members: []api.ClassMember{}, Assigned: []api.ClassAssignment{}}
		for _, m := range ms {
			if m.ClassID == r.ID {
				co.Members = append(co.Members, api.ClassMember{ID: m.ID, Email: m.Email, Avatar: m.Avatar})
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
	rows, err := db.Or(ctx, c.pool).ListClasses(ctx)
	out := make(map[int64]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// CreateClass makes a Class that actor teaches, and returns its ID and the name it was given, trimmed.
func (c *Catalog) CreateClass(ctx context.Context, actor db.Person, name string) (int64, string, error) {
	name, err := className(name)
	if err != nil {
		return 0, "", err
	}
	var id int64
	err = c.pool.Write(ctx, func(q *db.Queries) (err error) {
		if id, err = q.CreateClass(ctx, db.CreateClassParams{Name: name, Key: strings.ToLower(name)}); err != nil {
			return err
		}
		_, err = q.AddClassInstructor(ctx, db.AddClassInstructorParams{ClassID: id, PersonID: actor.ID})
		return err
	})
	return id, name, nameTaken(err)
}

// RenameClass renames the Class id, and returns its new name and the name it had.
func (c *Catalog) RenameClass(ctx context.Context, id int64, name string) (string, string, error) {
	name, err := className(name)
	if err != nil {
		return "", "", err
	}
	q := db.Or(ctx, c.pool)
	cur, err := getClass(ctx, q, id)
	if err != nil {
		return "", "", err
	}
	n, err := q.RenameClass(ctx, db.RenameClassParams{ID: id, Name: name, Key: strings.ToLower(name)})
	if err == nil && n == 0 {
		err = ErrNoClass
	}
	return name, cur.Name, nameTaken(err)
}

// DeleteClass deletes the Class id and returns its name. Its members are left in none, and its Assignments no
// longer reach them; what they did and the Ranges they hold stay.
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

// Move is one person put in a Class, for the audit line.
type Move struct {
	Email string // the person's
	Name  string // the Class's, empty for none
	Was   int64  // the Class they left, 0 for none
	// Teaches is whether they teach the Class now, and Taught whether they did before.
	Teaches, Taught bool
}

// SetClass has the person learn in the Class classID, out of any other, or in none when classID is 0. actor must choose who
// is in the Class they come to and in the one they leave. Nobody learns in a Class they teach: they stop teaching it.
func (c *Catalog) SetClass(ctx context.Context, actor db.Person, person, classID int64) (Move, error) {
	var m Move
	// The join and the receipts its prior work earns commit together, or neither does.
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		p, err := q.GetPerson(ctx, person)
		if err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		var to, from db.Class
		if classID != 0 {
			if to, err = getClass(ctx, q, classID); err != nil {
				return err
			}
		}
		if p.ClassID.Valid {
			if from, err = getClass(ctx, q, p.ClassID.Int64); err != nil {
				return err
			}
		}
		t, err := readTeachers(ctx, q)
		if err != nil {
			return err
		}
		if classID != 0 && !t.choose(actor, classID) || from.ID != 0 && !t.choose(actor, from.ID) {
			return ErrNotYours
		}
		m = Move{Email: p.Email, Name: to.Name, Was: from.ID}
		if m.Taught, err = stopTeaching(ctx, q, t, actor, p.ID, classID); err != nil {
			return err
		}
		return join(ctx, q, p, classID)
	})
	return m, err
}

// SetInstructor has the person teach the Class id, or teach it no more. actor must choose who is in it. Whoever learned in
// it teaches it instead. The last one who teaches it stays, unless an Admin says so.
func (c *Catalog) SetInstructor(ctx context.Context, actor db.Person, id, person int64, teaches bool) (Move, error) {
	var m Move
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		co, err := getClass(ctx, q, id)
		if err != nil {
			return err
		}
		t, err := readTeachers(ctx, q)
		if err != nil {
			return err
		}
		if !t.choose(actor, id) {
			return ErrNotYours
		}
		p, err := q.GetPerson(ctx, person)
		if err != nil {
			return db.NoRow(err, ErrNoMember)
		}
		m = Move{Email: p.Email, Name: co.Name, Teaches: teaches, Taught: t.teaches(person, id)}
		if !teaches {
			m.Taught, err = stopTeaching(ctx, q, t, actor, person, id)
			return err
		}
		if p.Disabled || p.Deleting || !p.IsAdmin && !p.IsInstructor {
			return ErrNotStaff
		}
		if p.ClassID.Int64 == id {
			m.Was = id
			if err := join(ctx, q, p, 0); err != nil {
				return err
			}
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

// join puts p in the Class, or in none when it is 0, and records what their prior work completes there. Nobody learns in a
// Class they teach, so one who taught it before they lost the role does not teach it again when they get it back.
func join(ctx context.Context, q *db.Queries, p db.Person, classID int64) error {
	if _, err := q.RemoveClassInstructor(ctx, db.RemoveClassInstructorParams{ClassID: classID, PersonID: p.ID}); err != nil {
		return err
	}
	n, err := q.SetPersonClass(ctx, db.SetPersonClassParams{ID: p.ID, ClassID: sql.NullInt64{Int64: classID, Valid: classID != 0}})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoMember
	}
	if classID == 0 || p.InviteHash != nil { // whoever has never signed in has no work yet
		return nil
	}
	return recordReceipts(ctx, q, p.ID, localDay())
}
