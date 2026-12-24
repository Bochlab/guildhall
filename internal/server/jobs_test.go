package server_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
)

// runner runs one kind of job, "test", on a's database until the test ends.
func (a *app) runner(limit int, timeout time.Duration, run func(context.Context, jobs.Job) error) *jobs.Runner {
	r := jobs.New(a.pool, slog.New(slog.DiscardHandler), 50*time.Millisecond, []jobs.Kind{{Name: "test", Limit: limit, Timeout: timeout, Run: run}})
	a.t.Cleanup(func() { r.Stop(context.Background()) })
	return r
}

func (a *app) ask(r *jobs.Runner, targets ...int64) {
	a.t.Helper()
	if err := a.pool.Write(a.t.Context(), func(q *db.Queries) error { return r.Add(a.t.Context(), q, "test", targets...) }); err != nil {
		a.t.Fatal(err)
	}
}

// A job that panics and one that fails are each kept with the reason and put off for longer each time. One that hangs is
// cut off, which says nothing of the job: it runs again soon and uses up no try. None holds up the others.
func TestAFailingJobIsPutOffAndHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	var done, hung atomic.Int64
	r := a.runner(2, 100*time.Millisecond, func(ctx context.Context, j jobs.Job) error {
		switch j.Target {
		case 1:
			panic("a broken job")
		case 2:
			return errors.New("no luck")
		case 3:
			hung.Add(1)
			<-ctx.Done()
			return ctx.Err()
		}
		done.Add(1)
		return nil
	})
	a.ask(r, 1, 2, 3, 4, 5, 6, 7)
	r.Start(t.Context())
	eventually(t, "the four good jobs done, and the others tried twice", func() bool {
		left := a.jobs("test")
		return done.Load() == 4 && len(left) == 3 && left[0].Attempts > 1 && left[1].Attempts > 1 && hung.Load() > 2
	})
	want := map[int64]string{1: "panic: a broken job", 2: "no luck", 3: "deadline exceeded"}
	for _, j := range a.jobs("test") {
		if !holds(j.Error, want[j.Target]) {
			t.Errorf("job %d: %q", j.Target, j.Error)
		}
		if j.Target == 3 {
			if j.Attempts != 0 {
				t.Errorf("the one cut off used up %d tries", j.Attempts)
			}
		} else if wait := time.Until(j.RunAt.Time); wait < 10*time.Second {
			t.Errorf("job %d runs again in %v after its second failure", j.Target, wait)
		}
	}
}

// A restart takes up what waits at once: the time it waits for may be that of a clock set back since.
func TestWhatWaitsRunsAtTheNextStart(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	ran := make(chan struct{}, 8)
	r := a.runner(4, time.Minute, func(context.Context, jobs.Job) error { ran <- struct{}{}; return nil })
	a.ask(r, 1)
	a.sql("UPDATE jobs SET run_at = $1", db.At(time.Now().Add(time.Hour)))
	r.Start(t.Context())
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for an hour that a clock set back will not reach")
	}
}

