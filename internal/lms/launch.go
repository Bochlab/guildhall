package lms

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/lrs"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// Refused is a launch, or an action in one, that is not taken, in words for the person.
type Refused string

func (e Refused) Error() string { return string(e) }

// SignedIn asks before a launch replaces the login of someone else in this browser.
type SignedIn struct{}

func (SignedIn) Error() string { return "someone else is signed in to Guildhall in this browser" }

const again = " Open it again from your LMS."

const errBusy = Refused("Many launches are being opened right now. Try again in a minute.")

// asked is a launch URL that was read, and that an Admin's entry allows.
type asked struct {
	api.LMSLaunchRequest
	lms        db.Lm
	at         catalog.LaunchedUnit
	actor      string // written again from what was read of it
	home, name string
}

// read checks a launch without calling anyone.
func (l *LMS) read(ctx context.Context, r api.LMSLaunchRequest) (asked, error) {
	a := asked{LMSLaunchRequest: r}
	if r.Endpoint == "" || r.Fetch == "" || r.Actor == "" || !cmi5.IsUUID(r.Registration) || r.ActivityID == "" ||
		len(r.Actor) > 4096 || len(r.ActivityID) > 2048 {
		return a, Refused("This is not a whole cmi5 launch." + again)
	}
	all, err := db.New(l.pool).ListLMS(ctx)
	if err != nil {
		return a, err
	}
	for _, x := range all {
		if e, err := url.Parse(r.Endpoint); x.Enabled && under(x.FetchUrl, r.Fetch) && under(x.Endpoint, r.Endpoint) && err == nil && e.RawQuery == "" && !e.ForceQuery {
			a.lms = db.Lm{ID: x.ID, Name: x.Name, Private: x.Private, MaxPeople: x.MaxPeople}
		}
	}
	if a.lms.ID == 0 {
		return a, Refused("This launch comes from an LMS that may not launch here. An Admin of Guildhall has to add its address first.")
	}
	if a.actor, a.home, a.name = actor(r.Actor); a.actor == "" {
		return a, Refused("Your LMS did not say who you are the way cmi5 asks (an actor with an account).")
	}
	if a.at, err = l.cat.LaunchedUnit(ctx, r.Release, r.Unit); errors.Is(err, catalog.ErrNoCourse) {
		return a, Refused("Guildhall has no such Range Unit to launch. The package in your LMS may be from another Guildhall.")
	} else if err != nil {
		return a, err
	}
	if a.at.Exam {
		return a, Refused("An Exam cannot be launched from another LMS.")
	}
	return a, nil
}

// actor reads the actor of a launch, all "" when it is not one agent with an account and nothing else (8.1.3). The LMS is
// asked about what was read, written again: a key spelled otherwise, or there twice, could name someone else to it.
func actor(raw string) (again, home, name string) {
	var m map[string]any
	if cmi5.StrictJSON([]byte(raw), &m) != nil {
		return "", "", ""
	}
	for k, v := range m {
		s, text := v.(string)
		if k != "account" && !(k == "name" && text) && !(k == "objectType" && s == "Agent") {
			return "", "", ""
		}
	}
	account, _ := m["account"].(map[string]any)
	home, _ = account["homePage"].(string)
	name, _ = account["name"].(string)
	b, err := json.Marshal(m)
	if err != nil || len(account) != 2 || home == "" || name == "" || strings.Contains(home+name, "\x00") {
		return "", "", ""
	}
	return string(b), home, name
}

// Look says what a launch would open, and of which LMS it is when one is known, and calls nobody.
func (l *LMS) Look(ctx context.Context, r api.LMSLaunchRequest) (api.LMSLaunchLook, int64, error) {
	a, err := l.read(ctx, r)
	if err != nil {
		return api.LMSLaunchLook{}, a.lms.ID, err
	}
	return api.LMSLaunchLook{LMS: a.lms.Name, Course: a.at.Course.Title, Unit: a.at.Unit.Title}, a.lms.ID, nil
}

