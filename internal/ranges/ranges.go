// Package ranges launches, watches, and destroys Ranges, and checks who owns
// them. Each Range has one job that walks it from launching to deployed or
// failed, and another from destroying to gone, so the work survives a restart.
package ranges

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
)

var (
	// ErrNotFound is also the answer for a Range someone else owns, so it does not reveal that one exists.
	ErrNotFound         = errors.New("no such Range")
	ErrNoBlueprint      = errors.New("no such Range design")
	ErrRetired          = errors.New("this Range design version is retired and cannot be launched")
	ErrReplaced         = errors.New("this Range design version was replaced by a newer one and cannot be launched")
	ErrNotCandidate     = errors.New("this version was published or replaced while it was being launched; open it again")
	ErrWorkstation      = errors.New("that system is not one this Range design allows for its Workstation")
	ErrNoFreeNumber     = errors.New("no free Range number: every number up to " + fmt.Sprint(ludus.MaxRangeNumber) + " is in use or overlaps GUILDHALL_RESERVED_NETWORKS")
	ErrLudusAdmin       = errors.New("a Ludus admin user already has this person's Ludus user ID; Guildhall will not act as an admin")
	ErrExamKey          = errors.New("you hold a Range of an Exam, so Guildhall does not show your Ludus key now: with it you could read its answers and change what its grader runs. Destroy that Range first")
	ErrNoKey            = errors.New("only an Admin sees the key of their own Ludus user, and an Instructor while an Admin allows it on Settings")
	ErrLudusUserChanged = errors.New("your Ludus user changed while Guildhall was getting its key; try again")
	ErrLinkedKey        = errors.New("an Admin linked your account to a Ludus user that Guildhall did not create, so Guildhall does not reset its key: whoever uses that key would lose access. Use that Ludus user's own key")
	ErrBadSettings      = errors.New("the Range Limit, simultaneous deploys, and Range Lifetime must each be a whole number from 1 to " + fmt.Sprint(maxSetting) +
		", and so must the Server Budget while it is on, and what the Forge may keep")
	ErrNoExtension   = errors.New("Range extension or Range Lifetime is turned off on this server")
	ErrExtended      = errors.New("this Range was extended already: it can be extended again in its last hour, unless it is being destroyed")
	ErrNoWorkstation = errors.New("this Range has no Workstation; reach it over WireGuard")
	// ErrNoAccess is Ludus refusing the owner's own Ludus user the Range: their access was revoked there. Guildhall keeps
	// its own grant and an admin key, so it checks the owner's before it hands out any way in.
	ErrNoAccess = errors.New("the owner's Ludus account no longer reaches this Range in Ludus, so Guildhall will not open it. An Admin can restore that access in Ludus; then try again")
	// ErrNotOurs is Ludus holding, under the Range's ID, something other than the Range Guildhall made, or nothing.
	ErrNotOurs = errors.New("the Range under this ID in Ludus is no longer the one Guildhall made, so Guildhall will not open it")
	// ErrNoWorkstationVM is Ludus listing no Workstation VM in the Range now.
	ErrNoWorkstationVM = errors.New("Ludus lists no Workstation VM in this Range now, so Guildhall will not open it; try again once the VM is back")
	// ErrLudusAway refuses a launch at once. The Launch Queue waits for room on the server, never for a Ludus that is gone.
	ErrLudusAway = errors.New("Ludus does not answer, so nothing was launched. Try again once it does")
	// ErrLudusUnanswered is Ludus failing to say whether the owner still reaches the Range. Nothing is opened.
	ErrLudusUnanswered = errors.New("Ludus did not answer whether this Range can be opened; try again")
	ErrNotDeployed     = errors.New("this works once the Range is deployed")
	ErrNoPerson        = errors.New("no such person")
	ErrHasLudusUser    = errors.New("this person already has a Ludus user")
	ErrLudusUserMaking = errors.New("Ludus is still making this person's Ludus user; try again in a few minutes")
	ErrNoLudusUser     = errors.New("Ludus has no user with that ID")
	ErrOurLudusUser    = errors.New("that Ludus user is one Guildhall made; link only a user created outside Guildhall")
	ErrLudusTaken      = errors.New("another person is already linked to that Ludus user")
	ErrNotDisabled     = errors.New("disable this person first")
	ErrInviteUsed      = errors.New("this person has used their invite: an Admin disables or deletes them")
	ErrNotYourInvite   = errors.New("only an Admin, or whoever invited this person, takes the invite back")
	ErrPersonGoing     = errors.New("this person is being deleted")
	// ErrRecordsRetained refuses removing a person who has learning records: they stay until an Admin
	// erases the person (ErasePerson), so Disable is how to offboard them.
	ErrRecordsRetained = errors.New("this person has learning records, which a Delete does not take: disable them, or erase them with their records")
	ErrNoReset         = errors.New("only a Range Unit's Range has a snapshot to reset to")
	// ErrSubmitWaits asks the owner of a Range before a Destroy that uses up an Exam's Submit.
	ErrSubmitWaits = errors.New("Your Exam Submit on this Range still waits to be graded. Destroy the Range now and that Submit counts as used, with every Check on a VM failed")
	ErrResetBusy   = errors.New("Reset works once the Range is deployed and no Submit is being graded")
	ErrUnitHeld    = errors.New("you already hold this Range Unit's Range; open it, or destroy it to launch the Range Unit again")
)

// Unit names the Range Unit of a Course a Range is launched for; the zero Unit is a Range launched by itself.
// Checks are the unit's, as stored: the launch makes a Range's secrets for those that name a VM.
type Unit struct {
	Simulation    int64
	Course, Key   string
	CourseID      int64 // the Course version launched from, when known
	Sitting       int64 // the Exam sitting (its Assignment) launched in; 0 outside an Exam
	Checks        []api.Check
	RequireDomain string                      // VM to verify before recording a Submit
	Release       int64                       // the release this launch tests: with a Key, that Range Unit of it; else its Range design
	Exam          bool                        // the Course is an Exam
	Recheck       func(context.Context) error // recheck a Range Unit launch after waiting for limits
}

// LimitError refuses a launch over a limit, saying what is in use.
type LimitError string

func (e LimitError) Error() string { return string(e) }

// maxSetting keeps every setting well inside the database's int.
const maxSetting = 1_000_000

// The kinds of job, each with its own limit (jobs.Kind).
const (
	jobRange     = "range"      // walks a Range from launching to deployed or failed, and through a Reset
	jobDestroy   = "destroy"    // removes a Range
	jobGrade     = "grade"      // grades an Attempt
	jobTest      = "test"       // grades a test run of a release
	jobLudusUser = "ludus_user" // ends a person's Ludus user, and a removed person
)

// workers is how many jobs of one kind run at once.
const workers = 10

// personClaim is held by whoever makes, deletes or resets the key of a person's Ludus user, or gives it a Range.
func personClaim(id int64) string { return fmt.Sprintf("ludus user of person %d", id) }

type Config struct {
	Reserved []*net.IPNet // GUILDHALL_RESERVED_NETWORKS
	Poll     time.Duration
	Timeout  time.Duration    // of one run of a Range's job; 0 is 3 minutes, as a step makes a few Ludus calls, each with its own limit
	Sweep    time.Duration    // how often Guildhall looks for Ranges whose Range Lifetime ended
	Now      func() time.Time // Guildhall's clock for Range Lifetimes; tests move it on
	Grader   catalog.Role     // Guildhall's grader role, from the binary
	Secret   []byte           // Guildhall's key file, from which the grader's credentials come
	Tunnel   Tunnel           // the way into Ranges
	Results  Results          // files a graded Attempt with the Course; nil is off
	// Audit keeps why each Range is destroyed and what became of it; nil keeps the default number
	// of events in the pool's audit.
	Audit *audit.Log
	// OutsidePublishing runs in each sweep while it writes the Ranges made outside Guildhall it read, before it commits; tests pause a sweep there. Nil is nothing.
	OutsidePublishing func()
	Sweeps            []jobs.Sweep // of other parts of Guildhall, run beside its own
}

// Results files a graded Attempt in its person's registration of the Course, in the grade's transaction
// (catalog.Catalog.RecordAttempt).
type Results interface {
	RecordAttempt(ctx context.Context, tx *db.Tx, id int64) error
	// ReadyTest has Ludus hold what the test run of release id deploys, or says what it waits for.
	ReadyTest(ctx context.Context, audits *audit.Log, id int64) (busy string, err error)
}

// warnBefore is how long before a Range's end its owner is warned.
const warnBefore = time.Hour

type Ranges struct {
	pool  *db.DB
	ludus *ludus.Client
	cfg   Config
	log   *slog.Logger
	jobs  *jobs.Runner
	// audits keeps the causes of destroys and the observations of the workers that run them.
	audits *audit.Log
	// unreached is the last Range the grader could not reach while the tunnel worked.
	unreached atomic.Pointer[Unreached]
	// held is the query that names the tables holding rows of one person ($1), read from the database's own foreign
	// keys to people at startup: every table that references a person but the ephemeral ones.
	held string
	// sent is when this process sent the calls marked in the database, by the mark's time: a clock that jumps ends none.
	sent sync.Map
	// read is how many lines of a running deploy's log were read, by Range: after a restart it is read from the start.
	read sync.Map
	// cleared is when Ludus was asked to remove the VMs of a Range, by Range.
	cleared sync.Map
}

// Ephemeral are the tables whose rows of a person are working state, not learning history: logins and where they came from, Ranges (destroyed
// before a removal), Assignment rosters, the Classes they learn in and teach and what Guildhall noted of their Ludus user. A
// table.column is one key alone: whom they invited stays without them. Every other table with a foreign key to people holds
// history, so a row there keeps the person, a table added later included.
var Ephemeral = []string{"sessions", "ranges", "assignment_people", "collection_receipts", "ludus_keys_shown", "ludus_unbound", "api_keys", "sign_in_places",
	"class_people", "class_instructors", "people.invited_by"}

// heldQuery makes, of the foreign keys to people, the one query that names, for person $1, each table other than
// Ephemeral that holds a row of them.
func heldQuery(ctx context.Context, pool *db.DB) (string, error) {
	refs, err := pool.References(ctx, "people")
	if err != nil {
		return "", err
	}
	var parts []string
	for _, x := range refs {
		if !slices.Contains(Ephemeral, x.Table) && !slices.Contains(Ephemeral, x.Table+"."+x.Column) {
			parts = append(parts, fmt.Sprintf("CASE WHEN EXISTS (SELECT 1 FROM %s WHERE %s = $1) THEN '%s ' ELSE '' END", x.Table, x.Column, x.Table))
		}
	}
	if len(parts) == 0 {
		return "", errors.New("no table references people")
	}
	return "SELECT " + strings.Join(parts, " || "), nil
}

// Held names the tables holding learning history of person: any of them keeps the person.
func (r *Ranges) Held(ctx context.Context, q db.DBTX, person int64) ([]string, error) {
	var held string
	err := q.QueryRowContext(ctx, r.held, person).Scan(&held)
	return slices.Compact(strings.Fields(held)), err
}

