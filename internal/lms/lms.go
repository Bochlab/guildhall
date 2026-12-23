// Package lms lets another cmi5 LMS launch a Range Unit here, where Guildhall is the AU and not the LMS. A launch is a URL
// that anyone can write, so nothing in it is used before an Admin's entry for that LMS allows its addresses.
package lms

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/source"
)

// A launch with no request of its person's ends after idle, and one with a Range, which people work in outside the
// browser, after as long as their login lasts: then nobody can still be at work in it. An open page makes requests.
const (
	idle      = 2 * time.Hour
	idleRange = identity.SessionTTL
)

const jobReport = "lms_report" // sends what is unsent of one launch

type Config struct {
	Secret []byte // seals tokens
	// Dial connects to an LMS; private is whether it may be on a private network. Nil is source.Dialer's.
	Dial   func(private bool) func(ctx context.Context, network, address string) (net.Conn, error)
	Now    func() time.Time
	Sweep  time.Duration
	Fenced bool // a clone calls nobody
}

type LMS struct {
	pool *db.DB
	cat  *catalog.Catalog
	cfg  Config
	log  *slog.Logger
	jobs *jobs.Runner
	// used are the fetch URLs asked since the start, by hash, and when; the database keeps those of launches that opened.
	used  once
	slots chan struct{} // launches that talk to an LMS at once
	lines sync.Map      // a *line for each LMS by its ID, so that one that hangs leaves room
}

// line is the launches that talk to one LMS, and those that wait to.
type line struct {
	turns   chan struct{}
	waiting atomic.Int64
}

// once knows what was used for an hour at least and two at most, by dropping the older half each hour.
type once struct {
	mu       sync.Mutex
	now, old map[[32]byte]bool
	since    time.Time
}

// first reports whether key was not used before, and notes that it is now.
func (o *once) first(key [32]byte, at time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if at.Sub(o.since) > time.Hour {
		o.old, o.now, o.since = o.now, map[[32]byte]bool{}, at
	}
	if o.now[key] || o.old[key] {
		return false
	}
	o.now[key] = true
	return true
}

// The launches that talk to an LMS at once, in all and to one, and how many of one wait for a turn, and how long.
const (
	atOnce, atOnceEach = 20, 4
	mayWait            = 100
	turnWait           = 10 * time.Second
)

