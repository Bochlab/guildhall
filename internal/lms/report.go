package lms

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"time"

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// said is a statement to make: its verb and result.
type said struct {
	verb   string
	result map[string]any
}

// result is what became of the unit: a pass, or the best failed Submit.
type result struct {
	passed        bool
	points, total int32
}

// or is the better of two; the first pass stays.
func (r result) or(o result) result {
	if r.passed || !o.passed && r.total > 0 && int64(o.points)*int64(r.total) <= int64(r.points)*int64(o.total) {
		return r
	}
	return o
}

// keep keeps r until a launch of session s's registration tells it, unless one tells a pass already (9.3).
func (l *LMS) keep(ctx context.Context, q *db.Queries, s db.LmsSession, r result) error {
	told, err := q.LMSTold(ctx, db.LMSToldParams{PersonID: s.PersonID, Registration: s.Registration, Slug: s.Slug, Unit: s.Unit, Verb: cmi5.VerbPassed})
	if err != nil || told {
		return err
	}
	was, err := q.TakeLMSResult(ctx, db.TakeLMSResultParams{PersonID: s.PersonID, Registration: s.Registration, Slug: s.Slug, Unit: s.Unit, Failed: true})
	if err == nil {
		r = result{was.Passed, was.Points, was.Total}.or(r)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return q.PutLMSResult(ctx, db.PutLMSResultParams{PersonID: s.PersonID, Registration: s.Registration, Slug: s.Slug, Unit: s.Unit, Passed: r.passed, Points: r.points, Total: r.total})
}

// hand takes the kept result for session s to tell, a failed one only at its end: a session tells one (9.3).
func (l *LMS) hand(ctx context.Context, q *db.Queries, s db.LmsSession, failed bool) ([]said, error) {
	r, err := q.TakeLMSResult(ctx, db.TakeLMSResultParams{PersonID: s.PersonID, Registration: s.Registration, Slug: s.Slug, Unit: s.Unit, Failed: failed})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err == nil {
		err = q.TellLMSSession(ctx, db.TellLMSSessionParams{ID: s.ID, Passed: r.Passed, Points: r.Points, Total: r.Total})
	}
	if err != nil {
		return nil, err
	}
	scaled := math.Round(float64(r.Points)/float64(max(r.Total, 1))*1e4) / 1e4
	if !r.Passed {
		res := map[string]any{"success": false}
		// One that reached the mark and failed on a required Check goes without its score (9.3.5).
		if !s.Mastery.Valid || scaled < s.Mastery.Float64 {
			res["score"] = map[string]any{"scaled": scaled}
		}
		return []said{{cmi5.VerbFailed, res}}, nil
	}
	if s.Mastery.Valid {
		scaled = max(scaled, s.Mastery.Float64) // rounding must not take a pass below the mark (9.3.4)
	}
	out := []said{{cmi5.VerbPassed, map[string]any{"success": true, "score": map[string]any{"scaled": scaled}}}}
	completed, err := q.LMSTold(ctx, db.LMSToldParams{PersonID: s.PersonID, Registration: s.Registration, Slug: s.Slug, Unit: s.Unit, Verb: cmi5.VerbCompleted})
	if !completed {
		out = append([]said{{cmi5.VerbCompleted, map[string]any{"completion": true}}}, out...)
	}
	return out, err
}

// say writes statements of session s, made at, after those it has, and asks for them to be sent.
func (l *LMS) say(ctx context.Context, q *db.Queries, s db.LmsSession, at time.Time, sts ...said) error {
	have, err := q.LMSStatements(ctx, s.ID)
	if err != nil {
		return err
	}
	at, seq := at.UTC().Truncate(time.Millisecond), int32(len(have))
	if seq > 0 && !at.After(have[seq-1].At.Time) {
		at = have[seq-1].At.Time.UTC().Add(time.Millisecond)
	}
	for _, x := range sts {
		by := cmi5.Launched{Actor: json.RawMessage(s.Actor), Registration: s.Registration, Activity: s.Activity, At: s.StartedAt.Time}
		if err := cmi5.StrictJSON([]byte(s.Template), &by.Template); err != nil {
			return err
		}
		if s.Mastery.Valid {
			by.Mastery = &s.Mastery.Float64
		}
		st := by.Say(x.verb, x.result, at)
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if err := q.AddLMSStatement(ctx, db.AddLMSStatementParams{ID: st["id"].(string), SessionID: s.ID, Seq: seq, Verb: x.verb, Body: string(b), At: db.At(at)}); err != nil {
			return err
		}
		at, seq = at.Add(time.Millisecond), seq+1
	}
	return l.jobs.Add(ctx, q, jobReport, s.ID)
}

// ReadyTest is the catalog's: a test run has no launch by another LMS. Implements ranges.Results.
func (l *LMS) ReadyTest(ctx context.Context, audits *audit.Log, id int64) (string, error) {
	return l.cat.ReadyTest(ctx, audits, id)
}

// RecordAttempt files graded Attempt id in Guildhall's own records, and with the launch of another LMS it was made in: a
// pass is sent at once, and the best failed Submit when that launch ends. Implements ranges.Results.
func (l *LMS) RecordAttempt(ctx context.Context, tx *db.Tx, id int64) error {
	if err := l.cat.RecordAttempt(ctx, tx, id); err != nil {
		return err
	}
	q := db.New(tx)
	a, err := q.GetAttempt(ctx, id)
	if err != nil || a.AssignmentID.Valid {
		return err
	}
	all, err := q.PersonLMSSessions(ctx, db.PersonLMSSessionsParams{PersonID: a.PersonID, Slug: a.Course, Unit: a.Unit})
	if err != nil {
		return err
	}
	// The launch it was made in, or the last one by a clock that disagrees.
	var in, open *db.LmsSession
	for i, s := range all {
		if s.Mode != cmi5.Normal || s.CourseID != a.CourseID {
			continue
		}
		if in == nil || in.StartedAt.Time.After(a.CreatedAt.Time) && !s.StartedAt.Time.After(a.CreatedAt.Time) {
			in = &all[i]
		}
	}
	if in == nil {
		return nil
	}
	r := result{a.Passed, a.Points, a.Total}
	best := result{in.Passed, in.Points, in.Total}.or(r)
	if err := errors.Join(q.GradeLMSSession(ctx, db.GradeLMSSessionParams{ID: in.ID, Passed: best.passed, Points: best.points, Total: best.total}), l.keep(ctx, q, *in, r)); err != nil {
		return err
	}
	// Told by the launch that is open now, which may have taken that one's place, or else by the next.
	for i, s := range all {
		if !s.EndedAt.Valid && s.Mode == cmi5.Normal && s.Registration == in.Registration {
			open = &all[i]
		}
	}
	if open == nil {
		return nil
	}
	if pass, err := l.hand(ctx, q, *open, false); err != nil {
		return err
	} else if len(pass) > 0 {
		if err := l.say(ctx, q, *open, l.cfg.Now(), pass...); err != nil {
			return err
		}
	}
	if open.Ending {
		return l.end(ctx, q, *open)
	}
	return nil
}

// end ends session s, once no Submit of it waits to be graded: the best failed Submit is reported when none passed, and
// terminated comes last (9.3).
func (l *LMS) end(ctx context.Context, q *db.Queries, s db.LmsSession) error {
	if s.EndedAt.Valid {
		return nil
	}
	if waits, err := q.UngradedSubmit(ctx, db.UngradedSubmitParams{PersonID: s.PersonID, Course: s.Slug, Unit: s.Unit}); err != nil {
		return err
	} else if waits {
		return q.EndingLMSSession(ctx, s.ID)
	}
	var last []said
	if s.Mode == cmi5.Normal {
		var err error
		if last, err = l.hand(ctx, q, s, true); err != nil {
			return err
		}
	}
	if err := q.EndLMSSession(ctx, db.EndLMSSessionParams{ID: s.ID, At: l.now()}); err != nil {
		return err
	}
	return l.say(ctx, q, s, l.cfg.Now(), append(last, said{cmi5.VerbTerminated, nil})...)
}

// Leave ends session id for its person, or as soon as their last Submit is graded.
func (l *LMS) Leave(ctx context.Context, id int64) (db.LmsSession, error) {
	var s db.LmsSession
	err := l.pool.Write(ctx, func(q *db.Queries) (err error) {
		if s, err = q.GetLMSSession(ctx, id); err != nil {
			return err
		}
		if err = l.end(ctx, q, s); err != nil {
			return err
		}
		s, err = q.GetLMSSession(ctx, id)
		return err
	})
	return s, err
}

// endIdle ends the sessions nobody will end.
func (l *LMS) endIdle(ctx context.Context) error {
	now := l.cfg.Now()
	unseen := db.LMSSessionsToEndParams{Idle: db.At(now.Add(-idle)), Login: db.At(now.Add(-idleRange))}
	if some, err := db.New(l.pool).LMSSessionsToEnd(ctx, unseen); err != nil || len(some) == 0 {
		return err
	}
	return l.pool.Write(ctx, func(q *db.Queries) error {
		all, err := q.LMSSessionsToEnd(ctx, unseen)
		for _, s := range all {
			err = errors.Join(err, l.end(ctx, q, s))
		}
		return err
	})
}

// telling is held while a statement of registration is on its way, and while a launch takes over what is unsent.
func telling(registration string) string { return "lms registration " + registration }

// report is the job that sends what is unsent of a session, in order.
func (l *LMS) report(ctx context.Context, j jobs.Job) error {
	for {
		if more, err := l.sendNext(ctx, j); err != nil || !more {
			return err
		}
	}
}

// sendNext sends the first unsent statement of a session, and says whether to go on.
func (l *LMS) sendNext(ctx context.Context, j jobs.Job) (bool, error) {
	q := db.New(l.pool)
	s, err := q.GetLMSSession(ctx, j.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	claim, err := l.pool.Claim(ctx, telling(s.Registration))
	if err != nil {
		return false, err
	}
	defer claim.Release()
	st, err := q.NextLMSStatement(ctx, s.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, errors.Join(q.LMSProblem(ctx, db.LMSProblemParams{ID: s.ID}), q.ClearLMSToken(ctx, db.ClearLMSTokenParams{ID: s.ID, Empty: []byte{}}))
	} else if err != nil {
		return false, err
	}
	x, err := q.GetLMS(ctx, s.LmsID)
	if err != nil || !x.Enabled {
		return false, err // held: turning the LMS on asks again
	}
	stop := func(why string) (bool, error) {
		return false, q.LMSProblem(ctx, db.LMSProblemParams{ID: s.ID, Problem: why, Stopped: true})
	}
	// The Admin may have moved the LMS since.
	if !under(x.Endpoint, s.Endpoint) {
		return stop("its record store's address is no longer one this LMS may use")
	}
	c := l.client(x.Private)
	if c.endpoint, c.auth = s.Endpoint, ludus.Unseal(l.cfg.Secret, s.Token, s.Endpoint); c.auth == "" {
		return stop("Guildhall cannot read the kept token, as its own key changed")
	}
	// Marked before it goes, so that it counts as perhaps there also when Guildhall stops now.
	if err := q.LMSStatementUnsure(ctx, db.LMSStatementUnsureParams{ID: st.ID, Unsure: true}); err != nil {
		return false, err
	}
	at := c.endpoint + "/statements?" + url.Values{"statementId": {st.ID}}.Encode()
	status, _, err := c.do(ctx, "PUT", at, []byte(st.Body), 64<<10)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	ok := err == nil && (status == http.StatusOK || status == http.StatusNoContent)
	if !ok && status >= 300 && final(status, err) {
		// Refused. An earlier try that got no answer may have put it there all the same.
		there := http.StatusNotFound
		if st.Unsure {
			there, _, err = c.do(ctx, "GET", at, nil, 256<<10)
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
		}
		if ok = err == nil && there == http.StatusOK; !ok && final(there, err) {
			if there == http.StatusNotFound { // else it may still be there, for the next launch to settle
				if err := q.LMSStatementUnsure(ctx, db.LMSStatementUnsureParams{ID: st.ID}); err != nil {
					return false, err
				}
				if st.Seq == 0 && st.Verb != cmi5.VerbInitialized {
					return true, l.retell(ctx, s.ID) // of an earlier launch, and not there: this one tells it
				}
			}
			l.log.Warn("another LMS refused a statement", "launch", s.ID, "statement", st.ID, "status", status)
			return stop(fmt.Sprintf("the LMS answered %d to %q", status, path.Base(st.Verb)))
		}
	}
	if !ok {
		why := "the LMS did not answer"
		if err == nil {
			why = fmt.Sprintf("the LMS answered %d", status)
		}
		return false, errors.Join(errors.New(why), q.LMSProblem(ctx, db.LMSProblemParams{ID: s.ID, Problem: why, Stopped: j.Last}))
	}
	return true, q.LMSStatementSent(ctx, db.LMSStatementSentParams{ID: st.ID, At: l.now()})
}

// final is whether an answer stays the same when asked again.
func final(status int, err error) bool {
	return err == nil && status < 500 && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
}

// retell says anew what session id has to say, once the LMS turned out not to have the statement it carried for an
// earlier launch. Nothing of its own was sent yet, as that one came first.
func (l *LMS) retell(ctx context.Context, id int64) error {
	return l.pool.Write(ctx, func(q *db.Queries) error {
		s, err := q.GetLMSSession(ctx, id)
		if err != nil {
			return err
		}
		if err := q.DropLMSStatements(ctx, db.DropLMSStatementsParams{SessionID: id}); err != nil {
			return err
		}
		if err := l.keep(ctx, q, s, result{s.Passed, s.Points, s.Total}); err != nil {
			return err
		}
		return l.begin(ctx, q, s)
	})
}
