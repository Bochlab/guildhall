package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// LearnerClassNames returns only memberships as a learner, even for people who also teach.
func (c *Catalog) LearnerClassNames(ctx context.Context, person int64) ([]string, error) {
	return db.Or(ctx, c.pool).LearnerClassNames(ctx, person)
}

// MyAssignments lists the person's Assignments soonest due first, including passed Courses.
// It omits retired Courses and Blueprints and never names other people on the Assignment.
func (c *Catalog) MyAssignments(ctx context.Context, v Viewer) ([]api.MyAssignment, error) {
	q := db.Or(ctx, c.pool)
	acc, err := c.access(ctx, v)
	if err != nil {
		return nil, err
	}
	bs, err := q.ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	proj := acc.proj // read already when the person has a Campaign
	if proj == nil {
		if proj, err = project(ctx, q, v.ID, v.Today); err != nil {
			return nil, err
		}
	}
	launches, err := q.ListPersonBlueprintLaunches(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	f := faces{course: proj.face, blueprint: latestApproved(bs, blueprintFace)}
	out := []api.MyAssignment{}
	for _, r := range acc.assignments {
		if r.Kind == "campaign" {
			if len(acc.steps[r.ID]) > 0 { // it may have been removed since the membership read
				out = append(out, campaignRow(r, acc, f, proj, v))
			}
			continue
		}
		if !f.approved(r.Kind, r.Slug) && !proj.started[taker{v.ID, r.Slug}] && proj.sits[[2]int64{r.ID, v.ID}].CourseID == 0 {
			continue // retired: nothing to start
		}
		var m measure
		if r.Kind == "course" {
			// The one standing; an Exam's through this Assignment's sitting.
			m = proj.measure(taker{v.ID, r.Slug}, r.ID)
			if err := c.withPublishers(ctx, q, &f, m.version.ID); err != nil {
				return nil, err
			}
		}
		a := api.MyAssignment{ID: r.ID, Kind: r.Kind, Slug: r.Slug, OpensOn: dayOf(r.OpensOn), ClosesOn: dayOf(r.ClosesOn), DueOn: dayOf(r.DueOn), CreatedBy: r.CreatedBy}
		if a.Title, a.Style, a.Units, err = f.of(r.Kind, r.Slug, m.version); err != nil {
			return nil, err
		}
		a.Open = open(a.OpensOn, a.ClosesOn, v.Today)
		done := false
		if r.Kind == "course" {
			a.Release = m.version.ID
			st := m.CourseStanding
			// Passed stays listed, as finished: Home tells it apart from work never assigned (Continue skips it).
			a.Status, a.PassedAt, done = st.Status, st.PassedAt, st.Status == "passed"
			a.UnitsPassed, a.UnitsTotal = st.UnitsPassed, st.Units
			if a.Style == "exam" {
				us, err := units(m.version)
				if err != nil {
					return nil, err
				}
				sit := proj.sits[[2]int64{r.ID, v.ID}]
				take := examTake(r, v.Today, us, sit)
				a.ExamState = take.State
				a.ActiveSitting = take.State == "open" && sit.CourseID != 0
			}
			if a.Style == "exam" && !(a.OpensOn != "" && a.ClosesOn != "" && a.Open) {
				a.Units, a.UnitsPassed, a.UnitsTotal = []api.AssignmentUnit{}, 0, 0 // outside its days an Exam shows only its title and days
			}
		} else {
			// Launched since it was assigned, as the Assignments page counts it.
			done = slices.ContainsFunc(launches, func(l db.ListPersonBlueprintLaunchesRow) bool {
				return l.Slug == r.Slug && !l.LaunchedAt.Time.Before(r.CreatedAt.Time)
			})
		}
		a.PastDue = !done && a.DueOn != "" && a.DueOn < v.Today
		out = append(out, a)
	}
	sources, err := q.LearningSources(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*api.MyAssignment{}
	for i := range out {
		a := &out[i]
		byID[a.ID] = a
		if a.ClosesOn != "" {
			d, _ := time.Parse(time.DateOnly, a.ClosesOn)
			end := closeOf(d)
			a.ClosesAt = &end
		}
	}
	for _, source := range sources {
		a := byID[source.AssignmentID]
		if a == nil {
			continue
		}
		a.Sources = append(a.Sources, api.LearningSource{ClassID: source.ClassID, Name: source.ClassName})
		if source.Assessed {
			var mark api.CampaignMark
			if err := json.Unmarshal([]byte(source.Mark), &mark); err != nil {
				return nil, err
			}
			switch {
			case mark.Released:
				a.Portfolio = "released"
			case !source.Submitted:
				a.Portfolio = "submission"
			case source.Feedback:
				a.Portfolio = "feedback"
			default:
				a.Portfolio = "review"
			}
		}
	}
	// The soonest due first, then the soonest to close; those with neither last, oldest first.
	last := func(d string) string { return cmp.Or(d, "9999-12-31") }
	slices.SortFunc(out, func(a, b api.MyAssignment) int {
		return cmp.Or(cmp.Compare(last(a.DueOn), last(b.DueOn)), cmp.Compare(last(a.ClosesOn), last(b.ClosesOn)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// campaignRow is Campaign r as the person's Home shows it: its goal and each Course in order, the ones it does not
// open locked, and a Private one they may not otherwise see left unnamed.
func campaignRow(r db.Assignment, acc access, f faces, proj *projection, v Viewer) api.MyAssignment {
	a := api.MyAssignment{ID: r.ID, Kind: r.Kind, Title: r.Title, Goal: r.Goal, Units: []api.AssignmentUnit{}, Steps: []api.CampaignStep{},
		OpensOn: dayOf(r.OpensOn), ClosesOn: dayOf(r.ClosesOn), DueOn: dayOf(r.DueOn), CreatedBy: r.CreatedBy}
	a.Open = open(a.OpensOn, a.ClosesOn, v.Today)
	p := acc.progress[r.ID]
	// The same view staff's roster and Class grid show of the person (staffCampaign), a Private Course unnamed.
	cp := proj.campaignView(v.ID, acc.steps[r.ID], p, acc.receipts[r.ID], func(slug string) (string, bool) {
		return f.titleOf(slug), acc.see("course", slug)
	})
	a.StepsDone, a.Waiting, a.Steps, a.Status, a.Receipt = cp.StepsDone, cp.Waiting, cp.Steps, cp.Status, cp.Receipt
	a.PastDue = a.DueOn != "" && a.DueOn < v.Today && p.done < len(a.Steps) && a.Receipt == nil
	return a
}

// Work is one unit a person worked on in Course version CourseID and sitting Sitting (0 outside an Exam): a Range Unit
// by its key (Unit), or an AU by its index (AU, -1 when Unit names it); neither for a launch of the version's Range
// Unit known only by version, which makes the version the one worked on and names no unit.
type Work struct {
	CourseID, Sitting int64
	Unit              string
	AU                int
}

// WorkedOn is what the person worked on, the last first: the Range Units they submitted or launched a Range
// of, and the AUs they launched in Normal mode, each in its version and sitting.
func (c *Catalog) WorkedOn(ctx context.Context, personID int64) ([]Work, error) {
	rows, err := db.Or(ctx, c.pool).ListWorkedOn(ctx, personID)
	out := make([]Work, len(rows))
	for i, r := range rows {
		out[i] = Work{r.CourseID, r.Sitting, r.Unit, int(r.Au)}
	}
	return out, err
}

// SittingOf is the sitting a person takes Course c in: an Exam's Assignment, else 0.
func SittingOf(c *api.LearnCourse) int64 {
	if c.Exam != nil {
		return c.Exam.AssignmentID
	}
	return 0
}

// is reports whether w is work on unit u.
func (w Work) is(u api.LearnUnit) bool {
	if w.Unit != "" {
		return u.Kind == KindRange && u.Key == w.Unit
	}
	return w.AU >= 0 && ((u.AU != nil && *u.AU == w.AU) || (u.RangeAU != nil && *u.RangeAU == w.AU))
}

// MarkStarted sets Started on each unit of Course c the person worked on in the version and sitting shown: a new
// version or sitting starts fresh, as NextIn does.
func MarkStarted(c *api.LearnCourse, worked []Work) {
	sitting := SittingOf(c)
	for _, w := range worked {
		if w.CourseID != c.ID || w.Sitting != sitting {
			continue
		}
		for i, u := range c.Units {
			if w.is(u) {
				c.Units[i].Started = true
			}
		}
	}
}

// NextIn is the unit Continue offers in Course c: the unit of this version and sitting last worked on that is still
// outstanding and can be launched today, else the first such unit in the outline's order. A replaced version or a new
// sitting starts fresh: work on another counts for nothing here. A unit counts as the standing counts it: a Range Unit,
// or an AU the Course player launches (a generated activity, or a publisher's AU) outside an Exam, whose supplementary
// AUs count for nothing. nil when none qualifies, or the Course is passed. Home and the Course page both read it, so
// they agree.
func NextIn(c *api.LearnCourse, worked []Work) *api.Continue {
	if c.PassedAt != nil || len(c.Units) == 0 {
		return nil
	}
	offer := func(u api.LearnUnit, started bool) *api.Continue {
		if u.Satisfied == nil || *u.Satisfied || u.Blocked != "" {
			return nil // counts nothing, done, or cannot be launched today
		}
		next := &api.Continue{Course: c.Slug, Version: c.ID, CourseTitle: c.Title, Unit: u.Key, Kind: u.Kind, Title: u.Title, Started: started}
		if c.Progress != nil {
			next.Units, next.UnitsPassed = &c.Progress.Units, &c.Progress.UnitsPassed
		}
		switch {
		case u.Kind == KindRange && u.Blueprint != nil:
			next.Rank, next.XP = u.Blueprint.Rank, u.XP
		case u.Kind != KindRange && u.AU != nil && c.Exam == nil:
			next.AU = u.AU
		default:
			return nil
		}
		return next
	}
	sitting := SittingOf(c)
	for _, w := range worked {
		if w.CourseID != c.ID || w.Sitting != sitting {
			continue
		}
		for _, u := range c.Units {
			if w.is(u) {
				if x := offer(u, true); x != nil {
					return x
				}
			}
		}
	}
	for _, u := range c.Units {
		if x := offer(u, false); x != nil {
			return x
		}
	}
	return nil
}

// Next picks Home's Continue from the Courses the person may take, with their progress: NextIn of the Course whose
// current version and sitting they last worked on that offers one, else of the first Course assigned to them that
// does. nil when none can be launched.
func Next(cs []api.LearnCourse, worked []Work, assigned []api.MyAssignment) *api.Continue {
	byID, bySlug := map[int64]*api.LearnCourse{}, map[string]*api.LearnCourse{}
	for i := range cs {
		byID[cs[i].ID], bySlug[cs[i].Slug] = &cs[i], &cs[i]
	}
	completedOnly := map[string]bool{}
	for _, a := range assigned {
		if a.Kind == "course" && a.Open {
			completedOnly[a.Slug] = false
		}
		for _, s := range a.Steps {
			if !s.Locked && a.Open {
				if _, seen := completedOnly[s.Slug]; !seen || a.Receipt == nil {
					completedOnly[s.Slug] = a.Receipt != nil
				}
			}
		}
	}
	// Recent work can come from a replacement opened after completion. Keep independent grants.
	for slug, only := range completedOnly {
		if c := bySlug[slug]; only && c != nil && !c.Public {
			delete(byID, c.ID)
		}
	}
	for _, w := range worked {
		if c := byID[w.CourseID]; c != nil && w.Sitting == SittingOf(c) {
			if x := NextIn(c, worked); x != nil {
				return x
			}
		}
	}
	for _, a := range assigned {
		if c := bySlug[a.Slug]; a.Kind == "course" && c != nil {
			if x := NextIn(c, worked); x != nil {
				return x
			}
		}
		if a.Receipt != nil {
			continue // a completed Campaign offers nothing to continue, whatever changed since
		}
		for _, s := range a.Steps { // a Campaign's Courses it opens, in order
			if c := bySlug[s.Slug]; !s.Locked && c != nil {
				if x := NextIn(c, worked); x != nil {
					return x
				}
			}
		}
	}
	return nil
}

// PersonalStarts distinguishes explicitly started Courses from mere visibility.
func (c *Catalog) PersonalStarts(ctx context.Context, person int64) (map[int64]bool, error) {
	ids, err := db.Or(ctx, c.pool).PersonalStarts(ctx, person)
	out := map[int64]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
