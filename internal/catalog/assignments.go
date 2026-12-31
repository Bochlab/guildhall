package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

var ErrNoAssignment = errors.New("no such Assignment")

// ErrExamStarted refuses to remove an Assignment, or change what it grants, once someone started an Exam through it.
var ErrExamStarted = errors.New("someone has started this Exam through this Assignment, so it stays: removing it or changing its Course would lose what they did and its sign-off. Change its days or people instead, or make a new Assignment")

// AssignmentError says why an Assignment cannot be made as asked.
type AssignmentError struct{ Reason string }

func (e *AssignmentError) Error() string { return e.Reason }

// assignment is an AssignmentRequest checked, its days parsed.
type assignment struct {
	kind, slug             string
	course                 sql.NullInt64 // the release of a Course it gives
	people, classes        []int64
	opens, closes, dueDate db.Date
}

// checkAssignment checks a request against what Guildhall holds: one Approved Course or Blueprint, someone to give
// it to, and days that make sense. A change of cur may keep what it grants after that was retired.
func (c *Catalog) checkAssignment(ctx context.Context, req api.AssignmentRequest, cur *db.Assignment) (assignment, error) {
	a := assignment{kind: req.Kind, slug: req.Slug}
	bad := func(format string, args ...any) (assignment, error) {
		return a, &AssignmentError{fmt.Sprintf(format, args...)}
	}
	q := db.Or(ctx, c.pool)
	kept := cur != nil && cur.Kind == req.Kind && cur.Slug == req.Slug
	switch req.Kind {
	case "course":
		if kept {
			a.course = cur.CourseID // changing its days or people moves nobody (MoveCourse)
			break
		}
		id, err := q.ApprovedCourse(ctx, req.Slug)
		if errors.Is(err, sql.ErrNoRows) {
			return bad("there is no live Course %q to assign", req.Slug)
		} else if err != nil {
			return a, err
		}
		a.course = sql.NullInt64{Int64: id, Valid: true}
	case "blueprint":
		bs, err := q.ListBlueprints(ctx)
		if err != nil {
			return a, err
		}
		if !kept && !slices.ContainsFunc(bs, func(r db.Blueprint) bool { return r.Slug == req.Slug && r.Status == "approved" }) {
			return bad("there is no live Range design %q to assign", req.Slug)
		}
	default:
		return bad("an Assignment is of a course or blueprint, not %q", req.Kind)
	}
	for _, id := range req.PersonIDs {
		if !slices.Contains(a.people, id) {
			a.people = append(a.people, id)
		}
	}
	for _, id := range req.ClassIDs {
		if !slices.Contains(a.classes, id) {
			a.classes = append(a.classes, id)
		}
	}
	if len(a.people) == 0 && len(a.classes) == 0 {
		return bad("assign it to at least one person or Class")
	}
	if err := parseDays(req, &a); err != nil {
		return a, err
	}
	if a.course.Valid && a.closes.Time.Format(time.DateOnly) >= c.Now().Local().Format(time.DateOnly) {
		// Kept or not: other days can open an Exam again that was over, and whose Range designs went Public since.
		if err := examClosed(ctx, q, a.course.Int64); err != nil {
			return a, err
		}
	}
	if a.kind == "course" && (!a.opens.Valid || !a.closes.Valid) {
		if exam, err := c.isExam(ctx, a.slug); err != nil {
			return a, err
		} else if exam {
			return bad("an Exam is taken only on days set for it: give the Assignment an open and close day")
		}
	}
	return a, nil
}

// parseDays reads req's open, close and due days into a, and checks it does not close before it opens.
func parseDays(req api.AssignmentRequest, a *assignment) error {
	for _, d := range []struct {
		text string
		to   *db.Date
		name string
	}{{req.OpensOn, &a.opens, "open day"}, {req.ClosesOn, &a.closes, "close day"}, {req.DueOn, &a.dueDate, "due date"}} {
		if d.text == "" {
			continue
		}
		t, err := time.Parse(time.DateOnly, d.text)
		if err != nil {
			return &AssignmentError{fmt.Sprintf("the %s %q is not a day written YYYY-MM-DD", d.name, d.text)}
		}
		*d.to = db.Date{Time: t, Valid: true}
	}
	if a.opens.Valid && a.closes.Valid && a.closes.Time.Before(a.opens.Time) {
		return &AssignmentError{fmt.Sprintf("the close day %s is before it opens on %s", req.ClosesOn, req.OpensOn)}
	}
	return nil
}

