package ranges

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// maxAnswer is the longest answer one flag Check takes.
const maxAnswer = catalog.MaxAnswer

var (
	ErrSeatGrading = errors.New("Your previous submission is still being graded. Wait for the result before trying again.")
	ErrNoUnitRange = errors.New("Submit grades your own Range of this Range Unit: launch it and wait until it is deployed, then Submit")
	ErrLongAnswer  = fmt.Errorf("an answer may be at most %d characters", maxAnswer)
	ErrExamEnded   = errors.New(catalog.ExamReview)
	ErrExamSigned  = errors.New(catalog.ExamSigned)
	// ErrLaunchUsed refuses a second Submit on an ordinary launch: it holds one outcome.
	ErrLaunchUsed = errors.New("This launch took its Submit already. Open the Range Unit again to Submit again.")
	// ErrRangeReplaced is a Range whose ID Ludus now gives another Range, or none: it is not graded.
	ErrRangeReplaced = errors.New("Ludus no longer has the Range Guildhall launched for this Range Unit under its ID, so it cannot be graded. No Submit was used: launch the Range Unit again")
	// ErrRangeUnconfirmed is a Submit Guildhall could not check against Ludus: nothing was used.
	// ErrNoTunnel is a Submit that needs the Range read now, while the tunnel is down: nothing was used.
	ErrNoTunnel         = errors.New("Guildhall has no connection to the Ranges right now, so it took no Submit and none was used. Your Range and your answers are kept: Submit again in a few minutes. An Admin finds the cause on the Admin page Health")
	ErrRangeUnconfirmed = errors.New("Guildhall could not ask Ludus which Range this is, so it took no Submit. Submit again in a moment")
)

// NotAnsweringError refuses a Submit while a Windows VM an events Check reads does not answer, as a domain
// controller does for minutes after a Reset: the Submit would fail those Checks for nothing.
type NotAnsweringError struct{ VMs []string }

func (e NotAnsweringError) Error() string {
	if len(e.VMs) == 1 {
		return fmt.Sprintf("The VM %s is not answering yet (it may still be starting after a Reset). Wait a minute and Submit again.", e.VMs[0])
	}
	return fmt.Sprintf("The VMs %s are not answering yet (they may still be starting after a Reset). Wait a minute and Submit again.", strings.Join(e.VMs, ", "))
}

// ExamSubmitsError refuses a Submit of a Range Unit of an Exam whose Submits are used up.
type ExamSubmitsError struct{ Submits int }

func (e ExamSubmitsError) Error() string {
	return catalog.UsedSubmits(e.Submits)
}

// Exam is the sitting a Submit of an Exam's Range Unit counts against: the Assignment it is taken through, and the
// Submits the unit allows.
type Exam struct {
	AssignmentID int64
	Submits      int
}

// Why a Check failed without being compared.
const (
	reasonNoAnswer = "No answer was given."
	reasonNoFlag   = "This Range holds no flag for this Check: it was launched before the Check was added to the Course. Destroy it and launch the Range Unit again."
	reasonGone     = "The Range was destroyed before Guildhall could grade this Check."
)

// gradeWithin is how long an ordinary Submit may wait to be graded: a tunnel down over a long weekend costs nobody anything, and
// its Range, which stays for it, does not stay for ever.
const gradeWithin = 72 * time.Hour

// Why an Attempt still waits, and why one was given back.
const (
	waitTunnel = "Guildhall has no connection to your Range right now, so this waits. It is graded by itself once the connection is back; keep your Range until then."
	waitLudus  = "Ludus has not said yet that this is still your Range, so this waits. It is graded by itself once Ludus answers; keep your Range until then."
	waitStaff  = "Ludus no longer has the Range this Submit was made on, so Guildhall cannot grade it by itself, and it waits for staff. An Admin who destroys the Range in Guildhall gives the Submit back."
	waitMarks  = "The Range is deployed, but Guildhall has no connection to it yet, which it needs to grade this Range Unit. It opens by itself once the connection is back."
	givenBack  = "The Range was gone before Guildhall could grade this Submit, so it does not count."
	usedUp     = "The Range's owner destroyed it before Guildhall could grade this Submit, so it counts as used."
	waitedOut  = "Guildhall could not grade this Submit within 3 days, so it does not count."
)

// Bind is the launch of the Range Unit's AU a Submit is an action on, and the browser's ID of that action.
// Check rechecks the launch in the Submit's transaction, which its ctx carries. nil checks nothing: the same action again, which only finds its Attempt.
type Bind struct {
	Launch    int64
	Equipment int64  // exact Simulation Range shown to the participant
	Action    string // UUID for a launch or Simulation submission
	Check     func(ctx context.Context) error
}

