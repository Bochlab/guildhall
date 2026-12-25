package ranges

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/db"
)

// Erasing a person is deleting them with their records: the foreign keys to people take every row that is theirs, and
// erase takes their email out of what they made or decided that others still use. The Ludus user goes first, as in every
// deletion (deleteLudusUser), so a Ludus that is away leaves the person there, disabled, until it answers.

var (
	ErrErasingRange  = errors.New("this person still has a Range: destroy it first, and erase them once it is gone")
	ErrErasingSubmit = errors.New("a Submit of this person is still being graded: erase them once it is")
	ErrNotTheirEmail = errors.New("type the person's email exactly, to be sure it is them you erase")
)

// ErasePerson erases a disabled person: email is what the Admin typed to confirm it. A job ends it, once their Ludus user
// is gone.
func (r *Ranges) ErasePerson(ctx context.Context, personID int64, email string) error {
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		p, err := q.GetPerson(ctx, personID)
		switch {
		case err != nil:
			return db.NoRow(err, ErrNoPerson)
		case !strings.EqualFold(strings.TrimSpace(email), p.Email):
			return ErrNotTheirEmail
		case !p.Disabled:
			return ErrNotDisabled
		}
		if err := eraseWaits(ctx, q, personID); err != nil {
			return err
		}
		if err := q.MarkPersonErasing(ctx, personID); err != nil {
			return err
		}
		if p.LudusUserID.Valid { // now, as the job forgets it before it erases the rest
			if err := q.EraseLudusUserFromAudit(ctx, db.EraseLudusUserFromAuditParams{LudusUser: p.LudusUserID.String, Gone: "ludus_user:" + db.Erased}); err != nil {
				return err
			}
		}
		return r.jobs.Add(ctx, q, jobLudusUser, personID)
	})
}

// eraseWaits is why a person cannot be erased yet, nil when nothing of theirs is under way.
func eraseWaits(ctx context.Context, q *db.Queries, person int64) error {
	n, err := q.PersonBusy(ctx, person)
	switch {
	case err != nil:
		return err
	case n.Ranges > 0:
		return ErrErasingRange
	case n.Submits > 0:
		return ErrErasingSubmit
	}
	return nil
}

// erase takes p's name out of every row that stays, in the transaction that removes them.
func erase(ctx context.Context, q *db.Queries, p db.Person) error {
	byKey := p.Email + " (API key)"
	rows, err := q.CommitsNaming(ctx, p.Email)
	if err != nil {
		return err
	}
	for _, v := range rows {
		all := strings.Split(v.CommitEmails, "\n")
		for i, e := range all {
			if e == p.Email {
				all[i] = db.Erased
			}
		}
		if err := q.SetCommitEmails(ctx, db.SetCommitEmailsParams{ID: v.ID, CommitEmails: strings.Join(slices.Compact(all), "\n")}); err != nil {
			return err
		}
	}
	return errors.Join(
		q.EraseFromAssignments(ctx, db.EraseFromAssignmentsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromExams(ctx, db.EraseFromExamsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromDesigns(ctx, db.EraseFromDesignsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromCourses(ctx, db.EraseFromCoursesParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromSources(ctx, db.EraseFromSourcesParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromRevisions(ctx, db.EraseFromRevisionsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromReleases(ctx, db.EraseFromReleasesParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromComments(ctx, db.EraseFromCommentsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromReports(ctx, db.EraseFromReportsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromTestRuns(ctx, db.EraseFromTestRunsParams{Email: p.Email, Gone: db.Erased}),
		q.EraseFromAudit(ctx, db.EraseFromAuditParams{Email: p.Email, ByKey: byKey[:min(len(byKey), 254)], Gone: db.Erased, Target: fmt.Sprintf("person:%d", p.ID)}),
		q.DeleteRecordExports(ctx),
	)
}

// EraseLeaves is what erasing person would leave, without their name, and why they cannot be erased now, or "".
func (r *Ranges) EraseLeaves(ctx context.Context, person int64) (made db.PersonMadeRow, waits string, err error) {
	q := db.New(r.pool)
	p, err := q.GetPerson(ctx, person)
	if err != nil {
		return made, "", db.NoRow(err, ErrNoPerson)
	}
	if made, err = q.PersonMade(ctx, db.PersonMadeParams{PersonID: person, Email: p.Email}); err != nil {
		return made, "", err
	}
	switch err := eraseWaits(ctx, q, person); {
	case errors.Is(err, ErrErasingRange), errors.Is(err, ErrErasingSubmit):
		return made, err.Error(), nil
	default:
		return made, "", err
	}
}