// setReach puts exactly a's people and Classes on the Assignment id.
func setReach(ctx context.Context, q *db.Queries, id int64, a assignment) error {
	if err := q.ClearAssignmentPeople(ctx, id); err != nil {
		return err
	}
	n, err := q.AddAssignmentPeople(ctx, db.AddAssignmentPeopleParams{AssignmentID: id, PersonIds: db.In(a.people)})
	if err == nil && int(n) != len(a.people) {
		err = &AssignmentError{"no such person: one of those to assign it to is not on this install, or is being deleted"}
	}
	if err != nil {
		return err
	}
	if err := q.ClearAssignmentClasses(ctx, id); err != nil {
		return err
	}
	n, err = q.AddAssignmentClasses(ctx, db.AddAssignmentClassesParams{AssignmentID: id, ClassIds: db.In(a.classes)})
	if err == nil && int(n) != len(a.classes) {
		err = &AssignmentError{"no such Class: one of those to assign it to was deleted"}
	}
	return err
}

// CreateAssignment grants a Course or Blueprint to people and Classes, or makes a Campaign, made by email, and
// returns its ID.
func (c *Catalog) CreateAssignment(ctx context.Context, email string, req api.AssignmentRequest) (int64, error) {
	if req.Kind == "campaign" {
		return c.createCampaign(ctx, email, req)
	}
	var id int64
	err := c.pool.Tx(ctx, func(tx *db.Tx) error {
		// In the transaction that writes: a retirement or an Approval counts before it or after it, never between.
		a, err := c.checkAssignment(db.InTx(ctx, tx), req, nil)
		if err != nil {
			return err
		}
		q := db.New(tx)
		id, err = q.CreateAssignment(ctx, db.CreateAssignmentParams{Kind: a.kind, Slug: a.slug, OpensOn: a.opens, ClosesOn: a.closes, DueOn: a.dueDate, CreatedBy: email, CourseID: a.course})
		if err != nil {
			return err
		}
		return setReach(ctx, q, id, a)
	})
	return id, err
}

// daysChanged says which days of cur are others in a, from what to what.
func daysChanged(cur db.Assignment, a assignment) (did []string) {
	for _, d := range []struct {
		name     string
		was, now db.Date
	}{{"opens", cur.OpensOn, a.opens}, {"closes", cur.ClosesOn, a.closes}, {"due", cur.DueOn, a.dueDate}} {
		if was, now := dayOf(d.was), dayOf(d.now); was != now {
			did = append(did, fmt.Sprintf("%s %s to %s", d.name, cmp.Or(was, "none"), cmp.Or(now, "none")))
		}
	}
	return did
}

// whatChanged is did as the audit keeps it.
func whatChanged(did []string) string { return cmp.Or(strings.Join(did, ", "), "nothing") }