// LearnerView is an Attempt as its Trainee sees it: what a state Check found and expected, and why a Check was
// interrupted, are for staff only.
func LearnerView(a api.Attempt) api.Attempt {
	a.Results = slices.Clone(a.Results)
	for i := range a.Results {
		a.Results[i].Found, a.Results[i].Expected, a.Results[i].Interrupted = "", "", nil
	}
	return a
}

// Submit records an Attempt at p's own Range Unit with the answers p typed, graded against Course version
// courseID, and queues its grading. It needs p's Range of the unit, deployed: that Range is what is graded. In an
// Exam (exam set) it counts against the sitting, refused once the unit's Submits are used or the sitting ended. bind
// is the launch it is made on: the same action again is the Attempt it made, and bind.Check rechecks the launch in the
// Submit's transaction. Before that, Ludus must still list the Range under its ID with Guildhall's marker and
// number; in the transaction, the Range must fit the version graded (its Blueprint and each Check's binding).
func (r *Ranges) Submit(ctx context.Context, p db.Person, unit Unit, courseID int64, answers map[string]string, exam *Exam, bind Bind) (api.Attempt, error) {
	for _, a := range answers {
		if len(a) > maxAnswer {
			return api.Attempt{}, ErrLongAnswer
		}
	}
	if answers == nil {
		answers = map[string]string{}
	}
	byAction := db.LaunchAttemptByActionParams{LaunchID: sql.NullInt64{Int64: bind.Launch, Valid: bind.Launch != 0}, Action: sql.NullString{String: bind.Action, Valid: bind.Action != ""}}
	// The same action again is the Attempt it made; an ordinary launch holds one outcome, so it takes no other.
	launched := func(q *db.Queries) (*db.Attempt, error) {
		used := false
		if exam == nil { // asked first: the same action sent beside this one may commit between the two reads
			_, err := q.LaunchOutcome(ctx, sql.NullInt64{Int64: bind.Launch, Valid: true})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			used = err == nil
		}
		prev, err := q.LaunchAttemptByAction(ctx, byAction)
		switch {
		case err == nil:
			return &prev, nil
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		case used:
			return nil, ErrLaunchUsed
		}
		return nil, nil
	}
	if bind.Launch != 0 {
		prev, err := launched(db.New(r.pool))
		if err != nil {
			return api.Attempt{}, err
		}
		if prev != nil {
			return toAttempt(*prev, false)
		}
	}
	b, err := json.Marshal(answers)
	if err != nil {
		return api.Attempt{}, err
	}
	// The window its events Checks read ends now, however long its grading waits: at this moment on
	// Linux, and on Windows where each log stands, read before the transaction so it never waits on the network.
	until := r.cfg.Now()
	lookup := func(q *db.Queries) (db.Range, error) {
		if unit.Simulation != 0 {
			return q.LiveSeatRange(ctx, db.LiveSeatRangeParams{Simulation: unit.Simulation, Person: p.ID, Equipment: bind.Equipment, Release: courseID, Activity: unit.Key})
		}
		return q.UnitRange(ctx, db.UnitRangeParams{PersonID: p.ID, Course: unit.Course, Unit: unit.Key})
	}
	pre, err := lookup(db.Or(ctx, r.pool))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && pre.State != "deployed") {
		return api.Attempt{}, ErrNoUnitRange
	} else if err != nil {
		return api.Attempt{}, err
	}
	if exam != nil {
		// An Exam's Submit is taken only while its Range can be read, not some time later in whatever state it is then.
		checks, err := db.Or(ctx, r.pool).ListRangeChecks(ctx, pre.ID)
		if err != nil {
			return api.Attempt{}, err
		}
		if slices.ContainsFunc(checks, func(k db.RangeCheck) bool { return k.Vm != "" }) && !r.answers(ctx) {
			return api.Attempt{}, ErrNoTunnel
		}
	}
	confirmed, err := r.confirm(ctx, pre)
	if err != nil {
		return api.Attempt{}, err
	}
	if unit.RequireDomain != "" {
		// Never contact a guest on a timed-out ownership check. Retry the same launch instead.
		if !confirmed {
			return api.Attempt{}, ErrRangeUnconfirmed
		}
		if err := r.requireDomain(ctx, pre, unit, courseID); err != nil {
			return api.Attempt{}, err
		}
	}
	endMarks, failed, err := r.logMarks(ctx, db.Or(ctx, r.pool), pre)
	if err != nil {
		return api.Attempt{}, err
	}
	// A VM that does not answer refuses the Submit, which is not recorded; one the Range does not have never will
	// answer, and fails its Checks.
	ends := logEnds{Marks: endMarks, Failed: map[string]string{}}
	var down []string
	for key, f := range failed {
		var nv noVM
		if errors.As(f.err, &nv) {
			ends.Failed[key] = f.err.Error()
		} else {
			down = append(down, f.name)
			r.log.Warn("a VM did not answer at Submit", "range", pre.ID, "vm", f.name, "err", f.err)
		}
	}
	if len(down) > 0 {
		if !r.answers(ctx) {
			return api.Attempt{}, ErrNoTunnel
		}
		slices.Sort(down)
		return api.Attempt{}, NotAnsweringError{down}
	}
	endsJSON, err := json.Marshal(ends)
	if err != nil {
		return api.Attempt{}, err
	}
	var at db.Attempt
	var prev *db.Attempt
	err = r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		// Read again: a Reset that started since leaves it not deployed.
		rg, err := lookup(q)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (rg.State != "deployed" || rg.ID != pre.ID)) {
			return ErrNoUnitRange
		} else if err != nil {
			return err
		}
		// Sent twice at once, the one that waited is the Attempt the other made, whatever that used up or ended.
		var again db.Attempt
		if unit.Simulation != 0 {
			again, err = q.SeatAction(ctx, db.SeatActionParams{PersonID: p.ID, SimulationID: unit.Simulation, Action: byAction.Action})
		} else {
			again, err = q.LaunchAttemptByAction(ctx, byAction)
		}
		if err == nil {
			prev = &again
			return nil
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if unit.Simulation != 0 {
			pending, err := q.SeatGrading(ctx, db.SeatGradingParams{SimulationID: unit.Simulation, PersonID: p.ID})
			if err != nil {
				return err
			}
			if pending {
				return ErrSeatGrading
			}
		}
		bp, err := q.GetBlueprint(ctx, rg.BlueprintID)
		if err != nil {
			return err
		}
		// Taken now, as the Range may be gone by grading: XP goes by the Rank of the Blueprint version launched.
		xp := int32(catalog.XP[bp.Rank.String])
		if unit.Simulation != 0 {
			xp = 0
		}
		var asg sql.NullInt64
		if exam != nil {
			asg = sql.NullInt64{Int64: exam.AssignmentID, Valid: true}
			// Its launch started the sitting on a version, which grades it, also once that is retired or a newer one is out.
			take, err := q.TakeExam(ctx, db.TakeExamParams{AssignmentID: exam.AssignmentID, PersonID: p.ID, CourseID: sql.NullInt64{Int64: courseID, Valid: true}})
			if err != nil {
				return err
			}
			courseID = cmp.Or(take.CourseID.Int64, courseID)
			// Before any Submit is used: the Range must fit the version this sitting is graded on.
			if err := provisioned(ctx, q, p.ID, rg, bp, courseID, unit.Key, true); err != nil {
				return err
			}
			n, err := q.CountExamSubmits(ctx, db.CountExamSubmitsParams{AssignmentID: asg, PersonID: p.ID, Unit: unit.Key})
			switch {
			case err != nil:
				return err
			case take.Result != "":
				return ErrExamSigned
			case take.EndedAt.Valid:
				return ErrExamEnded
			case int(n) >= exam.Submits:
				return ExamSubmitsError{exam.Submits}
			}
		}
		if exam == nil {
			// The Range must fit the version graded: one kept through an Approval that changed its Blueprint or a
			// Check's binding is not graded on the new one.
			if err := provisioned(ctx, q, p.ID, rg, bp, courseID, unit.Key, false); err != nil {
				return err
			}
		}
		if prev, err = r.accept(db.InTx(ctx, tx), q, bind, launched); err != nil || prev != nil {
			return err
		}
		at, err = q.InsertAttempt(ctx, db.InsertAttemptParams{SimulationID: unit.Simulation, PersonID: p.ID, Course: unit.Course, Unit: unit.Key, CourseID: courseID, RangeID: rg.ID, Answers: b, Xp: xp, AssignmentID: asg,
			LogsSince: rg.LogsSince, LogsUntil: db.At(until), LogMarks: rg.LogMarks, LogEnds: endsJSON,
			LaunchID: byAction.LaunchID, Action: byAction.Action, RangeConfirmed: confirmed})
		if err != nil {
			return err
		}
		return r.jobs.Add(ctx, q, jobGrade, at.ID)
	})
	if err != nil {
		return api.Attempt{}, err
	}
	if prev != nil {
		return toAttempt(*prev, false)
	}
	return toAttempt(at, false)
}

