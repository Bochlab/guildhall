package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// sitter is one person's sitting of an Exam through one Assignment, as it stands on today.
type sitter struct {
	asg    db.Assignment
	co     db.Course // the Exam version the sitting is taken on
	units  []api.CourseUnit
	person db.ListAssignmentPeopleRow
	sit    Sitting
	take   api.ExamTake
	// insider is what the person is, was or did that let them read the answers, to go after their name; empty for none.
	insider string
}

// couldRead is insider as the signer is told it.
func (x sitter) couldRead() string {
	switch {
	case x.insider == "":
		return ""
	case strings.HasSuffix(x.insider, "this Exam"):
		return x.insider + " and could read its answers"
	}
	return x.insider + " and could read this Exam's answers"
}

// markInsiders sets insider on each of xs, by the roles they truly have, whatever role they work in, those they had
// since the sitting began, and a hand in the Exam. A signed-off sitting keeps what its signer was told.
func markInsiders(ctx context.Context, q *db.Queries, xs []sitter) error {
	if len(xs) == 0 {
		return nil
	}
	staff, err := q.ListStaff(ctx)
	if err != nil {
		return err
	}
	role := map[int64]string{}
	for _, p := range staff {
		switch {
		case p.IsAdmin:
			role[p.ID] = "is an Admin"
		case p.IsInstructor:
			role[p.ID] = "is an Instructor"
		default:
			role[p.ID] = "is an Author"
		}
	}
	rows, err := q.ListExamMakers(ctx, sql.NullInt64{Int64: xs[0].co.ID, Valid: len(xs) == 1})
	if err != nil {
		return err
	}
	made := map[int64][]db.ListExamMakersRow{} // by Exam version
	for _, m := range rows {
		made[m.CourseID] = append(made[m.CourseID], m)
	}
	for i := range xs {
		x := &xs[i]
		if x.insider = x.sit.insider; x.sit.Result != "" {
			continue
		}
		x.insider = cmp.Or(role[x.person.ID], x.insider)
		if slices.ContainsFunc(made[x.co.ID], func(m db.ListExamMakersRow) bool {
			return m.Person == x.person.ID || m.Email == x.person.Email || slices.Contains(strings.Split(m.CommitEmails, "\n"), x.person.Email)
		}) {
			switch {
			case x.insider == "":
				x.insider = "helped to make this Exam"
			case x.insider == role[x.person.ID]:
				x.insider += " who helped to make this Exam"
			}
		}
	}
	return nil
}

// sitters is every person's sitting of every Exam an Assignment gives them, on today, and of everyone who started
// one through an Assignment that no longer reaches them.
func sitters(ctx context.Context, q *db.Queries, today string) ([]sitter, error) {
	asgs, err := q.ListAssignments(ctx)
	if err != nil {
		return nil, err
	}
	people, err := q.ListAssignmentPeople(ctx)
	if err != nil {
		return nil, err
	}
	courses, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	sits, err := sittings(ctx, q, 0, 0)
	if err != nil {
		return nil, err
	}
	reach := map[int64][]db.ListAssignmentPeopleRow{} // by Assignment
	on := map[[2]int64]bool{}
	for _, p := range people {
		reach[p.AssignmentID] = append(reach[p.AssignmentID], p)
		on[[2]int64{p.AssignmentID, p.ID}] = true
	}
	for k, s := range sits {
		if !on[k] && s.email != "" {
			reach[k[0]] = append(reach[k[0]], db.ListAssignmentPeopleRow{AssignmentID: k[0], ID: k[1], Email: s.email, Avatar: s.avatar})
		}
	}
	byID := map[int64]db.Course{}
	for _, co := range courses {
		byID[co.ID] = co
	}
	parsed := map[int64][]api.CourseUnit{}
	var out []sitter
	for _, a := range asgs {
		if a.Kind != "course" {
			continue
		}
		for _, p := range reach[a.ID] {
			s := sits[[2]int64{a.ID, p.ID}]
			co, ok := byID[examOn(a, s)]
			if !ok || co.Style != "exam" {
				continue
			}
			us, ok := parsed[co.ID]
			if !ok {
				if us, err = units(co); err != nil {
					return nil, err
				}
				parsed[co.ID] = us
			}
			out = append(out, sitter{asg: a, co: co, units: us, person: p, sit: s, take: examTake(a, today, us, s)})
		}
	}
	return out, nil
}