// UpdateAssignment changes everything about an Assignment but who made it and when, or of a Campaign what changeCampaign
// may, and says what changed, for the audit: never a title or a goal, which are free text. Nobody taken off it loses
// anything they did.
func (c *Catalog) UpdateAssignment(ctx context.Context, id int64, req api.AssignmentRequest) (changed string, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		cur, err := q.GetAssignment(ctx, id)
		if err != nil {
			return db.NoRow(err, ErrNoAssignment)
		}
		if (cur.Kind == "campaign") != (req.Kind == "campaign") {
			return ErrCampaignKind
		} else if cur.Kind == "campaign" {
			changed, err = changeCampaign(ctx, q, cur, req)
			return err
		}
		a, err := c.checkAssignment(db.InTx(ctx, tx), req, &cur)
		if err != nil {
			return err
		}
		if a.kind != cur.Kind || a.slug != cur.Slug {
			if started, err := q.ExamStarted(ctx, id); err != nil {
				return err
			} else if started {
				return ErrExamStarted
			}
		}
		n, err := q.UpdateAssignment(ctx, db.UpdateAssignmentParams{ID: id, Kind: a.kind, Slug: a.slug, OpensOn: a.opens, ClosesOn: a.closes, DueOn: a.dueDate, CourseID: a.course})
		if err != nil || n == 0 {
			return cmp.Or(err, ErrNoAssignment)
		}
		before, err := q.AssignmentReach(ctx, id)
		if err != nil {
			return err
		}
		if err := setReach(ctx, q, id, a); err != nil {
			return err
		}
		after, err := q.AssignmentReach(ctx, id)
		if err != nil {
			return err
		}
		var did []string
		if a.kind != cur.Kind || a.slug != cur.Slug {
			did = append(did, fmt.Sprintf("%s to %s", cur.Slug, a.slug))
		}
		did = append(did, daysChanged(cur, a)...)
		for _, k := range [][2]string{{"person", "people"}, {"class", "Classes"}} {
			other := func(r db.AssignmentReachRow) bool { return r.Kind != k[0] }
			if !slices.Equal(slices.DeleteFunc(slices.Clone(before), other), slices.DeleteFunc(slices.Clone(after), other)) {
				did = append(did, k[1])
			}
		}
		changed = whatChanged(did)
		return nil
	})
	return changed, err
}

// DeleteAssignment removes an Assignment, and returns what it granted. Attempts, passes, and Ranges stay. One
// through which someone started an Exam stays too (ErrExamStarted), as it holds their sitting and its sign-off.
func (c *Catalog) DeleteAssignment(ctx context.Context, id int64, review string) (kind, slug string, err error) {
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if started, err := q.ExamStarted(ctx, id); err != nil {
			return err
		} else if started {
			return ErrExamStarted
		}
		var impact api.RemovalImpact
		if err := removalImpact(ctx, q, id, &impact); err != nil {
			return err
		}
		if impact.Review != review {
			return ErrReviewRemoval
		}
		r, err := q.DeleteAssignment(ctx, id)
		if err != nil {
			return db.NoRow(err, ErrNoAssignment)
		}
		kind, slug = r.Kind, r.Slug
		return nil
	})
	return kind, slug, err
}

// Assignments lists every Assignment, newest first, with the people on it and how far each is on today.
func (c *Catalog) Assignments(ctx context.Context, viewer db.Person, today string) ([]api.Assignment, error) {
	return c.assignments(ctx, viewer, today)
}

// Assignment is Assignment id as Assignments lists it.
func (c *Catalog) Assignment(ctx context.Context, viewer db.Person, id int64, today string) (api.Assignment, error) {
	list, err := c.assignments(ctx, viewer, today, id)
	if err == nil && len(list) == 0 {
		err = ErrNoAssignment
	}
	if err != nil {
		return api.Assignment{}, err
	}
	return list[0], nil
}

// TeachHome is what Teach's first page shows on today, with at most shown of each kind.
func (c *Catalog) TeachHome(ctx context.Context, today string) (api.TeachHome, error) {
	const shown = 5
	h := api.TeachHome{Running: []api.TeachItem{}, Late: []api.TeachItem{}, NewerRelease: []api.TeachItem{}, Today: today}
	reviews, err := c.ExamReviews(ctx, today)
	if err != nil {
		return h, err
	}
	all, err := c.Assignments(ctx, db.Person{}, today) // whose Ranges are the viewer's is not on this page
	if err != nil {
		return h, err
	}
	for _, a := range all {
		x := api.TeachItem{ID: a.ID, Kind: a.Kind, Style: a.Style, Title: a.Title, To: a.To, OpensOn: a.OpensOn, ClosesOn: a.ClosesOn, DueOn: a.DueOn, People: len(a.People), Version: a.Version}
		for _, p := range a.People {
			if p.DoneAt != nil {
				x.Done++
			}
			if p.PastDue {
				x.PastDue++
			}
		}
		if x.PastDue > 0 {
			h.Late = append(h.Late, x)
		}
		if a.Newer != nil {
			x.Newer = a.Newer.Version
			h.NewerRelease = append(h.NewerRelease, x)
		}
		// Open now or about to open, with a window: the training running or coming.
		if (a.OpensOn != "" || a.ClosesOn != "") && (a.Open || a.OpensOn > today) {
			h.Running = append(h.Running, x)
		}
	}
	slices.SortStableFunc(h.Running, func(a, b api.TeachItem) int { return cmp.Compare(a.OpensOn, b.OpensOn) })
	h.ReviewsAll, h.RunningAll, h.LateAll, h.NewerAll = len(reviews), len(h.Running), len(h.Late), len(h.NewerRelease)
	h.Reviews, h.Running = reviews[:min(shown, len(reviews))], h.Running[:min(2*shown, len(h.Running))]
	h.Late, h.NewerRelease = h.Late[:min(shown, len(h.Late))], h.NewerRelease[:min(shown, len(h.NewerRelease))]
	return h, nil
}