// accept is the last word on a Submit, ordinary or Exam, in its transaction: bind.Check checks again the login, the live sitting, that the launch is
// active and started, its grants and the window's day; and the same action again returns its Attempt. Whatever changed
// while the Submit waited counts, and a refusal here uses nothing. ctx carries the transaction.
func (r *Ranges) accept(ctx context.Context, q *db.Queries, bind Bind, launched func(*db.Queries) (*db.Attempt, error)) (*db.Attempt, error) {
	if bind.Check != nil {
		if err := bind.Check(ctx); err != nil {
			return nil, err
		}
	}
	if bind.Launch != 0 {
		if prev, err := launched(q); err != nil || prev != nil {
			return prev, err
		}
	}
	return nil, nil
}

// confirmWait is how long a Submit waits for Ludus to say the Range is still the one Guildhall made.
const confirmWait = 3 * time.Second

// confirm asks Ludus whether it still lists rg under its ID with Guildhall's marker and number, and refuses a Submit when
// it does not or cannot say. A Ludus that is only slow holds no one up: confirmed is then false, the Submit is taken,
// and its grading asks again before it reads anything.
func (r *Ranges) confirm(ctx context.Context, rg db.Range) (confirmed bool, err error) {
	ictx, cancel := context.WithTimeout(ctx, confirmWait)
	defer cancel()
	switch who, _, err := r.identify(ictx, rg); {
	case err != nil && ctx.Err() == nil && ictx.Err() != nil:
		return false, nil
	case err != nil:
		r.log.Warn("cannot tell which Range Ludus has at Submit", "range", rg.ID, "err", err)
		return false, ErrRangeUnconfirmed
	case who != mine:
		return false, ErrRangeReplaced
	}
	return true, nil
}