// The run a restart brings forward is one more, not one of a job's tries: a server that is restarted often gives up a job
// no sooner. When it fails, the job waits until it would have run anyway.
func TestARestartUsesUpNoTry(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	due := time.Now().Add(time.Hour)
	for n := range 3 {
		ran := make(chan jobs.Job, 8)
		r := a.runner(4, time.Minute, func(_ context.Context, j jobs.Job) error { ran <- j; return errors.New("no luck") })
		if n == 0 {
			a.ask(r, 1)
			a.sql("UPDATE jobs SET run_at = $1, attempts = $2", db.At(due), jobs.Tries-1)
		}
		r.Start(t.Context())
		select {
		case j := <-ran:
			if j.Last {
				t.Error("it counts as the last try")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a restart did not try it")
		}
		eventually(t, "the failure kept", func() bool { left := a.jobs("test"); return len(left) == 0 || left[0].Error != "" })
		if err := r.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
		if left := a.jobs("test"); len(left) != 1 || left[0].Attempts != jobs.Tries-1 || left[0].RunAt.Time.Sub(due).Abs() > time.Second {
			t.Fatalf("after restart %d: %v", n+1, left)
		}
		if len(ran) != 0 {
			t.Fatal("it ran again at once")
		}
		a.sql("UPDATE jobs SET error = ''")
	}
}

// A job asked for again while it runs runs once more: what was asked for came after what the run read.
func TestAJobAskedForWhileItRunsRunsAgain(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	started, goOn := make(chan struct{}, 8), make(chan struct{})
	r := a.runner(4, time.Minute, func(context.Context, jobs.Job) error { started <- struct{}{}; <-goOn; return nil })
	release := sync.OnceFunc(func() { close(goOn) })
	defer release()
	var looks atomic.Int64
	r.Looked = func() { looks.Add(1) }
	r.Start(t.Context())
	a.ask(r, 1)
	eventually(t, "the first run starts", func() bool { return len(started) > 0 })
	<-started
	a.ask(r, 1)
	// The first look may already have read the jobs. The third begins after the second has started its jobs.
	was := looks.Load()
	eventually(t, "the runner has checked for more work", func() bool { return looks.Load() >= was+3 })
	if len(started) != 0 {
		t.Fatal("one job ran twice at the same time")
	}
	release()
	eventually(t, "the second run starts", func() bool { return len(started) > 0 })
	<-started
	eventually(t, "nothing left to do", func() bool { return len(a.jobs("test")) == 0 })
	if len(started) != 0 {
		t.Fatal("it ran a third time")
	}
}

// A job that ends between a look for due jobs and starting them is still in what that look read, and does not run again.
func TestAJobThatEndsDuringALookDoesNotRunAgain(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	var runs atomic.Int64
	started, goOn := make(chan struct{}), make(chan struct{})
	r := a.runner(4, time.Minute, func(context.Context, jobs.Job) error {
		if runs.Add(1) == 1 {
			close(started)
			<-goOn
		}
		return nil
	})
	var once sync.Once
	var looked atomic.Int64
	r.Looked = func() {
		looked.Add(1)
		if runs.Load() == 0 {
			return
		}
		once.Do(func() { // this look read the job while it ran: end it now
			close(goOn)
			eventually(t, "the job done", func() bool { return len(a.jobs("test")) == 0 })
			time.Sleep(200 * time.Millisecond) // for the runner to forget it, which must wait for this look and so tells nothing
		})
	}
	a.ask(r, 1)
	r.Start(t.Context())
	<-started
	eventually(t, "the job done", func() bool { return len(a.jobs("test")) == 0 })
	was := looked.Load()
	eventually(t, "three more looks", func() bool { return looked.Load() >= was+3 })
	if n := runs.Load(); n != 1 {
		t.Fatalf("one job ran %d times", n)
	}
}

// A stop ends a run and keeps its job, uncounted, and the next start takes it up at once; so does the start after a kill.
func TestAStoppedJobIsTakenUpAtTheNextStart(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"stop", "kill"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			a := newUnstartedApp(t)
			started := make(chan struct{})
			r := a.runner(1, time.Minute, func(ctx context.Context, _ jobs.Job) error { close(started); <-ctx.Done(); return ctx.Err() })
			a.ask(r, 1)
			r.Start(t.Context())
			<-started
			if how == "stop" {
				if err := r.Stop(t.Context()); err != nil {
					t.Fatal(err)
				}
			} // a kill leaves the row as it is while the job runs
			if left := a.jobs("test"); len(left) != 1 || left[0].Attempts != 0 {
				t.Fatalf("the job of a stopped run: %v", left)
			}
			again := make(chan struct{})
			began := time.Now()
			next := a.runner(1, time.Minute, func(context.Context, jobs.Job) error { close(again); return nil })
			next.Start(t.Context())
			<-again
			if took := time.Since(began); took > 2*time.Second {
				t.Fatalf("taken up after %v", took)
			}
		})
	}
}

