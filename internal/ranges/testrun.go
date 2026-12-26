package ranges

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
)

// A test run of a Range Unit grades its Checks twice on one real Range: as soon as it is deployed, when every Check
// must fail, and after the Author did their solution there, when every Check must pass. It is no Attempt and touches no
// record. Its states: launching, grading, solve (it waits for the solution), passed, failed.

const (
	maxTests    = 2                // test Ranges one person holds at once
	lookFor     = 30 * time.Minute // that a test's Range stays once the test ended
	findWhy     = 2 * time.Hour    // that it stays when the test failed: finding out why takes longer
	solveWithin = 24 * time.Hour   // of its launch, a test whose solution nobody does is given up
)

// ErrNoTestRun refuses a test run that is not there, or not waiting for a solution.
var ErrNoTestRun = errors.New("this test run is not waiting for a solution")

// ErrOthersTest refuses a solution of someone else's test run.
var ErrOthersTest = errors.New("whoever started a test run, or an Admin, does its solution and has it graded")

// courseUnit is the Range Unit a Range belongs to; a test run's Range belongs to none.
func courseUnit(u Unit) string {
	if u.Course == "" {
		return ""
	}
	return u.Key
}

// OwnTest reports whether Range id is one p launched to test a release.
func (r *Ranges) OwnTest(ctx context.Context, p db.Person, id int64) (bool, error) {
	row, err := db.New(r.pool).GetRange(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return row.TestOf != 0 && row.PersonID == p.ID, err
}

// endLook lets the Range of a test that ended go once its Author had time to look at it.
func (r *Ranges) endLook(ctx context.Context, q *db.Queries, id int64, stays time.Duration) error {
	return q.EndLook(ctx, db.EndLookParams{ID: id, Until: db.At(r.cfg.Now().Add(stays))})
}

// endLooks does so for the tests given up: their release went on without them, or a newer test of the unit began.
func (r *Ranges) endLooks(ctx context.Context, now time.Time) error {
	until := db.At(now.Add(lookFor))
	if any, err := db.New(r.pool).AnyLook(ctx, until); err != nil || !any {
		return err
	}
	return r.pool.Write(ctx, func(q *db.Queries) error { return q.EndLooks(ctx, until) })
}

func (r *Ranges) startTest(ctx context.Context, q *db.Queries, id int64) error {
	if n, err := q.MoveTestRun(ctx, db.MoveTestRunParams{ID: id, Was: "launching", State: "grading", Answers: db.JSON("{}"), Untouched: db.JSON("[]"), Solved: db.JSON("[]")}); err != nil || n == 0 {
		return err
	}
	return r.jobs.Add(ctx, q, jobTest, id)
}

// Solved grades test run id with p's solution: what they did on the Range, and answers.
func (r *Ranges) Solved(ctx context.Context, p db.Person, id int64, answers map[string]string) error {
	b, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	return r.pool.Write(ctx, func(q *db.Queries) error {
		t, err := q.GetTestRun(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNoTestRun
		} else if err != nil {
			return err
		} else if t.Person != p.ID && !p.IsAdmin {
			return ErrOthersTest
		}
		if n, err := q.MoveTestRun(ctx, db.MoveTestRunParams{ID: id, Was: "solve", State: "grading", Answers: b, Untouched: t.Untouched, Solved: db.JSON("[]")}); err != nil {
			return err
		} else if n == 0 {
			return ErrNoTestRun
		}
		return r.jobs.Add(ctx, q, jobTest, id)
	})
}

func (r *Ranges) gradeTest(ctx context.Context, job jobs.Job) error {
	q := db.New(r.pool)
	t, err := q.GetTestRun(ctx, job.Target)
	if errors.Is(err, sql.ErrNoRows) || err == nil && t.State != "grading" {
		return nil
	} else if err != nil {
		return err
	}
	rel, err := q.GetRelease(ctx, t.ReleaseID)
	if err != nil {
		return err
	}
	co, err := q.GetCourse(ctx, rel.CourseID.Int64)
	if err != nil {
		return err
	}
	unit, err := catalog.FindUnit(co.Units, t.Unit)
	if err != nil {
		return err
	}
	first := string(t.Untouched) == "[]"
	end := func(state string, results []api.CheckResult) error {
		b, err := json.Marshal(results)
		if err != nil {
			return err
		}
		if state != "solve" {
			stays := lookFor
			if state == "failed" {
				stays = findWhy
			}
			if err := r.pool.Write(ctx, func(q *db.Queries) error { return r.endLook(ctx, q, t.RangeID, stays) }); err != nil {
				return err
			}
		}
		m := db.MoveTestRunParams{ID: t.ID, Was: "grading", State: state, Answers: t.Answers, Untouched: b, Solved: db.JSON("[]")}
		if !first {
			m.Untouched, m.Solved = t.Untouched, b
		}
		_, err = q.MoveTestRun(ctx, m)
		return err
	}
	rg, err := q.GetRange(ctx, t.RangeID)
	if errors.Is(err, sql.ErrNoRows) {
		return end("failed", []api.CheckResult{})
	} else if err != nil {
		return err
	}
	if who, _, err := r.identify(ctx, rg); err != nil {
		return err
	} else if who != mine {
		return end("failed", []api.CheckResult{})
	}
	checks, err := q.ListRangeChecks(ctx, rg.ID)
	if err != nil {
		return err
	}
	answers, flags := map[string]string{}, map[string]string{}
	if err := json.Unmarshal(t.Answers, &answers); err != nil {
		return err
	}
	for _, k := range checks {
		flags[k.CheckKey] = k.Flag
	}
	onVMs := slices.ContainsFunc(unit.Checks, onVM)
	if onVMs && !r.answers(ctx) {
		return jobs.Later(r.cfg.Poll)
	}
	began := time.Now()
	runs, err := r.states(ctx, unit, rg, attemptWindow(db.Attempt{}, rg), false)
	if err != nil {
		return err
	}
	if onVMs {
		if !r.settle(ctx, rg, runs, began) {
			return jobs.Later(r.cfg.Poll)
		}
	}
	results, _, _, _ := gradeUnit(unit, answers, flags, runs, reasonNoFlag)
	state := "solve"
	if first {
		proves := false
		for i := range results {
			x := &results[i]
			// What must not match is right to pass where nobody did anything. Any other Check that passes there proves
			// nothing, and one that could not be run did not fail.
			x.Meant = x.Passed && slices.ContainsFunc(unit.Checks, func(k api.Check) bool { return k.Key == x.Key && k.Expect == "no_match" })
			if x.Passed && !x.Meant || runs[x.Key].Reason != "" {
				state = "failed"
			}
			proves = proves || !x.Passed
		}
		if !proves {
			state = "failed"
		}
	}
	if !first && !slices.ContainsFunc(results, func(x api.CheckResult) bool { return !x.Passed }) {
		state = "passed"
	}
	return end(state, results)
}