// grade evaluates every Check of an Attempt and records the result, and the unit's pass when it is the first.
// State Checks reach into the Range before the transaction, so it is never held open across the network.
func (r *Ranges) grade(ctx context.Context, job jobs.Job) error {
	q := db.New(r.pool)
	at, err := q.GetAttempt(ctx, job.Target)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && at.GradedAt.Valid) {
		return nil // graded by an earlier run
	} else if err != nil {
		return err
	}
	unit, style, answers, flags, err := gradedOn(ctx, q, at)
	if err != nil {
		return err
	}
	rg, err := q.GetRange(ctx, at.RangeID)
	gone := errors.Is(err, sql.ErrNoRows)
	if err != nil && !gone {
		return err
	}
	onVMs := slices.ContainsFunc(unit.Checks, onVM)
	// While Ludus deletes the Range, what its VMs answer, or do not, is no result.
	gone = gone || (onVMs && rg.State == "destroying")
	// asked is what Ludus says of the Range. One it no longer has gives nothing that counts, and an Exam's Submit on it
	// is for staff to judge: its taker may have a Ludus key of their own, and could gain Submits by removing the Range.
	asked := func() (hold string) {
		who, _, err := r.identify(ctx, rg)
		switch {
		case err != nil:
			r.log.Warn("an Attempt waits: Ludus has not said which Range it is on", "attempt", at.ID, "range", rg.ID, "err", err)
			return waitLudus
		case who != mine && at.AssignmentID.Valid:
			return waitStaff
		}
		gone = who != mine
		return ""
	}
	if !gone && !at.RangeConfirmed {
		if why := asked(); why != "" {
			return r.hold(ctx, at, why)
		}
	}
	if onVMs && !gone && !r.answers(ctx) {
		return r.hold(ctx, at, waitTunnel)
	}
	began := time.Now()
	runs, err := r.states(ctx, unit, rg, attemptWindow(at, rg), gone)
	if err != nil {
		return err
	}
	if onVMs && !gone {
		if !r.settle(ctx, rg, runs, began) {
			return r.hold(ctx, at, waitTunnel)
		}
	}
	noFlag := reasonNoFlag
	if gone {
		noFlag, flags = reasonGone, nil
	}
	results, points, total, passed := gradeUnit(unit, answers, flags, runs, noFlag)
	if onVMs && !gone && !passed { // a Destroy meanwhile may be why
		now, err := q.GetRange(ctx, rg.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		gone = err != nil || now.State == "destroying"
		if !gone && unreached(runs) { // so may a Range that vanished from Ludus after the Submit was taken
			if why := asked(); why != "" {
				return r.hold(ctx, at, why)
			}
		}
	}
	// A Submit Guildhall never got to read is given back, never a failed one.
	back := gone && slices.ContainsFunc(unit.Checks, func(k api.Check) bool { return k.Kind != "flag" })
	note := ""
	if back {
		note, points, passed = givenBack, 0, false
	}
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		credit := style != "exam" && unit.MoveOn != catalog.MoveOnNotApplicable
		return r.record(ctx, tx, at, credit, grade{results, points, total, passed, back, note})
	})
}

// grade is what an Attempt came to; back: it is given back, and note says why.
type grade struct {
	results       []api.CheckResult
	points, total int
	passed, back  bool
	note          string
}

