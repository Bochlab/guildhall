package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// Why a Campaign cannot change as asked. Its members opened its Courses in this order, and a receipt names the Courses
// it was completed with, so both stay what they were.
var (
	ErrCampaignKind   = errors.New("a Campaign stays a Campaign, and no other Assignment becomes one: make a new one")
	ErrCampaignClass  = errors.New("a Campaign stays with its Class: make a new one from it for another Class")
	ErrCampaignOrder  = errors.New("the Courses of a Campaign and their order stay: a Course can only be added after the last. Make a new Campaign from it for other Courses")
	ErrCampaignEarned = errors.New("someone has completed this Campaign, so no Course can be added to it. Make a new Campaign from it instead")
)

// The longest title and goal a Campaign takes, in characters.
const (
	maxCampaignTitle = 200
	maxCampaignGoal  = 2000
)

// campaignStep is one Course of a Campaign that reaches a person, as access reads it.
type campaignStep struct {
	position int
	slug     string
	granted  bool // the Campaign opens the Course to the person (progressOf)
}

// checkCampaign checks what req says of a Campaign, except its Courses and its Class, and gives its title, goal and days.
func checkCampaign(req api.AssignmentRequest) (title, goal string, a assignment, err error) {
	bad := func(format string, args ...any) { err = &AssignmentError{fmt.Sprintf(format, args...)} }
	title, goal, a = strings.TrimSpace(req.Title), strings.TrimSpace(req.Goal), assignment{kind: "campaign"}
	switch {
	case req.Slug != "":
		bad("a Campaign has no slug of its own: list its Courses by slug")
	case title == "":
		bad("give the Campaign a title")
	case utf8.RuneCountInString(title) > maxCampaignTitle:
		bad("the Campaign's title is longer than %d characters", maxCampaignTitle)
	case goal == "":
		bad("give the Campaign a goal: what its whole Class works toward")
	case utf8.RuneCountInString(goal) > maxCampaignGoal:
		bad("the Campaign's goal is longer than %d characters", maxCampaignGoal)
	default:
		err = parseDays(req, &a)
	}
	return title, goal, a, err
}

// addCampaignCourses puts the Courses slugs at the end of Campaign id, which holds the Courses have: each a live
// Course or CTF that is not in it.
func addCampaignCourses(ctx context.Context, q *db.Queries, id int64, have, slugs []string) error {
	bad := func(format string, args ...any) error { return &AssignmentError{fmt.Sprintf(format, args...)} }
	all := append(slices.Clone(have), slugs...)
	for i := len(have); i < len(all); i++ {
		slug := all[i]
		if slices.Contains(all[:i], slug) {
			return bad("the Course %q is in the Campaign twice", slug)
		}
		version, err := q.ApprovedCourse(ctx, slug)
		if errors.Is(err, sql.ErrNoRows) {
			return bad("there is no live Course %q to put in a Campaign: it is missing, retired or still in review", slug)
		} else if err != nil {
			return err
		}
		f, err := q.GetCourse(ctx, version)
		if err != nil {
			return err
		}
		if f.Style == "exam" {
			return bad("the Course %q is an Exam; a Campaign holds Courses and CTFs only", slug)
		}
		if err := q.AddCampaignCourse(ctx, db.AddCampaignCourseParams{AssignmentID: id, Position: int32(i + 1), Slug: slug, CourseID: version}); err != nil {
			return err
		}
	}
	return nil
}

