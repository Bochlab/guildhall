// Package jobs runs Guildhall's background work. A job is a row of the table jobs, one for each kind and thing it is done
// to, asked for in the transaction that makes the work needed and deleted once it is done. Nothing in the row says it
// is running: only this process knows, so what a stopped or killed Guildhall left is taken up at once by the next one.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// Tries is how often a job that fails is run before it is given up and its row goes: three weeks in all.
const Tries = 25

// Kind is one kind of job.
type Kind struct {
	Name string
	// Limit is how many run at once. Each kind has its own, so one whose jobs all hang holds up no other kind.
	Limit   int
	Timeout time.Duration // of one run
	// Run does the job: nil when it is done, Later to look again after a while, another error to try again after a
	// growing pause. It may be run again from the start at any time.
	Run func(ctx context.Context, j Job) error
	// RetryChanged records a failed run’s next try in the transaction that schedules it.
	// A new request or return to normal polling clears it. Routine polls stay quiet.
	RetryChanged func(ctx context.Context, q *db.Queries, target int64, at db.Time) error
	// GaveUp, unless nil, says that the job of target is given up over err, in the transaction that deletes its row: when it
	// fails, the job stays.
	GaveUp func(ctx context.Context, q *db.Queries, target int64, err error) error
}

// Job is one run of a job.
type Job struct {
	Target int64
	Try    int  // the runs that failed, and this one
	Last   bool // it is given up when this run fails
}

// Sweep is work done at the start and then every so often, with no row.
type Sweep struct {
	Name  string
	Every time.Duration
	Run   func(context.Context) error
}

type later time.Duration

func (l later) Error() string { return "again in " + time.Duration(l).String() }

// Later is a run that found nothing to do yet: the job runs again after d, and this counts as no failure.
func Later(d time.Duration) error { return later(d) }

type key struct {
	kind   string
	target int64
}

// Runner runs the jobs of one database.
type Runner struct {
	pool   *db.DB
	log    *slog.Logger
	kinds  map[string]Kind
	sweeps []Sweep
	look   time.Duration
	began  time.Time
	wake   chan struct{}
	// Looked, for tests, is called between a look for due jobs and starting them.
	Looked func()

	mu      sync.Mutex
	running map[key]bool
	counts  map[string]int
	early   map[key]bool // what waited at the start, and runs now whenever it is due

	work sync.WaitGroup
	stop context.CancelFunc
}

// New is a runner of kinds and sweeps. It looks for due jobs when one is asked for or done, when the next is due, and
// at least every look.
func New(pool *db.DB, log *slog.Logger, look time.Duration, kinds []Kind, sweeps ...Sweep) *Runner {
	r := &Runner{pool: pool, log: log, kinds: map[string]Kind{}, sweeps: sweeps, look: look, began: time.Now(), wake: make(chan struct{}, 1),
		running: map[key]bool{}, counts: map[string]int{}}
	for _, k := range kinds {
		r.kinds[k.Name] = k
	}
	return r
}

// now is when the runner was made and the time gone by since, so a host's clock set back holds up no job.
func (r *Runner) now() time.Time { return r.began.Add(time.Since(r.began)) }

// Add asks for a job of kind on each target, in q's transaction. One there already runs again from its first try, also
// when it runs now.
func (r *Runner) Add(ctx context.Context, q *db.Queries, kind string, targets ...int64) error {
	for _, t := range targets {
		if err := q.AddJob(ctx, db.AddJobParams{Kind: kind, Target: t, Now: db.At(r.now())}); err != nil {
			return err
		}
		if changed := r.kinds[kind].RetryChanged; changed != nil {
			if err := changed(ctx, q, t, db.Time{}); err != nil {
				return err
			}
		}
	}
	q.After(r.Wake)
	return nil
}

// Wake makes the runner look for due jobs now.
func (r *Runner) Wake() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Start runs jobs until Stop, first every one there is: what waits may do so by a clock that has been set back since.
// That run is one more: when it fails it counts as none of the job's tries, so restarts give up no job.
func (r *Runner) Start(ctx context.Context) {
	ctx, r.stop = context.WithCancel(ctx)
	r.work.Go(func() {
		all, err := db.New(r.pool).ListJobs(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.Error("cannot read the waiting jobs", "err", err)
		}
		r.mu.Lock()
		r.early = map[key]bool{}
		for _, j := range all {
			r.early[key{j.Kind, j.Target}] = true
		}
		r.mu.Unlock()
		for {
			t := time.NewTimer(r.start(ctx))
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-r.wake:
			case <-t.C:
			}
			t.Stop()
		}
	})
	for _, s := range r.sweeps {
		r.work.Go(func() {
			for {
				if err := Safely(ctx, s.Run); err != nil && ctx.Err() == nil {
					r.log.Warn("a sweep failed; it runs again", "sweep", s.Name, "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(s.Every):
				}
			}
		})
	}
}