// namedOn says whom Assignment a names: its Classes, and the people on it by themselves.
func namedOn(a api.Assignment) string {
	var names []string
	for _, c := range a.Classes {
		names = append(names, c.Name)
	}
	n, one := 0, ""
	for _, p := range a.People {
		if p.Direct {
			n++
			one, _, _ = strings.Cut(p.Email, "@")
		}
	}
	switch {
	case n == 1 && len(names) > 0:
		names = append(names, "1 person")
	case n == 1:
		names = append(names, one)
	case n > 1:
		names = append(names, fmt.Sprintf("%d people", n))
	}
	return cmp.Or(strings.Join(names, " and "), "nobody")
}

// assignments lists every Assignment, or those with an ID in only when it names any.
func (c *Catalog) assignments(ctx context.Context, viewer db.Person, today string, only ...int64) ([]api.Assignment, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListAssignments(ctx)
	if err != nil {
		return nil, err
	}
	if len(only) > 0 {
		rows = slices.DeleteFunc(rows, func(a db.Assignment) bool { return !slices.Contains(only, a.ID) })
	}
	people, err := q.ListAssignmentPeople(ctx)
	if err != nil {
		return nil, err
	}
	classes, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return nil, err
	}
	bs, err := q.ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	proj, err := project(ctx, q, 0, today)
	if err != nil {
		return nil, err
	}
	launches, err := q.ListBlueprintLaunches(ctx)
	if err != nil {
		return nil, err
	}
	held, err := q.ListHeldRanges(ctx)
	if err != nil {
		return nil, err
	}
	yours, err := ReachedRanges(ctx, q, viewer, 0)
	if err != nil {
		return nil, err
	}
	settings, err := q.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	f := faces{course: proj.face, blueprint: latestApproved(bs, blueprintFace)}
	for _, r := range rows {
		if err := c.withPublishers(ctx, q, &f, r.CourseID.Int64); err != nil {
			return nil, err
		}
	}
	kept, err := q.ListStartedAssignments(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := q.ListCampaignCourses(ctx)
	if err != nil {
		return nil, err
	}
	opens, err := readCampaignOpenings(ctx, q)
	if err != nil {
		return nil, err
	}
	receipts, err := readCampaignReceipts(ctx, q, 0)
	if err != nil {
		return nil, err
	}
	type key struct {
		person int64
		slug   string
	}
	launched := map[key]time.Time{}
	for _, l := range launches {
		launched[key{l.PersonID, l.Slug}] = l.LaunchedAt.Time
	}

	out := make([]api.Assignment, 0, len(rows))
	for _, r := range rows {
		a := api.Assignment{ID: r.ID, Kind: r.Kind, Slug: r.Slug, OpensOn: dayOf(r.OpensOn), ClosesOn: dayOf(r.ClosesOn), DueOn: dayOf(r.DueOn),
			CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt.Time, Units: []api.AssignmentUnit{}, People: []api.AssignedPerson{}, Classes: []api.AssignedClass{}, Title: r.Slug}
		for _, c := range classes {
			if c.AssignmentID == r.ID {
				a.Classes = append(a.Classes, api.AssignedClass{ID: c.ID, Name: c.Name})
			}
		}
		a.Open = open(a.OpensOn, a.ClosesOn, today)
		if slices.Contains(kept, r.ID) {
			a.Kept = ErrExamStarted.Error()
		}
		var slugs []string // a Campaign's Courses, in order
		if r.Kind == "campaign" {
			a.Title, a.Goal, a.Steps = r.Title, r.Goal, []api.CampaignStep{}
			for k := range receipts {
				a.Completed = a.Completed || k[1] == r.ID
			}
			for _, s := range steps {
				if s.AssignmentID == r.ID {
					a.Steps = append(a.Steps, api.CampaignStep{Position: int(s.Position), Slug: s.Slug, Title: f.titleOf(s.Slug)})
					slugs = append(slugs, s.Slug)
					if gap := campaignGap(f.course[s.Slug], int(s.Position), f.titleOf(s.Slug)); gap != "" {
						a.Gaps = append(a.Gaps, gap)
					}
				}
			}
			if len(slugs) == 0 {
				continue // removed between the Assignment and Course reads, as on Home
			}
		} else if a.Title, a.Style, a.Units, err = f.of(r.Kind, r.Slug, proj.byID[r.CourseID.Int64]); err != nil {
			return nil, err
		}
		if r.Kind == "course" {
			f.markCounted(proj, proj.byID[r.CourseID.Int64], a.Units)
			a.CourseID, a.Version = r.CourseID.Int64, proj.byID[r.CourseID.Int64].Version
			if n := f.course[r.Slug]; n.Status == "approved" && n.ID != a.CourseID {
				a.Newer = &api.NewerRelease{CourseID: n.ID, Version: n.Version}
			}
		}
		for _, p := range people {
			if p.AssignmentID != r.ID {
				continue
			}
			ap := api.AssignedPerson{ID: p.ID, Email: p.Email, Avatar: p.Avatar, Direct: p.Direct, Status: "not_started", Ranges: []api.AssignedRange{}}
			for _, h := range held {
				if h.PersonID == p.ID && launchedFor(h, r, slugs) {
					ap.Ranges = append(ap.Ranges, f.heldRange(h, yours(h.ID), settings.RangeLifetimeOn))
				}
			}
			k := key{p.ID, r.Slug}
			if r.Kind == "course" {
				// The one standing; an Exam's through this Assignment's sitting.
				sitting := int64(0)
				if a.Style == "exam" {
					sitting = r.ID
				}
				m := proj.measure(taker{p.ID, r.Slug}, sitting)
				st := m.CourseStanding
				ap.Status, ap.UnitsPassed, ap.Units, ap.DoneAt = st.Status, st.UnitsPassed, st.Units, st.PassedAt
				ap.Version = m.version.Version
			} else if r.Kind == "campaign" {
				ap.Status = "" // its progress is each Course's, in Campaign
			} else if at, ok := launched[k]; ok && !at.Before(a.CreatedAt) {
				ap.Status, ap.DoneAt = "launched", &at // launched since it was assigned
			}
			ap.PastDue = ap.DoneAt == nil && a.DueOn != "" && a.DueOn < today
			if r.Kind == "campaign" {
				// As the member's Home shows it, from one read of every recorded opening.
				cp := proj.staffCampaign(p.ID, r, slugs, opens, receipts, f.titleOf, today)
				ap.Campaign, ap.PastDue = &cp, cp.PastDue
			}
			if s := proj.sits[[2]int64{r.ID, p.ID}]; r.Kind == "course" && (a.Style == "exam" || s.CourseID != 0) {
				us, err := units(proj.byID[examOn(r, s)])
				if err != nil {
					return nil, err
				}
				ap.ExamState = examTake(r, today, us, s).State
			}
			a.People = append(a.People, ap)
		}
		a.To = namedOn(a)
		out = append(out, a)
	}
	return out, nil
}

