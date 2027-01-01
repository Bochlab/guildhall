package ludus

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Ludus keeps the Ranges of a user in the user's record, and saves that whole record with each call
// (updateLastActiveTimeAndLog in middleware.go at 2.3.11). A call that read it before a Range was removed and saves it
// after writes the removed Range back, and then Ludus answers 500 to everything that user asks, until somebody repairs the
// record on the server. So what changes the Ranges of a user runs alone: no other call that saves the same user beside it.

// record is the turn on the record of one Ludus user.
type record struct {
	change chan struct{} // held by the one call that changes which Ranges the user has

	mu     sync.Mutex
	calls  int           // those under way that save the user
	queue  int           // those that wait for a change to end
	alone  bool          // a change runs, or waits for the calls to end
	moved  chan struct{} // closed when calls or alone changed
	broken bool          // Ludus refuses every call of this user: see ErrRecord
}

const (
	// saves is long enough for a call that Ludus has to have saved its user, which it does first. Some, such as the
	// install of a collection, then go on for minutes, and a change does not wait for those.
	saves = 5 * time.Second
	// cutOff is how long a call that got no answer still counts, as Ludus may be at its start.
	cutOff = time.Second
)

// record is that of userID, or of the key's own user when that is empty.
func (c *Client) record(l *link, userID string) *record {
	if c.of != nil {
		c = c.of
	}
	if userID == l.user() {
		userID = ""
	}
	v, ok := c.records.Load(userID)
	if !ok {
		v, _ = c.records.LoadOrStore(userID, &record{change: make(chan struct{}, 1), moved: make(chan struct{})})
	}
	return v.(*record)
}

// tell wakes who waits. Caller holds mu.
func (r *record) tell() { close(r.moved); r.moved = make(chan struct{}) }

// enter waits until no change of the user's Ranges runs, and counts a call that saves the user until leave.
func (r *record) enter(ctx context.Context) (leave func(answered bool), err error) {
	r.mu.Lock()
	for r.alone {
		r.queue++
		moved := r.moved
		r.mu.Unlock()
		select {
		case <-moved:
		case <-ctx.Done():
		}
		r.mu.Lock()
		r.queue--
		if err := ctx.Err(); err != nil {
			r.tell()
			r.mu.Unlock()
			return nil, err
		}
	}
	r.calls++
	r.tell()
	r.mu.Unlock()
	end := func() { r.mu.Lock(); r.calls--; r.tell(); r.mu.Unlock() }
	return func(answered bool) {
		if answered {
			end()
		} else {
			time.AfterFunc(cutOff, end)
		}
	}, nil
}

// only waits for the turn to change the user's Ranges, and until every call that saves the user has ended or is long past
// its save. Until share is called no other call begins, and until end no other change; end shares too. Calls that waited for
// the change before go first, so many changes in a row hold up a page for one of them.
func (r *record) only(ctx context.Context) (share, end func(), err error) {
	select {
	case r.change <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	share = sync.OnceFunc(func() { r.mu.Lock(); r.alone = false; r.tell(); r.mu.Unlock() })
	end = func() { share(); <-r.change }
	passed := time.NewTimer(saves)
	defer passed.Stop()
	r.mu.Lock()
	r.alone = r.queue == 0
	for !r.alone || r.calls > 0 {
		moved := r.moved
		r.mu.Unlock()
		late := false
		select {
		case <-moved:
		case <-passed.C:
			late = true
		case <-ctx.Done():
			end()
			return nil, nil, ctx.Err()
		}
		r.mu.Lock()
		if late && r.alone {
			break
		} else if late { // who waited is through by now, whatever became of it
			passed.Reset(saves)
			r.alone = true
		} else if !r.alone {
			r.alone = r.queue == 0
		}
	}
	r.mu.Unlock()
	return share, end, nil
}

// aloneKey marks, in a context, the records whose turn the caller holds.
type aloneKey struct{}

// alone runs call while nothing else saves the users named, "" being the key's own. Two of them are always given in one
// order, the key's own first. When most is not 0, the calls of others begin again after that long, and only changes still wait.
func (c *Client) alone(ctx context.Context, most time.Duration, call func(context.Context) error, users ...string) error {
	l := c.current()
	if l == nil { // the call says why there is none
		return call(ctx)
	}
	var held []*record
	for _, u := range users {
		r := c.record(l, u)
		if slices.Contains(held, r) {
			continue
		}
		share, end, err := r.only(ctx)
		if err != nil {
			return errors.Join(ErrNotSent, err)
		}
		defer end()
		if most > 0 {
			defer time.AfterFunc(most, share).Stop()
		}
		held = append(held, r)
	}
	return call(context.WithValue(ctx, aloneKey{}, held))
}

// saving takes part in the turn for the user a request to path saves: whom its userID names, or the key's own.
func (c *Client) saving(ctx context.Context, l *link, path string) (r *record, leave func(answered bool), err error) {
	_, query, _ := strings.Cut(path, "?")
	q, _ := url.ParseQuery(query)
	r = c.record(l, q.Get("userID"))
	if held, _ := ctx.Value(aloneKey{}).([]*record); slices.Contains(held, r) {
		return r, func(bool) {}, nil
	}
	leave, err = r.enter(ctx)
	return r, leave, err
}

// ErrRecord is Ludus refusing every call of a user because the user's record still names a Range that is gone. Nothing but a
// repair on the Ludus server ends it (docs/troubleshooting.md).
var ErrRecord = errors.New("Ludus refuses every call of this user: its record of them names a Range that is gone")

// stale reports whether an answer is that one.
func stale(status int, message string) bool {
	return status == http.StatusInternalServerError && strings.Contains(message, "Error saving user") && strings.Contains(message, "Failed to find all relation records")
}

// answered notes whether Ludus still takes calls of the user.
func (r *record) answered(broken bool) { r.mu.Lock(); r.broken = broken; r.mu.Unlock() }

// Broken names the Ludus users whose record names a Range that is gone, as of Ludus's last answer to a call of theirs. The
// key's own user is "".
func (c *Client) Broken() (users []string) {
	c.records.Range(func(k, v any) bool {
		r := v.(*record)
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.broken {
			users = append(users, k.(string))
		}
		return true
	})
	slices.Sort(users)
	return users
}