// record writes the Attempt and its registration outcome in tx. Only a credited pass earns XP here.
func (r *Ranges) record(ctx context.Context, tx *db.Tx, at db.Attempt, credit bool, g grade) error {
	b, err := json.Marshal(g.results)
	if err != nil {
		return err
	}
	q := db.New(tx)
	incomplete := slices.ContainsFunc(g.results, func(k api.CheckResult) bool { return k.Reason != "" && k.Reason != reasonNoAnswer })
	n, err := q.GradeAttempt(ctx, db.GradeAttemptParams{Incomplete: incomplete, ID: at.ID, Points: int32(g.points), Total: int32(g.total), Passed: g.passed, Results: b, Note: g.note, GivenBack: g.back})
	if err != nil || n == 0 {
		return err
	}
	if g.passed && credit && at.SimulationID == 0 {
		if err := q.PassUnit(ctx, db.PassUnitParams{PersonID: at.PersonID, Course: at.Course, Unit: at.Unit, AttemptID: at.ID}); err != nil {
			return err
		}
	}
	if r.cfg.Results != nil && !g.back && at.SimulationID == 0 { // a Submit given back does nothing to the registration
		if err := r.cfg.Results.RecordAttempt(ctx, tx, at.ID); err != nil {
			return err
		}
	}
	q.After(func() {
		r.audit("attempt.graded", "attempt", at.ID, "course", at.Course, "unit", at.Unit, "points", g.points, "total", g.total, "passed", g.passed, "given_back", g.back)
	})
	return nil
}

// useUp grades at, an Exam's Submit that waits on rg, as its owner destroys rg: nothing on a VM is read any more, and
// the Submit counts. Otherwise a Destroy would take back a Submit its owner thinks better of.
func (r *Ranges) useUp(ctx context.Context, tx *db.Tx, at db.Attempt, rg db.Range) error {
	unit, _, answers, flags, err := gradedOn(ctx, db.New(tx), at)
	if err != nil {
		return err
	}
	runs, err := r.states(ctx, unit, rg, window{}, true)
	if err != nil {
		return err
	}
	results, points, total, passed := gradeUnit(unit, answers, flags, runs, reasonNoFlag)
	return r.record(ctx, tx, at, false, grade{results, points, total, passed, false, usedUp})
}

// gradedOn is what at is graded on, without its VMs: its Range Unit and the Course's style, the answers typed, and the
// seeded flags its Range still holds, by Check key.
func gradedOn(ctx context.Context, q *db.Queries, at db.Attempt) (unit api.CourseUnit, style string, answers, flags map[string]string, err error) {
	co, err := q.GetCourse(ctx, at.CourseID)
	if err != nil {
		return unit, "", nil, nil, err
	}
	if unit, err = catalog.FindUnit(co.Units, at.Unit); err != nil {
		return unit, "", nil, nil, fmt.Errorf("Course %s v%d: %w", co.Slug, co.Version, err)
	}
	if err := json.Unmarshal(at.Answers, &answers); err != nil {
		return unit, "", nil, nil, err
	}
	checks, err := q.ListRangeChecks(ctx, at.RangeID)
	flags = map[string]string{}
	for _, k := range checks {
		flags[k.CheckKey] = k.Flag
	}
	return unit, co.Style, answers, flags, err
}

// hold leaves at ungraded for now and says why on it; its grading runs again after a poll.
func (r *Ranges) hold(ctx context.Context, at db.Attempt, why string) error {
	if at.Note != why {
		r.log.Warn("an Attempt waits to be graded", "attempt", at.ID, "range", at.RangeID, "why", why)
	}
	if err := db.New(r.pool).HoldAttempt(ctx, db.HoldAttemptParams{ID: at.ID, Note: why}); err != nil {
		return err
	}
	return jobs.Later(r.cfg.Poll)
}

// unreached reports whether a VM of runs did not take a connection.
func unreached(runs map[string]stateRun) bool {
	for _, x := range runs {
		if errors.Is(x.err, errUnreachable) {
			return true
		}
	}
	return false
}

// settle decides whether runs, made since began, say something about the Range. A Check that could not be run may be
// the tunnel's failure and not the VM's: then it is not a result, and the grading runs again. It does so too when a new
// WireGuard session began meanwhile, which may be the tunnel coming back, and when Guildhall had lost its access.
func (r *Ranges) settle(ctx context.Context, rg db.Range, runs map[string]stateRun, began time.Time) bool {
	broken := false
	for _, x := range runs {
		broken = broken || x.err != nil
	}
	if broken && (!r.answers(ctx) || r.cfg.Tunnel.Status().Handshake.After(began)) {
		return false
	}
	if !unreached(runs) {
		if u := r.unreached.Load(); u != nil && u.Range == rg.LudusRangeID {
			r.unreached.CompareAndSwap(u, nil)
		}
		return true
	}
	if granted, err := r.grant(ctx, rg); r.linkDown(ctx, err) || errors.As(err, new(*readError)) {
		r.log.Warn("Ludus does not say whether Guildhall may reach a Range it does not reach", "range_id", rg.LudusRangeID, "err", err)
		return false
	} else if err != nil {
		r.log.Warn("cannot check Guildhall's own access to a Range it does not reach", "range_id", rg.LudusRangeID, "err", err)
	} else if granted {
		return false
	}
	r.unreached.Store(&Unreached{Range: rg.LudusRangeID, At: time.Now()})
	return true
}

