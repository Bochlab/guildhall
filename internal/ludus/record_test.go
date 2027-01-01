package ludus

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func newRecord() *record {
	return &record{change: make(chan struct{}, 1), moved: make(chan struct{})}
}

// A change of a user's Ranges runs beside no call that saves the user, whoever came first, and holds each of them up for one
// change, however many wait in a row.
func TestAChangeOfAUsersRangesRunsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRecord()
		var saving, changing atomic.Int32
		var wg sync.WaitGroup
		for i := range 20 {
			wg.Go(func() {
				time.Sleep(time.Duration(i) * 50 * time.Millisecond)
				for range 20 {
					from := time.Now()
					leave, err := r.enter(t.Context())
					if err != nil {
						t.Error(err)
						return
					}
					if took := time.Since(from); took > 2200*time.Millisecond {
						t.Errorf("a call waited %s", took)
					}
					saving.Add(1)
					if changing.Load() > 0 {
						t.Error("a call beside a change")
					}
					time.Sleep(100 * time.Millisecond)
					saving.Add(-1)
					leave(true)
				}
			})
		}
		for range 8 {
			wg.Go(func() {
				_, end, err := r.only(t.Context())
				if err != nil {
					t.Error(err)
					return
				}
				if changing.Add(1) > 1 || saving.Load() > 0 {
					t.Error("a change that is not alone")
				}
				time.Sleep(time.Second)
				changing.Add(-1)
				end()
			})
		}
		wg.Wait()
	})
}

// Ludus has saved the user long before a call of minutes ends, so a change waits for that only. A call nobody waits for any
// more may still be at its start, and counts a little longer.
func TestAChangeWaitsForTheSaveAndNotForTheCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRecord()
		leave, _ := r.enter(t.Context()) // an install that takes minutes
		from := time.Now()
		_, end, err := r.only(t.Context())
		if took := time.Since(from); err != nil || took != saves {
			t.Fatalf("after %s: %v", took, err)
		}
		end()
		leave(true)

		leave, _ = r.enter(t.Context())
		leave(false) // its caller gave up
		from = time.Now()
		_, end, _ = r.only(t.Context())
		if took := time.Since(from); took != cutOff {
			t.Fatalf("waited %s for a call without an answer", took)
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := r.enter(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a caller that gives up while a change runs: %v", err)
		}
		end()
		share, end, err := r.only(t.Context()) // and leaves no place in the queue behind
		if err != nil {
			t.Fatal(err)
		}
		share() // others go on, and a second change still waits for the end of the first
		if leave, err = r.enter(second(t)); err != nil {
			t.Fatal(err)
		}
		leave(true)
		if _, _, err := r.only(second(t)); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("two changes at once: %v", err)
		}
		end()
	})
}

func second(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	t.Cleanup(cancel)
	return ctx
}