// Launch takes a launch: it gets the token, reads what the LMS says of it, and opens a login of its person, stored under
// login until expires. now is who the browser is signed in as (zero is nobody), through the login was, which it replaces.
func (l *LMS) Launch(ctx context.Context, r api.LMSLaunchRequest, now db.Person, was, login []byte, expires time.Time) (s db.LmsSession, err error) {
	a, err := l.read(ctx, r)
	defer func() {
		if err != nil {
			s = db.LmsSession{LmsID: a.lms.ID} // whose launch it was, for the audit
		}
	}()
	if err != nil {
		return s, err
	}
	if l.cfg.Fenced {
		return s, Refused("This Guildhall is a copy that calls no other server, so nothing can be launched here.")
	}
	mine := now.LmsID.Int64 == a.lms.ID && now.LmsHome.String == a.home && now.LmsName.String == a.name
	if now.ID != 0 && !mine && !r.Replace {
		return s, SignedIn{}
	}
	hash := sha256.Sum256([]byte(r.Fetch))
	if s, err = db.New(l.pool).LMSSessionByFetch(ctx, hash[:]); err == nil {
		if mine && bytes.Equal(s.Login, was) && !s.EndedAt.Valid {
			return s, nil // the page was loaded again
		}
		return s, Refused("This launch was opened already." + again)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	err = nil
	x, _ := l.lines.LoadOrStore(a.lms.ID, &line{turns: make(chan struct{}, atOnceEach)})
	queue := x.(*line)
	if queue.waiting.Add(1) > mayWait {
		queue.waiting.Add(-1)
		return s, errBusy
	}
	late := time.After(turnWait)
	for _, turn := range []chan struct{}{queue.turns, l.slots} { // who waits on a channel gets it in the order they came
		select {
		case turn <- struct{}{}:
			defer func() { <-turn }()
		case <-late:
			err = errBusy
		case <-ctx.Done():
			err = ctx.Err()
		}
		if err != nil {
			break
		}
	}
	queue.waiting.Add(-1)
	if err != nil {
		return s, err
	}
	if !l.used.first(hash, time.Now()) {
		return s, Refused("This launch was opened already." + again)
	}
	c := l.client(a.lms.Private)
	token, err := c.token(ctx, r.Fetch)
	if err != nil {
		return s, Refused(err.Error())
	}
	c.endpoint, c.auth = strings.TrimSuffix(r.Endpoint, "/"), token
	d, err := c.launchData(ctx, a)
	if err != nil {
		return s, Refused(err.Error())
	}
	if d.MasteryScore != nil && math.Abs(*d.MasteryScore-a.at.Unit.PassMark) > 1e-9 {
		return s, Refused(fmt.Sprintf("Your LMS asks for a pass mark of %.4g for %q, and here it is %.4g. Guildhall grades by its own only: whoever runs your LMS has to set it back.",
			*d.MasteryScore, a.at.Unit.Title, a.at.Unit.PassMark))
	}
	sealed, err := ludus.Seal(l.cfg.Secret, token, c.endpoint)
	if err != nil {
		return s, err
	}
	p := db.AddLMSSessionParams{LmsID: a.lms.ID, CourseID: a.at.Course.ID, Slug: a.at.Course.Slug, Unit: r.Unit, Au: int32(a.at.AU), Login: login, FetchHash: hash[:],
		Endpoint: c.endpoint, Token: sealed, Actor: a.actor, Registration: r.Registration, Activity: r.ActivityID, Template: d.ContextTemplate, Mode: d.LaunchMode,
		ReturnUrl: d.ReturnURL, Now: l.now()}
	if d.MasteryScore != nil {
		p.Mastery = sql.NullFloat64{Float64: *d.MasteryScore, Valid: true}
	}
	// A statement on its way for an earlier launch arrives first, so that what it says is not said again.
	claim, err := l.pool.Claim(ctx, telling(p.Registration))
	if err != nil {
		return s, err
	}
	defer claim.Release()
	err = l.pool.Write(ctx, func(q *db.Queries) error { s, err = l.open(ctx, q, a, p, was, expires); return err })
	return s, err
}

// open makes what an accepted launch needs, in q's transaction: the account, its Course, the session and the login.
func (l *LMS) open(ctx context.Context, q *db.Queries, a asked, p db.AddLMSSessionParams, was []byte, expires time.Time) (db.LmsSession, error) {
	var s db.LmsSession
	of := sql.NullInt64{Int64: a.lms.ID, Valid: true}
	home, name := sql.NullString{String: a.home, Valid: true}, sql.NullString{String: a.name, Valid: true}
	if x, err := q.GetLMS(ctx, a.lms.ID); err != nil {
		return s, err
	} else if !x.Enabled {
		return s, Refused("This LMS may no longer launch here.")
	}
	person, err := q.LMSPerson(ctx, db.LMSPersonParams{LmsID: of, Home: home, Name: name})
	if errors.Is(err, sql.ErrNoRows) {
		use, err := q.LMSUse(ctx, of)
		if err != nil {
			return s, err
		} else if use.People >= int64(a.lms.MaxPeople) {
			return s, Refused(fmt.Sprintf("%s has as many accounts here as it may (%d). An Admin of Guildhall can allow more.", a.lms.Name, a.lms.MaxPeople))
		}
		email := "learner-" + strings.ToLower(rand.Text()) + "@lms.invalid"
		if person, err = q.AddLMSPerson(ctx, db.AddLMSPersonParams{Email: email, LmsID: of, Home: home, Name: name}); err != nil {
			return s, err
		}
	} else if err != nil {
		return s, err
	}
	if person.Disabled || person.Deleting {
		return s, Refused("Your account here is disabled. Ask an Admin of Guildhall.")
	}
	p.PersonID = person.ID
	if _, err := q.StartedOn(ctx, db.StartedOnParams{PersonID: person.ID, Slug: p.Slug}); errors.Is(err, sql.ErrNoRows) && a.at.Retired {
		if a.at.Newer {
			return s, Refused("This release of the Course is retired, so nobody can start it any more. There is a newer release: whoever runs your LMS has to import its package.")
		}
		return s, Refused("This Course is retired, so nobody can start it any more.")
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return s, err
	}
	if err := q.SetStarted(ctx, db.SetStartedParams{PersonID: person.ID, Slug: p.Slug, CourseID: p.CourseID}); err != nil {
		return s, err
	}
	unsure, err := l.takeOver(ctx, q, p)
	if err != nil {
		return s, err
	}
	if len(was) > 0 {
		if _, err := q.EndSession(ctx, was); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return s, err
		}
	}
	if err := q.AddLogin(ctx, db.AddLoginParams{TokenHash: p.Login, PersonID: person.ID, ExpiresAt: db.At(expires)}); err != nil {
		return s, err
	}
	if s, err = q.AddLMSSession(ctx, p); err != nil {
		return s, err
	}
	if unsure != nil {
		if err := errors.Join(q.CarryLMSStatement(ctx, db.CarryLMSStatementParams{ID: unsure.ID, SessionID: s.ID}),
			q.TellLMSSession(ctx, db.TellLMSSessionParams{ID: s.ID, Passed: unsure.result.passed, Points: unsure.result.points, Total: unsure.result.total}),
			q.ClearLMSToken(ctx, db.ClearLMSTokenParams{ID: unsure.SessionID, Empty: []byte{}})); err != nil {
			return s, err
		}
	}
	return s, l.begin(ctx, q, s)
}