// gradeUnit evaluates every Check of u against what the Trainee typed, the Range's seeded flags, and how each state
// Check's command ran, by Check key; noFlag is why a seeded Check without a flag fails. The unit passes when the
// points earned reach its pass mark and every required Check passed.
func gradeUnit(u api.CourseUnit, answers, flags map[string]string, runs map[string]stateRun, noFlag string) (results []api.CheckResult, points, total int, passed bool) {
	passed = true
	for _, k := range u.Checks {
		res := api.CheckResult{Key: k.Key}
		answer := strings.TrimSpace(answers[k.Key])
		if k.Kind == "seeded_flag" {
			res.Expected = flags[k.Key] // kept for staff, as the Range and its secrets may go
		}
		var matched bool
		switch {
		case k.Kind == "state" || k.Kind == "events":
			run, ok := runs[k.Key]
			if !ok {
				run.Reason = reasonNotRun // never a free pass
			}
			res.Reason, res.Found = run.Reason, run.Found
			// A state Check matches when the command exits 0, and prints the expected output when there is one.
			matched = run.Exit == 0 && (k.Output == "" || strings.TrimSpace(run.Stdout) == strings.TrimSpace(k.Output))
			if k.Kind == "events" {
				matched = run.Matched
				res.Interrupted = run.Interrupted
				// Silence from a log that was interrupted is never a pass; a match still counts.
				if k.Expect == "no_match" && res.Reason == "" {
					res.Reason = run.InterruptReason
				}
			}
		case answer == "":
			res.Reason = reasonNoAnswer // never a free pass, also for a Check that must not match
		case k.Kind == "flag":
			matched = answer == strings.TrimSpace(k.Answer)
		case flags[k.Key] == "":
			res.Reason = noFlag
		default:
			matched = answer == strings.TrimSpace(flags[k.Key])
		}
		if res.Reason == "" {
			res.Passed = matched == (k.Expect != "no_match")
		}
		total += k.Points
		if res.Passed {
			points += k.Points
		} else {
			passed = passed && !k.Required
		}
		results = append(results, res)
	}
	return results, points, total, passed && catalog.Reaches(points, total, u.PassMark)
}

// Attempts returns personID's Attempts at a Course's Range Units, newest first, by unit key. What a state Check
// found is kept for staff only. A non-zero assignment keeps only the Attempts made through it: one sitting of an Exam.
func (r *Ranges) Attempts(ctx context.Context, personID int64, course string, staff bool, assignment int64) (map[string][]api.Attempt, error) {
	rows, err := db.New(r.pool).ListAttempts(ctx, db.ListAttemptsParams{PersonID: personID, Course: course})
	out := map[string][]api.Attempt{}
	for _, x := range rows {
		switch {
		case assignment != 0 && x.Attempt.AssignmentID.Int64 != assignment:
			continue
		case assignment == 0 && !staff && x.Attempt.AssignmentID.Valid:
			continue // an Exam's Attempt shows only in its sitting, should the Course no longer be an Exam
		}
		a, err := toAttempt(x.Attempt, x.Earned)
		if err != nil {
			return nil, err
		}
		if !staff {
			a = LearnerView(a)
		}
		out[x.Attempt.Unit] = append(out[x.Attempt.Unit], a)
	}
	return out, err
}

