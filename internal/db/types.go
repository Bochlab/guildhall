package db

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// The values the engines keep differently, or have no type for (schema/0001_start.sql).

// Time is a moment, or none. SQLite keeps it as microseconds since 1970, Postgres as a timestamptz.
type Time struct {
	Time  time.Time
	Valid bool
}

// At is the moment t.
func At(t time.Time) Time { return Time{Time: t, Valid: true} }

func (t Time) Value() (driver.Value, error) {
	if !t.Valid {
		return nil, nil
	}
	return t.Time.UTC().Truncate(time.Microsecond), nil
}

func (t *Time) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*t = Time{}
	case time.Time:
		*t = At(v.UTC())
	case int64:
		*t = At(time.UnixMicro(v).UTC())
	default:
		return fmt.Errorf("a time cannot be read from %T", src)
	}
	return nil
}

// Date is a day, or none, kept as YYYY-MM-DD.
type Date struct {
	Time  time.Time
	Valid bool
}

func (d Date) Value() (driver.Value, error) {
	if !d.Valid {
		return nil, nil
	}
	return d.Time.Format(time.DateOnly), nil
}

func (d *Date) Scan(src any) error {
	*d = Date{}
	s, err := text(src)
	if err != nil || s == "" {
		return err
	}
	t, err := time.Parse(time.DateOnly, s)
	*d = Date{Time: t, Valid: err == nil}
	return err
}

func text(src any) (string, error) {
	switch v := src.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	}
	return "", fmt.Errorf("text cannot be read from %T", src)
}

// JSON is a JSON value, nil for none.
type JSON []byte

func (j JSON) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return string(j), nil
}

func (j *JSON) Scan(src any) error {
	s, err := text(src)
	*j = nil
	if src != nil {
		*j = JSON(s)
	}
	return err
}

// Strings and IDs are lists, kept as JSON; none is an empty list.
type (
	Strings []string
	IDs     []int64
)

func (l Strings) Value() (driver.Value, error) { return list(l) }
func (l *Strings) Scan(src any) error          { return scanList(src, l) }
func (l IDs) Value() (driver.Value, error)     { return list(l) }
func (l *IDs) Scan(src any) error              { return scanList(src, l) }

func list[E any, L ~[]E](l L) (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(l)
	return string(b), err
}

func scanList[E any, L ~[]E](src any, l *L) error {
	*l = nil
	if src == nil {
		return nil // of a row that is not there
	}
	*l = L{}
	s, err := text(src)
	if err != nil || s == "" {
		return err
	}
	return json.Unmarshal([]byte(s), l)
}

// In is a list for a query that asks whether a value is in it: strpos(@list, '//' || value || '//') > 0. No value Guildhall
// asks for so (IDs, slugs, paths in a package) holds "//". It reads the whole table, which both engines do the same way:
// 33 ms on SQLite and 63 ms on Postgres to assign 2,000 of 2,000 people, under 5 ms for a few.
func In[E int64 | int32 | string](list []E) string {
	if len(list) == 0 {
		return ""
	}
	var b strings.Builder
	for _, e := range list {
		fmt.Fprint(&b, "//", e)
	}
	return b.String() + "//"
}

// People are the persons a query is about: one, or everyone. It is a range, as a database reads that by its index either
// way.
type People struct{ FromPerson, ToPerson int64 }

// Who is one person, or everyone when it is 0.
func Who(person int64) People {
	if person == 0 {
		return People{0, math.MaxInt64}
	}
	return People{person, person}
}

// Erased stands where the email of an erased person was (internal/ranges/erase.go). It is no email, so nobody can ever sign
// in as it.
const Erased = "erased person"