// review is the sitting as the Reviews page lists it: ready since the first of what made it ready.
func (x sitter) review(today string) api.Review {
	r := api.Review{AssignmentID: x.asg.ID, PersonID: x.person.ID, Email: x.person.Email, Avatar: x.person.Avatar, Course: x.co.Slug,
		CourseID: x.co.ID, Title: x.co.Title, OpensOn: x.take.OpensOn, ClosesOn: x.take.ClosesOn, CouldRead: x.couldRead()}
	for _, u := range x.units {
		if u.Kind == KindRange {
			r.Submits += x.sit.Submits[u.Key]
			r.SubmitsAllowed += max(u.Submits, 1)
		}
	}
	ready := func(at time.Time, why string) {
		if r.Why == "" || at.Before(r.ReadyAt) {
			r.ReadyAt, r.Why = at, why
		}
	}
	if x.sit.usedAll(x.units) {
		ready(x.sit.Last, "submits")
	}
	if x.sit.Ended {
		ready(x.sit.EndedAt, "ended")
		r.EndedBy = x.sit.EndedBy
	}
	if r.ClosesOn != "" && today > r.ClosesOn {
		ready(closeOf(x.asg.ClosesOn.Time), "closed")
	}
	return r
}

// ExamReviews lists every sitting of an Exam ready for review and not yet signed off, on today, the oldest first.
func (c *Catalog) ExamReviews(ctx context.Context, today string) ([]api.Review, error) {
	q := db.Or(ctx, c.pool)
	xs, err := sitters(ctx, q, today)
	if err != nil {
		return nil, err
	}
	xs = slices.DeleteFunc(xs, func(x sitter) bool { return x.take.State != "review" })
	if err := markInsiders(ctx, q, xs); err != nil {
		return nil, err
	}
	out := []api.Review{}
	for _, x := range xs {
		out = append(out, x.review(today))
	}
	slices.SortStableFunc(out, func(a, b api.Review) int { return a.ReadyAt.Compare(b.ReadyAt) })
	return out, nil
}

// WaitingReviews counts what ExamReviews lists.
func (c *Catalog) WaitingReviews(ctx context.Context, today string) (n int, err error) {
	rows, err := db.Or(ctx, c.pool).CountReviews(ctx, today)
	for _, r := range rows {
		over := r.Ended
		if !over { // no unit takes more Submits than it allows, so all are used once the sum is
			us, err := units(db.Course{Slug: r.Slug, Version: r.Version, Units: r.Units})
			if err != nil {
				return 0, err
			}
			allowed := 0
			for _, u := range us {
				if u.Kind == KindRange {
					allowed += max(u.Submits, 1)
				}
			}
			over = int(r.Submits) >= allowed
		}
		if over {
			n += int(r.Sittings)
		}
	}
	return n, err
}

var (
	ErrNoReview  = errors.New("no such person sitting an Exam through this Assignment")
	ErrNotReady  = errors.New("this Exam is not ready for review yet: the person is still taking it")
	ErrOwnExam   = errors.New("you sat this Exam yourself, so another Instructor or an Admin signs it off")
	ErrSignedOff = errors.New("this Exam is already signed off, and a sign-off is final; for a retake, make a new Assignment")
	ErrGrading   = errors.New("Guildhall is still grading an Attempt of this Exam: sign it off once every Attempt is graded")
)

