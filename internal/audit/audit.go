// Package audit is Guildhall's local administrative audit: allowlisted events, each with its UTC time,
// action, principal, target, outcome and the request it came from, kept in Guildhall's own database up to a fixed number
// and read by Admins. Refusals have a number of their own, and one that comes again soon is counted instead of kept, so
// whoever is refused, however often, pushes out nothing that was done. What any account may do in a loop, to sign in and to
// launch, is counted by the hour in the same way, and past the number the oldest events of whoever has the most go, so no
// account pushes out another's. Nothing is sent anywhere, and it is no immutable
// record: an Admin of the database can change it.
package audit

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// DefaultKeep is how many events of what was done are kept, and a tenth as many refusals: about 220 MB of the database at
// most.
const DefaultKeep = 1_000_000

// again is how long the same refusal, by the same person on the same thing, is counted with the first, and so a sign-in or
// launch of the same person.
const again = time.Hour

// repeats is what any account may do as often as it likes, and reads of the audit itself; CountRepeat and its index name the same.
var repeats = []string{"login", "login.oidc", "logout", "course.launch", "course.handoff", "audit.read"}

// MaxPage is the most events one read returns.
const MaxPage = 500

// Outcomes.
const (
	OK     = "ok"
	Denied = "denied"
	Failed = "failed"
)

type Event struct {
	ID          int64
	At          time.Time // UTC
	Action      string
	Principal   string // the person's email, Guildhall for automatic Range work, or empty
	Target      string // kind:value
	Outcome     string
	Correlation string // the request, sweep or observation ID
	// Range requests and observations. Each field comes from a closed set Guildhall writes.
	OwnerID      int64  // the person whose Range it is; 0 when not named
	LudusRangeID string // the Range's ID in Ludus once allocated
	Reason       string // why it went, such as owner or admin_left_queue
	// Read back only: how often a refusal, sign-in or launch came, and when it last did.
	Times int32
	Last  time.Time
}

// Filter narrows a read; empty fields do not filter. An Action ending in "." is a prefix (catalog.), and finds
// the action of that name alone too (login.).
type Filter struct {
	Action, Principal, Target, Outcome, Correlation string
	Since, Until                                    time.Time
	Before                                          int64 // only events older than this ID: the next page's cursor
	Limit                                           int   // 1 to MaxPage+1 (one more tells whether a page follows)
	// Text finds events by words in who, what, to what, why and the request, each of which may have a letter or two wrong.
	Text  string
	Names Names
}

type Log struct {
	q             *db.Queries
	keep          int64
	done, refused atomic.Int64 // recorded since the start
}

// New keeps up to keep events (DefaultKeep when 0) in pool's database.
func New(pool *db.DB, keep int64) *Log {
	if keep <= 0 {
		keep = DefaultKeep
	}
	return &Log{q: db.New(pool), keep: keep}
}

// Record keeps e (its ID and time are set by the store). What is past the kept number is dropped now and then, as finding
// it reads as many rows: up to a thousandth more is there meanwhile.
func (l *Log) Record(ctx context.Context, e Event) error { return l.RecordIn(ctx, l.q, e) }

// RecordIn is Record in the transaction of q, so the event commits or rolls back with the change it describes.
func (l *Log) RecordIn(ctx context.Context, q *db.Queries, e Event) error {
	var n int64
	var err error
	switch since := db.At(time.Now().Add(-again)); {
	case e.Outcome == Denied:
		n, err = q.CountRefusal(ctx, db.CountRefusalParams{Action: e.Action, Principal: e.Principal, Target: e.Target, Reason: e.Reason, Since: since})
	case e.Outcome == OK && slices.Contains(repeats, e.Action):
		n, err = q.CountRepeat(ctx, db.CountRepeatParams{Action: e.Action, Principal: e.Principal, Since: since})
	}
	if err != nil || n > 0 {
		return err
	}
	if err := q.RecordAuditEvent(ctx, db.RecordAuditEventParams{Action: e.Action, Principal: e.Principal, Target: e.Target,
		Outcome: e.Outcome, Correlation: e.Correlation, OwnerID: sql.NullInt64{Int64: e.OwnerID, Valid: e.OwnerID != 0},
		LudusRangeID: e.LudusRangeID, Reason: e.Reason}); err != nil {
		return err
	}
	if e.Outcome == Denied {
		if keep := max(l.keep/10, 1); (l.refused.Add(1)-1)%max(keep/1000, 1) == 0 {
			return q.DropRefusals(ctx, int32(keep))
		}
	} else if (l.done.Add(1)-1)%max(l.keep/1000, 1) == 0 {
		if n, err := q.AuditDone(ctx); err != nil || n <= l.keep {
			return err
		} else {
			return q.DropAuditEvents(ctx, int32(n-l.keep))
		}
	}
	return nil
}

// List returns the events f selects, newest first, and the time of the oldest event still kept (zero when none):
// anything older is gone.
func (l *Log) List(ctx context.Context, f Filter) ([]Event, time.Time, error) {
	limit := min(max(f.Limit, 1), MaxPage+1)
	var rows []db.AuditEvent
	var err error
	if f.Text == "" {
		text := func(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
		at := func(t time.Time) db.Time { return db.Time{Time: t, Valid: !t.IsZero()} }
		rows, err = l.q.AuditEvents(ctx, db.AuditEventsParams{Before: sql.NullInt64{Int64: f.Before, Valid: f.Before > 0},
			Action: text(f.Action), Principal: text(f.Principal), Target: text(f.Target), Outcome: text(f.Outcome),
			Correlation: text(f.Correlation), Since: at(f.Since), Until: at(f.Until), Lim: int32(limit)})
	} else if s, e := l.search(ctx, f.Text, f.Names); e != nil {
		err = e
	} else {
		err = l.each(ctx, f, s, func(r db.AuditEvent) bool {
			if what, who, how := f.takes(r); what && who && how {
				rows = append(rows, r)
			}
			return len(rows) < limit
		})
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	out := make([]Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, Event{ID: r.ID, At: r.At.Time.UTC(), Action: r.Action, Principal: r.Principal, Target: r.Target,
			Outcome: r.Outcome, Correlation: r.Correlation, OwnerID: r.OwnerID.Int64, LudusRangeID: r.LudusRangeID, Reason: r.Reason, Times: r.Times, Last: r.LastAt.Time.UTC()})
	}
	oldest, err := l.q.OldestAuditEvent(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return out, time.Time{}, nil
	}
	return out, oldest.Time.UTC(), err
}