func New(pool *db.DB, lc *ludus.Client, cfg Config, log *slog.Logger) (*Ranges, error) {
	if cfg.Poll == 0 {
		cfg.Poll = 10 * time.Second
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 3 * time.Minute
	}
	if cfg.Sweep == 0 {
		cfg.Sweep = time.Minute
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if len(cfg.Secret) == 0 {
		return nil, errors.New("Guildhall has no key file to work out the grader's credentials from")
	}
	r := &Ranges{pool: pool, ludus: lc, cfg: cfg, log: log, audits: cfg.Audit}
	if r.audits == nil {
		r.audits = audit.New(pool, audit.DefaultKeep)
	}
	hctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	held, err := heldQuery(hctx, pool)
	cancel()
	if err != nil {
		return nil, fmt.Errorf("read the tables that reference people: %w", err)
	}
	r.held = held
	r.jobs = jobs.New(pool, log, cfg.Poll, []jobs.Kind{
		{Name: jobRange, Limit: workers, Timeout: cfg.Timeout, GaveUp: r.gaveUp, Run: func(ctx context.Context, j jobs.Job) error { return r.work(ctx, j, false) }},
		{Name: jobDestroy, Limit: workers, Timeout: cfg.Timeout, GaveUp: r.destroyGaveUp, RetryChanged: seatRetry, Run: func(ctx context.Context, j jobs.Job) error { return r.work(ctx, j, true) }},
		{Name: jobGrade, Limit: workers, Timeout: 2 * time.Minute, Run: r.grade}, // an events query may take 90 seconds
		{Name: jobTest, Limit: workers, Timeout: 2 * time.Minute, Run: r.gradeTest},
		{Name: jobLudusUser, Limit: workers, Timeout: 3 * time.Minute, Run: r.deleteLudusUser},
	}, append([]jobs.Sweep{
		// The ends are in Guildhall's records, so a restart loses no timer.
		{Name: "Range Lifetime", Every: cfg.Sweep, Run: r.endLifetimes},
		// Apart: Ludus being out of reach must not hold up the Range Lifetimes.
		{Name: "the Ranges made outside Guildhall", Every: cfg.Sweep, Run: r.syncOutside},
		{Name: "the Ludus keys of who may have none any more", Every: cfg.Sweep, Run: r.endKeys}}, cfg.Sweeps...)...)
	return r, nil
}

// Start runs the background work until Stop.
func (r *Ranges) Start(ctx context.Context) { r.jobs.Start(ctx) }

// Stop cancels running jobs; each is taken up again at the next start.
func (r *Ranges) Stop(ctx context.Context) error { return r.jobs.Stop(ctx) }

// Reserved are the networks no VM of a Range reaches.
func (r *Ranges) Reserved() []*net.IPNet { return r.cfg.Reserved }

// Now is Guildhall's clock, which tests move on.
func (r *Ranges) Now() time.Time { return r.cfg.Now() }

// ludusAway is why nothing may launch now while Ludus does not answer.
func (r *Ranges) ludusAway(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := r.ludus.Version(ctx); ludus.Unready(err) {
		return err
	} else if ludus.Uncertain(err) && !errors.Is(err, ludus.ErrFenced) { // one that answers an error does answer
		return ErrLudusAway
	}
	return nil
}

// Launch records a new Range of the Blueprint for p, with the Workstation
// template p chose (empty for its default), and starts it, or puts it in the
// Launch Queue when it does not fit now. Anyone launches an Approved Blueprint;
// a Candidate launches only as the test of its release (unit.Release), which who may test was checked for.
// The Range Limit and Server Budget apply to everyone, Admins and Instructors too.
// A Range Unit's Range is launched the same way, one at a time per person and unit.
func (r *Ranges) Launch(ctx context.Context, p db.Person, blueprintID int64, workstation string, unit Unit) (api.Range, error) {
	if err := r.ludus.Settings().Err; err != nil {
		return api.Range{}, err
	}
	if err := r.ludusAway(ctx); err != nil {
		return api.Range{}, err
	}
	q := db.New(r.pool)
	b, err := q.GetBlueprint(ctx, blueprintID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && b.Status == "candidate" && unit.Release == 0) {
		return api.Range{}, ErrNoBlueprint
	} else if err != nil {
		return api.Range{}, err
	}
	// A Range Unit launches the design its Course release holds, whatever became of it since.
	switch held := (unit.Course != "" || unit.Release != 0) && b.ApprovedAt.Valid; {
	case b.Status == "retired" && !held:
		return api.Range{}, ErrRetired
	case b.Status == "replaced" && !held:
		return api.Range{}, ErrReplaced
	}
	ws, err := workstationOf(b)
	if err != nil {
		return api.Range{}, err
	}
	switch {
	case ws == nil && workstation != "":
		return api.Range{}, ErrWorkstation
	case ws != nil && workstation == "":
		workstation = ws.Default
	case ws != nil && !slices.Contains(ws.Allowed, workstation):
		return api.Range{}, ErrWorkstation
	}
	// What the Range will run, its Workstation's template set.
	config, err := rangeConfig(b, workstation)
	if err != nil {
		return api.Range{}, err
	}
	// A Blueprint version approved after the Course may not run its Checks: refused before anything is made. Why is
	// for staff only, as it names the Checks' VMs and logs.
	if len(unit.Checks) > 0 {
		if err := catalog.ChecksFit(unit.Checks, config); err != nil {
			why := ""
			if p.IsAdmin || p.IsInstructor || p.IsAuthor {
				why = " (" + err.Error() + ")"
			}
			return api.Range{}, UnitError("The Range design this Range Unit launches now cannot run its Checks" + why + ". " +
				"Nothing was launched: ask staff to restore a Range design the unit can run on.")
		}
	}
	// What a release under test needs comes to Ludus right before its Range is made (create).
	if b.Status != "candidate" {
		if err := r.checkInstalled(ctx, q, b); err != nil {
			return api.Range{}, err
		}
	}
	// A Check on a VM adds Guildhall's grader role to the Range (withGrader).
	grader := slices.ContainsFunc(unit.Checks, func(k api.Check) bool { return k.VM != "" })
	// An existing account is checked now. A failed look-up refuses nothing here: the launch checks again when it
	// leaves the Launch Queue, and retries a failed look-up there.
	var read *readError
	if err := r.checkOwnRoles(ctx, p, b.ID, grader); err != nil && !errors.As(err, &read) {
		return api.Range{}, err
	}
	var checkVMs []string
	for _, k := range unit.Checks {
		if k.VM != "" {
			checkVMs = append(checkVMs, k.VM)
		}
	}
	if err := r.checkGrader(ctx, q, p, config, checkVMs, unit.Exam); err != nil && !errors.As(err, &read) {
		return api.Range{}, err
	}
	steps, err := stepsOf(config, grader, unit.Course != "" || unit.Key != "")
	if err != nil {
		return api.Range{}, err
	}
	var row db.Range
	var s db.Setting
	var place map[int64]int
	err = r.pool.Tx(ctx, func(tx *db.Tx) (err error) {
		q := db.New(tx)
		if s, err = q.GetSettings(ctx); err != nil {
			return err
		}
		if err := checkLimits(ctx, q, s, p, b); err != nil {
			return err
		}
		// Past the Server Budget or the simultaneous deploys, each while it is on, the launch waits in the Launch Queue.
		state := "launching"
		if s.ServerBudgetOn || s.MaxDeploysOn {
			need, err := catalog.RAMGB(b.RangeConfig)
			if err != nil {
				return err
			}
			// The launch being pressed has no ID yet, so it is 0 in the line.
			if start, err := startable(ctx, q, s, waiting{ram: need}); err != nil {
				return err
			} else if !start[0] {
				state = "queued"
			}
		}
		if unit.Course != "" && unit.Simulation == 0 {
			held, err := q.HoldsUnitRange(ctx, db.HoldsUnitRangeParams{PersonID: p.ID, Course: unit.Course, Unit: unit.Key})
			if err != nil || held {
				return cmp.Or(err, ErrUnitHeld)
			}
		}
		if unit.Recheck != nil {
			if err := unit.Recheck(db.InTx(ctx, tx)); err != nil {
				return err
			}
		}
		// Kept while Range Lifetime is off too; turning it on restarts every Range's lifetime.
		end := r.cfg.Now().Add(time.Duration(s.RangeLifetimeHours) * time.Hour)
		// A letter first and random after, so it never names a Range Guildhall did not create. Short, as Blueprints name
		// Windows hosts {{ range_id }}-DC01 and the like, and Ludus refuses two domain VMs whose names share their
		// first 15 characters once it fills in the range ID (troubleshooting.md). 5 characters of base32 are 33 million IDs.
		var test int64
		var look db.Time
		if unit.Release != 0 {
			if n, err := q.CountTestRanges(ctx, p.ID); err != nil {
				return err
			} else if n >= maxTests {
				return LimitError(fmt.Sprintf("You hold %d test Ranges, and nobody holds more at once. Destroy one, or let it go by itself after its test.", n))
			}
			look = db.At(r.cfg.Now().Add(solveWithin))
		}
		var run db.TestRun
		if unit.Release != 0 {
			if run, err = q.AddTestRun(ctx, db.AddTestRunParams{ReleaseID: unit.Release, Unit: unit.Key, Person: p.ID, Email: p.Email, Workstation: workstation}); err != nil {
				return err
			}
			if unit.Key != "" { // the test of a Range design is its deploy
				test = run.ID
			}
		}
		row, err = q.CreateRange(ctx, db.CreateRangeParams{
			LudusRangeID: "r" + strings.ToLower(rand.Text()[:5]), LudusMarker: strings.ToLower(rand.Text()[:12]), PersonID: p.ID, BlueprintID: b.ID, Workstation: workstation,
			EndsAt: db.At(end), Course: unit.Course, Unit: courseUnit(unit),
			Grader: slices.ContainsFunc(unit.Checks, onVM), State: state, Exam: unit.Exam,
			CourseID: sql.NullInt64{Int64: unit.CourseID, Valid: unit.CourseID != 0}, Sitting: unit.Sitting, TestRun: test, TestOf: unit.Release, LookUntil: look, Steps: steps,
		})
		if err != nil {
			return err
		}
		if unit.Simulation != 0 {
			if err := q.KeepPreviousSeat(ctx, db.KeepPreviousSeatParams{SimulationID: unit.Simulation, PersonID: p.ID}); err != nil {
				return err
			}
			n, err := q.BindSeat(ctx, db.BindSeatParams{SimulationID: unit.Simulation, PersonID: p.ID, NewRange: row.ID})
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrUnitHeld
			}
		}
		if run.ID != 0 {
			if err := q.TestRunRange(ctx, db.TestRunRangeParams{ID: run.ID, RangeID: row.ID}); err != nil {
				return err
			}
		}
		// A launch from the Ranges page of the Approved version is what a Blueprint Assignment asks for; a test deploy or a Range Unit is not.
		if unit.Simulation == 0 && unit.Course == "" && unit.Release == 0 && b.Status == "approved" {
			if err := q.RecordLaunch(ctx, db.RecordLaunchParams{PersonID: p.ID, Slug: b.Slug}); err != nil {
				return err
			}
		}
		// Refused, and nothing is kept, when the version stopped being a Candidate since it was read.
		if b.Status == "candidate" {
			if now, err := q.GetBlueprint(ctx, b.ID); err != nil || now.Status == "replaced" {
				return cmp.Or(err, ErrReplaced)
			} else if now.Status != "candidate" {
				return ErrNotCandidate
			}
		}
		// A Range Unit's launch is activity in its Course, kept after the Range is gone.
		if unit.Course != "" && unit.Simulation == 0 {
			if err := q.RecordCourseLaunch(ctx, db.RecordCourseLaunchParams{PersonID: p.ID, Course: unit.Course}); err != nil {
				return err
			}
			if unit.CourseID != 0 {
				if unit.Sitting != 0 { // as Catalog.Launch does
					if _, err := q.TakeExam(ctx, db.TakeExamParams{AssignmentID: unit.Sitting, PersonID: p.ID, CourseID: sql.NullInt64{Int64: unit.CourseID, Valid: true}}); err != nil {
						return err
					}
				}
				if err := q.StartRelease(ctx, db.StartReleaseParams{PersonID: p.ID, ID: unit.CourseID}); err != nil {
					return err
				}
				if err := q.RecordCourseVersionLaunch(ctx, db.RecordCourseVersionLaunchParams{PersonID: p.ID, CourseID: unit.CourseID}); err != nil {
					return err
				}
			}
		}
		for _, k := range unit.Checks {
			if k.VM == "" {
				continue
			}
			var flag string
			if k.Kind == "seeded_flag" {
				flag = newFlag()
			}
			if err := q.AddRangeCheck(ctx, db.AddRangeCheckParams{RangeID: row.ID, CheckKey: k.Key, Vm: k.VM, Path: k.Path, Flag: flag, Source: k.Source}); err != nil {
				return err
			}
		}
		if err := r.jobs.Add(ctx, q, jobRange, row.ID); err != nil {
			return err
		}
		place, err = positions(ctx, q)
		return err
	})
	if err != nil {
		return api.Range{}, err
	}
	out := r.toAPI(row, b.Name, b.Version, p.Email, s.RangeLifetimeOn, 0)
	out.Position = place[row.ID]
	return out, nil
}

// waiting is one launch in the Launch Queue and the RAM it needs.
type waiting struct {
	id  int64
	ram float64
}

// startable returns which Ranges of the Launch Queue may start now, with more, launches being pressed now, last in line.
func startable(ctx context.Context, q *db.Queries, s db.Setting, more ...waiting) (map[int64]bool, error) {
	rows, err := q.ListQueue(ctx)
	if err != nil {
		return nil, err
	}
	line := make([]waiting, 0, len(rows)+len(more))
	for _, x := range rows {
		gb, err := catalog.RAMGB(x.RangeConfig)
		if err != nil {
			return nil, err
		}
		line = append(line, waiting{id: x.ID, ram: gb})
	}
	ram, _, err := usage(ctx, q, 0) // no one's Ranges: only the server's RAM
	if err != nil {
		return nil, err
	}
	starting, err := q.CountStarting(ctx)
	if err != nil {
		return nil, err
	}
	return admit(append(line, more...), ram, int(starting), s), nil
}

// admit lets out of the line, first come first served, each launch that fits the Server Budget and finds a
// free deploy slot, each while it is on. One that does not fit leaves the room to those behind it that do.
func admit(line []waiting, ram float64, starting int, s db.Setting) map[int64]bool {
	out := map[int64]bool{}
	for _, w := range line {
		if s.MaxDeploysOn && starting >= int(s.MaxDeploys) {
			break
		}
		if s.ServerBudgetOn && ram+w.ram > float64(s.ServerBudgetGb.Int32) {
			continue
		}
		out[w.id] = true
		ram += w.ram
		starting++
	}
	return out
}

// positions returns each waiting Range's place in the Launch Queue, from 1.
func positions(ctx context.Context, q *db.Queries) (map[int64]int, error) {
	rows, err := q.ListQueue(ctx)
	out := make(map[int64]int, len(rows))
	for i, x := range rows {
		out[x.ID] = i + 1
	}
	return out, err
}

// checkLimits refuses a launch of b by p past p's Range Limit, which counts waiting launches too, or one
// bigger than the whole Server Budget, which would wait for ever; each while it is on. A launch that only
// does not fit now waits in the Launch Queue instead.
func checkLimits(ctx context.Context, q *db.Queries, s db.Setting, p db.Person, b db.Blueprint) error {
	if s.RangeLimitOn {
		_, mine, err := usage(ctx, q, p.ID)
		if err != nil {
			return err
		}
		if len(mine) >= int(s.RangeLimit) {
			return LimitError(fmt.Sprintf("You hold %d of your %d Ranges (%s). Destroy one to launch another.",
				len(mine), s.RangeLimit, strings.Join(mine, ", ")))
		}
	}
	if !s.ServerBudgetOn {
		return nil
	}
	need, err := catalog.RAMGB(b.RangeConfig)
	if err != nil {
		return err
	}
	if budget := float64(s.ServerBudgetGb.Int32); need > budget {
		return LimitError(fmt.Sprintf("%s needs %g GB of RAM, more than the whole Server Budget of %g GB, so it could never start. Ask an Admin to raise the budget.",
			b.Name, need, budget))
	}
	return nil
}

// usage returns the RAM every Range Guildhall holds or sees made outside it uses, and the Blueprint names of personID's Ranges.
// A Range waiting in the Launch Queue is one of its owner's but uses no RAM yet.
// shortcut: parses every Range's config on each call; store a Blueprint's RAM if launches or the status get slow.
func usage(ctx context.Context, q *db.Queries, personID int64) (float64, []string, error) {
	rows, err := q.ListRangeUse(ctx)
	if err != nil {
		return 0, nil, err
	}
	ram, err := q.OutsideRAM(ctx)
	if err != nil {
		return 0, nil, err
	}
	var mine []string
	for _, x := range rows {
		gb, err := catalog.RAMGB(x.RangeConfig)
		if err != nil {
			return 0, nil, err
		}
		if x.State != "queued" {
			ram += gb
		}
		if x.PersonID == personID {
			mine = append(mine, x.Name)
		}
	}
	return ram, mine, nil
}

// Usage is what is used and left of the limits, for p.
func (r *Ranges) Usage(ctx context.Context, p db.Person) (api.Usage, error) {
	q := db.New(r.pool)
	s, err := q.GetSettings(ctx)
	if err != nil {
		return api.Usage{}, err
	}
	ram, mine, err := usage(ctx, q, p.ID)
	u := api.Usage{RAMUsedGB: ram, RangesUsed: len(mine), RangeExtension: s.RangeLifetimeOn && s.RangeExtension, OutsideTracked: s.TrackOutsideRanges}
	if s.RangeLifetimeOn {
		u.RangeLifetimeHours = int(s.RangeLifetimeHours)
	}
	if s.ServerBudgetOn {
		u.ServerBudgetGB = int(s.ServerBudgetGb.Int32)
	}
	if s.RangeLimitOn {
		u.RangeLimit = int(s.RangeLimit)
	}
	return u, err
}

// Settings returns the limits an Admin sets.
func (r *Ranges) Settings(ctx context.Context) (api.Settings, error) {
	s, err := db.New(r.pool).GetSettings(ctx)
	return api.Settings{RangeLimit: int(s.RangeLimit), ServerBudgetGB: int(s.ServerBudgetGb.Int32), MaxDeploys: int(s.MaxDeploys),
		RangeLifetimeHours: int(s.RangeLifetimeHours), RangeExtension: s.RangeExtension,
		RangeLimitOn: s.RangeLimitOn, ServerBudgetOn: s.ServerBudgetOn, MaxDeploysOn: s.MaxDeploysOn, RangeLifetimeOn: s.RangeLifetimeOn,
		TrackOutsideRanges: s.TrackOutsideRanges, SecondPerson: &s.SecondPerson, ForgeLimitGB: int(s.ForgeLimitGb), ForgeLimitOn: &s.ForgeLimitOn,
		InstructorKeys: &s.InstructorKeys, WatchersShown: s.WatchersShown}, err
}

// SetWatchersShown says whether participants are shown who watches their screen, and reports whether that is new.
func (r *Ranges) SetWatchersShown(ctx context.Context, shown bool) (bool, error) {
	n, err := db.New(r.pool).SetWatchersShown(ctx, shown)
	return n > 0, err
}

// SetSettings changes the limits. Ranges already held stay, even past a lowered limit,
// and keep their end; a new Range Lifetime applies to new Ranges and extensions.
// Turning Range Lifetime on starts a full lifetime for every Range, so none is destroyed at once.
func (r *Ranges) SetSettings(ctx context.Context, s api.Settings) error {
	budgetMin := 0 // a Server Budget that is off may be unset
	if s.ServerBudgetOn {
		budgetMin = 1
	}
	if min(s.RangeLimit, s.MaxDeploys, s.RangeLifetimeHours) < 1 || s.ServerBudgetGB < budgetMin || s.ForgeLimitOn != nil && s.ForgeLimitGB < 1 ||
		max(s.RangeLimit, s.ServerBudgetGB, s.MaxDeploys, s.RangeLifetimeHours, s.ForgeLimitGB) > maxSetting {
		return ErrBadSettings
	}
	return r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		old, err := q.GetSettings(ctx)
		if err != nil {
			return err
		}
		second := old.SecondPerson // a request that does not name it changes nothing
		if s.SecondPerson != nil {
			second = *s.SecondPerson
		}
		forgeGB, forgeOn := old.ForgeLimitGb, old.ForgeLimitOn
		if s.ForgeLimitOn != nil {
			forgeGB, forgeOn = int32(s.ForgeLimitGB), *s.ForgeLimitOn
		}
		instructorKeys := old.InstructorKeys
		if s.InstructorKeys != nil {
			instructorKeys = *s.InstructorKeys
		}
		if s.RangeLifetimeOn && !old.RangeLifetimeOn {
			end := r.cfg.Now().Add(time.Duration(s.RangeLifetimeHours) * time.Hour)
			if err := q.RestartLifetimes(ctx, db.At(end)); err != nil {
				return err
			}
		}
		if err := q.SetSettings(ctx, db.SetSettingsParams{
			RangeLimit: int32(s.RangeLimit), ServerBudgetGb: sql.NullInt32{Int32: int32(s.ServerBudgetGB), Valid: s.ServerBudgetGB > 0},
			MaxDeploys: int32(s.MaxDeploys), RangeLifetimeHours: int32(s.RangeLifetimeHours), RangeExtension: s.RangeExtension,
			RangeLimitOn: s.RangeLimitOn, ServerBudgetOn: s.ServerBudgetOn, MaxDeploysOn: s.MaxDeploysOn, RangeLifetimeOn: s.RangeLifetimeOn,
			TrackOutsideRanges: s.TrackOutsideRanges, SecondPerson: second,
			ForgeLimitGb: forgeGB, ForgeLimitOn: forgeOn, InstructorKeys: instructorKeys,
		}); err != nil {
			return err
		}
		// Off at once: nothing made outside Guildhall is listed or counted after Save. A sweep that wrote what it read has
		// committed and this delete sees its rows; a later one sees tracking off.
		if !s.TrackOutsideRanges {
			return q.PruneOutsideRanges(ctx, "")
		}
		return nil
	})
}

