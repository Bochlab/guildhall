package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// CourseReport is the evidence behind version id's standing, for staff, read from Guildhall's records only.
func (c *Catalog) CourseReport(ctx context.Context, id int64, today string) (api.CourseReport, error) {
	q := db.Or(ctx, c.pool)
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return api.CourseReport{}, db.NoRow(err, ErrNoCourse)
	}
	p, err := project(ctx, q, 0, today)
	if err != nil {
		return api.CourseReport{}, err
	}
	face, ok := p.face[co.Slug]
	out := api.CourseReport{Version: co.Version, Current: !ok || face.ID == co.ID, Classes: []api.ClassReport{}, Scores: []api.UnitScore{}}
	people, err := q.ListPeople(ctx)
	if err != nil {
		return out, err
	}
	class, err := classNames(ctx, q)
	if err != nil {
		return out, err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return out, err
	}
	out.Units = len(p.units(co))
	byClass := map[string]*api.ClassReport{}
	workedOn := map[int64]bool{} // who has work on this version, in any sitting
	for k := range p.activity {
		if k[1] == co.ID {
			workedOn[k[0]] = true
		}
	}
	for _, x := range people {
		k := taker{x.ID, co.Slug}
		// Measured on this version exactly: those on it now, and those who worked on it, a sitting on it too.
		m := p.on(x.ID, co)
		worked := workedOn[x.ID] || m.sitting != 0 && p.sits[[2]int64{m.sitting, x.ID}].CourseID == co.ID
		on, _ := p.release(k)
		if x.Deleting || !worked && !(p.taking(k) && on.ID == co.ID) {
			continue
		}
		count := func(people, started, satisfied *int) {
			*people++
			if m.Status != "not_started" {
				*started++
			}
			if m.Status == "passed" {
				*satisfied++
			}
		}
		count(&out.People, &out.Started, &out.Satisfied)
		names := in.names(x.ID, class)
		if len(names) == 0 {
			names = []string{""}
		}
		for _, name := range names { // in each of their Classes
			r := byClass[name]
			if r == nil {
				r = &api.ClassReport{Class: name}
				byClass[name] = r
			}
			count(&r.People, &r.Started, &r.Satisfied)
		}
	}
	for _, r := range byClass {
		out.Classes = append(out.Classes, *r)
	}
	slices.SortFunc(out.Classes, func(a, b api.ClassReport) int { return cmp.Compare(a.Class, b.Class) })
	sessions, err := q.VersionSessions(ctx, id)
	if err != nil {
		return out, err
	}
	var lasted time.Duration // summed, then shown in minutes
	for _, s := range sessions {
		if s.State == "ended" {
			lasted += s.SettledAt.Time.Sub(s.CreatedAt.Time)
		}
	}
	out.Sessions, out.Minutes = len(sessions), int(lasted.Minutes())
	for k, a := range p.activity { // the version's last work of any kind
		if t := a.LastAt.Time; k[1] == id && a.LastAt.Valid && (out.LastActivity == nil || t.After(*out.LastActivity)) {
			out.LastActivity = &t
		}
	}
	scores, err := q.VersionScores(ctx, id)
	if err != nil {
		return out, err
	}
	for _, s := range scores {
		out.Scores = append(out.Scores, api.UnitScore{Key: s.Unit, Attempts: int(s.Attempts), Best: int(s.Best), Total: int(s.Total)})
	}
	quizzes, err := q.VersionQuizScores(ctx, id)
	if err != nil {
		return out, err
	}
	out.Quizzes = []api.QuizScore{}
	if len(quizzes) > 0 {
		labels := c.auLabels(ctx, q, id)
		for _, s := range quizzes { // a quiz's best scaled score, as a percentage
			out.Quizzes = append(out.Quizzes, api.QuizScore{Key: labels[int(s.AuIndex)], Submissions: int(s.Submissions), Best: int(math.Round(s.Best * 100))})
		}
	}
	return out, nil
}

// MaxTimeline bounds one page of a Timeline.
const MaxTimeline = 200