func New(pool *db.DB, cat *catalog.Catalog, cfg Config, log *slog.Logger) *LMS {
	if cfg.Dial == nil {
		cfg.Dial = func(private bool) func(context.Context, string, string) (net.Conn, error) {
			return source.Dialer(private).DialContext
		}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Sweep == 0 {
		cfg.Sweep = time.Minute
	}
	l := &LMS{pool: pool, cat: cat, cfg: cfg, log: log, slots: make(chan struct{}, atOnce)}
	l.jobs = jobs.New(pool, log, cfg.Sweep, []jobs.Kind{{Name: jobReport, Limit: 5, Timeout: 2 * time.Minute, Run: l.report}},
		jobs.Sweep{Name: "the launches of other LMSs", Every: cfg.Sweep, Run: l.endIdle})
	return l
}

func (l *LMS) Start(ctx context.Context)      { l.jobs.Start(ctx) }
func (l *LMS) Stop(ctx context.Context) error { return l.jobs.Stop(ctx) }

func (l *LMS) now() db.Time { return db.At(l.cfg.Now()) }

var (
	ErrNoLMS  = errors.New("no such LMS")
	ErrInUse  = errors.New("this LMS has accounts here, whose records are kept: turn it off instead")
	ErrNoSend = errors.New("there is nothing to send again for this launch")
)

// BadLMS refuses an Admin's entry, saying why.
type BadLMS string

func (e BadLMS) Error() string { return string(e) }

// List is every LMS that may launch here.
func (l *LMS) List(ctx context.Context) ([]api.LMS, error) {
	q := db.New(l.pool)
	rows, err := q.ListLMS(ctx)
	if err != nil {
		return nil, err
	}
	refused, err := q.LMSRefusals(ctx) // the last first
	out := make([]api.LMS, len(rows))
	for i, r := range rows {
		out[i] = api.LMS{ID: r.ID, Name: r.Name, FetchURL: r.FetchUrl, Endpoint: r.Endpoint, Private: r.Private, Enabled: r.Enabled,
			MaxPeople: int(r.MaxPeople), MaxRanges: int(r.MaxRanges), People: int(r.People), Ranges: int(r.Ranges)}
		for _, no := range refused {
			if no.Target == fmt.Sprint("lms:", r.ID) && len(out[i].Refusals) < 3 {
				out[i].Refusals = append(out[i].Refusals, api.LMSRefusal{At: no.At.Time, Reason: no.Reason})
			}
		}
	}
	return out, err
}

// Save adds an LMS, or with an ID changes one. One turned off ends the logins it opened, and what it is to be told waits.
func (l *LMS) Save(ctx context.Context, x api.LMS) (int64, error) {
	x.Name = strings.TrimSpace(x.Name)
	if x.Endpoint == "" {
		x.Endpoint = x.FetchURL
	}
	if x.Name == "" || len(x.Name) > 100 {
		return 0, BadLMS("give the LMS a name of at most 100 characters")
	}
	if x.MaxPeople < 1 || x.MaxPeople > 100_000 || x.MaxRanges < 1 || x.MaxRanges > 1000 {
		return 0, BadLMS("allow 1 to 100,000 accounts and 1 to 1,000 Ranges at once")
	}
	for _, a := range []*string{&x.FetchURL, &x.Endpoint} {
		u, err := address(strings.TrimSpace(*a))
		switch {
		case err != nil || u.RawQuery != "" || u.ForceQuery:
			return 0, BadLMS(errAddress.Error())
		case u.Scheme == "http" && !x.Private:
			return 0, BadLMS("http is only for an LMS on a private network: tokens cross it unprotected")
		}
		*a = u.String()
	}
	id := x.ID
	err := l.pool.Write(ctx, func(q *db.Queries) error {
		all, err := q.ListLMS(ctx)
		if err != nil {
			return err
		}
		for _, o := range all {
			if o.ID != x.ID && strings.EqualFold(o.Name, x.Name) {
				return BadLMS("another LMS has this name")
			}
			// One launch belongs to one LMS, so that its actors are that one's.
			if o.ID != x.ID && (under(o.FetchUrl, x.FetchURL) || under(x.FetchURL, o.FetchUrl)) {
				return BadLMS("its fetch address overlaps that of " + o.Name)
			}
		}
		if id == 0 {
			id, err = q.AddLMS(ctx, db.AddLMSParams{Name: x.Name, FetchUrl: x.FetchURL, Endpoint: x.Endpoint, Private: x.Private, Enabled: x.Enabled,
				MaxPeople: int32(x.MaxPeople), MaxRanges: int32(x.MaxRanges)})
			return err
		}
		n, err := q.SetLMS(ctx, db.SetLMSParams{ID: id, Name: x.Name, FetchUrl: x.FetchURL, Endpoint: x.Endpoint, Private: x.Private, Enabled: x.Enabled,
			MaxPeople: int32(x.MaxPeople), MaxRanges: int32(x.MaxRanges)})
		if err != nil {
			return err
		} else if n == 0 {
			return ErrNoLMS
		}
		if !x.Enabled {
			return nil
		}
		waiting, err := q.UnsentLMSSessions(ctx, id)
		if err != nil {
			return err
		}
		return l.jobs.Add(ctx, q, jobReport, waiting...)
	})
	return id, err
}

// Delete removes an LMS nobody ever came from.
func (l *LMS) Delete(ctx context.Context, id int64) error {
	n, err := db.New(l.pool).DeleteLMS(ctx, id)
	if err == nil && n == 0 {
		if _, err = db.New(l.pool).GetLMS(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return ErrNoLMS
		} else if err == nil {
			err = ErrInUse
		}
	}
	return err
}

// Launches are an LMS's launches before launch before (0 is the last ones), and what became of their results.
func (l *LMS) Launches(ctx context.Context, id, before int64) ([]api.LMSLaunch, error) {
	if before == 0 {
		before = 1 << 62
	}
	rows, err := db.New(l.pool).ListLMSSessions(ctx, db.ListLMSSessionsParams{LmsID: id, Before: before})
	out := make([]api.LMSLaunch, len(rows))
	for i, r := range rows {
		x := api.LMSLaunch{ID: r.ID, Actor: r.LmsName.String, Course: r.Title, Version: int(r.Version), Unit: r.Unit, Mode: r.Mode,
			StartedAt: r.StartedAt.Time, Problem: r.Problem, Points: int(r.Points), Total: int(r.Total), Passed: r.Passed, Graded: r.Graded}
		switch {
		case r.Stopped:
			x.State = "stopped"
		case r.Unsent > 0 && !r.Enabled:
			x.State = "held"
		case r.Unsent > 0:
			x.State = "waiting"
		case r.EndedAt.Valid:
			x.State = "sent"
		default:
			x.State = "open"
		}
		out[i] = x
	}
	return out, err
}

// SendAgain takes up the reports of a launch that were given up or refused.
func (l *LMS) SendAgain(ctx context.Context, id int64) error {
	return l.pool.Write(ctx, func(q *db.Queries) error {
		s, err := q.GetLMSSession(ctx, id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !s.Stopped {
			return ErrNoSend
		} else if err != nil {
			return err
		}
		later, err := q.PersonLMSSessions(ctx, db.PersonLMSSessionsParams{PersonID: s.PersonID, Slug: s.Slug, Unit: s.Unit})
		if err != nil {
			return err
		}
		for _, o := range later {
			if o.ID > s.ID && o.LmsID == s.LmsID && o.Registration == s.Registration {
				return ErrNoSend // that launch took its result over, and the LMS closed this one
			}
		}
		if err := q.ResumeLMSSession(ctx, id); err != nil {
			return err
		}
		return l.jobs.Add(ctx, q, jobReport, id)
	})
}

// Room refuses a Range for a person of an LMS whose people hold as many as it may; ctx carries the launch's transaction.
func (l *LMS) Room(ctx context.Context, person db.Person) error {
	q := db.Or(ctx, l.pool)
	x, err := q.GetLMS(ctx, person.LmsID.Int64)
	if err != nil {
		return err
	}
	use, err := q.LMSUse(ctx, person.LmsID)
	if err == nil && use.Ranges >= int64(x.MaxRanges) {
		return Refused(fmt.Sprintf("People from %s hold %d Ranges now, as many as they may at once. Try again later.", x.Name, use.Ranges))
	}
	return err
}

// Session is the launch the login key (identity.LoginKey) came from.
func (l *LMS) Session(ctx context.Context, login []byte) (db.LmsSession, bool, error) {
	s, err := db.Or(ctx, l.pool).LMSSessionOf(ctx, login)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	return s, err == nil, err
}

// Seen notes that the person is still there, at most once a minute.
func (l *LMS) Seen(ctx context.Context, s *db.LmsSession) error {
	if now := l.now(); now.Time.Sub(s.SeenAt.Time) > time.Minute {
		s.SeenAt = now
		return db.New(l.pool).SeenLMSSession(ctx, db.SeenLMSSessionParams{ID: s.ID, SeenAt: now})
	}
	return nil
}

// View is launch s as its own page shows it.
func (l *LMS) View(ctx context.Context, s db.LmsSession) (api.LMSSession, error) {
	q := db.New(l.pool)
	x, err := q.GetLMS(ctx, s.LmsID)
	if err != nil {
		return api.LMSSession{}, err
	}
	sts, err := q.LMSStatements(ctx, s.ID)
	if err != nil {
		return api.LMSSession{}, err
	}
	out := api.LMSSession{LMS: x.Name, Slug: s.Slug, Unit: s.Unit, CourseID: s.CourseID, Mode: s.Mode, State: "open", ReturnURL: s.ReturnUrl}
	switch {
	case s.EndedAt.Valid:
		out.State = "ended"
	case s.Ending:
		out.State = "ending"
	}
	for _, st := range sts {
		if !st.SentAt.Valid {
			out.Waiting++
		}
	}
	out.Stopped = s.Stopped
	if u, err := url.Parse(s.ReturnUrl); err == nil && u.Host != "" {
		out.ReturnHost = u.Host
		for _, a := range []string{x.FetchUrl, x.Endpoint} {
			if o, err := url.Parse(a); err == nil && under(o.Scheme+"://"+o.Host, u.Scheme+"://"+u.Host) {
				out.ReturnKnown = true
			}
		}
	}
	return out, nil
}