// Changed is closed at the next write to the database.
func (r *Ranges) Changed() <-chan struct{} { return r.pool.Changed() }

// Tell is news that is in no table: db.DB.Tell.
func (r *Ranges) Tell() { r.pool.Tell() }

// List returns p's own Ranges, an Admin's too.
func (r *Ranges) List(ctx context.Context, p db.Person) ([]api.Range, error) {
	return r.list(ctx, db.Who(p.ID))
}

// Everyones lists all Ranges, for an Admin.
func (r *Ranges) Everyones(ctx context.Context) ([]api.Range, error) { return r.list(ctx, db.Who(0)) }

// list is the Ranges of who.
func (r *Ranges) list(ctx context.Context, who db.People) ([]api.Range, error) {
	q := db.New(r.pool)
	s, err := q.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListRanges(ctx, db.ListRangesParams(who))
	if err != nil {
		return nil, err
	}
	place, err := positions(ctx, q)
	if err != nil {
		return nil, err
	}
	units := map[int64][]api.CourseUnit{} // by Course version
	out := make([]api.Range, 0, len(rows))
	for _, x := range rows {
		rg := r.toAPI(db.Range{ID: x.ID, Number: x.Number, State: x.State, StateSince: x.StateSince, Error: x.Error, CreatedAt: x.CreatedAt,
			EndsAt: x.EndsAt, Extended: x.Extended, Workstation: x.Workstation, Course: x.Course, Unit: x.Unit,
			Steps: x.Steps, Step: x.Step, CreateAttemptedAt: x.CreateAttemptedAt},
			x.BlueprintName, x.BlueprintVersion, x.OwnerEmail, s.RangeLifetimeOn, x.Usual)
		rg.Release = x.CourseID.Int64
		rg.Simulation, rg.SimulationID = x.Simulation != 0, x.Simulation
		rg.Position, rg.CourseTitle = place[x.ID], x.CourseTitle
		if x.Unit != "" {
			us, ok := units[x.CourseID.Int64]
			if !ok {
				if us, err = catalog.Units(x.CourseUnits); err != nil {
					return nil, err
				}
				units[x.CourseID.Int64] = us
			}
			if i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == x.Unit }); i >= 0 {
				rg.UnitTitle = us[i].Title
			}
		}
		out = append(out, rg)
	}
	return out, nil
}

// Get returns one Range p looks after. The login of its Workstation is for its owner and Admins, who may open it.
func (r *Ranges) Get(ctx context.Context, p db.Person, id int64) (api.Range, error) {
	row, err := r.lookedAfter(ctx, p, id)
	if err != nil {
		return api.Range{}, err
	}
	list, err := r.list(ctx, db.Who(row.PersonID))
	if err != nil {
		return api.Range{}, err
	}
	if i := slices.IndexFunc(list, func(x api.Range) bool { return x.ID == id }); i >= 0 {
		if row.PersonID != p.ID && !p.IsAdmin {
			list[i].Login = nil
		}
		return list[i], nil
	}
	return api.Range{}, ErrNotFound
}

// Why a Range is destroyed, as the audit keeps it: its owner, an Instructor or an Admin pressed Destroy, or Leave
// the Launch Queue on a Range still waiting in it; its Range Lifetime ended; or an Admin removed its owner's Ludus user or
// deleted its owner.
const (
	ReasonOwner               = "owner"
	ReasonInstructor          = "instructor"
	ReasonAdmin               = "admin"
	ReasonOwnerLeftQueue      = "owner_left_queue"
	ReasonInstructorLeftQueue = "instructor_left_queue"
	ReasonAdminLeftQueue      = "admin_left_queue"
	ReasonLifetime            = "lifetime"
	ReasonTestEnded           = "test_ended"
	ReasonLudusUserRemoved    = "ludus_user_removed"
	ReasonPersonDeleted       = "person_deleted"
	ReasonWaitedTooLong       = "waited_too_long" // a Submit
	// An Admin gave up the Ludus server it was on, which still answered then, or did not.
	ReasonServerAnswered = "ludus_server_answered"
	ReasonServerSilent   = "ludus_server_silent"
)

// System is the audit's principal for what Guildhall does by itself: a sweep's destroy, and every observation of the
// workers that run destroys.
const System = "guildhall"

// Cause is the signed-in Admin and the ID of their request, which a destroy Guildhall runs for them is kept under.
type Cause struct{ Principal, Correlation string }

// DestroyRequest is what a press of Destroy asked for: whose Range, its Ludus Range ID once allocated (empty before),
// why, and whether the Range was already being destroyed, which makes it a retry of the first request.
type DestroyRequest struct {
	OwnerID      int64
	LudusRangeID string
	Reason       string
	Retry        bool
}

func removalRequest(p db.Person, row db.Range) DestroyRequest {
	d := DestroyRequest{OwnerID: row.PersonID, Reason: ReasonOwner, Retry: row.State == "destroying"}
	// As in destroy, a number means the create may have reached Ludus even without an acknowledgement.
	if row.Number.Valid {
		d.LudusRangeID = row.LudusRangeID
	}
	switch queued := row.State == "queued"; {
	case row.PersonID != p.ID && p.IsAdmin && queued:
		d.Reason = ReasonAdminLeftQueue
	case row.PersonID != p.ID && p.IsAdmin:
		d.Reason = ReasonAdmin
	case row.PersonID != p.ID && queued:
		d.Reason = ReasonInstructorLeftQueue
	case row.PersonID != p.ID:
		d.Reason = ReasonInstructor
	case queued:
		d.Reason = ReasonOwnerLeftQueue
	}
	return d
}

// Destroy marks a Range p looks after for removal from Ludus and queues it. keep records the request in the same
// transaction: the request, the move to destroying and the queued job commit together, or none does. The Range keeps
// correlation, the request's ID, as the cause its worker reports under, unless it was being destroyed already.
// Asking again queues it again, which retries a destroy that gave up; it stays a retry, never a new cause.
// The returned request is filled once the Range is known to be one p looks after, a failed request's included.
// The owner of a Range an Exam's Submit still waits on is refused with ErrSubmitWaits, until they ask with useSubmit:
// that Submit is then used. Nobody else's action, such as an Admin's, costs them one: it is given back.
func (r *Ranges) Destroy(ctx context.Context, p db.Person, id int64, useSubmit bool, correlation string, keep func(context.Context, *db.Queries, DestroyRequest) error) (DestroyRequest, error) {
	var d DestroyRequest
	err := r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		row, err := r.lookedAfter(db.InTx(ctx, tx), p, id)
		if err != nil {
			return err
		}
		d = removalRequest(p, row)
		if row.PersonID == p.ID && !d.Retry {
			waiting, err := q.WaitingExamAttempts(ctx, id)
			if err != nil {
				return err
			}
			for _, at := range waiting {
				if !useSubmit {
					return ErrSubmitWaits
				}
				if err := r.useUp(ctx, tx, at, row); err != nil {
					return err
				}
			}
		}
		if err := q.StartDestroy(ctx, db.StartDestroyParams{ID: id, Reason: d.Reason, Correlation: correlation}); err != nil {
			return err
		}
		if err := r.jobs.Add(ctx, q, jobDestroy, id); err != nil {
			return err
		}
		return keep(ctx, q, d)
	})
	return d, err
}

// Extend gives a Range p may act on another full Range Lifetime, when Range extension is on: the first time whenever they
// like, and again each time it is in its last hour.
func (r *Ranges) Extend(ctx context.Context, p db.Person, id int64) (api.Range, error) {
	if _, err := r.owned(ctx, p, id); err != nil {
		return api.Range{}, err
	}
	if err := r.pool.Write(ctx, func(q *db.Queries) error {
		s, err := q.GetSettings(ctx)
		if err != nil {
			return err
		} else if !s.RangeLifetimeOn || !s.RangeExtension {
			return ErrNoExtension
		}
		row, err := q.GetRange(ctx, id)
		if err != nil {
			return db.NoRow(err, ErrNotFound)
		}
		end := row.EndsAt.Time.Add(time.Duration(s.RangeLifetimeHours) * time.Hour)
		if n, err := q.ExtendRange(ctx, db.ExtendRangeParams{ID: id, EndsAt: db.At(end), Again: db.At(r.cfg.Now().Add(warnBefore))}); err != nil || n == 0 {
			return cmp.Or(err, ErrExtended)
		}
		return nil
	}); err != nil {
		return api.Range{}, err
	}
	return r.Get(ctx, p, id)
}

// snapshotName is the snapshot of a Range Unit's Range taken right after deploy, which Reset rolls back to.
const snapshotName = "guildhall-deployed"

// Reset rolls p's own deployed Range of a Range Unit back to how it was right after deploy, and queues it.
// Attempts and passes are Guildhall's records, not the Range's, so they stay. Not even an Admin resets another person's Range.
func (r *Ranges) Reset(ctx context.Context, p db.Person, id int64) error {
	row, err := r.owned(ctx, p, id)
	switch {
	case err != nil:
		return err
	case row.PersonID != p.ID:
		return ErrNotFound
	case row.Course == "" && row.TestRun == 0:
		return ErrNoReset
	}
	return r.pool.Write(ctx, func(q *db.Queries) error {
		if n, err := q.StartReset(ctx, id); err != nil || n == 0 {
			return cmp.Or(err, ErrResetBusy)
		}
		return r.jobs.Add(ctx, q, jobRange, id)
	})
}