// createCampaign makes a Campaign by email from req: a title, a goal, at least two distinct live Courses or CTFs
// in order, and exactly one Class.
func (c *Catalog) createCampaign(ctx context.Context, email string, req api.AssignmentRequest) (int64, error) {
	title, goal, a, err := checkCampaign(req)
	switch {
	case err != nil:
		return 0, err
	case len(req.PersonIDs) > 0 || len(req.ClassIDs) != 1:
		return 0, &AssignmentError{"a Campaign is assigned to exactly one Class, and to no one by name"}
	case len(req.Courses) < 2:
		return 0, &AssignmentError{"a Campaign has at least two Courses, in order"}
	}
	var id int64
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		var err error
		id, err = q.CreateCampaign(ctx, db.CreateCampaignParams{Title: title, Goal: goal, OpensOn: a.opens, ClosesOn: a.closes, DueOn: a.dueDate, CreatedBy: email})
		if err != nil {
			return err
		}
		if err := addCampaignCourses(ctx, q, id, nil, req.Courses); err != nil {
			return err
		}
		n, err := q.AddAssignmentClasses(ctx, db.AddAssignmentClassesParams{AssignmentID: id, ClassIds: db.In(req.ClassIDs)})
		if err == nil && n != 1 {
			err = &AssignmentError{"no such Class: the one to assign the Campaign to was deleted"}
		}
		if err != nil {
			return err
		}
		return receiptsAtCreation(ctx, q, id, req.ClassIDs[0], req.Courses)
	})
	return id, err
}

// changeCampaign changes the title, goal and days of the Campaign cur, and adds Courses after its last while nobody has
// completed it. It says what changed.
func changeCampaign(ctx context.Context, q *db.Queries, cur db.Assignment, req api.AssignmentRequest) (string, error) {
	title, goal, a, err := checkCampaign(req)
	if err != nil {
		return "", err
	}
	of, err := q.CampaignHas(ctx, cur.ID)
	if err != nil {
		return "", err
	}
	// Its Class may have been deleted, which leaves none.
	if len(req.PersonIDs) > 0 || len(req.ClassIDs) > 1 || len(req.ClassIDs) == 1 && req.ClassIDs[0] != of.ClassID || len(req.ClassIDs) == 0 && of.ClassID != 0 {
		return "", ErrCampaignClass
	}
	rows, err := q.ListCampaignCourses(ctx)
	if err != nil {
		return "", err
	}
	var have []string
	for _, r := range rows {
		if r.AssignmentID == cur.ID {
			have = append(have, r.Slug)
		}
	}
	if len(req.Courses) < len(have) || !slices.Equal(req.Courses[:len(have)], have) {
		return "", ErrCampaignOrder
	}
	added := req.Courses[len(have):]
	if len(added) > 0 && of.Completed {
		return "", ErrCampaignEarned
	}
	if err := addCampaignCourses(ctx, q, cur.ID, have, added); err != nil {
		return "", err
	}
	if n, err := q.UpdateCampaign(ctx, db.UpdateCampaignParams{ID: cur.ID, Title: title, Goal: goal, OpensOn: a.opens, ClosesOn: a.closes, DueOn: a.dueDate}); err != nil || n == 0 {
		return "", cmp.Or(err, ErrNoAssignment)
	}
	var did []string
	if title != cur.Title {
		did = append(did, "title")
	}
	if goal != cur.Goal {
		did = append(did, "goal")
	}
	did = append(did, daysChanged(cur, a)...)
	for _, slug := range added {
		did = append(did, "added "+slug)
	}
	return whatChanged(did), nil
}

// receiptsAtCreation keeps, in the transaction that makes Campaign id of the Courses slugs for Class class, the
// receipt of each current member who already completed every Course. A failure fails the creation, so no
// Campaign is made without the receipts its members earned. One projection serves every member, so the reads do not
// grow with the Class; a new Campaign has no openings yet.
func receiptsAtCreation(ctx context.Context, q *db.Queries, id, class int64, slugs []string) error {
	members, err := q.ClassMemberIDs(ctx, class)
	if err != nil || len(members) == 0 {
		return err
	}
	proj, err := project(ctx, q, 0, localDay())
	if err != nil {
		return err
	}
	for _, m := range members {
		if err := keepReceipt(ctx, q, m, id, slugs, proj.campaignOf(m, slugs, nil)); err != nil {
			return err
		}
	}
	return nil
}

// localDay is Guildhall's local day, as YYYY-MM-DD.
func localDay() string { return time.Now().Local().Format(time.DateOnly) }