// Timeline is person's events in version id, newest first: limit of them (50 by default) from before, a cursor the
// last page gave. Every statement of the person's registrations is one.
func (c *Catalog) Timeline(ctx context.Context, id, person int64, today string, limit int, before string) (api.Timeline, error) {
	q := db.Or(ctx, c.pool)
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return api.Timeline{}, db.NoRow(err, ErrNoCourse)
	}
	if _, err := q.GetPerson(ctx, person); err != nil {
		return api.Timeline{}, db.NoRow(err, ErrNoMember)
	}
	var cur struct {
		at  time.Time
		key string
	}
	if before != "" {
		at, key, _ := strings.Cut(before, "|")
		n, err := strconv.ParseInt(at, 10, 64)
		if err != nil || key == "" {
			return api.Timeline{}, ErrBadCursor
		}
		cur.at, cur.key = time.Unix(0, n), key
	}
	p, err := project(ctx, q, person, today)
	if err != nil {
		return api.Timeline{}, err
	}
	out := api.Timeline{Standing: p.on(person, co).CourseStanding, Events: []api.TimelineEvent{},
		Version: co.Version, Titles: c.unitTitles(ctx, q, co.ID)}
	if out.Events, err = c.events(ctx, q, id, person, p); err != nil {
		return out, err
	}
	slices.SortFunc(out.Events, func(a, b api.TimelineEvent) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Key, b.Key))
	})
	if before != "" {
		out.Events = slices.DeleteFunc(out.Events, func(e api.TimelineEvent) bool {
			c := cur.at.Compare(e.At)
			return c < 0 || (c == 0 && e.Key <= cur.key)
		})
	}
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, MaxTimeline)
	if len(out.Events) > limit {
		out.Events = out.Events[:limit]
		last := out.Events[limit-1]
		out.Next = fmt.Sprintf("%d|%s", last.At.UnixNano(), last.Key)
	}
	return out, nil
}

// events is person's work in version id: their launches, Attempts, signed Exam results and statements.
func (c *Catalog) events(ctx context.Context, q *db.Queries, id, person int64, p *projection) ([]api.TimelineEvent, error) {
	out := []api.TimelineEvent{}
	labels := c.auLabels(ctx, q, id)
	launches, err := q.PersonVersionLaunches(ctx, db.PersonVersionLaunchesParams{PersonID: person, CourseID: id})
	if err != nil {
		return nil, err
	}
	for _, l := range launches {
		var s struct{ ID string }
		if err := json.Unmarshal(l.Session, &s); err != nil {
			return nil, err
		}
		e := api.TimelineEvent{Key: fmt.Sprintf("launch/%d", l.ID), At: l.CreatedAt.Time, Kind: "launch", Unit: labels[int(l.AuIndex)], Sitting: l.Sitting,
			LaunchID: l.ID, AttemptID: l.AttemptID, State: l.State, Session: s.ID}
		if l.SettledAt.Valid && l.State == "ended" {
			s := int(l.SettledAt.Time.Sub(l.CreatedAt.Time).Seconds())
			e.Seconds = &s
		}
		out = append(out, e)
	}
	attempts, err := q.PersonVersionAttempts(ctx, db.PersonVersionAttemptsParams{PersonID: person, CourseID: id})
	if err != nil {
		return nil, err
	}
	for _, a := range attempts {
		e := api.TimelineEvent{Key: fmt.Sprintf("attempt/%d", a.ID), At: a.CreatedAt.Time, Kind: "attempt", Unit: a.Unit, AttemptID: a.ID, LaunchID: a.LaunchID,
			Sitting: a.AssignmentID, State: "grading"}
		if a.GradedAt.Valid {
			pts, passed := int(a.Points), a.Passed
			e.State, e.Points, e.Total, e.Passed = "graded", &pts, int(a.Total), &passed
		}
		if a.GivenBack {
			e.State, e.Points, e.Total, e.Passed = "not counted", nil, 0, nil
		}
		out = append(out, e)
	}
	for k, s := range p.sits {
		if k[1] == person && s.CourseID == id && s.Result != "" {
			out = append(out, api.TimelineEvent{Key: fmt.Sprintf("review/%d", k[0]), At: s.SignedAt, Kind: "review", Sitting: k[0], State: s.Result})
		}
	}
	play, err := c.playable(ctx, q, id)
	if err != nil {
		return nil, err
	}
	rows, err := q.PersonStatements(ctx, db.PersonStatementsParams{PersonID: person, CourseID: id})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, play.event(r, labels))
	}
	return out, nil
}

