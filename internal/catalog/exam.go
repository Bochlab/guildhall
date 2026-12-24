package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// exam is the Assignment through which the person sits the Exam slug: one whose days hold today (the latest made),
// else the one opening soonest, else the one that closed last. Nil when no Assignment gives it to them.
func (a access) exam(slug string) *db.Assignment {
	var now, next, last *db.Assignment
	for _, x := range a.exams[slug] {
		switch opens, closes := dayOf(x.OpensOn), dayOf(x.ClosesOn); {
		case opens != "" && closes != "" && open(opens, closes, a.v.Today):
			if now == nil || x.ID > now.ID {
				now = &x
			}
		case a.v.Today < opens:
			if next == nil || opens < dayOf(next.OpensOn) {
				next = &x
			}
		case last == nil || closes > dayOf(last.ClosesOn):
			last = &x
		}
	}
	return cmp.Or(now, next, last)
}

// Sitting is what one person did in an Exam through one Assignment: Submits by Range Unit key and when the last was,
// whether an Instructor ended it, and the sign-off once one is made.
type Sitting struct {
	Submits map[string]int
	Last    time.Time // the last Submit
	Ended   bool
	EndedAt time.Time
	EndedBy string
	// Result is passed or failed once an Instructor signed it off, with the Note they gave.
	Result, Note, SignedBy string
	SignedAt               time.Time
	// CourseID is the Course version the sitting is taken on, once it started; 0 before.
	CourseID      int64
	email, avatar string // who sits it, once it started
	insider       string // as exam_takes keeps it
}

// used reports whether Range Unit u had all its Submits, and usedAll whether every one of units had.
func (s Sitting) used(u api.CourseUnit) bool { return s.Submits[u.Key] >= max(u.Submits, 1) }

func (s Sitting) usedAll(units []api.CourseUnit) bool {
	for _, u := range units {
		if u.Kind == KindRange && !s.used(u) {
			return false
		}
	}
	return true
}

// sittings maps the Sittings through Assignment asg of person by Assignment and person; 0 for either means any.
func sittings(ctx context.Context, q *db.Queries, asg, person int64) (map[[2]int64]Sitting, error) {
	a, who := sql.NullInt64{Int64: asg, Valid: asg != 0}, db.Who(person)
	out := map[[2]int64]Sitting{}
	get := func(k [2]int64) Sitting {
		s, ok := out[k]
		if !ok {
			s = Sitting{Submits: map[string]int{}}
		}
		return s
	}
	subs, err := q.ListExamSubmits(ctx, db.ListExamSubmitsParams{OnlyAssignment: a, FromPerson: who.FromPerson, ToPerson: who.ToPerson})
	if err != nil {
		return nil, err
	}
	for _, x := range subs {
		k := [2]int64{x.AssignmentID, x.PersonID}
		s := get(k)
		s.Submits[x.Unit] = int(x.Submits)
		if x.LastAt.Time.After(s.Last) {
			s.Last = x.LastAt.Time
		}
		out[k] = s
	}
	takes, err := q.ListExamTakes(ctx, db.ListExamTakesParams{AssignmentID: a, FromPerson: who.FromPerson, ToPerson: who.ToPerson})
	if err != nil {
		return nil, err
	}
	for _, t := range takes {
		x := t.ExamTake
		k := [2]int64{x.AssignmentID, x.PersonID}
		s := get(k)
		s.Ended, s.EndedAt, s.EndedBy = x.EndedAt.Valid, x.EndedAt.Time, x.EndedBy
		s.Result, s.Note, s.SignedBy, s.SignedAt = x.Result, x.Note, x.SignedBy, x.SignedAt.Time
		s.CourseID, s.email, s.avatar, s.insider = x.CourseID.Int64, t.Email, t.Avatar, x.Insider
		out[k] = s
	}
	return out, nil
}