// endLifetimes starts the destroy of every Range whose Range Lifetime has ended, as a person's Destroy does. Each
// Range's cause is kept in the same transaction, by Guildhall under this sweep's own correlation. A Range stays
// for a Submit that waits to be graded, so an ordinary one that waited gradeWithin is given back first, which tells
// staff. An Exam's waits without a limit: given back after the Exam ended, a correct one would be lost for good.
func (r *Ranges) endLifetimes(ctx context.Context) error {
	now := r.cfg.Now()
	if err := r.endLooks(ctx, now); err != nil {
		return err
	}
	before := db.At(now.Add(-gradeWithin))
	if ended, err := db.New(r.pool).AnyLifetimeEnded(ctx, db.AnyLifetimeEndedParams{Now: db.At(now), Before: before}); err != nil || !ended {
		return err // most sweeps find none, and take no write
	}
	var rows []db.EndRangesRow
	sweep := "sweep-" + rand.Text()
	var back []db.GiveBackAttemptsRow
	err := r.pool.Tx(ctx, func(tx *db.Tx) (err error) {
		q := db.New(tx)
		back, err = q.GiveBackAttempts(ctx, db.GiveBackAttemptsParams{Before: before, Note: waitedOut})
		if err != nil {
			return err
		}
		for _, x := range back {
			if err := r.audits.RecordIn(ctx, q, audit.Event{Action: "attempt.given_back", Principal: System, Target: fmt.Sprintf("attempt:%d", x.ID),
				Outcome: audit.Failed, Correlation: sweep, OwnerID: x.PersonID, Reason: ReasonWaitedTooLong}); err != nil {
				return err
			}
		}
		rows, err = q.EndRanges(ctx, db.EndRangesParams{Now: db.At(now), Correlation: sweep})
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, x := range rows {
			if err := r.jobs.Add(ctx, q, jobDestroy, x.ID); err != nil {
				return err
			}
			e := audit.Event{Action: "range.destroy", Principal: System, Target: rangeTarget(x.ID), Outcome: audit.OK,
				Correlation: sweep, OwnerID: x.PersonID, LudusRangeID: allocated(x.Number, x.LudusRangeID), Reason: x.DestroyReason}
			if err := r.audits.RecordIn(ctx, q, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, x := range back {
			r.audit("attempt.given_back", "attempt", x.ID, "course", x.Course, "unit", x.Unit, "reason", ReasonWaitedTooLong)
		}
		for _, x := range rows {
			r.audit("range.lifetime_ended", "range", x.ID, "range_id", x.LudusRangeID, "request", sweep)
		}
	}
	return err
}

// Log returns the deploy log of a Range p looks after, from line cursor on, and the next cursor.
func (r *Ranges) Log(ctx context.Context, p db.Person, id int64, cursor int) (string, int, error) {
	row, err := r.lookedAfter(ctx, p, id)
	if err != nil {
		return "", cursor, err
	}
	owner, err := db.New(r.pool).GetPerson(ctx, row.PersonID)
	if err != nil || !row.Created || !owner.LudusUserID.Valid {
		return "", cursor, err
	}
	return r.ludus.Logs(ctx, owner.LudusUserID.String, row.LudusRangeID, cursor)
}

// Workstation returns the address and template of the Workstation of a deployed Range p may act on, once Ludus has
// confirmed its owner still reaches that Range and lists the Workstation VM.
func (r *Ranges) Workstation(ctx context.Context, p db.Person, id int64) (host, template string, err error) {
	t, err := r.target(ctx, p, id)
	if err != nil {
		return "", "", err
	}
	vm, _, err := r.liveWorkstation(ctx, t)
	return vm.IP, t.row.Workstation, err
}

// liveWorkstation returns the Workstation of a deployed Range as Guildhall placed it and as Ludus lists it now, checked
// as reach checks it.
func (r *Ranges) liveWorkstation(ctx context.Context, t target) (api.VM, ludus.VM, error) {
	ws, err := t.workstation()
	if err != nil {
		return api.VM{}, ludus.VM{}, err
	}
	lr, err := r.reach(ctx, t)
	if err != nil {
		return api.VM{}, ludus.VM{}, err
	}
	i := slices.IndexFunc(lr.VMs, func(vm ludus.VM) bool { return vm.Name == ws.Name })
	if i < 0 {
		return api.VM{}, ludus.VM{}, ErrNoWorkstationVM
	}
	return ws, lr.VMs[i], nil
}

// reach asks Ludus, as the Range's owner, for the Range, so Ludus itself says whether the owner's grant still stands,
// and checks it is the Range Guildhall made: same name, marker included, and number. It never changes or forgets
// anything, whatever the answer: a refused way in is only refused.
func (r *Ranges) reach(ctx context.Context, t target) (ludus.Range, error) {
	if t.userID == "" || !t.row.Created {
		return ludus.Range{}, ErrNotDeployed
	}
	lr, err := r.ludus.GetRange(ctx, t.userID, t.row.LudusRangeID)
	var se *ludus.StatusError
	switch {
	case errors.As(err, &se) && se.Status == http.StatusForbidden:
		r.log.Warn("Ludus refuses the owner this Range; not opening it", "range_id", t.row.LudusRangeID, "user_id", t.userID)
		return ludus.Range{}, ErrNoAccess
	case errors.As(err, &se) && se.Status == http.StatusNotFound:
		return ludus.Range{}, ErrNotOurs
	case err != nil:
		r.log.Warn("could not ask Ludus whether the owner reaches this Range; not opening it", "range_id", t.row.LudusRangeID, "err", err)
		return ludus.Range{}, ErrLudusUnanswered
	case !matches(lr, t.row):
		r.log.Warn("the Range under this ID in Ludus is not the one Guildhall made; not opening it", "range_id", t.row.LudusRangeID,
			"name", lr.Name, "number", lr.RangeNumber)
		return ludus.Range{}, ErrNotOurs
	}
	return lr, nil
}

// Topology returns the network of a Range p may act on: the VMs its config names,
// with their power and addresses as Ludus reports them now.
func (r *Ranges) Topology(ctx context.Context, p db.Person, id int64) (api.Topology, error) {
	t, err := r.target(ctx, p, id)
	if err != nil {
		return api.Topology{}, err
	}
	var live []ludus.VM
	if t.row.Created {
		lr, err := r.ludus.GetRange(ctx, t.userID, t.row.LudusRangeID)
		if err != nil {
			return api.Topology{}, err
		}
		live = lr.VMs
	}
	return topologyOf(t, live)
}

func topologyOf(t target, live []ludus.VM) (api.Topology, error) {
	vms, network, err := catalog.Network(t.config, t.ws)
	if err != nil {
		return api.Topology{}, err
	}
	for i, vm := range vms {
		vm = t.placed(vm)
		// The router is named by Ludus unless the config names it.
		if j := slices.IndexFunc(live, func(l ludus.VM) bool { return l.Name == vm.Name || (vm.Router && l.IsRouter) }); j >= 0 {
			vm.PoweredOn = live[j].PoweredOn
			vm.IP = cmp.Or(live[j].IP, vm.IP)
		}
		vms[i] = vm
	}
	return api.Topology{VMs: vms, Network: network}, nil
}

// Seat is a Range that was found for whoever asks, and the ways to its Workstation's screen.
type Seat struct {
	r *Ranges
	t target
}

func (r *Ranges) own(ctx context.Context, p db.Person, id int64) (Seat, error) {
	t, err := r.target(ctx, p, id)
	return Seat{r, t}, err
}

// Console returns a one-time VNC ticket and password for the Workstation of a deployed Range, and the Proxmox ID of the VM
// it opens.
func (s Seat) Console(ctx context.Context) (ticket, password string, vmid int, err error) {
	if vmid, err = s.ConsoleVM(ctx); err != nil {
		return "", "", 0, err
	}
	ticket, password, err = s.r.ludus.ConsoleTicket(ctx, s.t.userID, vmid)
	return ticket, password, vmid, err
}

// ConsoleVM returns the Proxmox ID of the Workstation VM of a deployed Range, as Ludus lists it now, checked as Workstation
// checks it.
func (s Seat) ConsoleVM(ctx context.Context) (int, error) {
	_, vm, err := s.r.liveWorkstation(ctx, s.t)
	return vm.ProxmoxID, err
}

// Console is Seat.Console of a Range p may act on.
func (r *Ranges) Console(ctx context.Context, p db.Person, id int64) (ticket, password string, vmid int, err error) {
	s, err := r.own(ctx, p, id)
	if err != nil {
		return "", "", 0, err
	}
	return s.Console(ctx)
}

// ConsoleVM is Seat.ConsoleVM of a Range p may act on.
func (r *Ranges) ConsoleVM(ctx context.Context, p db.Person, id int64) (int, error) {
	s, err := r.own(ctx, p, id)
	if err != nil {
		return 0, err
	}
	return s.ConsoleVM(ctx)
}

// MayUse is nil while p may act on the Range and it is deployed. It asks the database alone, so it may be asked often.
func (r *Ranges) MayUse(ctx context.Context, p db.Person, id int64) error {
	row, err := r.owned(ctx, p, id)
	if err == nil && row.State != "deployed" {
		err = ErrNotDeployed
	}
	return err
}

// MayShare is nil while the Range is the seat p takes in a live Simulation, open and deployed: whoever runs it may watch it.
func (r *Ranges) MayShare(ctx context.Context, p db.Person, id int64) error {
	ok, err := db.Or(ctx, r.pool).SharesSeat(ctx, db.SharesSeatParams{RangeID: id, PersonID: p.ID})
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}

// Desktop is the remote desktop of a Workstation: where it is, the login it ships with, and the Proxmox ID of its VM.
type Desktop struct {
	Address, Username, Password string
	Windows                     bool
	VM                          int
}

// Desktop is Seat.Desktop of a Range p may act on.
func (r *Ranges) Desktop(ctx context.Context, p db.Person, id int64) (Desktop, error) {
	s, err := r.own(ctx, p, id)
	if err != nil {
		return Desktop{}, err
	}
	return s.Desktop(ctx)
}

// Desktop returns the remote desktop of the Workstation of a deployed Range, checked as Workstation checks it.
func (s Seat) Desktop(ctx context.Context) (Desktop, error) {
	ws, vm, err := s.r.liveWorkstation(ctx, s.t)
	if err != nil {
		return Desktop{}, err
	}
	d := Desktop{Address: net.JoinHostPort(ws.IP, "3389"), Windows: ws.Windows, VM: vm.ProxmoxID}
	d.Username, d.Password = credentials(s.t.row.Workstation)
	return d, nil
}

// WireGuard returns the WireGuard config of the owner of a Range p may act on, as Ludus makes it now.
func (r *Ranges) WireGuard(ctx context.Context, p db.Person, id int64) (string, error) {
	t, err := r.target(ctx, p, id)
	if err != nil {
		return "", err
	}
	// The config is the owner's tunnel, so it is handed out from a deployed Range only while the owner still reaches
	// that Range and, when it has one, Ludus still lists its Workstation VM.
	if t.ws != nil {
		_, _, err = r.liveWorkstation(ctx, t)
	} else if t.row.State != "deployed" {
		err = ErrNotDeployed
	} else {
		_, err = r.reach(ctx, t)
	}
	if err != nil {
		return "", err
	}
	return r.ludus.WireGuard(ctx, t.userID)
}

// Power powers every VM of a deployed Range p may act on on or off.
func (r *Ranges) Power(ctx context.Context, p db.Person, id int64, on bool) error {
	t, err := r.target(ctx, p, id)
	if err != nil {
		return err
	}
	if t.row.State != "deployed" {
		return ErrNotDeployed
	}
	switch id, lr, err := r.identify(ctx, t.row); {
	case err != nil:
		return err
	case id == gone:
		return ErrNotFound
	case id == notMine:
		if waiting, err := db.New(r.pool).WaitingExamAttempts(ctx, t.row.ID); err != nil || len(waiting) > 0 {
			return cmp.Or(err, ErrNotFound) // kept for staff, as its Submit is (waitStaff)
		}
		return cmp.Or(r.forget(ctx, t.row, t.userID, lr), ErrNotFound)
	}
	return r.ludus.Power(ctx, t.userID, t.row.LudusRangeID, on)
}

// rangeIDVar is how a range config names the Range's ID, which Ludus fills in.
var rangeIDVar = regexp.MustCompile(`\{\{\s*range_id\s*\}\}`)

// target is a Range p may act on, as Guildhall sent it to Ludus.
type target struct {
	row    db.Range
	userID string           // the owner's Ludus user; empty before it exists
	ws     *api.Workstation // nil when the Blueprint has none
	config string           // the range config with the chosen Workstation template
}

func (r *Ranges) target(ctx context.Context, p db.Person, id int64) (target, error) {
	row, err := r.owned(ctx, p, id)
	if err != nil {
		return target{}, err
	}
	return r.targetOf(ctx, row)
}

func (r *Ranges) targetOf(ctx context.Context, row db.Range) (target, error) {
	q := db.New(r.pool)
	owner, err := q.GetPerson(ctx, row.PersonID)
	if err != nil {
		return target{}, err
	}
	b, err := q.GetBlueprint(ctx, row.BlueprintID)
	if err != nil {
		return target{}, err
	}
	t := target{row: row, userID: owner.LudusUserID.String}
	if t.ws, err = workstationOf(b); err != nil {
		return target{}, err
	}
	t.config = b.RangeConfig
	if t.ws != nil {
		t.config, err = withTemplate(t.config, t.ws.VM, row.Workstation)
	}
	return t, err
}

// workstation returns the Workstation VM of a deployed Range, placed.
func (t target) workstation() (api.VM, error) {
	switch {
	case t.ws == nil:
		return api.VM{}, ErrNoWorkstation
	case t.row.State != "deployed":
		return api.VM{}, ErrNotDeployed
	}
	vms, _, err := catalog.Network(t.config, t.ws)
	if i := slices.IndexFunc(vms, func(vm api.VM) bool { return vm.Workstation }); err == nil && i >= 0 {
		return t.placed(vms[i]), nil
	}
	return api.VM{}, cmp.Or(err, fmt.Errorf("the Workstation VM %s is not in the range config", t.ws.VM))
}

// placed fills in the name Ludus gives vm and, but for the router, the address Ludus puts it at.
func (t target) placed(vm api.VM) api.VM {
	vm.Name = rangeIDVar.ReplaceAllString(vm.Name, t.row.LudusRangeID)
	vm.Hostname = rangeIDVar.ReplaceAllString(vm.Hostname, t.row.LudusRangeID)
	if t.row.Number.Valid && !vm.Router {
		// Ludus addresses a VM as 10.<Range number>.<vlan>.<ip_last_octet>.
		vm.IP = fmt.Sprintf("10.%d.%d.%d", t.row.Number.Int32, vm.VLAN, vm.IPLastOctet)
	}
	return vm
}

// owned returns the Range when Guildhall's records say p owns it, and no Simulation keeps p out of it, or p is an Admin.
func (r *Ranges) owned(ctx context.Context, p db.Person, id int64) (db.Range, error) {
	x, err := db.Or(ctx, r.pool).RangeAndLock(ctx, id)
	if err != nil {
		return db.Range{}, db.NoRow(err, ErrNotFound)
	}
	if !p.IsAdmin && (x.Range.PersonID != p.ID || x.Locked) {
		return db.Range{}, ErrNotFound
	}
	return x.Range, nil
}

// lookedAfter returns the Range when p owns it, is an Admin, or is an Instructor who looks after it: enough to see it,
// read its deploy log and destroy it. Every way into a Range, and what changes a running one, takes owned.
func (r *Ranges) lookedAfter(ctx context.Context, p db.Person, id int64) (db.Range, error) {
	row, err := r.owned(ctx, p, id)
	if !errors.Is(err, ErrNotFound) {
		return row, err
	}
	q := db.Or(ctx, r.pool)
	if yours, err := catalog.ReachedRanges(ctx, q, p, id); err != nil {
		return db.Range{}, err
	} else if !yours(id) {
		return db.Range{}, ErrNotFound
	}
	row, err = q.GetRange(ctx, id)
	return row, db.NoRow(err, ErrNotFound)
}

// toAPI shows the Range's end only while Range Lifetime is on. It never fills in Why: who may read that, the handler says.
func (r *Ranges) toAPI(x db.Range, name, version, owner string, lifetimeOn bool, usual int64) api.Range {
	out := api.Range{
		ID: x.ID, Blueprint: name, BlueprintVersion: version, Owner: owner,
		Number: int(x.Number.Int32), State: x.State, Error: x.Error, Since: x.StateSince.Time, CreatedAt: x.CreatedAt.Time, Extended: x.Extended,
		Course: x.Course, Unit: x.Unit, Progress: progress(x, usual),
	}
	if lifetimeOn && x.State != "queued" { // a waiting Range's lifetime starts when it leaves the line
		out.EndsAt = &x.EndsAt.Time
		out.Warning = x.State != "destroying" && !r.cfg.Now().Before(x.EndsAt.Time.Add(-warnBefore))
	}
	if x.Workstation != "" {
		user, pass := credentials(x.Workstation)
		out.Login = &api.Login{Username: user, Password: pass}
	}
	return out
}

// PickNumber returns the lowest Usable Range number from start on that is not in used.
func PickNumber(start int, used []int, reserved []*net.IPNet) (int, bool) {
	for n := max(start, 1); n <= ludus.MaxRangeNumber; n++ {
		if !slices.Contains(used, n) && ludus.UsableNumber(n, reserved) {
			return n, true
		}
	}
	return 0, false
}

// work moves a Range on until it waits for something, and then looks again after a poll, holding no worker meanwhile.
// destroying is the job that removes it; the other one leaves a Range being destroyed alone.
func (r *Ranges) work(ctx context.Context, j jobs.Job, destroying bool) error {
	for {
		o, err := r.step(ctx, j, destroying)
		switch {
		case err != nil:
			return err // Ludus unreachable or similar: tried again after a pause
		case o == done:
			return nil
		case o == wait:
			return jobs.Later(r.cfg.Poll)
		case o == busy:
			return jobs.Later(min(r.cfg.Poll, time.Second))
		}
	}
}

type outcome int

const (
	wait outcome = iota // poll Ludus again later
	next                // move on at once
	done
	busy // another worker acts on the Range now; look again soon
)

// step moves one Range one step on. It claims the Range, so a launch and a destroy never act on it at once, reads it,
// calls Ludus with no transaction open, and writes what came of it only while the Range is still in the state it read.
//
// A step can stop anywhere and be run again: a create, deploy or delete is marked before it is sent, and while its
// outcome is unknown Ludus is asked first; every other call gives the same result when repeated.
func (r *Ranges) step(ctx context.Context, j jobs.Job, destroying bool) (outcome, error) {
	id := j.Target
	c := r.pool.TryClaim(fmt.Sprintf("range %d", id))
	if c == nil {
		return busy, nil
	}
	defer c.Release()
	q := db.New(r.pool)
	row, err := q.GetRange(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return done, nil
	} else if err != nil {
		return wait, err
	}
	if (row.State == "destroying") != destroying {
		return done, nil
	}
	o, err := r.act(ctx, row)
	if err == nil {
		if err := r.linkNote(ctx, row, o == wait, ""); err != nil {
			return wait, err
		}
		return o, nil
	}
	if ctx.Err() == nil && r.linkDown(ctx, err) {
		// Nothing is known of the Range, and no try is used up: it goes on once an Admin has mended the link.
		if row.Error != waitLink {
			r.log.Warn("a Range waits: Ludus does not take Guildhall's connection", "range", id, "state", row.State, "err", err)
		}
		return wait, r.linkNote(ctx, row, true, waitLink)
	}
	var se *ludus.StatusError
	var lookup *identityError // no answer about which Range is under the ID: try again, never a refusal
	var read *readError
	refused := errors.As(err, &se) && se.Status/100 == 4 && !errors.As(err, &lookup) && !errors.As(err, &read) &&
		(se.Status != http.StatusForbidden || j.Try >= forbiddenTries) // access taken away may be given back
	switch snap := row.State == "snapshotting" || row.State == "resetting"; {
	case snap && (refused || errors.Is(err, ludus.ErrSnapshot)):
		// The Range itself still works: let its owner in, or back in, and say what did not happen.
		msg := "Reset did not finish, so some VMs may be stopped or not reset. Press Reset again, or destroy the Range and launch it again: "
		if row.State == "snapshotting" {
			msg = "Guildhall could not take the snapshot Reset goes back to, so Reset will not work on this Range; destroy it and launch again to get one: "
		}
		r.log.Warn("Ludus refused a step of a Range", "range", id, "range_id", row.LudusRangeID, "state", row.State, "err", err)
		return r.move(ctx, row, "deployed", msg+r.told(ctx, row, err), done, nil)
	case row.State != "destroying" && (refused || errors.Is(err, ErrNoFreeNumber) || errors.Is(err, ErrLudusAdmin)):
		// Retrying will not help: the person destroys the Range and launches again.
		r.log.Warn("Ludus refused a step of a Range", "range", id, "range_id", row.LudusRangeID, "state", row.State, "err", err)
		return r.failed(ctx, row, r.told(ctx, row, err), err.Error())
	case row.State == "destroying" && ctx.Err() == nil && !j.Last: // cut off, not failed; or given up (destroyGaveUp)
		r.unfinished(ctx, id)
	}
	return wait, err
}

// gaveUp marks a Range failed whose job is given up, in the transaction that ends the job: none is left in a moving
// state that nothing ends.
func (r *Ranges) gaveUp(ctx context.Context, q *db.Queries, id int64, err error) error {
	row, rerr := q.GetRange(ctx, id)
	if errors.Is(rerr, sql.ErrNoRows) {
		return nil
	} else if rerr != nil {
		return rerr
	}
	switch row.State {
	case "deployed", "failed", "destroying": // nothing moves it, or its destroy job does
		return nil
	}
	if _, err := q.MoveRange(ctx, db.MoveRangeParams{ID: id, Was: row.State, State: "failed", Error: r.told(ctx, row, err)}); err != nil {
		return err
	}
	return r.endTest(ctx, q, id, err.Error())
}

func seatRetry(ctx context.Context, q *db.Queries, id int64, at db.Time) error {
	return q.SeatRetry(ctx, db.SeatRetryParams{Equipment: id, RetryAt: at})
}

// destroyGaveUp says in the audit that a Range's destroy was given up. It stays destroying, for a later Destroy to retry.
func (r *Ranges) destroyGaveUp(ctx context.Context, q *db.Queries, id int64, _ error) error {
	if err := q.SeatRetry(ctx, db.SeatRetryParams{Equipment: id, RemovalStalled: true}); err != nil {
		return err
	}
	return r.stillDestroying(ctx, q, id, "range.destroy_gave_up")
}

// forbiddenTries is how often a step is tried that Ludus forbids for this Range or its owner: some 6 minutes.
const forbiddenTries = 5

// waitLink is what a Range says while Ludus refuses Guildhall's key or an Admin must act on the link.
const waitLink = "Ludus does not accept Guildhall's connection right now, so this waits. It goes on by itself once an Admin has fixed the connection on the Admin page Ludus."

// linkNote puts note on a Range that stays in its state, or takes waitLink off it.
func (r *Ranges) linkNote(ctx context.Context, row db.Range, stays bool, note string) error {
	if !stays || row.Error == note || (note == "" && row.Error != waitLink) {
		return nil
	}
	_, err := r.move(ctx, row, row.State, note, wait, nil)
	return err
}

func (r *Ranges) act(ctx context.Context, row db.Range) (outcome, error) {
	owner, err := db.New(r.pool).GetPerson(ctx, row.PersonID)
	if err != nil {
		return wait, err
	}
	switch row.State {
	case "destroying":
		return r.destroy(ctx, row, owner)
	case "queued":
		return r.queued(ctx, row)
	case "launching":
		return r.launch(ctx, row, owner)
	case "deploying":
		return r.watch(ctx, row, owner)
	case "snapshotting":
		return r.snapshot(ctx, row, owner)
	case "resetting":
		return r.reset(ctx, row, owner)
	}
	return done, nil
}

// move takes the Range on from the state row was read in, with also in the same transaction, and returns then. If the
// Range changed state meanwhile, as when its owner pressed Destroy, nothing is written and the new state is acted on.
func (r *Ranges) move(ctx context.Context, row db.Range, state, msg string, then outcome, also func(q *db.Queries) error) (outcome, error) {
	err := r.pool.Write(ctx, func(q *db.Queries) error {
		n, err := q.MoveRange(ctx, db.MoveRangeParams{ID: row.ID, Was: row.State, State: state, Error: msg})
		if err != nil {
			return err
		}
		if n == 0 {
			then = next
			return nil
		}
		if also != nil {
			return also(q)
		}
		return nil
	})
	return then, err
}

// fail marks a Range failed with why, and so the test deploy it is, if it is still the latest.
func (r *Ranges) fail(ctx context.Context, row db.Range, msg string) (outcome, error) {
	return r.failed(ctx, row, msg, msg)
}

// failed is fail with a reason of its own for the test deploy, which only staff read, on the Blueprint's page.
func (r *Ranges) failed(ctx context.Context, row db.Range, msg, staff string) (outcome, error) {
	return r.move(ctx, row, "failed", msg, done, func(q *db.Queries) error { return r.endTest(ctx, q, row.ID, staff) })
}

// endTest marks the test deploy that Range id is, if it is still the latest, failed with why, and lets a test run's
// Range be looked at before it goes.
func (r *Ranges) endTest(ctx context.Context, q *db.Queries, id int64, why string) error {
	if err := r.endLook(ctx, q, id, findWhy); err != nil {
		return err
	}
	return q.EndTestDeploy(ctx, db.EndTestDeployParams{RangeID: id, State: "failed", Problem: why})
}

// told is what a Range says of err to its owner. Guildhall's own words stand. What Ludus or the network answered names
// servers, users and VMs, so only an Admin reads it there, and everyone else where to find it.
func (r *Ranges) told(ctx context.Context, row db.Range, err error) string {
	if errors.Is(err, ErrNoFreeNumber) || errors.Is(err, ErrLudusAdmin) {
		return err.Error()
	}
	if p, perr := db.New(r.pool).GetPerson(ctx, row.PersonID); perr == nil && p.IsAdmin {
		return err.Error()
	}
	var se *ludus.StatusError
	switch errors.As(err, &se); {
	case se != nil && se.Status == http.StatusForbidden:
		return "Ludus says that this Range's owner may not use it. An Admin can give the access back in Ludus; then destroy the Range and launch it again."
	case se != nil && strings.HasSuffix(se.Message, "from query parameter not found"):
		return "The Ludus user of this Range's owner is no longer in Ludus. An Admin finds the reason in Guildhall's log."
	}
	return "Ludus did not do what Guildhall asked for this Range. An Admin finds the reason in Guildhall's log."
}

// queued keeps a Range in the Launch Queue until it may start, then lets it out, its Range Lifetime starting then.
// Nothing of a waiting Range is in Ludus, so leaving the line is a destroy that never reaches Ludus.
func (r *Ranges) queued(ctx context.Context, row db.Range) (o outcome, err error) {
	err = r.pool.Write(ctx, func(q *db.Queries) error {
		s, err := q.GetSettings(ctx)
		if err != nil {
			return err
		}
		if start, err := startable(ctx, q, s); err != nil {
			return err
		} else if start[row.ID] {
			o = next
			end := r.cfg.Now().Add(time.Duration(s.RangeLifetimeHours) * time.Hour)
			return q.AdmitRange(ctx, db.AdmitRangeParams{ID: row.ID, EndsAt: db.At(end)})
		}
		o = wait
		// The budget lowered below what this launch needs since Launch was pressed: say why it waits.
		msg := ""
		if b, err := q.GetBlueprint(ctx, row.BlueprintID); err != nil {
			return err
		} else if err := checkLimits(ctx, q, db.Setting{ServerBudgetOn: s.ServerBudgetOn, ServerBudgetGb: s.ServerBudgetGb}, db.Person{}, b); err != nil {
			msg = err.Error()
		}
		if msg == row.Error {
			return nil
		}
		_, err = q.MoveRange(ctx, db.MoveRangeParams{ID: row.ID, Was: "queued", State: "queued", Error: msg})
		return err
	})
	return o, err
}

// neverDeployed is Ludus's state for a Range no deploy was started on, and vmsRemoved for one whose VMs it removed.
const neverDeployed, vmsRemoved = "NEVER DEPLOYED", "DESTROYED"

// grant gives the admin key's Ludus user, whose tunnel the grader goes through, access to the Range's network. Being an
// admin gives none. granted is false when it had it already.
func (r *Ranges) grant(ctx context.Context, row db.Range) (granted bool, err error) {
	me, err := r.ludus.Self(ctx)
	if err != nil {
		return false, &readError{"cannot tell whose the admin key is", err}
	}
	switch err := r.ludus.Assign(ctx, me.UserID, row.LudusRangeID); {
	case conflict(err, "already has access"):
		return false, nil
	case err != nil:
		return false, err
	}
	r.audit("ludus.grant_grader", "range_id", row.LudusRangeID, "user_id", me.UserID)
	return true, nil
}

// ungrant takes the grader's access to the Range away again, so that its delete changes nothing in the record of the user
// every other call of Guildhall saves. When Ludus refuses, it names that user, and the delete has to run alone.
func (r *Ranges) ungrant(ctx context.Context, row db.Range) (with []string, err error) {
	me, err := r.ludus.Self(ctx)
	if err != nil {
		return nil, &readError{"cannot tell whose the admin key is", err}
	}
	var refused *ludus.StatusError
	switch err := r.ludus.Revoke(ctx, me.UserID, row.LudusRangeID); {
	case conflict(err, "does not have access"):
		return nil, nil
	case errors.As(err, &refused) && !r.linkDown(ctx, err):
		r.log.Warn("Ludus did not take the grader's access to a Range away", "range_id", row.LudusRangeID, "err", err)
		return []string{""}, nil
	case err != nil:
		return nil, err
	}
	r.audit("ludus.revoke_grader", "range_id", row.LudusRangeID, "user_id", me.UserID)
	return nil, nil
}

func (r *Ranges) launch(ctx context.Context, row db.Range, owner db.Person) (outcome, error) {
	q := db.New(r.pool)
	if !owner.LudusUserID.Valid {
		c, err := r.pool.Claim(ctx, personClaim(owner.ID))
		if err != nil {
			return wait, err
		}
		defer c.Release()
		if _, err = r.createUser(ctx, owner.ID); errors.Is(err, ErrLudusUserMaking) {
			return wait, nil
		}
		return next, err
	}
	if !row.Number.Valid {
		return next, r.renumber(ctx, row, 1)
	}
	b, err := q.GetBlueprint(ctx, row.BlueprintID)
	if err != nil {
		return wait, err
	}
	checks, err := q.ListRangeChecks(ctx, row.ID)
	if err != nil {
		return wait, err
	}
	config, err := rangeConfig(b, row.Workstation)
	if err != nil {
		return wait, err
	}
	var checkVMs []string
	for _, k := range checks {
		checkVMs = append(checkVMs, k.Vm)
	}
	// Someone may have made it an admin in Ludus since: then a Range of it reaches what is everyone's.
	if u, _, err := r.ludus.User(ctx, owner.LudusUserID.String); err != nil {
		return wait, &readError{"cannot read the person's Ludus user", err}
	} else if u.IsAdmin {
		return r.fail(ctx, row, ErrLudusAdmin.Error())
	}
	if !row.Created {
		return r.create(ctx, row, owner, b, config, checkVMs)
	}
	userID := owner.LudusUserID.String
	// Resumed after the create, perhaps after a restart: the Range under the ID must still be the one Guildhall made.
	switch id, lr, err := r.identify(ctx, row); {
	case err != nil:
		return wait, err
	case id == gone:
		return wait, fmt.Errorf("the Range %s is gone from Ludus", row.LudusRangeID)
	case id == notMine:
		return done, r.forget(ctx, row, userID, lr)
	case row.DeployAttemptedAt.Valid && lr.RangeState != neverDeployed: // an earlier try started the deploy
		return r.move(ctx, row, "deploying", "", wait, nil)
	}
	// Again here, as the launch may have waited in the Launch Queue: Ludus would run the person's own copy.
	var own RoleError
	if err := r.checkOwnRoles(ctx, owner, row.BlueprintID, len(checks) > 0); errors.As(err, &own) {
		return r.fail(ctx, row, err.Error())
	} else if err != nil {
		return wait, err
	}
	// D6 again before the config goes: this step may resume long after the Range was made (a failed config send,
	// a restart), and the person's own ansible.windows may have changed since.
	var receipt ReceiptError
	if err := r.checkGrader(ctx, q, owner, config, checkVMs, row.Exam); errors.As(err, &receipt) {
		return r.fail(ctx, row, err.Error())
	} else if err != nil {
		return wait, err
	}
	if len(checks) > 0 {
		if err := r.installGrader(ctx); err != nil {
			return wait, err
		}
		if config, err = withGrader(config, checks, r.graderSecret(row)); err != nil {
			return wait, err
		}
	}
	if err := r.ludus.PutConfig(ctx, userID, row.LudusRangeID, config); err != nil {
		return wait, err
	}
	// Before the first deploy: once the router exists, a powered-off one refuses the grant.
	if _, err := r.grant(ctx, row); err != nil {
		return wait, err
	}
	if row.Course == "" && b.Status == "candidate" {
		if err := r.recordDrift(ctx, q, row, b); err != nil {
			return wait, err
		}
	}
	if ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
		return q.MarkDeployAttempt(ctx, db.MarkDeployAttemptParams{ID: row.ID, At: at})
	}); err != nil || !ok {
		return next, err
	}
	switch err := r.ludus.Deploy(ctx, userID, row.LudusRangeID); {
	case conflict(err, "active deployment"): // an earlier try started it
	case err != nil:
		return wait, err
	default:
		r.audit("ludus.deploy_range", "range_id", row.LudusRangeID, "user_id", userID)
	}
	return r.move(ctx, row, "deploying", "", wait, nil)
}

// mark writes, before a call that must not be repeated blindly, that it may go to Ludus now. It reports false when the
// Range is no longer in the state the call is for.
func (r *Ranges) mark(ctx context.Context, f func(q *db.Queries, at db.Time) (int64, error)) (ok bool, err error) {
	now := time.Now()
	at := db.At(now)
	r.sent.Range(func(k, v any) bool {
		if now.Sub(v.(time.Time)) > deleteLimit {
			r.sent.Delete(k)
		}
		return true
	})
	r.sent.Store(at.Time.UnixMicro(), now)
	err = r.pool.Write(ctx, func(q *db.Queries) error {
		n, err := f(q, at)
		ok = n > 0
		return err
	})
	return ok, err
}

// mayRun reports whether a call marked at may still be running in Ludus, which carries on after its caller is gone.
// A mark of this process goes by its own steady clock; only one from before a restart by the time of day.
func (r *Ranges) mayRun(at db.Time, limit time.Duration) bool {
	if !at.Valid {
		return false
	}
	if sent, ok := r.sent.Load(at.Time.UnixMicro()); ok {
		return time.Since(sent.(time.Time)) < limit
	}
	return time.Since(at.Time) < limit
}

// removing reports whether Ludus may still be removing the VMs of a Range it says it is destroying. Guildhall keeps only in
// memory when it asked, and after a restart counts from its first look.
func (r *Ranges) removing(id int64) bool {
	at, _ := r.cleared.LoadOrStore(id, time.Now())
	return time.Since(at.(time.Time)) < deleteLimit
}

const (
	// createLimit is ample for a create, which makes a pool, a bridge and the grants, a matter of seconds (CreateRange
	// at 2.3.11 has no limit of its own).
	createLimit = 5 * time.Minute
	// deleteLimit is long past Ludus's own 5 minutes for a delete (deleteRangeResources at 2.3.11).
	deleteLimit = 10 * time.Minute
	// deployStarts is ample for Ludus to start the process of a deploy it took, a matter of seconds.
	deployStarts = time.Minute
)

// renumber gives the Range the lowest free number from start on.
func (r *Ranges) renumber(ctx context.Context, row db.Range, start int) error {
	n, err := r.freeNumber(ctx, db.New(r.pool), start)
	if err != nil {
		return err
	}
	return r.pool.Write(ctx, func(q *db.Queries) error {
		return q.SetRangeNumber(ctx, db.SetRangeNumberParams{ID: row.ID, Number: sql.NullInt32{Int32: int32(n), Valid: true}})
	})
}

// create makes the Range in Ludus, once.
func (r *Ranges) create(ctx context.Context, row db.Range, owner db.Person, b db.Blueprint, config string, checkVMs []string) (outcome, error) {
	q, userID := db.New(r.pool), owner.LudusUserID.String
	created := func() (outcome, error) {
		return next, r.pool.Write(ctx, func(q *db.Queries) error { return q.SetRangeCreated(ctx, row.ID) })
	}
	if row.CreateAttemptedAt.Valid {
		// An earlier try sent the create and did not record what came of it: Ludus says.
		running := r.mayRun(row.CreateAttemptedAt, createLimit)
		switch id, lr, err := r.identify(ctx, row); {
		case err != nil:
			return wait, err
		case id == notMine && lr.Name == rangeName(row) && ludus.UsableNumber(lr.RangeNumber, r.cfg.Reserved):
			// The marker is this launch's own, so this Range is too: Guildhall made it after the backup that this record
			// was restored from. It keeps the number it has in Ludus.
			return next, r.pool.Write(ctx, func(q *db.Queries) error {
				return q.SetRangeNumber(ctx, db.SetRangeNumberParams{ID: row.ID, Number: sql.NullInt32{Int32: int32(lr.RangeNumber), Valid: true}})
			})
		case id == notMine:
			return wait, fmt.Errorf("the Range %s exists in Ludus but does not match Guildhall's record", row.LudusRangeID)
		case id == mine:
			// Ludus lists the Range before it has given the owner access to it.
			var se *ludus.StatusError
			if _, err := r.ludus.GetRange(ctx, userID, row.LudusRangeID); errors.As(err, &se) && se.Status == http.StatusForbidden && running {
				return wait, nil
			}
			return created()
		case running:
			return wait, nil
		}
	}
	if b.Status == "candidate" {
		busy, err := r.cfg.Results.ReadyTest(ctx, r.audits, row.TestOf)
		var no *catalog.RefusedError
		switch {
		case errors.As(err, &no):
			return r.fail(ctx, row, err.Error())
		case err != nil:
			return wait, err
		case busy != "":
			return wait, r.linkNote(ctx, row, true, busy)
		}
	}
	// A test run needs another version of a role this design uses, for as long as its deploy: nobody deploys code that
	// is not published, so this waits.
	if lent, err := q.DesignWaits(ctx, b.ID); err != nil {
		return wait, err
	} else if len(lent) > 0 {
		return wait, r.linkNote(ctx, row, true, fmt.Sprintf("Ludus holds an unpublished version of the %s %s for a test run just now. This goes on by itself once the published one is back, a minute or so after the test Range is deployed.", lent[0].Kind, lent[0].Name))
	}
	// Again here, as the launch may have waited in the Launch Queue: a Dependency approved meanwhile and not
	// installed would run whatever Ludus holds of its name, or none.
	var notInstalled NotInstalledError
	if err := r.checkInstalled(ctx, q, b); errors.As(err, &notInstalled) {
		return r.fail(ctx, row, err.Error())
	} else if err != nil {
		return wait, err
	}
	// D6 again here, before anything is made in Ludus, as the launch may have waited in the Launch Queue and the
	// person's own ansible.windows may have changed meanwhile. A failed look-up is tried again.
	var receipt ReceiptError
	if err := r.checkGrader(ctx, q, owner, config, checkVMs, row.Exam); errors.As(err, &receipt) {
		return r.fail(ctx, row, err.Error())
	} else if err != nil {
		return wait, err
	}
	// One creation at a time: Ludus 2.3.11 brings the new Range's bridge up with ifup inside the
	// call, and two at once can lose ifupdown2's lock, leaving the bridge down and the deploy failing
	// at "Add network interface to router" (docs/troubleshooting.md).
	// The person too, so their Ludus user is not deleted while it gets a Range.
	one, err := r.pool.Claim(ctx, "range create", personClaim(owner.ID))
	if err != nil {
		return wait, err
	}
	defer one.Release()
	if now, err := q.GetPerson(ctx, owner.ID); err != nil {
		return wait, err
	} else if now.LudusUserID != owner.LudusUserID {
		return next, nil
	}
	if ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
		return q.MarkCreateAttempt(ctx, db.MarkCreateAttemptParams{ID: row.ID, At: at})
	}); err != nil || !ok {
		return next, err
	}
	refused := func() error {
		return r.pool.Write(ctx, func(q *db.Queries) error { return q.ClearCreateAttempt(ctx, row.ID) })
	}
	n := int(row.Number.Int32)
	err = r.ludus.CreateRange(ctx, userID, row.LudusRangeID, rangeName(row), n)
	switch {
	case err == nil:
		r.audit("ludus.create_range", "range_id", row.LudusRangeID, "user_id", userID, "number", n)
		return created()
	case conflict(err, "range number"), conflict(err, "range id"):
		// The ID or the number is taken. The message does not tell which: a lost race names both. So Ludus is asked what
		// has our ID: an earlier create of this Range may have gone through, and is then settled under the mark.
		id, _, lookErr := r.identify(ctx, row)
		if lookErr != nil {
			return wait, lookErr
		}
		if id == gone && conflict(err, "range number") { // reserved, or taken meanwhile
			r.log.Info("Ludus refused a Range number; trying the next", "range_id", row.LudusRangeID, "number", n, "reason", err.Error())
			return next, cmp.Or(refused(), r.renumber(ctx, row, n+1))
		}
		return next, nil
	case ludus.Uncertain(err):
		return wait, err // the mark stays
	}
	return wait, cmp.Or(refused(), err)
}