// faces are what Assignments grant, as people see them: the active Approved version of each Course and
// Blueprint, or of a retired one the last that was approved.
type faces struct {
	course    map[string]db.Course
	blueprint map[string]db.Blueprint
	// publishers is the publisher AUs of each Course release withPublishers read.
	publishers map[int64][]publisherAU
}

// launchedFor reports whether Range h is of what Assignment a, a Campaign of the Courses slugs or another kind, gives. A
// Course's Range Units launch only through it; a Range design's Range counts once launched since it was assigned, as
// Launched does.
func launchedFor(h db.ListHeldRangesRow, a db.Assignment, slugs []string) bool {
	switch a.Kind {
	case "course":
		return h.Course == a.Slug && (!h.Exam || h.Sitting == a.ID) // an Exam's is of its own sitting
	case "campaign":
		return slices.Contains(slugs, h.Course)
	}
	return h.Course == "" && h.Slug == a.Slug && !h.CreatedAt.Time.Before(a.CreatedAt.Time)
}

// heldRange is Range h beside its holder's name. It shows its end only while Range Lifetime is on.
func (f *faces) heldRange(h db.ListHeldRangesRow, yours, lifetimeOn bool) api.AssignedRange {
	out := api.AssignedRange{ID: h.ID, State: h.State, Title: f.titleOfRange(h), Yours: yours}
	if lifetimeOn && h.EndsAt.Valid {
		out.EndsAt = &h.EndsAt.Time
	}
	return out
}