var (
	ErrBadResult   = errors.New("a sign-off is passed or failed")
	ErrNoteTooLong = fmt.Errorf("a sign-off note is at most %d characters", maxNote)
)

const maxNote = 2000

// UnsubmittedError refuses to pass an Exam with a Range Unit that has no Attempt: a pass stands on one per unit.
type UnsubmittedError struct{ Unit string }

func (e UnsubmittedError) Error() string {
	return fmt.Sprintf("%s has no Submit, so this Exam can only be failed.", e.Unit)
}

// SignOff decides one person's Exam given through Assignment id, by the staff member signer with this email, once it is
// ready for review on today. Passed writes the pass of each Range Unit on its best Attempt through the Assignment, which
// earns that Attempt's XP, and so the Course pass; either way each Range Unit gets one signed record. The statements say
// it apart: one about the Exam is the decision, with the points of all units, and each unit's is its own best Attempt.
// What is open in the sitting ends. It is final. It returns why the person could read the answers, as the review said.
func (c *Catalog) SignOff(ctx context.Context, id, personID int64, today string, d api.SignOff, signer int64, email string) (couldRead string, err error) {
	if d.Result != "passed" && d.Result != "failed" {
		return "", ErrBadResult
	}
	if utf8.RuneCountInString(d.Note) > maxNote {
		return "", ErrNoteTooLong
	}
	d.Note = strings.TrimSpace(d.Note)
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		x, err := sitterOf(ctx, q, id, personID, today)
		switch {
		case err != nil:
			return err
		case x.sit.Result != "":
			return ErrSignedOff
		case x.take.State != "review":
			return ErrNotReady
		}
		if err := maySignOff(ctx, q, personID, signer); err != nil {
			return err
		}
		rows, err := q.ListAttempts(ctx, db.ListAttemptsParams{PersonID: personID, Course: x.co.Slug})
		if err != nil {
			return err
		}
		// The best Attempt at each unit through this Assignment: passed, then the most points, then the latest.
		best := map[string]db.Attempt{}
		for _, r := range rows {
			a := r.Attempt
			if !a.AssignmentID.Valid || a.AssignmentID.Int64 != id {
				continue
			}
			if !a.GradedAt.Valid {
				return ErrGrading
			}
			if a.GivenBack {
				continue // as if never submitted
			}
			b, ok := best[a.Unit]
			if !ok || cmp.Or(cmpBool(a.Passed, b.Passed), cmp.Compare(a.Points, b.Points), cmp.Compare(a.ID, b.ID)) > 0 {
				best[a.Unit] = a
			}
		}
		passed := d.Result == "passed"
		var points, total int32
		for _, u := range x.units {
			if u.Kind != KindRange {
				continue
			}
			a, ok := best[u.Key]
			if !ok && passed {
				return UnsubmittedError{u.Title}
			}
			if !ok { // no points of those it had
				for _, k := range u.Checks {
					a.Total += int32(k.Points)
				}
			}
			points, total = points+a.Points, total+a.Total
		}
		couldRead = x.couldRead()
		if n, err := q.SignOffExam(ctx, db.SignOffExamParams{AssignmentID: id, PersonID: personID, Result: d.Result, Note: d.Note, SignedBy: email,
			CourseID: sql.NullInt64{Int64: x.co.ID, Valid: true}, Insider: x.insider}); err != nil {
			return err
		} else if n == 0 {
			return ErrSignedOff
		}
		decision, err := c.decide(ctx, q, personID, x.co.ID, id, signer, points, total, passed)
		if err != nil {
			return err
		}
		if !passed {
			decision = ""
		}
		for _, u := range x.units {
			if u.Kind != KindRange {
				continue
			}
			rec := db.InsertExamRecordParams{PersonID: personID, Course: x.co.Slug, CourseID: x.co.ID, Unit: u.Key, Passed: passed}
			if a, ok := best[u.Key]; ok {
				rec.Points, rec.Total = a.Points, a.Total
				if passed {
					if err := q.PassUnit(ctx, db.PassUnitParams{PersonID: personID, Course: a.Course, Unit: a.Unit, AttemptID: a.ID}); err != nil {
						return err
					}
				}
			}
			if err := q.InsertExamRecord(ctx, rec); err != nil {
				return err
			}
			if err := c.record(ctx, q, result{person: personID, version: x.co.ID, sitting: id, unit: u.Key,
				points: rec.Points, total: rec.Total, passed: best[u.Key].Passed, signedOff: decision}); err != nil {
				return err
			}
		}
		return c.endSitting(ctx, q, personID, x.co.ID, id, 0)
	})
	return couldRead, err
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// sitterOf is the person's sitting of the Exam given through Assignment id, on today: someone it reaches, or who
// started a sitting through it.
func sitterOf(ctx context.Context, q *db.Queries, id, personID int64, today string) (sitter, error) {
	a, err := q.GetAssignment(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && a.Kind != "course") {
		return sitter{}, ErrNoReview
	} else if err != nil {
		return sitter{}, err
	}
	p, err := q.GetAssignmentPerson(ctx, db.GetAssignmentPersonParams{AssignmentID: id, PersonID: personID})
	if err != nil {
		return sitter{}, db.NoRow(err, ErrNoReview)
	}
	sits, err := sittings(ctx, q, id, personID)
	if err != nil {
		return sitter{}, err
	}
	s := sits[[2]int64{id, personID}]
	co, err := q.GetCourse(ctx, examOn(a, s))
	if err != nil {
		return sitter{}, err
	} else if co.Style != "exam" {
		return sitter{}, ErrNoReview
	}
	us, err := units(co)
	if err != nil {
		return sitter{}, err
	}
	xs := []sitter{{asg: a, co: co, units: us, person: db.ListAssignmentPeopleRow{AssignmentID: id, ID: p.ID, Email: p.Email, Avatar: p.Avatar},
		sit: s, take: examTake(a, today, us, s)}}
	err = markInsiders(ctx, q, xs)
	return xs[0], err
}