func (r *Ranges) watch(ctx context.Context, row db.Range, owner db.Person) (outcome, error) {
	lr, err := r.ludus.GetRange(ctx, owner.LudusUserID.String, row.LudusRangeID)
	if err != nil {
		return wait, err
	}
	// A state counts only from the Range Guildhall made, never from another made since under its ID.
	if !matches(lr, row) {
		switch id, other, err := r.identify(ctx, row); {
		case err != nil:
			return wait, err
		case id == notMine:
			return done, r.forget(ctx, row, owner.LudusUserID.String, other)
		case id == gone:
			return wait, fmt.Errorf("the Range %s is gone from Ludus", row.LudusRangeID)
		}
		return wait, fmt.Errorf("Ludus lists the Range %s as Guildhall made it, but its owner sees another", row.LudusRangeID)
	}
	switch lr.RangeState {
	case "SUCCESS":
		state, o := "deployed", done
		if row.Course != "" || row.TestRun != 0 {
			state, o = "snapshotting", next
		}
		return r.move(ctx, row, state, "", o, func(q *db.Queries) error {
			if row.TestOf != 0 && row.TestRun == 0 { // a Range design's test is its deploy
				if err := r.endLook(ctx, q, row.ID, lookFor); err != nil {
					return err
				}
			}
			if state == "deployed" {
				if err := r.took(ctx, q, row); err != nil {
					return err
				}
			}
			return q.EndTestDeploy(ctx, db.EndTestDeployParams{RangeID: row.ID, State: "passed"})
		})
	case "ERROR", "ABORTED":
		return r.broke(ctx, row, owner.LudusUserID.String, lr.RangeState)
	}
	r.follow(ctx, row, owner.LudusUserID.String)
	return wait, nil
}