// LaunchAttempt is the latest Attempt made on launch, which must be personID's, and whether it was made in an Exam.
func (r *Ranges) LaunchAttempt(ctx context.Context, personID, launch int64) (*api.Attempt, bool, error) {
	x, err := db.New(r.pool).LatestLaunchAttempt(ctx, sql.NullInt64{Int64: launch, Valid: true})
	if errors.Is(err, sql.ErrNoRows) || err == nil && x.PersonID != personID {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	earned, err := db.New(r.pool).AttemptEarned(ctx, x.ID)
	if err != nil {
		return nil, false, err
	}
	a, err := toAttempt(x, earned)
	if err != nil {
		return nil, false, err
	}
	a = LearnerView(a)
	return &a, x.AssignmentID.Valid, nil
}

// Passes returns the XP of personID's first pass of each Range Unit, by Course slug and unit key.
func (r *Ranges) Passes(ctx context.Context, personID int64) (map[string]map[string]int, error) {
	rows, err := db.New(r.pool).ListUnitPasses(ctx, personID)
	out := map[string]map[string]int{}
	for _, x := range rows {
		if out[x.Course] == nil {
			out[x.Course] = map[string]int{}
		}
		out[x.Course][x.Unit] = int(x.Xp)
	}
	return out, err
}

// XP returns each person's XP by person id: only personID's, or everyone's when it is 0. A person with none is absent.
func (r *Ranges) XP(ctx context.Context, personID int64) (map[int64]int, error) {
	rows, err := db.New(r.pool).ListXP(ctx, db.ListXPParams(db.Who(personID)))
	out := map[int64]int{}
	for _, x := range rows {
		out[x.PersonID] = int(x.Xp)
	}
	return out, err
}

// toAttempt gives the XP the Attempt earned when it is the first pass of its unit (earned).
func toAttempt(x db.Attempt, earned bool) (api.Attempt, error) {
	a := api.Attempt{ID: x.ID, CreatedAt: x.CreatedAt.Time, CourseID: x.CourseID, Points: int(x.Points), Total: int(x.Total), Passed: x.Passed, Results: []api.CheckResult{}, Note: x.Note, GivenBack: x.GivenBack}
	if earned {
		a.XP = int(x.Xp)
	}
	if x.GradedAt.Valid {
		a.GradedAt = &x.GradedAt.Time
	}
	return a, json.Unmarshal(x.Results, &a.Results)
}

// installGrader installs Guildhall's grader role globally unless Guildhall installed this version already. The grader is part
// of Guildhall and ships with its binary, so it is installed when a launch needs it, not by an Admin's action as a
// content Dependency is: upgrading Guildhall is the change made on purpose.
func (r *Ranges) installGrader(ctx context.Context) error {
	g := r.cfg.Grader
	if g.Archive == nil {
		return errors.New("Guildhall was started without its grader role")
	}
	c, err := r.pool.Claim(ctx, catalog.DependencyClaim("role", g.Name))
	if err != nil {
		return err
	}
	defer c.Release()
	d, err := db.New(r.pool).GetDependencyVersion(ctx, db.GetDependencyVersionParams{Kind: "role", Name: g.Name, Version: g.Version, Digest: g.Digest})
	recorded := err == nil && d.Status == "approved" && d.InstalledAt.Valid
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if recorded {
		// Guildhall installed this version; it stays only while Ludus still lists it. A failed look-up is retried with
		// the launch, never taken for an absence.
		items, err := r.ludus.Global(ctx)
		if err != nil {
			return &readError{"cannot read the global roles on the Ludus server", err} // retried, never a refused launch
		}
		if slices.ContainsFunc(items, func(x ludus.Installed) bool { return x.Kind == "role" && x.Name == g.Name }) {
			return nil
		}
	}
	if err := r.ludus.UploadRole(ctx, g.Name, g.Archive); err != nil {
		return err
	}
	err = r.pool.Write(ctx, func(q *db.Queries) error {
		id, err := q.AddDependency(ctx, db.AddDependencyParams{Kind: "role", Name: g.Name, Version: g.Version, Origin: "guildhall", Digest: g.Digest})
		if errors.Is(err, sql.ErrNoRows) { // known already
			id, err = d.ID, nil
		}
		if err != nil {
			return err
		}
		// The installed copy of the name is cleared first: at most one version of a name is recorded installed.
		if err := q.ReplaceOtherVersions(ctx, db.ReplaceOtherVersionsParams{Kind: "role", Name: g.Name, ID: id}); err != nil {
			return err
		}
		return q.InstallDependency(ctx, id)
	})
	if err != nil {
		return err
	}
	if recorded {
		r.audit("ludus.install_role", "role", g.Name, "version", g.Version, "reason", "Ludus no longer held it")
	} else {
		r.audit("ludus.install_role", "role", g.Name, "version", g.Version)
	}
	return nil
}

// withGrader adds the grader role to every VM a Check names, with that VM's seeded flags and the log sources its
// events Checks read as its role_vars. Only a VM a state or events Check logs in to gets the grader account, and
// only the credential its OS takes: the key's public half on Linux, a password of its own on Windows. A VM that holds only
// seeded flags gets neither, so no account with sudo or Administrators.
func withGrader(config string, checks []db.RangeCheck, secret graderSecret) (string, error) {
	pub, err := secret.publicKey()
	if err != nil {
		return "", err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(config), &doc); err != nil {
		return "", err
	}
	// A value VMs share through an anchor, an alias, or a merge key is copied to each first, so the grader added to
	// one VM never reaches another.
	expanded, err := materialize(&doc)
	if err != nil {
		return "", err
	}
	doc = *expanded
	network, _, err := catalog.Network(config, nil)
	if err != nil {
		return "", err
	}
	var vms []string
	flags := map[string][]map[string]string{}
	events := map[string][]string{}
	login := map[string]bool{} // a state or events Check logs in to the VM
	for _, k := range checks {
		if !slices.Contains(vms, k.Vm) {
			vms = append(vms, k.Vm)
			flags[k.Vm] = []map[string]string{}
			events[k.Vm] = []string{}
		}
		if k.Flag != "" {
			flags[k.Vm] = append(flags[k.Vm], map[string]string{"path": k.Path, "value": k.Flag})
		} else {
			login[k.Vm] = true // a Range Check without a seeded flag is a state or events Check
		}
		if k.Source != "" && !slices.Contains(events[k.Vm], k.Source) {
			events[k.Vm] = append(events[k.Vm], k.Source)
		}
	}
	for _, name := range vms {
		v := vmNode(&doc, name)
		if v == nil {
			return "", fmt.Errorf("the VM %s a Check names is not in the range config", name)
		}
		roles := child(v, "roles", yaml.SequenceNode)
		roles.Content = append(roles.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: catalog.GraderRole})
		vars := child(v, "role_vars", yaml.MappingNode)
		var val yaml.Node
		if err := val.Encode(flags[name]); err != nil {
			return "", err
		}
		*child(vars, "guildhall_grader_flags", 0) = val
		var ev yaml.Node
		slices.Sort(events[name])
		if err := ev.Encode(events[name]); err != nil {
			return "", err
		}
		*child(vars, "guildhall_grader_events", 0) = ev
		var k, pw string
		if login[name] {
			i := slices.IndexFunc(network, func(vm api.VM) bool { return vm.Name == name && vm.Windows })
			if i >= 0 {
				pw = secret.password(network[i])
			} else {
				k = pub
			}
		}
		*child(vars, "guildhall_grader_key", 0) = yaml.Node{Kind: yaml.ScalarNode, Value: k}
		*child(vars, "guildhall_grader_password", 0) = yaml.Node{Kind: yaml.ScalarNode, Value: pw}
	}
	return encode(&doc)
}