// Every deploy that may run hangs in Ludus: a Submit is still graded, and a Destroy still goes through.
func TestDeploysThatHangHoldUpNeitherAGradeNorADestroy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	root := a.flagsReady(admin, trainee)
	_, bs := a.blueprints(admin)
	kali := bs["kali-desktop"]["id"]
	id := slices.Min(slices.Collect(maps.Keys(a.ranges(admin)))) // the Admin's own, from the test deploy

	var mu sync.Mutex
	hung, letGo := 0, make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(letGo) }))
	a.ludus.During(func(call string) {
		if call == "PUT /api/v2/range/config" {
			mu.Lock()
			hung++
			mu.Unlock()
			<-letGo
		}
	})
	const slots = 10 // ranges.workers
	for i := range slots + 1 {
		who := a.addPerson(fmt.Sprintf("p%d@example.com", i), false, false)
		a.launch(who, map[string]any{"blueprintId": kali})
	}
	eventually(t, "every slot for deploys taken", func() bool { mu.Lock(); defer mu.Unlock(); return hung == slots })

	l := a.rangeLaunch(trainee, "flags", "one", "")
	if r := a.submitOn(trainee, l, newAction(), map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	if at := a.delivered(trainee, l); at["passed"] != true {
		t.Fatalf("the Attempt: %v", at)
	}
	if r := a.destroyRange(admin, id); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(admin, id)
	if mu.Lock(); hung != slots {
		t.Errorf("%d deploys under way", hung)
	}
	mu.Unlock()
}

// No job goes while its Range is still in a moving state, which nothing would then ever end: not when its last try is
// cut off, and not when that fails at any point. A Range whose destroy is given up stays destroying, and the audit says
// so, for its owner to press Destroy again.
func TestNoRangeIsLeftMovingWithoutItsJob(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"queued", "launching", "deploying", "snapshotting", "resetting", "destroying"} {
		for _, how := range []string{"cut off", "failed"} {
			t.Run(state+" "+how, func(t *testing.T) {
				t.Parallel()
				a := newApp(t)
				admin := a.adminCookie()
				trainee := a.author("trainee@example.com")
				id, _ := a.deployedKali(trainee, "guildhallp2", a.submitted(admin)["kali-desktop"]["id"])
				a.rg.Stop(t.Context())
				kind := "range"
				if state == "destroying" {
					kind = "destroy"
				}
				a.sql("DELETE FROM jobs")
				a.sql("UPDATE ranges SET state = $1 WHERE id = $2", state, int64(id))
				if err := a.pool.Write(t.Context(), func(q *db.Queries) error {
					return q.AddJob(t.Context(), db.AddJobParams{Kind: kind, Target: int64(id), Now: db.At(time.Now().Add(-time.Second))})
				}); err != nil {
					t.Fatal(err)
				}
				a.sql("UPDATE jobs SET attempts = $1", jobs.Tries-1)
				left := func() bool {
					return a.count("SELECT count(*) FROM ranges WHERE state NOT IN ('deployed', 'failed') AND NOT EXISTS (SELECT 1 FROM jobs WHERE target = ranges.id)") > 0
				}
				if how == "cut off" {
					a.timeout = 200 * time.Millisecond
					reached, release := a.holdQuery("GetRange")
					a.start()
					<-reached
					time.Sleep(2 * a.timeout) // the run's time has to pass
					release()
					for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
						if left() {
							t.Fatal("the job is gone and its Range still moves")
						}
					}
					return
				}
				a.failNth(1, "GetRange", "the database is away")
				a.start()
				eventually(t, "the job given up", func() bool { return len(a.jobs(kind)) == 0 })
				if state == "destroying" {
					a.waitTrail(admin, id, "range.destroy_gave_up")
				} else if left() {
					t.Fatal("the job is gone and its Range still moves")
				}
			})
		}
	}
}