// snapshot takes the snapshot Reset rolls back to, before the Trainee is let in. Without RAM: a
// snapshot with RAM costs disk per VM and puts the guest clock back on rollback.
func (r *Ranges) snapshot(ctx context.Context, row db.Range, owner db.Person) (outcome, error) {
	userID := owner.LudusUserID.String
	// Resumed perhaps long after the watch, as after a failed try or a restart: the Range must still be Guildhall's.
	switch id, lr, err := r.identify(ctx, row); {
	case err != nil:
		return wait, err
	case id == gone:
		return wait, fmt.Errorf("the Range %s is gone from Ludus", row.LudusRangeID)
	case id == notMine:
		return done, r.forget(ctx, row, userID, lr)
	}
	// The window events Checks read starts here: what happened before the Trainee is let in never counts. On Windows
	// it starts after each log's newest record, read before the snapshot so a retry reads it again.
	since := r.cfg.Now()
	marks, failed, err := r.logMarks(ctx, db.New(r.pool), row)
	if err != nil {
		return wait, err
	}
	var msgs []string
	for _, f := range failed {
		msgs = append(msgs, fmt.Sprintf(reasonNoMarks, f.name, f.err))
		r.log.Warn("could not read the logs' marks", "range", row.ID, "vm", f.name, "err", f.err)
	}
	if len(failed) > 0 && !r.answers(ctx) {
		// Not the VMs' doing: without the marks this Range's events Checks could never be graded, so it waits.
		return r.move(ctx, row, row.State, waitMarks, wait, nil)
	}
	slices.Sort(msgs)
	b, err := json.Marshal(marks)
	if err != nil {
		return wait, err
	}
	if err := r.ludus.Snapshot(ctx, userID, row.LudusRangeID, snapshotName); err != nil {
		return wait, err
	}
	r.audit("ludus.snapshot_range", "range_id", row.LudusRangeID, "user_id", userID)
	return r.move(ctx, row, "deployed", strings.Join(msgs, " "), done, func(q *db.Queries) error {
		if err := errors.Join(q.SetLogsSince(ctx, db.SetLogsSinceParams{ID: row.ID, LogsSince: db.At(since)}), r.took(ctx, q, row)); err != nil {
			return err
		}
		if err := q.SetLogMarks(ctx, db.SetLogMarksParams{ID: row.ID, LogMarks: b}); err != nil || row.TestRun == 0 {
			return err
		}
		return r.startTest(ctx, q, row.TestRun)
	})
}

// bootLimit is how long a Reset waits for VMs that boot in well under a minute (41 seconds, measured).
const bootLimit = 90 * time.Second

// awaitVMs waits, after a Reset, until every VM the Range's Checks run on takes a connection: a Submit before that
// would fail for nothing, and spend one of an Exam's. It ends early when the tunnel is down, as nobody can tell then,
// and when the Range left row's state, as for a Destroy.
func (r *Ranges) awaitVMs(ctx context.Context, row db.Range) error {
	q := db.New(r.pool)
	b, err := q.GetBlueprint(ctx, row.BlueprintID)
	if err != nil {
		return err
	}
	vms, _, err := catalog.Network(b.RangeConfig, nil)
	if err != nil {
		return err
	}
	checks, err := q.ListRangeChecks(ctx, row.ID)
	if err != nil {
		return err
	}
	tg, booting := r.gradeTarget(row), map[string]bool{}
	for _, k := range checks {
		if vm, _, ip, reason, _ := checkVM(api.Check{VM: k.Vm}, tg, vms, nil); reason == "" {
			booting[net.JoinHostPort(ip, map[bool]string{false: "22", true: "5986"}[vm.Windows])] = true
		}
	}
	for until := time.Now().Add(bootLimit); ; {
		for addr := range booting {
			dctx, cancel := context.WithTimeout(ctx, answersWithin)
			if c, err := tg.dial(dctx, "tcp", addr); err == nil {
				c.Close()
				delete(booting, addr)
			}
			cancel()
		}
		if len(booting) == 0 || time.Now().After(until) || !r.answers(ctx) {
			return ctx.Err()
		}
		if now, err := q.GetRange(ctx, row.ID); err != nil || now.State != row.State {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(r.cfg.Poll, 2*time.Second)):
		}
	}
}

// reset rolls the Range back to its snapshot, which leaves every VM stopped, so it then powers them on.
func (r *Ranges) reset(ctx context.Context, row db.Range, owner db.Person) (outcome, error) {
	userID := owner.LudusUserID.String
	switch id, lr, err := r.identify(ctx, row); {
	case err != nil:
		return wait, err
	case id == gone: // gone without a destroy: never reported as one
		return done, r.pool.Write(ctx, func(q *db.Queries) error { return r.finish(ctx, q, row.ID, "range.found_absent") })
	case id == notMine:
		return done, r.forget(ctx, row, userID, lr)
	}
	if err := r.ludus.Rollback(ctx, userID, row.LudusRangeID, snapshotName); err != nil {
		return wait, err
	}
	r.audit("ludus.rollback_range", "range_id", row.LudusRangeID, "user_id", userID)
	if err := r.ludus.Power(ctx, userID, row.LudusRangeID, true); err != nil {
		return wait, err
	}
	r.audit("ludus.power_on", "range_id", row.LudusRangeID, "user_id", userID)
	if err := r.awaitVMs(ctx, row); err != nil {
		return wait, err
	}
	// The logs went back with the VMs; the window events Checks read starts again now.
	return r.move(ctx, row, "deployed", "", done, func(q *db.Queries) error {
		return q.SetLogsSince(ctx, db.SetLogsSinceParams{ID: row.ID, LogsSince: db.At(r.cfg.Now())})
	})
}

// destroy deletes the Range from Ludus, then Guildhall's record once Ludus has no such Range.
func (r *Ranges) destroy(ctx context.Context, row db.Range, owner db.Person) (outcome, error) {
	r.read.Delete(row.ID)
	finish := func(action string) error {
		return r.pool.Write(ctx, func(q *db.Queries) error { return r.finish(ctx, q, row.ID, action) })
	}
	// A test deploy destroyed before it finished did not pass.
	if err := r.pool.Write(ctx, func(q *db.Queries) error {
		return q.EndTestDeploy(ctx, db.EndTestDeployParams{RangeID: row.ID, State: "failed", Problem: "The test deploy was destroyed before it finished."})
	}); err != nil {
		return wait, err
	}
	if !row.Number.Valid || !owner.LudusUserID.Valid { // never sent to Ludus
		return done, finish("range.destroy_cancelled")
	}
	userID := owner.LudusUserID.String
	// Another Range made since under the same ID, after ours was removed in Ludus, is someone's own work: Guildhall
	// forgets its Range and touches nothing in Ludus. Checked again right before the delete.
	var deploy string // the state of its last deploy
	empty := false    // Ludus has no VM of it
	settled := func() (o outcome, handled bool, err error) {
		id, lr, err := r.identify(ctx, row)
		deploy = lr.RangeState
		empty = deploy == vmsRemoved || deploy == neverDeployed && len(lr.VMs) == 0
		switch {
		case err != nil:
			return wait, true, err
		case id == gone && !row.Created && r.mayRun(row.CreateAttemptedAt, createLimit):
			// The launch stopped with its create sent: Ludus may still be making the Range, so it is not gone yet.
			return wait, true, nil
		case id == gone:
			// Ludus answered that it has no Range under the ID. Only a send that survived in Guildhall's records makes
			// it a confirmed destroy; without one, the Range is found absent.
			action := "range.found_absent"
			if row.DestroySentAt.Valid {
				action = "range.destroyed"
			}
			r.audit(action, "range_id", row.LudusRangeID, "user_id", userID, "request", row.DestroyCorrelation)
			return done, true, finish(action)
		case id == notMine:
			return done, true, r.forget(ctx, row, userID, lr)
		case !row.Created: // the create did go through, so once the Range is gone, it is
			row.Created = true
			return wait, false, r.pool.Write(ctx, func(q *db.Queries) error { return q.SetRangeCreated(ctx, row.ID) })
		}
		return wait, false, nil
	}
	if o, handled, err := settled(); handled || err != nil {
		return o, err
	}
	// Ludus deletes synchronously and may outlast our timeout, carrying on anyway; resend only once the last delete
	// that may have gone out, recorded or not, is long over.
	if r.mayRun(row.DestroySentAt, deleteLimit) || r.mayRun(row.DestroyAttemptedAt, deleteLimit) {
		return wait, nil
	}
	// A delete does not stop a deploy, which could go on making VMs in a Range that is no longer there. An abort whose
	// answer was lost may still be ending the processes, so ABORTED asks again and waits for them. That state lasts, so
	// there a refusal does not hold up the delete.
	if deploy == "DEPLOYING" || deploy == "ABORTED" {
		var refused *ludus.StatusError
		switch err := r.ludus.AbortDeploy(ctx, userID, row.LudusRangeID); {
		case errors.Is(err, ludus.ErrNoDeploy):
			if deploy == "DEPLOYING" && r.mayRun(row.DeployAttemptedAt, deployStarts) {
				return wait, nil // Ludus took the deploy and has not started its process yet
			}
		case errors.As(err, &refused) && deploy == "ABORTED":
			r.log.Warn("Ludus did not say that the aborted deploy has ended", "range_id", row.LudusRangeID, "err", err)
		case err != nil:
			return wait, err
		default:
			r.audit("ludus.abort_deploy", "range_id", row.LudusRangeID, "user_id", userID)
		}
	}
	// The VMs go first, which takes minutes. What follows is over in a second or two, and only that needs the record of a
	// Ludus user to itself (internal/ludus/record.go).
	if !empty {
		if deploy == "DESTROYING" && r.removing(row.ID) {
			return wait, nil
		}
		r.cleared.Store(row.ID, time.Now())
		switch err := r.ludus.RemoveVMs(ctx, userID, row.LudusRangeID); {
		case err == nil:
			r.audit("ludus.remove_vms", "range_id", row.LudusRangeID, "user_id", userID)
		case ludus.Uncertain(err):
			return wait, nil // Ludus carries on, and says on the Range when it is done
		default:
			return wait, err
		}
	}
	with, err := r.ungrant(ctx, row)
	if err != nil {
		return wait, err
	}
	if ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
		return q.MarkDestroyAttempt(ctx, db.MarkDestroyAttemptParams{ID: row.ID, At: at})
	}); err != nil || !ok {
		return next, err // not ok: someone else found the Range gone and removed it
	}
	clear := func() {
		if err := r.pool.Write(ctx, func(q *db.Queries) error { return q.ClearDestroyAttempt(ctx, row.ID) }); err != nil {
			r.log.Warn("cannot clear the delete mark; the next delete waits out Ludus's limit", "range_id", row.LudusRangeID, "err", err)
		}
	}
	// The ID may have changed hands while the mark waited its turn.
	if o, handled, err := settled(); handled {
		if err != nil {
			clear()
		}
		return o, err
	}
	var se *ludus.StatusError
	err = r.ludus.DeleteRange(ctx, userID, row.LudusRangeID, with...)
	if err != nil && !ludus.Uncertain(err) {
		clear()
		return wait, err
	}
	if errors.As(err, &se) {
		return wait, err // a proxy can lose the reply while Ludus continues deleting: the mark stays
	}
	// Sent, but not yet confirmed: a delete with no answer stays uncertain until Ludus says the ID is free.
	sent, outcome := "range.destroy_sent", audit.OK
	if err != nil {
		r.log.Warn("Ludus Range delete did not answer in time; polling until it is gone", "range_id", row.LudusRangeID, "err", err)
		sent, outcome = "range.destroy_unanswered", audit.Failed
	}
	r.audit("ludus.delete_range", "range_id", row.LudusRangeID, "user_id", userID)
	o := next
	err = r.pool.Write(ctx, func(q *db.Queries) error {
		// A concurrent Power lookup may already have removed the row and recorded a final observation.
		n, err := q.SetDestroySent(ctx, db.SetDestroySentParams{ID: row.ID, Now: db.At(time.Now())})
		if err != nil || n == 0 {
			o = done
			return err
		}
		return r.observe(ctx, q, row, sent, outcome)
	})
	return o, err
}