// event is a stored statement as staff read it. Class says what it is: au, block or course (a cmi5 defined statement on
// one), fact (Guildhall's own scored result of a Range Unit, or an Exam's sign-off) or interaction (an AU's own activity). The
// engine took nothing that does not bind to its registration, session and AU.
func (p *playable) event(r db.PersonStatementsRow, labels map[int]string) api.TimelineEvent {
	var st struct {
		Timestamp time.Time
		Object    struct{ ID string }
		Result    struct {
			Success, Completion *bool
			Duration            string
			Score               struct{ Scaled *float64 }
		}
		Context struct {
			ContextActivities struct{ Category []struct{ ID string } }
		}
	}
	_ = json.Unmarshal([]byte(r.Body), &st) // the engine wrote it
	e := api.TimelineEvent{Key: "statement/" + r.ID, At: cmp.Or(st.Timestamp, r.StoredAt.Time), Kind: "statement", Unit: labels[int(r.AuIndex)], Sitting: r.Sitting,
		Verb: r.Verb, Session: r.Session, Passed: st.Result.Success, Completion: st.Result.Completion, Duration: st.Result.Duration,
		Score: st.Result.Score.Scaled, Class: "interaction"}
	defined := slices.ContainsFunc(st.Context.ContextActivities.Category, func(c struct{ ID string }) bool { return c.ID == cmi5.Category })
	switch kind, _ := p.course.Unit(st.Object.ID); {
	case r.Lms && r.Verb == cmi5.VerbScored:
		e.Class = "fact"
	case defined && kind != "":
		e.Class = kind
		if kind != "au" {
			e.Unit = ""
		}
	}
	return e
}

// ErrBadCursor refuses a Timeline page asked from a cursor no page gave.
var ErrBadCursor = errors.New("that is not a page of the timeline")

// auLabels names each AU of version id for staff: its unit's key, else the title the package gives it, else its
// place. Never anything a learner wrote.
func (c *Catalog) auLabels(ctx context.Context, q *db.Queries, id int64) map[int]string {
	out, _ := c.auNames(ctx, q, id)
	return out
}

// unitTitles maps each AU's label in version id (as auLabels gives it, the key a Timeline and an activity carry) to its
// title in that version, so staff read the titles of the version the evidence is of, never another's.
func (c *Catalog) unitTitles(ctx context.Context, q *db.Queries, id int64) map[string]string {
	labels, titles := c.auNames(ctx, q, id)
	out := map[string]string{}
	for i, l := range labels {
		out[l] = cmp.Or(titles[i], l)
	}
	return out
}

// auNames is each AU's label and its composed outline's title in version id, by index.
func (c *Catalog) auNames(ctx context.Context, q *db.Queries, id int64) (map[int]string, map[int]string) {
	if v, ok := c.names.Load(id); ok { // a version's package never changes, and is up to 64 MB to read
		n := v.([2]map[int]string)
		return n[0], n[1]
	}
	out, titles := map[int]string{}, map[int]string{}
	pk, err := q.GetCoursePackage(ctx, id)
	if err != nil {
		return out, titles
	}
	var man Manifest
	if json.Unmarshal(pk.Manifest, &man) != nil {
		return out, titles
	}
	z, err := q.GetCoursePackageZip(ctx, id)
	if err == nil {
		if items, err := composedOutline(z, man); err == nil {
			for _, it := range items {
				if it.AU != nil {
					titles[*it.AU] = it.Title
				}
			}
		}
	}
	// Two AUs of one title read apart wherever staff see their titles too, by their place.
	sameTitle := map[string]int{}
	for _, t := range titles {
		sameTitle[t]++
	}
	for i, t := range titles {
		if sameTitle[t] > 1 {
			titles[i] = fmt.Sprintf("%s (AU %d)", t, i+1)
		}
	}
	seen := map[string]int{}
	for _, au := range man.AUs {
		out[au.Index] = cmp.Or(au.Key, titles[au.Index], fmt.Sprintf("AU %d", au.Index+1))
		seen[out[au.Index]]++
	}
	// Two AUs of one title and no key read apart by their place.
	for i, l := range out {
		if seen[l] > 1 {
			out[i] = fmt.Sprintf("%s (AU %d)", l, i+1)
		}
	}
	if err == nil {
		c.names.Store(id, [2]map[int]string{out, titles})
	}
	return out, titles
}