// titleOfRange is what Range h is of: its Range Unit's title, or its Range design's name.
func (f *faces) titleOfRange(h db.ListHeldRangesRow) string {
	if h.Course == "" {
		return h.Name
	}
	us, _ := units(f.course[h.Course]) // a Course that cannot be read fails where its units are shown
	if i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == h.Unit }); i >= 0 {
		return us[i].Title
	}
	return h.Unit
}

// ReachedRanges says of which Ranges viewer may see the state and the deploy log, and destroy: an Admin all, an
// Instructor those they look after (the query says which), nobody else any. With only, it is asked of that one.
func ReachedRanges(ctx context.Context, q *db.Queries, viewer db.Person, only int64) (func(id int64) bool, error) {
	if viewer.IsAdmin || !viewer.IsInstructor {
		return func(int64) bool { return viewer.IsAdmin }, nil
	}
	ids, err := q.ReachedRanges(ctx, db.ReachedRangesParams{InstructorID: viewer.ID, InstructorEmail: viewer.Email, OnlyRange: sql.NullInt64{Int64: only, Valid: only != 0}})
	if err != nil {
		return nil, err
	}
	// The Range of a Simulation's seat is looked after by those Instructors who may run it.
	seats, err := q.SeatRanges(ctx, only)
	if err != nil {
		return nil, err
	}
	if len(seats) > 0 {
		runs, err := RunsOf(ctx, q, identity.Login{Person: viewer}, 0)
		if err != nil {
			return nil, err
		}
		for _, x := range seats {
			if runs.Has(x.SimulationID) {
				ids = append(ids, x.RangeID)
			}
		}
	}
	return func(id int64) bool { return slices.Contains(ids, id) }, nil
}

// withPublishers reads the publisher AUs of Course release id, which an Assignment of a Course shows.
func (c *Catalog) withPublishers(ctx context.Context, q *db.Queries, f *faces, id int64) error {
	if id == 0 || f.publishers[id] != nil {
		return nil
	}
	ps, err := c.publisherAUs(ctx, q, id)
	if err != nil {
		return err
	}
	if f.publishers == nil {
		f.publishers = map[int64][]publisherAU{}
	}
	f.publishers[id] = ps
	return nil
}

// titleOf is the Course slug's title, as its face has it, else its slug.
func (f faces) titleOf(slug string) string { return cmp.Or(f.course[slug].Title, slug) }

// approved reports whether the Course or Blueprint slug has an Approved version: it is not retired.
func (f faces) approved(kind, slug string) bool {
	if kind == "course" {
		return f.course[slug].Status == "approved"
	}
	return f.blueprint[slug].Status == "approved"
}

// open reports whether a window from opens to closes, days that may be empty, holds on today.
func open(opens, closes, today string) bool {
	return (opens == "" || opens <= today) && (closes == "" || today <= closes)
}