// rangeName is the name Guildhall gives a Range in Ludus: its own ID and a marker drawn at launch, by which it knows the
// Range under the ID is still the one it made.
func rangeName(row db.Range) string {
	return fmt.Sprintf("Guildhall Range %d %s", row.ID, row.LudusMarker)
}

// identity is what Ludus holds under a Range's ID.
type identity int

const (
	gone    identity = iota // no Range has the ID
	mine                    // the Range Guildhall made: same number and name, marker included
	notMine                 // another Range, made since under the same ID
)

// readError is a failed read that changed nothing in Ludus, such as its role inventory. Like identityError it is never
// taken as Ludus refusing the step, so the step is tried again.
type readError struct {
	what string
	err  error
}

func (e *readError) Error() string { return e.what + ": " + e.err.Error() }
func (e *readError) Unwrap() error { return e.err }

// linkDown reports whether err is about Guildhall's own way to Ludus: its key is refused, or an Admin must act on the link
// first. That says nothing about the Range or person a call was about, so whatever was asked waits and goes on after.
// A 403 may be either: it is about the Range or person when Ludus still knows the key as an admin's.
func (r *Ranges) linkDown(ctx context.Context, err error) bool {
	var se *ludus.StatusError
	if !errors.As(err, &se) || se.Status != http.StatusForbidden {
		return ludus.Unready(err) || errors.Is(err, ludus.ErrRecord) || (se != nil && se.Status == http.StatusUnauthorized)
	}
	me, err := r.ludus.Self(ctx)
	return err != nil || !me.IsAdmin
}

// identityError is a failed look at what Range is under an ID. It is never taken as Ludus refusing the step that
// asked, so the step is tried again rather than given up on.
type identityError struct{ err error }

func (e *identityError) Error() string {
	return "cannot tell which Range Ludus has under this ID: " + e.err.Error()
}
func (e *identityError) Unwrap() error { return e.err }

// identify looks the Range under row's ID up in Ludus's list of every Range, read with the service key, so a Range its
// owner lost access to is still known for what it is. The marker guards against an ID reused by accident,
// not against someone copying the whole name.
func (r *Ranges) identify(ctx context.Context, row db.Range) (identity, ludus.Range, error) {
	all, err := r.ludus.AllRanges(ctx)
	if err != nil {
		return gone, ludus.Range{}, &identityError{err}
	}
	i := slices.IndexFunc(all, func(x ludus.Range) bool { return x.RangeID == row.LudusRangeID })
	lr := ludus.Range{}
	if i >= 0 {
		lr = all[i]
	} else {
		// Missing from the list is no proof: Ludus 2.3.11 leaves out a Range whose VMs it cannot read and still answers
		// 200. Only Ludus saying it has no Range under the ID, asked for that one with the service key, is.
		lr, err = r.ludus.GetRange(ctx, "", row.LudusRangeID)
		var se *ludus.StatusError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return gone, ludus.Range{}, nil
		} else if err != nil {
			return gone, ludus.Range{}, &identityError{err}
		}
	}
	if matches(lr, row) {
		return mine, lr, nil
	}
	return notMine, lr, nil
}

// matches reports whether lr, as Ludus lists it, is the Range Guildhall made for row.
func matches(lr ludus.Range, row db.Range) bool {
	return lr.Name == rangeName(row) && lr.RangeNumber == int(row.Number.Int32)
}

// forget drops Guildhall's record of a Range whose ID Ludus now gives to another Range, touching nothing in Ludus.
func (r *Ranges) forget(ctx context.Context, row db.Range, userID string, lr ludus.Range) error {
	r.log.Warn("the Range under this ID in Ludus is not the one Guildhall made; leaving it alone", "range_id", row.LudusRangeID,
		"name", lr.Name, "number", lr.RangeNumber, "want_number", row.Number.Int32)
	r.audit("range.not_ours", "range_id", row.LudusRangeID, "user_id", userID)
	return r.pool.Write(ctx, func(q *db.Queries) error {
		// A test deploy this Range is, if still the latest and running, did not finish: it ends failed, not left running.
		if err := q.EndTestDeploy(ctx, db.EndTestDeployParams{RangeID: row.ID, State: "failed", Problem: "Its Range was replaced in Ludus by another under the same ID before the test deploy finished; Guildhall left that Range alone."}); err != nil {
			return err
		}
		return r.finish(ctx, q, row.ID, "range.not_ours")
	})
}

// A Destroy may have committed or another observer removed the Range during the Ludus lookup.
// Only the caller that removes the row records its final observation, under the cause on that row.
func (r *Ranges) finish(ctx context.Context, q *db.Queries, id int64, action string) error {
	if err := q.ObserveSeatRemoval(ctx, db.ObserveSeatRemovalParams{Equipment: id, Observation: action}); err != nil {
		return err
	}
	row, err := q.DeleteRange(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	r.cleared.Delete(id)
	return r.observe(ctx, q, row, action, audit.OK)
}

// Link makes an existing Ludus user the person's own. Guildhall still manages only the Ranges it creates.
func (r *Ranges) Link(ctx context.Context, personID int64, userID string) error {
	if strings.HasPrefix(userID, "guildhall") {
		return ErrOurLudusUser // a person's own, or the admin key's
	}
	// Not while a launch makes them one, which the link would leave without an owner. The look comes after, so Guildhall
	// does not move to another Ludus server between it and the link.
	c, err := r.pool.Claim(ctx, personClaim(personID))
	if err != nil {
		return err
	}
	defer c.Release()
	u, found, err := r.ludus.User(ctx, userID)
	switch {
	case err != nil:
		return err
	case !found:
		return ErrNoLudusUser
	case u.IsAdmin:
		return ErrLudusAdmin
	}
	q := db.New(r.pool)
	if p, err := q.GetPerson(ctx, personID); errors.Is(err, sql.ErrNoRows) {
		return ErrNoPerson
	} else if err != nil {
		return err
	} else if p.Deleting {
		return ErrPersonGoing
	}
	n, err := q.LinkLudusUser(ctx, db.LinkLudusUserParams{ID: personID, LudusUserID: sql.NullString{String: userID, Valid: true}})
	if db.IsUnique(err) {
		return ErrLudusTaken
	} else if err == nil && n == 0 {
		return ErrHasLudusUser
	}
	return err
}

// DeletePerson destroys every Range of a disabled person, then deletes the Ludus user Guildhall
// made for them, or unlinks one an Admin linked, which Guildhall never deletes.
// With remove, the person goes too once their Ludus user is gone; an invited person needs no disable first.
// It returns the person, for the audit line. Each of their Ranges keeps by's request as the cause of its destroy, in the
// audit and on the Range, unless it was being destroyed already, which the audit keeps as a retry.
func (r *Ranges) DeletePerson(ctx context.Context, personID int64, remove bool, by Cause) (db.Person, error) {
	return r.deletePerson(ctx, personID, remove, by, func(db.Person) error { return nil })
}

// TakeBackInvite removes a person who has not used their invite, for whoever made it or an Admin.
func (r *Ranges) TakeBackInvite(ctx context.Context, actor db.Person, personID int64, by Cause) (db.Person, error) {
	return r.deletePerson(ctx, personID, true, by, func(p db.Person) error {
		switch {
		case !catalog.InviteOf(actor, p):
			return ErrNotYourInvite
		case p.InviteHash == nil:
			return ErrInviteUsed
		}
		return nil
	})
}

func (r *Ranges) deletePerson(ctx context.Context, personID int64, remove bool, by Cause, may func(db.Person) error) (p db.Person, err error) {
	return p, r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		p, err = q.GetPerson(ctx, personID)
		if err != nil {
			return db.NoRow(err, ErrNoPerson)
		}
		if err := may(p); err != nil {
			return err
		}
		// An invited person has never signed in, so removing them needs no disable first.
		if !p.Disabled && !(remove && p.InviteHash != nil) {
			return ErrNotDisabled
		}
		if remove {
			if held, err := r.Held(ctx, tx, personID); err != nil {
				return err
			} else if len(held) > 0 {
				return ErrRecordsRetained
			}
			if p.Disabled {
				if err := q.MarkPersonDeleting(ctx, personID); err != nil {
					return err
				}
			} else if n, err := q.MarkInvitedDeleting(ctx, personID); err != nil {
				return err
			} else if n == 0 {
				return ErrInviteUsed // just now, since it was read
			}
		}
		reason := ReasonLudusUserRemoved
		if remove {
			reason = ReasonPersonDeleted
		}
		rows, err := q.ListPersonRanges(ctx, personID)
		if err != nil {
			return err
		}
		for _, x := range rows {
			if err := q.StartDestroy(ctx, db.StartDestroyParams{ID: x.ID, Reason: reason, Correlation: by.Correlation}); err != nil {
				return err
			}
			if err := r.jobs.Add(ctx, q, jobDestroy, x.ID); err != nil {
				return err
			}
			action := "range.destroy"
			if x.State == "destroying" {
				action = "range.destroy_retry"
			}
			e := audit.Event{Action: action, Principal: by.Principal, Target: rangeTarget(x.ID), Outcome: audit.OK,
				Correlation: by.Correlation, OwnerID: personID, LudusRangeID: allocated(x.Number, x.LudusRangeID), Reason: reason}
			if err := r.audits.RecordIn(ctx, q, e); err != nil {
				return err
			}
		}
		return r.jobs.Add(ctx, q, jobLudusUser, personID)
	})
}

// Impact is what removing person would take with it: the counts of their records, and the tables holding history
// of them (Held), any of which keeps them.
func (r *Ranges) Impact(ctx context.Context, person int64) (db.PersonRecordsRow, []string, error) {
	q := db.New(r.pool)
	if _, err := q.GetPerson(ctx, person); err != nil {
		return db.PersonRecordsRow{}, nil, db.NoRow(err, ErrNoPerson)
	}
	n, err := q.PersonRecords(ctx, person)
	if err != nil {
		return n, nil, err
	}
	held, err := r.Held(ctx, r.pool, person)
	return n, held, err
}

// remove takes the row of p, whom an Admin deleted or erased, with every row that is theirs.
func remove(ctx context.Context, q *db.Queries, p db.Person) error {
	if p.Erasing {
		if err := erase(ctx, q, p); err != nil {
			return err
		}
	}
	return q.RemovePerson(ctx, p.ID)
}

// deleteLudusUser waits until the person's Ranges are gone, then deletes or unlinks their Ludus user,
// and removes a person an Admin deleted or erased.
// The claim keeps a launch of theirs from making a Range in Ludus meanwhile (create).
func (r *Ranges) deleteLudusUser(ctx context.Context, job jobs.Job) (err error) {
	defer func() {
		if r.linkDown(ctx, err) { // no try is used up, however long an Admin takes
			r.log.Warn("a Ludus user's deletion waits: Ludus does not take Guildhall's connection", "person", job.Target, "err", err)
			err = jobs.Later(r.cfg.Poll)
		}
	}()
	c := r.pool.TryClaim(personClaim(job.Target))
	if c == nil {
		return jobs.Later(min(r.cfg.Poll, time.Second))
	}
	defer c.Release()
	var p db.Person
	who := func() string { // for the log, which an erased person's email stays out of
		if p.Erasing {
			return fmt.Sprint(p.ID)
		}
		return p.Email
	}
	var again, idle, removed, kept bool
	// ready reads the person: idle when there is nothing to do, again while they still have a Range.
	ready := func(q *db.Queries) (err error) {
		p, err = q.GetPerson(ctx, job.Target)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !p.Deleting && (!p.Disabled || (!p.LudusUserID.Valid && p.LudusUserMarker == ""))) {
			idle = true // enabled again meanwhile, or nothing left to delete
			return nil
		} else if err != nil {
			return err
		}
		ids, err := q.ListPersonRanges(ctx, p.ID)
		again = len(ids) > 0
		return err
	}
	err = r.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if err := ready(q); err != nil || idle || again {
			return err
		}
		// A removal whose person gained records since keeps them: the person stays, disabled, and only their Ludus user goes.
		if p.Deleting && !p.Erasing {
			held, err := r.Held(ctx, tx, p.ID)
			if err != nil {
				return err
			}
			if kept = len(held) > 0; kept {
				if err := q.KeepPerson(ctx, p.ID); err != nil {
					return err
				}
				p.Deleting = false
			}
		}
		if p.LudusUserID.Valid || p.LudusUserMarker != "" {
			return nil
		}
		idle = true // no Ludus user to delete
		if kept {
			return nil
		}
		removed = true
		return remove(ctx, q, p)
	})
	if err != nil {
		return err
	}
	if kept {
		r.audit("person.remove_refused", "person", who(), "reason", "learning records are kept")
	}
	if !idle && !again {
		userID, action := p.LudusUserID, "person.unlink_ludus_user"
		if p.LudusUserMarker != "" && (!userID.Valid || p.LudusUserLinked) {
			switch id, err := r.deleteUnrecorded(ctx, p); {
			case err != nil:
				return err
			case id != "":
				r.audit("ludus.delete_user", "user_id", id, "person", who())
			case r.mayRun(p.LudusUserAttemptedAt, createLimit):
				return jobs.Later(r.cfg.Poll) // Ludus may still be making it
			}
		}
		if userID.Valid && !p.LudusUserLinked {
			// Ludus answers 500 for a user it does not have, so look first: an earlier try may have deleted it.
			if _, found, err := r.ludus.User(ctx, userID.String); err != nil {
				return err
			} else if found {
				if err := r.ludus.DeleteUser(ctx, userID.String); err != nil {
					return err
				}
				action = "ludus.delete_user"
			}
		}
		err := r.pool.Write(ctx, func(q *db.Queries) error {
			// The Ludus user is gone, so the person holds it no longer, whatever became of them meanwhile.
			if err := q.ClearLudusUser(ctx, p.ID, db.At(r.cfg.Now())); err != nil {
				return err
			}
			if err := ready(q); err != nil {
				return err
			}
			if p.Erasing && userID.Valid { // again: the end of their key may have come into the audit since ErasePerson
				if err := q.EraseLudusUserFromAudit(ctx, db.EraseLudusUserFromAuditParams{LudusUser: userID.String, Gone: "ludus_user:" + db.Erased}); err != nil {
					return err
				}
			}
			if idle || again {
				return nil
			}
			removed = true
			return remove(ctx, q, p)
		})
		if err != nil {
			return err
		}
		if userID.Valid {
			r.audit(action, "user_id", userID.String, "person", who())
		}
	}
	if removed {
		r.audit("person.removed", "person", who())
	}
	if again {
		return jobs.Later(r.cfg.Poll)
	}
	return nil
}

// ludusUserName is the name of the Ludus user Guildhall makes for p. Ludus derives the Proxmox and host username from it, so
// it is unique and at most 32 characters.
func ludusUserName(p db.Person) string {
	return fmt.Sprintf("guildhall p%d %s", p.ID, p.LudusUserMarker)
}

// madeFor returns the ID of the Ludus user among users that Guildhall made for p, known by its name, or "".
func madeFor(users []ludus.User, p db.Person) string {
	i := slices.IndexFunc(users, func(u ludus.User) bool { return u.Name == ludusUserName(p) && !u.IsAdmin })
	if i < 0 {
		return ""
	}
	return users[i].UserID
}

