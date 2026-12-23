package ranges

import (
	"context"
	"errors"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// Ready reports whether the app's database answers.
func (r *Ranges) Ready(ctx context.Context) error {
	_, err := db.New(r.pool).Ready(ctx)
	return err
}

// Engine names the database in use.
func (r *Ranges) Engine() string {
	if r.pool.Postgres() {
		return "Postgres"
	}
	return "SQLite"
}

// Work is what the background work holds now, in totals only. Ages are in seconds; 0 when nothing waits.
type Work struct {
	JobsWaiting, JobsOldest     int64 // jobs due and not yet taken
	GradesWaiting, GradesFailed int64 // ungraded Attempts with a live grade job, and without one
	GradesOldest                int64 // of both
	GradesBack                  int64 // Attempts given back in the last seven days
	// Exams are the Exam Submits, as "person, course/unit", that wait over an hour or for staff: no time limit ends them.
	Exams []string
}

// Work reads the totals of the background work. An ungraded Attempt without a grade job failed for good.
func (r *Ranges) Work(ctx context.Context) (Work, error) {
	n, waited, err := r.jobs.Waiting(ctx)
	if err != nil {
		return Work{}, err
	}
	q, now := db.New(r.pool), time.Now()
	g, err := q.CountUngraded(ctx, db.At(now.AddDate(0, 0, -7)))
	if err != nil {
		return Work{}, err
	}
	w := Work{JobsWaiting: int64(n), JobsOldest: int64(waited.Seconds()), GradesWaiting: g.Waiting - g.Failed, GradesFailed: g.Failed, GradesBack: g.Back}
	if g.Oldest.Valid {
		w.GradesOldest = max(0, int64(now.Sub(g.Oldest.Time).Seconds()))
	}
	exams, err := q.LateExamSubmits(ctx, db.LateExamSubmitsParams{Note: waitStaff, Before: db.At(now.Add(-time.Hour))})
	for _, x := range exams {
		w.Exams = append(w.Exams, x.Email+", "+x.Course+"/"+x.Unit)
	}
	return w, err
}

// ErrNoAction is RunNow's answer for an action it does not know.
var ErrNoAction = errors.New("no such recovery action")

// maxRegrade bounds how many failed grades one Grade again puts back.
const maxRegrade = 100

// RunNow runs a safe recovery action and returns how many jobs it queued. grades queues a grade job for each
// Attempt still ungraded with none: grading an Attempt twice changes nothing, as only an ungraded one is graded.
func (r *Ranges) RunNow(ctx context.Context, action string) (int, error) {
	if action != "grades" {
		return 0, ErrNoAction
	}
	return r.regrade(ctx)
}

func (r *Ranges) regrade(ctx context.Context) (n int, err error) {
	return n, r.pool.Write(ctx, func(q *db.Queries) error {
		ids, err := q.ListUngraded(ctx, maxRegrade)
		n = len(ids)
		if err != nil {
			return err
		}
		return r.jobs.Add(ctx, q, jobGrade, ids...)
	})
}