// begin says what session s has to from its start: initialized, a pass kept from an earlier launch, and when it is over
// already its result and terminated.
func (l *LMS) begin(ctx context.Context, q *db.Queries, s db.LmsSession) error {
	var sts []said
	at := l.cfg.Now()
	if s.Mode == cmi5.Normal {
		var err error
		if sts, err = l.hand(ctx, q, s, s.EndedAt.Valid); err != nil {
			return err
		}
	}
	if s.EndedAt.Valid {
		at, sts = s.EndedAt.Time, append(sts, said{cmi5.VerbTerminated, nil})
	}
	if err := l.say(ctx, q, s, s.StartedAt.Time, said{cmi5.VerbInitialized, nil}); err != nil {
		return err
	}
	return l.say(ctx, q, s, at, sts...)
}

// carried is a statement of an earlier launch that may be in the LMS, and the result of that launch.
type carried struct {
	db.LmsStatement
	result result
}

// takeOver ends the person's earlier launches of the unit. The LMS closes those of the same registration once it launches
// again (9.3.6), so a result that was not sent goes back to be told by a later one. One whose answer was lost may have
// been told: it is returned, for the new launch to settle first.
func (l *LMS) takeOver(ctx context.Context, q *db.Queries, p db.AddLMSSessionParams) (*carried, error) {
	was, err := q.PersonLMSSessions(ctx, db.PersonLMSSessionsParams{PersonID: p.PersonID, Slug: p.Slug, Unit: p.Unit})
	if err != nil {
		return nil, err
	}
	var unsure *carried
	for _, s := range was {
		if s.Registration != p.Registration {
			if err := l.end(ctx, q, s); err != nil {
				return nil, err
			}
			continue
		}
		sts, err := q.LMSStatements(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		if !s.EndedAt.Valid {
			if err := q.EndLMSSession(ctx, db.EndLMSSessionParams{ID: s.ID, At: p.Now}); err != nil {
				return nil, err
			}
		}
		sts = slices.DeleteFunc(sts, func(st db.LmsStatement) bool { return st.SentAt.Valid })
		keep := "" // at most one is unsure, as each waits for the one before
		if len(sts) > 0 && sts[0].Unsure && tells(sts[0]) {
			keep, unsure = sts[0].ID, &carried{sts[0], result{s.Passed, s.Points, s.Total}}
		}
		if err := errors.Join(q.DropLMSStatements(ctx, db.DropLMSStatementsParams{SessionID: s.ID, But: keep}), q.ClearLMSToken(ctx, db.ClearLMSTokenParams{ID: s.ID, Empty: []byte{}})); err != nil {
			return nil, err
		}
		if len(sts) == 0 {
			continue
		}
		if err := q.LMSProblem(ctx, db.LMSProblemParams{ID: s.ID, Problem: "it was launched again, and the later launch reports the result", Stopped: true}); err != nil {
			return nil, err
		}
		if slices.ContainsFunc(sts, func(st db.LmsStatement) bool { return st.ID != keep && tells(st) }) {
			if err := l.keep(ctx, q, s, result{s.Passed, s.Points, s.Total}); err != nil {
				return nil, err
			}
		}
	}
	return unsure, nil
}

// tells is whether st says what became of the unit.
func tells(st db.LmsStatement) bool {
	return st.Verb == cmi5.VerbCompleted || st.Verb == cmi5.VerbPassed || st.Verb == cmi5.VerbFailed
}

// client talks to one LMS for one launch.
type client struct {
	http           *http.Client
	endpoint, auth string
}

func (l *LMS) client(private bool) *client {
	// No proxy: it, and not the address check, would decide where a connection goes.
	c, tr := lrs.Guarded(l.cfg.Dial(private))
	tr.DisableKeepAlives = true // it serves one launch
	return &client{http: c}
}

var errSilent = errors.New("Your LMS did not answer Guildhall, or its address is one Guildhall may not connect to." + again)

// do sends one request and reads at most limit bytes of the answer.
func (c *client) do(ctx context.Context, method, address string, body []byte, limit int64) (int, []byte, error) {
	auth := c.auth
	if auth != "" {
		auth = "Basic " + auth
	}
	status, b, err := lrs.Do(ctx, c.http, method, address, auth, "application/json", body, limit)
	if err != nil || int64(len(b)) > limit {
		return 0, nil, errSilent // the error would quote the address
	}
	return status, b, nil
}

// token asks the fetch URL, once (8.2).
func (c *client) token(ctx context.Context, fetch string) (string, error) {
	status, b, err := c.do(ctx, "POST", fetch, nil, 64<<10)
	if err != nil {
		return "", err
	}
	var got map[string]any
	read := cmi5.StrictJSON(b, &got) == nil
	if token, _ := got["auth-token"].(string); read && status == http.StatusOK && token != "" && len(token) <= 4096 &&
		!strings.ContainsFunc(token, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return token, nil
	}
	return "", errors.New("Your LMS gave Guildhall no token for this launch. It may have been used already." + again)
}

type launchData struct {
	ContextTemplate, LaunchMode, ReturnURL string
	MasteryScore                           *float64
}

// launchData reads what the LMS wrote for exactly this actor, activity and registration, which is what proves the launch,
// and the learner preferences, which cmi5 asks every AU to read first (10, 11).
func (c *client) launchData(ctx context.Context, a asked) (launchData, error) {
	var d launchData
	status, b, err := c.do(ctx, "GET", c.endpoint+"/activities/state?"+url.Values{"stateId": {"LMS.LaunchData"}, "activityId": {a.ActivityID},
		"agent": {a.actor}, "registration": {a.Registration}}.Encode(), nil, 256<<10)
	if err != nil {
		return d, err
	}
	var m map[string]any
	read := cmi5.StrictJSON(b, &m) == nil
	template, _ := m["contextTemplate"].(map[string]any)
	extensions, _ := template["extensions"].(map[string]any)
	if v := m["masteryScore"]; v != nil {
		n, _ := v.(json.Number)
		mark, err := n.Float64()
		d.MasteryScore, read = &mark, read && err == nil
	}
	d.LaunchMode, _ = m["launchMode"].(string)
	d.ReturnURL, _ = m["returnURL"].(string)
	if !read || status != http.StatusOK || extensions[cmi5.SessionID] == nil || d.LaunchMode != cmi5.Normal && d.LaunchMode != cmi5.Browse && d.LaunchMode != cmi5.Review {
		return d, errors.New("Your LMS has no record of this launch that Guildhall can use." + again)
	}
	// The address of a launch is the learner's to change: the unit and release are those whose ID the LMS names (9.6.2.3).
	activities, _ := template["contextActivities"].(map[string]any)
	if !slices.ContainsFunc(cmi5.List(activities["grouping"]), func(v any) bool { x, _ := v.(map[string]any); return x["id"] == a.at.ID }) {
		return d, errors.New("Your LMS launched another unit than this address opens." + again)
	}
	if b, err = json.Marshal(template); err != nil {
		return d, err
	}
	d.ContextTemplate = string(b)
	if u, err := url.Parse(d.ReturnURL); err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || len(d.ReturnURL) > 4096 {
		d.ReturnURL = ""
	}
	_, _, err = c.do(ctx, "GET", c.endpoint+"/agents/profile?"+url.Values{"profileId": {"cmi5LearnerPreferences"}, "agent": {a.actor}}.Encode(), nil, 64<<10)
	return d, err
}
