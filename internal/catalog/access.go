package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Viewer is who asks to see or launch a Course or Blueprint, on the day they ask.
type Viewer struct {
	ID    int64
	Staff bool   // an Admin or all-content Instructor: sees and launches everything
	Today string // Guildhall's local day, as YYYY-MM-DD
	LMS   bool   // an account of another LMS: it has the Courses it was launched into from there, and nothing else
}

// ClosedError refuses a launch through an Assignment whose window does not hold today.
type ClosedError struct{ Reason string }

func (e *ClosedError) Error() string { return e.Reason }

// ChangedError refuses a launch asked for another version or unit than the one there now.
type ChangedError struct{}

func (ChangedError) Error() string {
	return "This Course changed since the page was opened. It has been read again: check the outline, then open it again."
}

// access is the one rule of who may see and launch what: a person may see and launch a Course or Blueprint
// when it is Public or an Assignment reaches them, and launch through an Assignment only inside its window.
// Staff may do both always.
type access struct {
	simulations   []db.LiveChallengesRow
	v             Viewer
	publicCourses []string
	private       []string                       // Blueprints made Private
	assignments   []db.Assignment                // the same membership read for Home and the grants below
	grants        map[[2]string]grant            // by kind and slug, what the person's Assignments give
	exams         map[string][]db.Assignment     // by slug, the person's Assignments of each Course, for an Exam's sitting
	stays         map[int64]int64                // by Campaign, the person's stay in its Class
	campaigns     map[string][]db.Assignment     // by slug, the person's Campaigns that open each Course
	steps         map[int64][]campaignStep       // by Campaign, its Courses in order, and which it opens
	progress      map[int64]campaignProgress     // by Campaign, how far the person is in it
	receipts      map[int64]*api.CampaignReceipt // by Campaign, the person's completion receipt once kept
	proj          *projection                    // the person's standing, read when they have a Campaign; nil otherwise
}

type grant struct {
	open   bool   // some Assignment's window holds today
	ends   string // the last day of the open ones; empty when one has none
	opens  string // else the soonest day one opens, if one is still to open
	closed string // else the last day one closed
}

// reason says why the grant does not let the person launch today; empty when it does.
func (g grant) reason() string {
	switch {
	case g.open:
		return ""
	case g.opens != "":
		return fmt.Sprintf("Your Assignment of this opens on %s; it cannot be launched before then.", g.opens)
	}
	return fmt.Sprintf("Your Assignment of this closed on %s; it can no longer be launched.", g.closed)
}

func (c *Catalog) access(ctx context.Context, v Viewer) (access, error) {
	return c.accessWithCampaignRecords(ctx, v, true)
}

// accessWithCampaignRecords lets a notebook use the Learn grants without recording any Campaign progress.
func (c *Catalog) accessWithCampaignRecords(ctx context.Context, v Viewer, recordCampaign bool) (access, error) {
	q := db.Or(ctx, c.pool)
	a := access{v: v, grants: map[[2]string]grant{}, exams: map[string][]db.Assignment{}, campaigns: map[string][]db.Assignment{}, stays: map[int64]int64{}, steps: map[int64][]campaignStep{},
		progress: map[int64]campaignProgress{}, receipts: map[int64]*api.CampaignReceipt{}}
	var err error
	if v.LMS {
		launched, err := q.LMSCourses(ctx, v.ID)
		for _, slug := range launched {
			a.grants[[2]string{"course", slug}] = grant{open: true}
		}
		return a, err
	}
	if a.publicCourses, err = q.ListPublicCourses(ctx); err != nil {
		return a, err
	}
	if a.private, err = q.ListPrivateBlueprints(ctx); err != nil {
		return a, err
	}
	if v.ID > 0 {
		a.simulations, err = q.LiveChallenges(ctx, db.LiveChallengesParams(db.Who(v.ID)))
		if err != nil {
			return a, err
		}
		for _, row := range a.simulations {
			a.grants[[2]string{"course", row.Slug}] = grant{open: true}
		}
	}
	if a.assignments, err = q.PersonAssignments(ctx, v.ID); err != nil {
		return a, err
	}
	for _, r := range a.assignments {
		if r.Kind == "campaign" {
			continue // grants the Courses it opens, below
		}
		if r.Kind == "course" {
			a.exams[r.Slug] = append(a.exams[r.Slug], r)
		}
		a.grant(r.Kind, r.Slug, r)
	}
	err = a.campaignSteps(ctx, q, recordCampaign)
	return a, err
}