// deleteUnrecorded deletes the Ludus user made for p whose create was never answered, and returns its ID, or "" when
// Ludus has none. Nobody ever had its key, so the default Range Ludus made with it goes too, if it is as it was made.
// Any other Range stays, as with every Ludus user Guildhall deletes.
func (r *Ranges) deleteUnrecorded(ctx context.Context, p db.Person) (userID string, err error) {
	users, err := r.ludus.Users(ctx)
	if err != nil {
		return "", err
	}
	if userID = madeFor(users, p); userID == "" {
		return "", nil
	}
	all, err := r.ludus.AllRanges(ctx)
	if err != nil {
		return "", err
	}
	// Before the user: once that is gone, nothing leads to the Range any more.
	if slices.ContainsFunc(all, func(x ludus.Range) bool {
		return x.RangeID == userID && x.RangeState == neverDeployed && len(x.VMs) == 0
	}) {
		if err := r.ludus.DeleteRange(ctx, userID, userID); err != nil {
			return "", err
		}
		r.audit("ludus.delete_range", "range_id", userID, "user_id", userID)
	}
	return userID, r.ludus.DeleteUser(ctx, userID)
}

// createUser creates the person's non-admin Ludus user on first need, under their claim c. Its API key is discarded.
//
// Guildhall never deletes a Range when it deletes a Ludus user, so the default Range of a person's earlier
// Ludus user may still hold the pool named after its ID, and Ludus then refuses that ID. The next is tried:
// guildhallp<id>, guildhallp<id>v2, guildhallp<id>v3, and so on. Ludus 2.3.11 takes at most 21 letters and digits.
// A Ludus user that already has an ID is never adopted: it may be another Guildhall's on the same Ludus, or anyone's.
// Only one with the random name kept before the create was sent is this person's, made by an earlier try whose answer
// was lost.
func (r *Ranges) createUser(ctx context.Context, person int64) (db.Person, error) {
	q := db.New(r.pool)
	p, err := q.GetPerson(ctx, person)
	if err != nil || p.LudusUserID.Valid { // another launch made it
		return p, err
	}
	if p.LudusUserMarker == "" {
		p.LudusUserMarker = strings.ToLower(rand.Text()[:10])
		if ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
			return q.SetLudusUserMarker(ctx, db.SetLudusUserMarkerParams{ID: p.ID, LudusUserMarker: p.LudusUserMarker})
		}); err != nil || !ok {
			return p, cmp.Or(err, ErrLudusUserChanged)
		}
	}
	users, err := r.ludus.Users(ctx)
	if err != nil {
		return p, err
	}
	userID := madeFor(users, p)
	if userID == "" && r.mayRun(p.LudusUserAttemptedAt, createLimit) {
		// Ludus lists a user once it is made, and two creates at once can end with the one's clean-up removing the other's.
		return p, ErrLudusUserMaking
	}
	// attempt keeps that a create goes to Ludus now, or that it was refused.
	attempt := func(sent bool) error {
		ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
			if !sent {
				at = db.Time{}
			}
			return q.MarkLudusUserAttempt(ctx, db.MarkLudusUserAttemptParams{ID: p.ID, At: at})
		})
		if err == nil && !ok {
			err = ErrLudusUserChanged
		}
		return err
	}
	for n := 1; n <= 20 && userID == ""; n++ {
		id := fmt.Sprintf("guildhallp%d", p.ID)
		if n > 1 {
			id = fmt.Sprintf("%sv%d", id, n)
		}
		if slices.ContainsFunc(users, func(u ludus.User) bool { return u.UserID == id }) {
			r.log.Info("a Ludus user already has this ID; trying the next", "user_id", id, "person", p.Email)
			continue
		}
		if err := attempt(true); err != nil {
			return p, err
		}
		// Ludus requires a unique email; the person's own may already be on their Ludus user, so use one of ours.
		err := r.ludus.AddUser(ctx, id, ludusUserName(p), id+"@guildhall.invalid")
		var se *ludus.StatusError
		switch {
		case err == nil:
			userID = id
		case errors.As(err, &se) && se.Status == http.StatusBadRequest && strings.Contains(se.Message, "Pool with the name"):
			r.log.Info("Ludus still holds a pool under this user ID; trying the next", "user_id", id, "reason", err.Error())
			if err := attempt(false); err != nil {
				return p, err
			}
		case errors.As(err, &se) && strings.Contains(se.Message, "already exists"):
			// The name is only ours, so an earlier try is still being made; a later look finds it.
			return p, ErrLudusUserMaking
		case ludus.Uncertain(err):
			return p, err // the mark stays, and the next try finds the user by its name once it is made
		default:
			return p, cmp.Or(attempt(false), err)
		}
	}
	if userID == "" {
		return p, fmt.Errorf("Ludus holds every user ID Guildhall would give %s", p.Email)
	}
	r.audit("ludus.create_user", "user_id", userID, "person", p.Email)
	p.LudusUserID = sql.NullString{String: userID, Valid: true}
	if ok, err := r.mark(ctx, func(q *db.Queries, at db.Time) (int64, error) {
		return q.SetLudusUserID(ctx, db.SetLudusUserIDParams{ID: p.ID, LudusUserID: p.LudusUserID})
	}); err != nil || !ok {
		return p, cmp.Or(err, ErrLudusUserChanged)
	}
	// Provisioning keeps the new account's first receipt. A failed look-up leaves it for the next launch that
	// needs it, which looks again and retries.
	if _, err := r.readReceipt(ctx, q, p); err != nil {
		r.log.Warn("could not read the new Ludus user's own "+graderCollection+"; the next Windows grader launch reads it", "user_id", userID, "err", err)
	}
	return p, nil
}

// LudusKey resets the person's Ludus user key and returns their user ID and the new key,
// first making the Ludus user if they have none, as a first launch does.
// It holds the person's claim: the clean-up of this Ludus user waits, so a key never reaches a later one of the same ID.
func (r *Ranges) LudusKey(ctx context.Context, p db.Person) (userID, key string, err error) {
	c, err := r.pool.Claim(ctx, personClaim(p.ID))
	if err != nil {
		return "", "", err
	}
	defer c.Release()
	if may, err := r.MayHoldKey(ctx, p); err != nil {
		return "", "", err
	} else if !may { // in the role they work in now, too
		return "", "", ErrNoKey
	}
	if !p.LudusUserID.Valid {
		if p, err = r.createUser(ctx, p.ID); err != nil {
			return "", "", err
		}
	}
	// A linked Ludus user is not Guildhall's: its key may be in use elsewhere, and its Ranges are left alone too.
	if p.LudusUserLinked {
		return "", "", ErrLinkedKey
	}
	// A user made a Ludus admin since it was recorded is never handed out.
	if u, _, err := r.ludus.User(ctx, p.LudusUserID.String); err != nil {
		return "", "", err
	} else if u.IsAdmin {
		return "", "", ErrLudusAdmin
	}
	// A shown key reads a Range's seeded flags and can change the account's own collections, which an Exam's Windows
	// grader runs: never while the person holds an Exam's Range, and recorded first, so the account is taken as uncontrolled from now.
	// Both in one transaction: a launch that commits first is seen, and one after sees the record.
	err = r.pool.Write(ctx, func(q *db.Queries) error {
		if err := keyAllowed(ctx, q, p); err != nil {
			return err
		}
		if held, err := q.HoldsExamRange(ctx, p.ID); err != nil {
			return err
		} else if held {
			return ErrExamKey
		}
		return q.SetKeyShown(ctx, db.SetKeyShownParams{PersonID: p.ID, LudusUserID: p.LudusUserID.String})
	})
	if err != nil {
		return "", "", err
	}
	if key, err = r.ludus.ResetKey(ctx, p.LudusUserID.String); err != nil {
		return "", "", err
	}
	// Someone disabled or demoted while Ludus made the key never sees it, and nobody else has it.
	if err := r.pool.Write(ctx, func(q *db.Queries) error { return keyAllowed(ctx, q, p) }); err != nil {
		return "", "", err
	}
	return p.LudusUserID.String, key, nil
}

// mayHoldKey is whether p, enabled, may have the key of their own Ludus user: with it they can do in Ludus what Guildhall
// does not see, so an Admin allows it for Instructors. KeysToEnd says the same.
func mayHoldKey(p db.Person, s db.Setting) bool {
	return p.IsAdmin || p.IsInstructor && s.InstructorKeys
}

// MayHoldKey is mayHoldKey with the settings of now.
func (r *Ranges) MayHoldKey(ctx context.Context, p db.Person) (bool, error) {
	s, err := db.New(r.pool).GetSettings(ctx)
	return err == nil && mayHoldKey(p, s), err
}

// endKeys ends the shown key of everyone who may have none any more: disabled, no longer staff by whatever way, or an
// Instructor once an Admin turned those keys off. Ludus makes another key, and nobody sees it.
func (r *Ranges) endKeys(ctx context.Context) error {
	ids, err := db.New(r.pool).KeysToEnd(ctx)
	for _, id := range ids {
		if e := r.endKey(ctx, id); e != nil {
			err = errors.Join(err, fmt.Errorf("person %d: %w", id, e))
		}
	}
	return err
}

func (r *Ranges) endKey(ctx context.Context, id int64) error {
	c, err := r.pool.Claim(ctx, personClaim(id)) // no key is shown meanwhile, and their Ludus user stays theirs
	if err != nil {
		return err
	}
	defer c.Release()
	q := db.New(r.pool)
	if ids, err := q.KeysToEnd(ctx); err != nil || !slices.Contains(ids, id) {
		return err // allowed again
	}
	p, err := q.GetPerson(ctx, id)
	if err != nil {
		return err
	}
	user := p.LudusUserID.String
	if _, found, err := r.ludus.User(ctx, user); err != nil {
		return err
	} else if found { // one gone from Ludus has no key
		if _, err := r.ludus.ResetKey(ctx, user); err != nil {
			return err
		}
	}
	return r.pool.Write(ctx, func(q *db.Queries) error {
		if err := q.SetKeyEnded(ctx, id); err != nil {
			return err
		}
		return r.audits.RecordIn(ctx, q, audit.Event{Action: "person.end_ludus_key", Principal: System, Target: "ludus_user:" + user, Outcome: audit.OK, Correlation: rand.Text()})
	})
}

// keyAllowed checks, in q's transaction, that they may still have the key of the Ludus user p holds: still allowed one,
// enabled and not being deleted, and still bound to that Ludus user, which is Guildhall's.
func keyAllowed(ctx context.Context, q *db.Queries, p db.Person) error {
	now, err := q.GetPerson(ctx, p.ID)
	if err != nil {
		return err
	}
	s, err := q.GetSettings(ctx)
	if err != nil {
		return err
	}
	switch {
	case now.Disabled || now.Deleting || !mayHoldKey(now, s):
		return ErrNoKey
	case now.LudusUserID != p.LudusUserID || now.LudusUserLinked:
		return ErrLudusUserChanged
	}
	return nil
}

// freeNumber picks the lowest Usable number from start on that neither Ludus nor Guildhall holds.
func (r *Ranges) freeNumber(ctx context.Context, q *db.Queries, start int) (int, error) {
	all, err := r.ludus.AllRanges(ctx)
	if err != nil {
		return 0, err
	}
	ours, err := q.UsedRangeNumbers(ctx)
	if err != nil {
		return 0, err
	}
	var used []int
	for _, x := range all {
		used = append(used, x.RangeNumber)
	}
	for _, n := range ours {
		used = append(used, int(n.Int32))
	}
	n, ok := PickNumber(start, used, r.cfg.Reserved)
	if !ok {
		return 0, ErrNoFreeNumber
	}
	return n, nil
}

// rangeTarget is a Range's target in the audit.
func rangeTarget(id int64) string { return fmt.Sprintf("range:%d", id) }

// allocated is a Range's Ludus ID once it has a Range number, when the create may have reached Ludus; empty before.
func allocated(number sql.NullInt32, ludusRangeID string) string {
	if number.Valid {
		return ludusRangeID
	}
	return ""
}

// observe keeps in the audit, in q's transaction, what a worker found of Range row or did to it. While the
// Range is being destroyed it is kept under the destroy's cause, which the Range holds, so any worker reports under
// it; otherwise under a correlation of its own, with no reason. A final observation commits with the row's removal.
func (r *Ranges) observe(ctx context.Context, q *db.Queries, row db.Range, action, outcome string) error {
	e := audit.Event{Action: action, Principal: System, Target: rangeTarget(row.ID), Outcome: outcome, Correlation: rand.Text(),
		OwnerID: row.PersonID, LudusRangeID: allocated(row.Number, row.LudusRangeID)}
	if row.State == "destroying" {
		e.Correlation, e.Reason = row.DestroyCorrelation, row.DestroyReason
	}
	return r.audits.RecordIn(ctx, q, e)
}

// unfinished keeps in the audit, best effort, that a step of a Range's destroy failed and is tried again.
func (r *Ranges) unfinished(ctx context.Context, id int64) {
	const action = "range.destroy_retrying"
	if err := r.pool.Write(ctx, func(q *db.Queries) error { return r.stillDestroying(ctx, q, id, action) }); err != nil {
		r.log.Error("audit event not kept", "action", action, "range", id, "err", err)
	}
}

// stillDestroying observes action of a Range while it is being destroyed.
func (r *Ranges) stillDestroying(ctx context.Context, q *db.Queries, id int64, action string) error {
	row, err := q.GetRange(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && row.State != "destroying") {
		return nil
	} else if err != nil {
		return err
	}
	return r.observe(ctx, q, row, action, audit.Failed)
}

func (r *Ranges) audit(action string, kv ...any) {
	r.log.Info("audit", append([]any{"action", action, "actor", "guildhall"}, kv...)...)
}

// conflict reports whether Ludus answered 409 with a message containing s
// (any case). The messages are Ludus 2.3.11's, in api_range_management.go.
func conflict(err error, s string) bool {
	var se *ludus.StatusError
	return errors.As(err, &se) && se.Status == http.StatusConflict && strings.Contains(strings.ToLower(se.Message), s)
}

// workstationOf returns the Blueprint's Workstation definition, nil when it has none.
func workstationOf(b db.Blueprint) (*api.Workstation, error) {
	if b.Workstation == nil {
		return nil, nil
	}
	var ws api.Workstation
	return &ws, json.Unmarshal(b.Workstation, &ws)
}

// rangeConfig is b's range config as a Range of it runs, with its Workstation's template set: workstation, or the
// Blueprint's default when empty.
func rangeConfig(b db.Blueprint, workstation string) (string, error) {
	ws, err := workstationOf(b)
	if err != nil || ws == nil {
		return b.RangeConfig, err
	}
	return withTemplate(b.RangeConfig, ws.VM, cmp.Or(workstation, ws.Default))
}

// withTemplate returns the range config with the VM named vm set to template.
// An unchanged template returns the config as approved, byte for byte.
func withTemplate(config, vm, template string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(config), &doc); err != nil {
		return "", err
	}
	v := vmNode(&doc, vm)
	if v == nil {
		return "", fmt.Errorf("the Workstation VM %s is not in the range config", vm)
	}
	t := field(v, "template")
	if t == nil {
		return "", fmt.Errorf("the Workstation VM %s has no template", vm)
	}
	if t.Value == template {
		return config, nil
	}
	t.Value = template
	return encode(&doc)
}

func encode(doc *yaml.Node) (string, error) {
	var out strings.Builder
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	err := enc.Encode(doc)
	return out.String(), err
}

// vmNode returns the VM named vm in a parsed range config, or nil.
func vmNode(doc *yaml.Node, vm string) *yaml.Node {
	if l := field(firstDoc(doc), "ludus"); l != nil {
		for _, v := range l.Content {
			if name := field(v, "vm_name"); name != nil && name.Value == vm {
				return v
			}
		}
	}
	return nil
}

// firstDoc returns the top node of a parsed YAML document, or nil.
func firstDoc(doc *yaml.Node) *yaml.Node {
	if len(doc.Content) == 0 {
		return nil
	}
	return doc.Content[0]
}

// field returns the value of key in a YAML mapping node, or nil.
func field(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