// Reasons nothing can be launched or submitted in an Exam. ExamReview and ExamSigned are also what a Submit that
// lost the race with the sitting ending or being signed off is refused with.
const (
	examScheduled = "Your Exam opens on %s; it cannot be taken before then."
	ExamReview    = "Your Exam is waiting for review: it takes no more launches or Submits."
	ExamSigned    = "Your Exam is signed off: it takes no more launches or Submits."
	examUndated   = "Your Exam has no days set: it can be taken once an Instructor gives its Assignment an open and close day."
)

// UsedSubmits says that a Range Unit of an Exam allowing n Submits has had them all.
func UsedSubmits(n int) string {
	if n == 1 {
		return "You have used this Range Unit's one Submit."
	}
	return fmt.Sprintf("You have used all %d Submits of this Range Unit.", n)
}

// examTake is a person's sitting of an Exam through Assignment a on today. It is ready for review once every Range
// Unit used its Submits, an Instructor ended it, or its close day passed, and passed or failed once signed off.
func examTake(a db.Assignment, today string, units []api.CourseUnit, s Sitting) api.ExamTake {
	t := api.ExamTake{AssignmentID: a.ID, OpensOn: dayOf(a.OpensOn), ClosesOn: dayOf(a.ClosesOn), State: "open"}
	if a.ClosesOn.Valid {
		end := closeOf(a.ClosesOn.Time)
		t.ClosesAt = &end
	}
	used := s.usedAll(units)
	switch {
	case s.Result != "":
		t.State, t.Note, t.Blocked = s.Result, s.Note, ExamSigned
	case t.OpensOn == "" || t.ClosesOn == "": // an Exam without days is closed
		t.State, t.Blocked = "scheduled", examUndated
	case today < t.OpensOn:
		t.State, t.Blocked = "scheduled", fmt.Sprintf(examScheduled, t.OpensOn)
	case used, s.Ended, today > t.ClosesOn:
		t.State, t.Blocked = "review", ExamReview
	}
	return t
}

// closeOf is the end of close day d where Guildhall runs, whose clock decides which day it is.
func closeOf(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, time.Local)
}

// inWindow reports whether today is one of the Exam's days, when its pages and Range Units show; never without days.
func inWindow(t *api.ExamTake, today string) bool {
	return t.OpensOn != "" && t.ClosesOn != "" && open(t.OpensOn, t.ClosesOn, today)
}

var (
	ErrNotExam         = errors.New("this Assignment is not of an Exam")
	ErrNotOnAssignment = errors.New("no such person on this Assignment")
	ErrExamEnded       = errors.New("this person's Exam was already ended")
)

// EndExam ends one person's sitting of an Exam through Assignment id early, by staff email: it is then ready for review.
func (c *Catalog) EndExam(ctx context.Context, id, personID int64, email string) error {
	q := db.Or(ctx, c.pool)
	a, err := q.GetAssignment(ctx, id)
	if err != nil {
		return db.NoRow(err, ErrNoAssignment)
	}
	if a.Kind != "course" {
		return ErrNotExam
	}
	sits, err := sittings(ctx, q, id, personID)
	if err != nil {
		return err
	}
	ver, err := q.GetCourse(ctx, examOn(a, sits[[2]int64{id, personID}]))
	if err != nil {
		return err
	} else if ver.Style != "exam" {
		return ErrNotExam
	}
	if _, err := q.GetAssignmentPerson(ctx, db.GetAssignmentPersonParams{AssignmentID: id, PersonID: personID}); err != nil {
		return db.NoRow(err, ErrNotOnAssignment)
	}
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		n, err := q.EndExam(ctx, db.EndExamParams{AssignmentID: id, PersonID: personID, EndedBy: email, CourseID: sql.NullInt64{Int64: ver.ID, Valid: true}})
		if err == nil && n == 0 {
			err = ErrExamEnded
		}
		if err != nil {
			return err
		}
		return c.endSitting(ctx, q, personID, ver.ID, id, 0)
	})
}

// units are a Course version's units.
func units(co db.Course) ([]api.CourseUnit, error) {
	us, err := Units(co.Units)
	if err != nil {
		return nil, fmt.Errorf("Course %s v%d: %w", co.Slug, co.Version, err)
	}
	return us, nil
}
