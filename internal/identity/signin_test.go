package identity

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
)

// signInQueue is an Identity with one password check at a time and a failed-login limit nine failures in, enough to
// drive checking without a database.
func signInQueue(t *testing.T) (*Identity, limit) {
	t.Helper()
	id := &Identity{now: time.Now}
	id.LimitSignIn(SignInLimits{Hashes: 1, Waiting: 4, Wait: 30 * time.Second, Buckets: 10})
	key := limit{sha256.Sum256([]byte("192.0.2.1 learner@example.com")), maxFailures}
	for range maxFailures - 1 {
		id.failed(key)
	}
	return id, key
}

// queueBehind holds the first sign-in's check, starts a second one, waits until it is confirmed waiting for its
// turn, then runs during while the first check still holds, and lets both finish. It returns the second's outcome
// and whether its check ran.
func queueBehind(t *testing.T, id *Identity, key limit, during func()) (error, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	holding, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- id.checking(ctx, "client", []limit{key}, func() {
			close(holding)
			<-release
			id.failed(key)
		})
	}()
	select {
	case <-holding:
	case <-ctx.Done():
		t.Fatal("the first sign-in never started its check")
	}
	ran := make(chan bool, 1)
	second := make(chan error, 1)
	go func() {
		checked := false
		second <- id.checking(ctx, "client", []limit{key}, func() { checked = true })
		ran <- checked
	}()
	for id.queued.Load() != 1 {
		if ctx.Err() != nil {
			t.Fatal("the second sign-in never waited for the first check")
		}
		time.Sleep(time.Millisecond)
	}
	during()
	close(release)
	if err := <-first; err != nil {
		t.Fatalf("the first sign-in: %v", err)
	}
	return <-second, <-ran
}

// A sign-in that waited for a password check meets the limit as it stands when its turn comes: the check it waited
// behind recorded the tenth failure, so it checks nothing and is limited.
func TestAWaitingSignInSkipsItsCheckAtTheLimit(t *testing.T) {
	t.Parallel()
	id, key := signInQueue(t)
	err, ran := queueBehind(t, id, key, func() {})
	if !errors.Is(err, ErrTooMany) || ran {
		t.Fatalf("the waiter after the tenth failure: want ErrTooMany with no check, got %v (checked: %v)", err, ran)
	}
}

// The control: when the failures were cleared while it waited (as a right password does), the waiter runs its check.
func TestAWaitingSignInBelowTheLimitRunsItsCheck(t *testing.T) {
	t.Parallel()
	id, key := signInQueue(t)
	err, ran := queueBehind(t, id, key, func() {
		id.mu.Lock()
		delete(id.failures, key.key)
		id.mu.Unlock()
	})
	if err != nil || !ran {
		t.Fatalf("the waiter below the limit: want its check run, got %v (checked: %v)", err, ran)
	}
}