// The most values, and bytes of them, a range config may hold once its aliases are expanded.
const (
	maxConfigNodes = 100000
	maxConfigBytes = 1 << 20
)

// errAliases refuses a range config whose aliases refer to themselves or expand past maxConfigNodes values.
var errAliases = fmt.Errorf("the range config's YAML aliases refer to themselves or expand past %d values or %d bytes", maxConfigNodes, maxConfigBytes)

// materialize returns n with every alias replaced by a copy of the value it names, every merge key ("<<") expanded
// into the keys it brings that the mapping does not set itself, and no anchors: the same document, with no value
// shared. It refuses an alias inside the value it names, and an expansion past maxConfigNodes.
func materialize(n *yaml.Node) (*yaml.Node, error) {
	count, size := 0, 0
	var expand func(n *yaml.Node, within []*yaml.Node) (*yaml.Node, error)
	expand = func(n *yaml.Node, within []*yaml.Node) (*yaml.Node, error) {
		count, size = count+1, size+len(n.Value)
		if count > maxConfigNodes || size > maxConfigBytes {
			return nil, errAliases
		}
		if n.Kind == yaml.AliasNode {
			if n.Alias == nil || slices.Contains(within, n.Alias) {
				return nil, errAliases
			}
			return expand(n.Alias, append(within, n.Alias))
		}
		c := *n
		c.Anchor, c.Content = "", nil
		if n.Anchor != "" {
			within = append(within, n)
		}
		for _, x := range n.Content {
			y, err := expand(x, within)
			if err != nil {
				return nil, err
			}
			c.Content = append(c.Content, y)
		}
		if c.Kind == yaml.MappingNode {
			merge(&c)
		}
		return &c, nil
	}
	return expand(n, nil)
}

// isMerge: k is a merge key, as YAML's decoder takes one: a plain "<<", untagged or tagged !!merge, never a quoted one.
func isMerge(k *yaml.Node) bool {
	return k.Kind == yaml.ScalarNode && k.Value == "<<" && k.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0 &&
		(k.Tag == "" || k.Tag == "!" || k.Tag == "!!merge" || k.Tag == "tag:yaml.org,2002:merge")
}

// merge expands the merge keys of the mapping m, whose values are already expanded.
func merge(m *yaml.Node) {
	var own, merged []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if !isMerge(k) {
			own = append(own, k, v)
			continue
		}
		from := []*yaml.Node{v}
		if v.Kind == yaml.SequenceNode {
			from = v.Content
		}
		for _, x := range from {
			if x.Kind == yaml.MappingNode {
				merged = append(merged, x.Content...)
			}
		}
	}
	has := func(key string) bool {
		for i := 0; i+1 < len(own); i += 2 {
			if own[i].Value == key {
				return true
			}
		}
		return false
	}
	for i := 0; i+1 < len(merged); i += 2 { // the first mapping merged wins, as YAML's merge key says
		if !has(merged[i].Value) {
			own = append(own, copyNode(merged[i]), copyNode(merged[i+1]))
		}
	}
	m.Content = own
}

// copyNode is a deep copy of n, which holds no alias.
func copyNode(n *yaml.Node) *yaml.Node {
	c := *n
	c.Content = nil
	for _, x := range n.Content {
		c.Content = append(c.Content, copyNode(x))
	}
	return &c
}

// child returns the value of key in mapping m, adding it, or making it of kind when it is another kind (0: any).
func child(m *yaml.Node, key string, kind yaml.Kind) *yaml.Node {
	v := field(m, key)
	if v == nil {
		v = &yaml.Node{Kind: kind}
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, v)
	} else if kind != 0 && v.Kind != kind {
		*v = yaml.Node{Kind: kind}
	}
	return v
}