func (a access) standing(ctx context.Context, q *db.Queries) (*projection, error) {
	if a.proj != nil {
		return a.proj, nil // already read for a Campaign
	}
	return project(ctx, q, a.v.ID, a.v.Today)
}

// grant adds what Assignment r gives of the Course or Blueprint slug, by its window, to what the person has of it.
func (a *access) grant(kind, slug string, r db.Assignment) {
	k := [2]string{kind, slug}
	g := a.grants[k]
	opens, closes := dayOf(r.OpensOn), dayOf(r.ClosesOn)
	switch {
	case opens != "" && a.v.Today < opens:
		if g.opens == "" || opens < g.opens {
			g.opens = opens
		}
	case closes != "" && a.v.Today > closes:
		g.closed = max(g.closed, closes)
	case g.open && (g.ends == "" || closes == ""):
		g.ends = ""
	default:
		g.open, g.ends = true, max(g.ends, closes)
	}
	a.grants[k] = g
}

func dayOf(d db.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// grantsOf names the original grants a launch may continue through. A Campaign's grant also names
// this stay in its Class and the versions that unlocked the Course, so a lost grant cannot revive.
func (a access) grantsOf(slug, unit string) []string {
	var out []string
	for _, row := range a.simulations {
		if row.Slug == slug && row.Unit == unit {
			out = append(out, row.Grant())
		}
	}
	if a.v.Staff {
		out = append(out, "staff")
	}
	if a.v.LMS && a.see("course", slug) {
		out = append(out, "lms")
	}
	if a.public("course", slug) {
		out = append(out, "public")
	}
	for _, r := range slices.Concat(a.exams[slug], a.campaigns[slug]) {
		if !open(dayOf(r.OpensOn), dayOf(r.ClosesOn), a.v.Today) {
			continue
		}
		if r.Kind == "campaign" {
			var grant strings.Builder
			fmt.Fprintf(&grant, "campaign:%d:%d", r.ID, a.stays[r.ID])
			for _, step := range a.steps[r.ID] {
				if step.slug == slug {
					break
				}
				fmt.Fprintf(&grant, ":%d", a.progress[r.ID].versions[step.position-1])
			}
			out = append(out, grant.String())
		} else {
			out = append(out, fmt.Sprintf("assignment:%d", r.ID))
		}
	}
	return out
}

func (a access) public(kind, slug string) bool {
	if kind == "course" {
		return slices.Contains(a.publicCourses, slug)
	}
	return !slices.Contains(a.private, slug)
}

// see reports whether the person may see the Course or Blueprint.
func (a access) see(kind, slug string) bool {
	_, assigned := a.grants[[2]string{kind, slug}]
	return a.v.Staff || a.public(kind, slug) || assigned
}

// ClosedTo marks the Ranges of list whose Course v may not open now.
func (c *Catalog) ClosedTo(ctx context.Context, v Viewer, list []api.Range) error {
	if v.Staff || !slices.ContainsFunc(list, func(r api.Range) bool { return r.Course != "" }) {
		return nil
	}
	acc, err := c.access(ctx, v)
	if err != nil {
		return err
	}
	for i, r := range list {
		list[i].CourseClosed = r.Course != "" && !acc.see("course", r.Course)
	}
	return nil
}

// blocked says why the person, who may see it, may not launch it today; empty when they may.
func (a access) blocked(kind, slug string) string {
	g := a.grants[[2]string{kind, slug}]
	if a.v.Staff || a.public(kind, slug) {
		return ""
	}
	return g.reason()
}

// state is whether the person, who may see the Course, may take it today, and its days, as api.LearnCourse has them.
func (a access) state(slug string) (state, opens, closes string) {
	g := a.grants[[2]string{"course", slug}]
	switch {
	case a.v.Staff, a.public("course", slug):
		return "open", "", ""
	case g.open:
		return "open", "", g.ends
	case g.opens != "":
		return "scheduled", g.opens, ""
	}
	return "finished", "", g.closed
}

// OpenDesigns lists the Approved Blueprints the person may see, as anyone may see them, each with why they may not
// launch it today, if they may not.
func (c *Catalog) OpenDesigns(ctx context.Context, v Viewer) ([]api.Blueprint, error) {
	acc, err := c.access(ctx, v)
	if err != nil {
		return nil, err
	}
	bs, err := c.Blueprints(ctx)
	if err != nil {
		return nil, err
	}
	out := []api.Blueprint{}
	for _, b := range bs {
		if b.Status == "approved" && acc.see("blueprint", b.Slug) {
			b = Launchable(b)
			b.Blocked = acc.blocked("blueprint", b.Slug)
			out = append(out, b)
		}
	}
	return out, nil
}

// MayLaunch refuses a launch from the Ranges page of the Blueprint version id the person may not see (ErrNoBlueprint) or may
// not launch today (a ClosedError). The launch itself refuses a version that is not Approved.
func (c *Catalog) MayLaunch(ctx context.Context, v Viewer, id int64) error {
	if v.Staff {
		return nil
	}
	b, err := db.Or(ctx, c.pool).GetBlueprint(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoBlueprint
	} else if err != nil {
		return err
	}
	acc, err := c.access(ctx, v)
	if err != nil {
		return err
	}
	if !acc.see("blueprint", b.Slug) { // whatever its state: a Private one is not named
		return ErrNoBlueprint
	}
	if b.Status != "approved" {
		return nil
	}
	if why := acc.blocked("blueprint", b.Slug); why != "" {
		return &ClosedError{why}
	}
	return nil
}

// MaySee reports whether the person may see the Blueprint version id: a Candidate or retired one only when staff.
func (c *Catalog) MaySee(ctx context.Context, v Viewer, id int64) (bool, error) {
	if v.Staff {
		return true, nil
	}
	b, err := db.Or(ctx, c.pool).GetBlueprint(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil || b.Status != "approved" {
		return false, err
	}
	acc, err := c.access(ctx, v)
	return err == nil && acc.see("blueprint", b.Slug), err
}

// SetBlueprintVisibility makes the Blueprint a version of which id is Public or Private, for every version. It
// returns the Blueprint's slug.
func (c *Catalog) SetBlueprintVisibility(ctx context.Context, id int64, public bool) (string, error) {
	b, err := db.Or(ctx, c.pool).GetBlueprint(ctx, id)
	if err != nil {
		return "", db.NoRow(err, ErrNoBlueprint)
	}
	return b.Slug, c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if public {
			if exam, err := q.ExamDesign(ctx, db.ExamDesignParams{Slug: b.Slug, Today: c.Now().Local().Format(time.DateOnly)}); err != nil {
				return err
			} else if exam {
				return ErrExamDesign
			}
		}
		return current(q.SetBlueprintPublic(ctx, db.SetBlueprintPublicParams{ID: id, Public: public}))
	})
}

// ErrNotCurrent refuses a settings change through a version kept as history, replaced or retired: the settings hold
// for every version, so they change through a current one.
var ErrNotCurrent = errors.New("this version is kept as history; change its settings on the current version")

// current turns a settings write that changed no row, its version no longer current when it ran, into ErrNotCurrent.
func current(n int64, err error) error {
	if err == nil && n == 0 {
		return ErrNotCurrent
	}
	return err
}