// recordReceipts keeps a completion receipt for each Campaign reaching person through a Class of theirs that they
// have completed and hold none of yet: every Course passed on the release they are on.
// It runs as a Course is satisfied and at joins, so completion never waits for the person to read Home.
func recordReceipts(ctx context.Context, q *db.Queries, person int64, today string) error {
	asgs, err := q.PersonAssignments(ctx, person)
	if err != nil {
		return err
	}
	var ids []int64
	for _, r := range asgs {
		if r.Kind == "campaign" {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	kept, err := readCampaignReceipts(ctx, q, person)
	if err != nil {
		return err
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { return kept[[2]int64{person, id}] != nil })
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.CampaignCoursesOf(ctx, db.CampaignCoursesOfParams{PersonID: person, Ids: db.In(ids)})
	if err != nil || len(rows) == 0 {
		return err
	}
	proj, err := project(ctx, q, person, today)
	if err != nil {
		return err
	}
	opens, err := q.CampaignOpensOf(ctx, db.CampaignOpensOfParams{PersonID: person, Ids: db.In(ids)})
	if err != nil {
		return err
	}
	slugs := map[int64][]string{}
	for _, s := range rows {
		slugs[s.AssignmentID] = append(slugs[s.AssignmentID], s.Slug)
	}
	for _, id := range slices.Sorted(maps.Keys(slugs)) {
		in := slugs[id]
		if err := keepReceipt(ctx, q, person, id, in, proj.campaignOf(person, in, openingsIn(opens, id))); err != nil {
			return err
		}
	}
	return nil
}

// keepReceipt keeps person's completion receipt of Campaign id, of the Courses slugs in order, when prog says they
// completed it. The write checks again that the Campaign reaches them and that each
// version is a release of its Course, so a move committed meanwhile writes nothing, and a
// receipt kept already, by a concurrent result or an earlier stay in the Class, is never written twice.
func keepReceipt(ctx context.Context, q *db.Queries, person, id int64, slugs []string, prog campaignProgress) error {
	if !prog.complete {
		return nil
	}
	return q.Atomic(ctx, func(q *db.Queries) error {
		steps, err := q.CampaignCoursesOf(ctx, db.CampaignCoursesOfParams{PersonID: person, Ids: db.In([]int64{id})})
		if err != nil || !slices.EqualFunc(steps, slugs, func(s db.CampaignCoursesOfRow, slug string) bool { return s.Slug == slug }) {
			return err
		}
		for i, slug := range slugs {
			if f, err := q.GetCourse(ctx, prog.versions[i]); errors.Is(err, sql.ErrNoRows) {
				return nil
			} else if err != nil || f.Slug != slug || !f.ApprovedAt.Valid || f.Style == "exam" {
				return err
			}
		}
		receipt, err := q.AddCampaignReceipt(ctx, db.AddCampaignReceiptParams{PersonID: person, AssignmentID: id})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		for i, slug := range slugs {
			if err := q.AddCampaignReceiptCourse(ctx, db.AddCampaignReceiptCourseParams{ReceiptID: receipt, Position: int32(i + 1), Slug: slug, CourseID: prog.versions[i]}); err != nil {
				return err
			}
		}
		return nil
	})
}

// openingsIn are the openings of Campaign id among rows.
func openingsIn(rows []db.CampaignOpensOfRow, id int64) []campaignOpening {
	var out []campaignOpening
	for _, o := range rows {
		if o.AssignmentID == id {
			out = append(out, campaignOpening{int(o.Position), o.Prereqs})
		}
	}
	return out
}

// campaignSteps reads the Courses of the person's Campaigns and what each opens to them, each opened Course granted
// as an Assignment of it with the Campaign's window. A Course at position k opens when every Course before it reads
// passed with clear sync on its current version, which records the opening with those versions, or when such an
// opening is recorded for exactly the current versions. What counts is read from the one standing, so the
// projection is read once here and kept for the caller.
func (a *access) campaignSteps(ctx context.Context, q *db.Queries, record bool) error {
	var ids []int64
	byID := map[int64]db.Assignment{}
	for _, r := range a.assignments {
		if r.Kind == "campaign" {
			ids = append(ids, r.ID)
			byID[r.ID] = r
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.CampaignCoursesOf(ctx, db.CampaignCoursesOfParams{PersonID: a.v.ID, Ids: db.In(ids)})
	if err != nil || len(rows) == 0 {
		return err
	}
	if a.proj, err = project(ctx, q, a.v.ID, a.v.Today); err != nil {
		return err
	}
	opens, err := q.CampaignOpensOf(ctx, db.CampaignOpensOfParams{PersonID: a.v.ID, Ids: db.In(ids)})
	if err != nil {
		return err
	}
	var kept campaignReceipts
	if record {
		if kept, err = readCampaignReceipts(ctx, q, a.v.ID); err != nil {
			return err
		}
	}
	slugs := map[int64][]string{}
	for _, s := range rows {
		a.stays[s.AssignmentID] = s.Stay
		a.steps[s.AssignmentID] = append(a.steps[s.AssignmentID], campaignStep{position: int(s.Position), slug: s.Slug})
		slugs[s.AssignmentID] = append(slugs[s.AssignmentID], s.Slug)
	}
	refresh := false
	for _, id := range slices.Sorted(maps.Keys(slugs)) {
		in := slugs[id]
		p := a.proj.campaignOf(a.v.ID, in, openingsIn(opens, id))
		if record {
			if p.complete && kept[[2]int64{a.v.ID, id}] == nil {
				// The first read that finds it complete keeps the receipt, if no standing check or join did.
				if err := keepReceipt(ctx, q, a.v.ID, id, in, p); err != nil {
					return err
				}
				refresh = true // A concurrent check may have kept the receipt first.
			}
			for _, o := range p.record {
				if err := q.RecordCampaignOpen(ctx, db.RecordCampaignOpenParams{PersonID: a.v.ID, AssignmentID: id,
					Position: int32(o.position), Prereqs: o.prereqs}); err != nil {
					return err
				}
			}
		}
		a.progress[id] = p
		r := byID[id]
		for i := range a.steps[id] {
			st := &a.steps[id][i]
			st.granted = p.open[i]
			if st.granted {
				a.campaigns[st.slug] = append(a.campaigns[st.slug], r)
				a.grant("course", st.slug, r)
			}
		}
	}
	if refresh {
		if kept, err = readCampaignReceipts(ctx, q, a.v.ID); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if r := kept[[2]int64{a.v.ID, id}]; r != nil {
			a.receipts[id] = r
		}
	}
	return nil
}

// campaignsOf are the person's Campaigns that open the Course slug to them, with its place in each.
func (a *access) campaignsOf(slug string) (out []api.CourseCampaign) {
	for _, r := range a.campaigns[slug] {
		steps := a.steps[r.ID]
		i := slices.IndexFunc(steps, func(s campaignStep) bool { return s.slug == slug })
		out = append(out, api.CourseCampaign{ID: r.ID, Title: r.Title, Position: i + 1, Courses: len(steps)})
	}
	return out
}

// stepEvidence is what a person's standing in one Course of a Campaign says to the Campaign.
type stepEvidence struct {
	ordinary bool  // a Course or a CTF, live or started by them, which a Campaign may open: never an Exam
	retired  bool  // its Course is retired and they did not start it
	clear    bool  // it reads passed
	version  int64 // the release they are on
	earlier  bool  // worked on a prior version, but has not started this one
}

// campaignOpening is a recorded opening of the Course at position, with the versions of the Courses before it, in
// order, that read passed when it opened.
type campaignOpening struct {
	position int
	prereqs  []int64
}

// campaignProgress is how far a person is in one Campaign.
type campaignProgress struct {
	open    []bool            // by position from 1, whether the Campaign opens the Course to them
	counts  []bool            // by position from 1, whether the Course counts for them
	done    int               // how many of its Courses count, in any order
	waiting string            // why the Course it waits on does not count though a result of it may, empty when none
	record  []campaignOpening // openings made by this read, to record
	// complete is true when every Course reads passed on versions, its current versions in order: the
	// person has completed the Campaign, and a receipt is kept of it.
	complete bool
	versions []int64
}

// progressOf is a Campaign's progress from its Courses' evidence, in order, and the openings recorded before.
// Credit and opening are kept apart. The Course at position k opens when the one before it is open and either every
// Course before it reads clear (an opening, recorded with their versions) or an opening is recorded for exactly their
// current versions. A Course counts when it reads clear, and counting never opens a Course. Only the first unmet Course
// says why it waits.
func progressOf(steps []stepEvidence, recorded []campaignOpening) campaignProgress {
	p := campaignProgress{open: make([]bool, len(steps)), counts: make([]bool, len(steps))}
	versions := make([]int64, len(steps))
	for i, s := range steps {
		versions[i] = s.version
	}
	matches := func(o campaignOpening) bool {
		return o.position >= 2 && o.position <= len(steps) && slices.Equal(o.prereqs, versions[:o.position-1])
	}
	p.versions = versions
	clearBefore := true
	for i, s := range steps {
		if i == 0 {
			p.open[i] = s.ordinary
		} else if p.open[i-1] && s.ordinary {
			stored := slices.ContainsFunc(recorded, func(o campaignOpening) bool { return o.position == i+1 && matches(o) })
			p.open[i] = clearBefore || stored
			if clearBefore && !stored {
				p.record = append(p.record, campaignOpening{i + 1, slices.Clone(versions[:i])})
			}
		}
		clearBefore = clearBefore && s.ordinary && s.clear
	}
	p.complete = len(steps) > 0 && clearBefore
	for i, s := range steps {
		// Credit follows this version alone. Opening a later Course still needs the whole prefix.
		p.counts[i] = s.ordinary && s.clear
		if p.counts[i] {
			p.done++
		}
	}
	for i, s := range steps {
		if p.counts[i] {
			continue
		}
		n := i + 1
		// A later Course opened on another version of this one: it changed since it counted for them.
		changed := slices.ContainsFunc(recorded, func(o campaignOpening) bool {
			return o.position > n && len(o.prereqs) >= n && o.prereqs[i] != s.version
		})
		switch {
		case s.retired:
			p.waiting = fmt.Sprintf("Course %d was retired with no Approved version in its place, so this Campaign cannot open it or the Courses after it. Your work is kept; ask your Instructor.", n)
		case !s.ordinary:
			p.waiting = fmt.Sprintf("Course %d became an Exam, so this Campaign cannot open it or the Courses after it. Ask your Instructor.", n)
		case changed || s.earlier:
			p.waiting = fmt.Sprintf("Course %d has a new version. Continue there. Work on earlier versions is kept and unchanged Courses still count.", n)
		}
		break
	}
	return p
}

// campaignOf is how far the person is in a Campaign of the Courses slugs, in order, with the openings recorded for
// them in it. It records none: the openings it would make are in its record, for Home's read alone.
func (p *projection) campaignOf(person int64, slugs []string, recorded []campaignOpening) campaignProgress {
	var ev []stepEvidence
	for _, slug := range slugs {
		ev = append(ev, p.stepEvidence(person, slug))
	}
	return progressOf(ev, recorded)
}

// campaignView is the person's progress prog in a Campaign of the Courses steps, as Home shows it and staff see it:
// each Course in order, locked while the Campaign does not open it, and named, with the person's standing and the
// version it measures, when title says the viewer may see it. It reads passed when every Course counts.
//
// A kept receipt makes it read passed, with the receipt and no reason to wait, whatever its Courses read now:
// a later Approval or retirement never withdraws a completion.
func (p *projection) campaignView(person int64, steps []campaignStep, prog campaignProgress, receipt *api.CampaignReceipt, title func(slug string) (string, bool)) api.CampaignProgress {
	out := api.CampaignProgress{StepsDone: prog.done, Waiting: prog.waiting, Steps: []api.CampaignStep{}, Receipt: receipt}
	for _, s := range steps {
		st := api.CampaignStep{Position: s.position, Locked: !s.granted}
		if t, ok := title(s.slug); ok {
			m := p.measure(taker{person, s.slug}, 0)
			st.Slug, st.Title, st.Style, st.Status, st.Version = s.slug, t, m.version.Style, m.Status, m.version.Version
		}
		out.Steps = append(out.Steps, st)
	}
	if prog.complete || receipt != nil {
		out.Status = "passed"
	}
	if receipt != nil {
		out.Waiting = ""
	}
	return out
}

// campaignGap alerts staff when the Course at position of a Campaign, its face face, is retired: it stays required, and
// the Campaign opens it only to who started it. Empty when it is not.
func campaignGap(face db.Course, position int, title string) string {
	if face.ID == 0 || face.Status != "approved" {
		return fmt.Sprintf("Course %d, %s, is retired. It is still required: only who started it can finish this Campaign, until a new release of it is published. Completed receipts stay.", position, title)
	}
	return ""
}

// campaignReceipts are the receipts kept, by person and Campaign.
type campaignReceipts map[[2]int64]*api.CampaignReceipt

// readCampaignReceipts reads one person's receipts, or everyone's when person is 0, for staff.
func readCampaignReceipts(ctx context.Context, q *db.Queries, person int64) (campaignReceipts, error) {
	rows, err := q.ListCampaignReceipts(ctx, sql.NullInt64{Int64: person, Valid: person != 0})
	out := campaignReceipts{}
	for _, r := range rows {
		k := [2]int64{r.PersonID, r.AssignmentID}
		if out[k] == nil {
			out[k] = &api.CampaignReceipt{CompletedAt: r.CompletedAt.Time, Versions: []int{}}
		}
		if r.Version != 0 {
			out[k].Versions = append(out[k].Versions, int(r.Version))
		}
	}
	return out, err
}

// campaignOpenings are the openings recorded in every Campaign, by person and Campaign, read once for staff.
type campaignOpenings map[[2]int64][]campaignOpening

func readCampaignOpenings(ctx context.Context, q *db.Queries) (campaignOpenings, error) {
	rows, err := q.ListCampaignOpens(ctx)
	out := campaignOpenings{}
	for _, o := range rows {
		k := [2]int64{o.PersonID, o.AssignmentID}
		out[k] = append(out[k], campaignOpening{int(o.Position), o.Prereqs})
	}
	return out, err
}

// staffCampaign is a member's progress in Campaign r of the Courses slugs, in order, as their Home shows it on today
// but with every Course named (title), from the openings recorded for them: staff's read records nothing.
func (p *projection) staffCampaign(person int64, r db.Assignment, slugs []string, opens campaignOpenings, receipts campaignReceipts, title func(string) string, today string) api.CampaignProgress {
	prog := p.campaignOf(person, slugs, opens[[2]int64{person, r.ID}])
	steps := make([]campaignStep, len(slugs))
	for i, slug := range slugs {
		steps[i] = campaignStep{position: i + 1, slug: slug, granted: prog.open[i]}
	}
	receipt := receipts[[2]int64{person, r.ID}]
	out := p.campaignView(person, steps, prog, receipt, func(slug string) (string, bool) { return title(slug), true })
	out.ID = r.ID
	out.OpensLater = dayOf(r.OpensOn) > today
	due := dayOf(r.DueOn)
	out.PastDue = due != "" && due < today && prog.done < len(slugs) && receipt == nil
	return out
}

// stepEvidence is what the person's standing in the Course slug says to a Campaign: nothing when it is an
// Exam. It reads clear once the standing reads passed.
func (p *projection) stepEvidence(person int64, slug string) stepEvidence {
	k := taker{person, slug}
	v, ok := p.release(k)
	if ok && p.gone(k, v) {
		return stepEvidence{retired: true}
	}
	if !ok || v.Style == "exam" {
		return stepEvidence{}
	}
	st := p.measure(k, 0).CourseStanding
	return stepEvidence{ordinary: true, version: v.ID, earlier: st.Status == "not_started" && p.worked[k], clear: st.Status == "passed"}
}