// maySignOff refuses signer the Exam they sat themselves (ErrOwnExam), whatever role they work in, unless the install
// does without a second person.
func maySignOff(ctx context.Context, q *db.Queries, personID, signer int64) error {
	if personID != signer {
		return nil
	}
	s, err := q.GetSettings(ctx)
	if err == nil && s.SecondPerson {
		err = ErrOwnExam
	}
	return err
}

// ExamReview is one person's sitting of the Exam given through Assignment id, ready for review or signed off, with
// every Attempt made through it. It holds the answers and what each Check found, so it is for staff only.
func (c *Catalog) ExamReview(ctx context.Context, id, personID int64, today string, viewer int64) (api.ExamReview, error) {
	q := db.Or(ctx, c.pool)
	x, err := sitterOf(ctx, q, id, personID, today)
	if err != nil {
		return api.ExamReview{}, err
	}
	if x.take.State != "review" && x.sit.Result == "" {
		return api.ExamReview{}, ErrNotReady
	}
	who, err := q.GetPerson(ctx, personID)
	if err != nil {
		return api.ExamReview{}, err
	}
	ta, err := attemptsOf(ctx, q, x.co, who, true, func(a db.Attempt) bool { return a.AssignmentID.Valid && a.AssignmentID.Int64 == id })
	if err != nil {
		return api.ExamReview{}, err
	}
	out := api.ExamReview{Review: x.review(today), Result: x.sit.Result, Note: x.sit.Note, SignedBy: x.sit.SignedBy, Units: ta.Units}
	if x.sit.Result != "" {
		out.SignedAt = &x.sit.SignedAt
	} else if err := maySignOff(ctx, q, personID, viewer); errors.Is(err, ErrOwnExam) {
		out.WhyNot = err.Error()
	} else if err != nil {
		return api.ExamReview{}, err
	}
	return out, nil
}