// of is the title, style, and units of the Course release co or the Blueprint slug. A
// Course's units are its publisher's AUs, then its Range Units and activities in authored order, a page whose rule
// counts among them; a page only to read is none.
func (f faces) of(kind, slug string, co db.Course) (title, style string, units []api.AssignmentUnit, err error) {
	// unitOf is a Range Unit launching the Blueprint slug, by the Rank of its Approved version, if it has one.
	unitOf := func(title, slug string) api.AssignmentUnit {
		u := api.AssignmentUnit{Kind: KindRange, Title: title, Blueprint: slug}
		if b, ok := f.blueprint[slug]; ok {
			u.Blueprint = b.Name
			if b.Status == "approved" {
				u.Rank = b.Rank.String
			}
		}
		return u
	}
	units = []api.AssignmentUnit{}
	if kind != "course" {
		u := unitOf("", slug)
		u.Title = u.Blueprint
		return u.Blueprint, "", append(units, u), nil
	}
	for _, p := range f.publishers[co.ID] {
		units = append(units, api.AssignmentUnit{Kind: "publisher", Key: p.id, Title: p.title})
	}
	var us []api.CourseUnit
	if co.Units != nil {
		if us, err = Units(co.Units); err != nil {
			return "", "", nil, fmt.Errorf("Course %s v%d: %w", co.Slug, co.Version, err)
		}
	}
	for _, u := range us {
		switch u.Kind {
		case KindRange:
			au := unitOf(u.Title, u.Blueprint)
			au.Key, au.XP = u.Key, XP[au.Rank]
			units = append(units, au)
		case KindKnowledgeCheck, KindQuiz, KindFlashcards:
			units = append(units, api.AssignmentUnit{Kind: u.Kind, Key: u.Key, Title: u.Title})
		case KindPage: // a page whose rule counts is launched and completed in the Course player; one only to read is not
			if u.MoveOn != "" && u.MoveOn != MoveOnNotApplicable {
				units = append(units, api.AssignmentUnit{Kind: u.Kind, Key: u.Key, Title: cmp.Or(u.Title, u.Page)})
			}
		}
	}
	return cmp.Or(co.Title, slug), co.Style, units, nil
}

// markCounted sets Counted on each unit of the Course release co that counts toward passing it, as the standing
// counts it: a generated unit by its key, a publisher's AU by its place in the package.
func (f faces) markCounted(p *projection, co db.Course, units []api.AssignmentUnit) {
	marks := p.units(co)
	index := map[string]int{}
	for _, pa := range f.publishers[co.ID] {
		index[pa.id] = pa.index
	}
	for i, u := range units {
		units[i].Counted = slices.ContainsFunc(marks, func(m unitMark) bool {
			if u.Kind == "publisher" {
				at, ok := index[u.Key]
				return ok && m.kind == "publisher" && m.index == at
			}
			return m.kind != "publisher" && m.key == u.Key
		})
	}
}

// latestApproved maps each slug to its face, by the rule reviews use too (baseline): its active Approved version,
// else the one approved last; a row never approved is left out.
func latestApproved[T any](rows []T, of func(T) (slug, status string, at db.Time)) map[string]T {
	out := map[string]T{}
	for _, r := range rows {
		slug, status, at := of(r)
		if l, ok := out[slug]; at.Valid {
			if _, lstatus, lat := of(l); !ok || baseline(status, at, lstatus, lat) {
				out[slug] = r
			}
		}
	}
	return out
}

// courseFace and blueprintFace are what latestApproved reads of a Course or Blueprint version.
func courseFace(r db.Course) (string, string, db.Time) {
	return r.Slug, r.Status, r.ApprovedAt
}
func blueprintFace(r db.Blueprint) (string, string, db.Time) {
	return r.Slug, r.Status, r.ApprovedAt
}

// isExam reports whether the Course slug is an Exam, by the style of its latest Approved version.
func (c *Catalog) isExam(ctx context.Context, slug string) (bool, error) {
	cs, err := db.Or(ctx, c.pool).ListCourses(ctx)
	return latestApproved(cs, courseFace)[slug].Style == "exam", err
}