// Stop cancels what runs and waits for it to end, or for ctx. The rows of the jobs stay for the next start.
func (r *Runner) Stop(ctx context.Context) error {
	if r.stop == nil {
		return nil
	}
	r.stop()
	done := make(chan struct{})
	go func() { r.work.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// start runs each due job whose kind has room, and returns how long to wait before the next look.
func (r *Runner) start(ctx context.Context) time.Duration {
	q, now := db.New(r.pool), r.now()
	r.mu.Lock() // before the read: a job that ended since would still be in it, and run again
	defer r.mu.Unlock()
	var due []db.Job
	var err error
	if len(r.early) == 0 {
		due, err = q.DueJobs(ctx, db.At(now))
	} else if due, err = q.ListJobs(ctx); err == nil {
		left := map[key]bool{}
		due = slices.DeleteFunc(due, func(j db.Job) bool {
			id := key{j.Kind, j.Target}
			left[id] = r.early[id]
			return !left[id] && j.RunAt.Time.After(now)
		})
		maps.DeleteFunc(left, func(_ key, early bool) bool { return !early })
		r.early = left
	}
	if err != nil {
		if ctx.Err() == nil {
			r.log.Error("cannot read the jobs", "err", err)
		}
		return time.Second
	}
	if r.Looked != nil {
		r.Looked()
	}
	for _, j := range due {
		k, ok := r.kinds[j.Kind]
		id := key{j.Kind, j.Target}
		if !ok || r.running[id] || r.counts[j.Kind] >= k.Limit || ctx.Err() != nil {
			continue
		}
		delete(r.early, id)
		r.running[id] = true
		r.counts[j.Kind]++
		r.work.Go(func() {
			r.run(ctx, k, j, j.RunAt.Time.After(now))
			r.mu.Lock()
			delete(r.running, id)
			r.counts[j.Kind]--
			r.mu.Unlock()
			r.Wake()
		})
	}
	next, err := q.NextJob(ctx, db.At(now))
	if err != nil {
		return r.look // none
	}
	return min(r.look, max(0, next.Time.Sub(now)))
}

// run runs one job and keeps what came of it. A failure of an early run, before the job was due, is no try of it, and
// neither is one that ran out of time: being cut off says nothing of the job.
func (r *Runner) run(ctx context.Context, k Kind, j db.Job, early bool) {
	cut := false
	err := Safely(ctx, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, k.Timeout)
		defer cancel()
		defer func() { cut = ctx.Err() != nil }()
		return k.Run(ctx, Job{Target: j.Target, Try: int(j.Attempts) + 1, Last: !early && j.Attempts+1 >= Tries})
	})
	if err != nil && ctx.Err() != nil {
		return // stopping: the row stays as it is, due now
	}
	put := db.PutOffJobParams{Kind: j.Kind, Target: j.Target, Asked: j.Asked, Attempts: j.Attempts}
	done := err == nil
	var l later
	switch {
	case done:
	case errors.As(err, &l):
		put.RunAt = db.At(r.now().Add(time.Duration(l)))
	case cut:
		put.Error = err.Error()
		put.RunAt = db.At(r.now().Add(r.look))
		r.log.Warn("a job ran out of time; it runs again", "kind", j.Kind, "target", j.Target, "again", put.RunAt.Time, "err", err)
	case early:
		put.Error = err.Error()
		put.RunAt = db.At(r.now().Add(pause(max(1, int(put.Attempts)))))
		if j.RunAt.Time.Before(put.RunAt.Time) { // later only by a clock set back since
			put.RunAt = j.RunAt
		}
		r.log.Warn("a job failed at the start; it runs again when it is due", "kind", j.Kind, "target", j.Target, "again", put.RunAt.Time, "err", err)
	default:
		put.Attempts++
		put.Error = err.Error()
		put.RunAt = db.At(r.now().Add(pause(int(put.Attempts))))
		if done = put.Attempts >= Tries; done {
			r.log.Error("giving up on a job", "kind", j.Kind, "target", j.Target, "tries", put.Attempts, "err", err)
		} else {
			r.log.Warn("a job failed; it runs again", "kind", j.Kind, "target", j.Target, "try", put.Attempts, "again", put.RunAt.Time, "err", err)
		}
	}
	// Kept also while stopping: the work is done.
	kctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	cause := err
	if done {
		err = r.pool.Write(kctx, func(q *db.Queries) error {
			n, err := q.EndJob(kctx, db.EndJobParams{Kind: j.Kind, Target: j.Target, Asked: j.Asked})
			if err != nil || n == 0 || cause == nil || k.GaveUp == nil { // none: asked for again meanwhile
				return err
			}
			return k.GaveUp(kctx, q, j.Target, cause)
		})
	} else if k.RetryChanged != nil && (put.Error != "" || j.Error != "") {
		err = r.pool.Write(kctx, func(q *db.Queries) error {
			n, err := q.PutOffJob(kctx, put)
			if err != nil || n == 0 { // a newer request superseded this run
				return err
			}
			var at db.Time
			if put.Error != "" {
				at = put.RunAt
			}
			return k.RetryChanged(kctx, q, j.Target, at)
		})
	} else {
		_, err = db.New(r.pool).PutOffJob(kctx, put)
	}
	if err != nil {
		r.log.Error("cannot keep what came of a job; it runs again", "kind", j.Kind, "target", j.Target, "err", err)
		select { // not at once: the database just refused
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// pause is how long a job waits after its nth failure: a second, then 16, 81 and so on.
func pause(n int) time.Duration {
	return time.Duration(math.Pow(float64(n), 4)) * time.Second
}

// Safely runs f, and returns a panic of it as its error: work in the background must not end the process.
func Safely(ctx context.Context, f func(context.Context) error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	return f(ctx)
}

// Waiting is how many jobs are due and not yet running, and how long the oldest has been.
func (r *Runner) Waiting(ctx context.Context) (n int, oldest time.Duration, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	due, err := db.New(r.pool).DueJobs(ctx, db.At(now))
	for _, j := range due {
		if _, ours := r.kinds[j.Kind]; ours && !r.running[key{j.Kind, j.Target}] {
			n++
			oldest = max(oldest, now.Sub(j.RunAt.Time))
		}
	}
	return n, oldest, err
}
