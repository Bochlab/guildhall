package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

var (
	ErrNoClass    = errors.New("no such Class")
	ErrClassTaken = errors.New("another Class has that name")
	ErrNoMember   = errors.New("no such person, or they are being deleted")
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

// Classes lists every Class by name, each with its members.
func (c *Catalog) Classes(ctx context.Context) ([]api.Class, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListClasses(ctx)
	if err != nil {
		return nil, err
	}
	ms, err := q.ListClassMembers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]api.Class, 0, len(rows))
	for _, r := range rows {
		co := api.Class{ID: r.ID, Name: r.Name, Members: []api.ClassMember{}}
		for _, m := range ms {
			if m.ClassID == r.ID {
				co.Members = append(co.Members, api.ClassMember{ID: m.ID, Email: m.Email, Avatar: m.Avatar})
			}
		}
		out = append(out, co)
	}
	return out, nil
}

// CreateClass makes a Class and returns its ID and the name it was given, trimmed.
func (c *Catalog) CreateClass(ctx context.Context, name string) (int64, string, error) {
	name, err := className(name)
	if err != nil {
		return 0, "", err
	}
	id, err := db.Or(ctx, c.pool).CreateClass(ctx, db.CreateClassParams{Name: name, Key: strings.ToLower(name)})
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
}

// SetClass puts the person in the Class classID, out of any other, or in none when classID is 0.
func (c *Catalog) SetClass(ctx context.Context, person, classID int64) (Move, error) {
	var m Move
	// The join and the receipts its prior work earns commit together, or neither does.
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if classID != 0 {
			co, err := getClass(ctx, q, classID)
			if err != nil {
				return err
			}
			m.Name = co.Name
		}
		p, err := q.GetPerson(ctx, person)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if n, err := q.SetPersonClass(ctx, db.SetPersonClassParams{ID: person, ClassID: sql.NullInt64{Int64: classID, Valid: classID != 0}}); err != nil {
			return err
		} else if n == 0 {
			return ErrNoMember
		}
		m.Email, m.Was = p.Email, p.ClassID.Int64
		if classID == 0 {
			return nil
		}
		return recordReceipts(ctx, q, person, localDay())
	})
	return m, err
}
