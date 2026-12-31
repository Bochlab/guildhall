package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// taker is one person in one Course, by its slug.
type taker struct {
	person int64
	slug   string
}

// CourseTrainees lists everyone taking the Course of version id, by email, with how far each is on today.
func (c *Catalog) CourseTrainees(ctx context.Context, id int64, today string) ([]api.CourseTrainee, error) {
	q := db.Or(ctx, c.pool)
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return nil, db.NoRow(err, ErrNoCourse)
	}
	p, err := project(ctx, q, 0, today)
	if err != nil {
		return nil, err
	}
	v := p.versionFor(co)
	people, err := q.ListPeople(ctx)
	if err != nil {
		return nil, err
	}
	class, err := classNames(ctx, q)
	if err != nil {
		return nil, err
	}
	in, err := readMembers(ctx, q)
	if err != nil {
		return nil, err
	}
	out := []api.CourseTrainee{}
	for _, x := range people {
		k := taker{x.ID, co.Slug}
		if x.Deleting || !p.taking(k) {
			continue
		}
		m := p.staff(x.ID, v)
		t := api.CourseTrainee{ID: x.ID, Email: x.Email, Name: x.Name, Avatar: x.Avatar, Classes: in.names(x.ID, class), Assigned: len(p.reach[k]) > 0, CourseStanding: m.CourseStanding,
			Version: m.version.Version}
		if a, ok := p.work(x.ID, m.version, m.sitting); ok { // the measured version's (and sitting's) work alone
			t.Attempts = int(a.Attempts)
			if a.LastAt.Valid {
				t.LastActivity = &a.LastAt.Time
			}
		}
		// A pass is activity too, should the Attempt that made it be older than the person's last Range.
		if t.PassedAt != nil && (t.LastActivity == nil || t.PassedAt.After(*t.LastActivity)) {
			t.LastActivity = t.PassedAt
		}
		out = append(out, t)
	}
	return out, nil
}

// classNames maps each Class's ID to its name.
func classNames(ctx context.Context, q *db.Queries) (map[int64]string, error) {
	rows, err := q.ListClasses(ctx)
	out := map[int64]string{}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// TraineeAttempts returns every Attempt the person made in the Course of version id, with what each Check expected
// and found. It holds the answers, seeded flags, and commands, so it is for staff only.
func (c *Catalog) TraineeAttempts(ctx context.Context, id, personID int64, today string) (api.TraineeAttempts, error) {
	q := db.Or(ctx, c.pool)
	var out api.TraineeAttempts
	co, err := q.GetCourse(ctx, id)
	if err != nil {
		return out, db.NoRow(err, ErrNoCourse)
	}
	who, err := q.GetPerson(ctx, personID)
	if err != nil {
		return out, db.NoRow(err, ErrNoMember)
	}
	out, err = attemptsOf(ctx, q, co, who, false, func(db.Attempt) bool { return true })
	if err != nil {
		return out, err
	}
	p, err := project(ctx, q, personID, today)
	if err != nil {
		return out, err
	}
	m := p.staff(personID, p.versionFor(co))
	out.Standing = m.CourseStanding
	out.MeasuredID, out.MeasuredVersion = m.version.ID, m.version.Version
	if out.Activities, err = c.activitiesOf(ctx, q, m, personID); err != nil {
		return out, err
	}
	out.Sittings = []api.TraineeSitting{}
	if m.version.Style == "exam" {
		ids := []int64{}
		for key := range p.sits {
			if key[1] == personID && p.asg[key[0]].Slug == co.Slug {
				ids = append(ids, key[0])
			}
		}
		for _, a := range p.reach[taker{personID, co.Slug}] {
			if !slices.Contains(ids, a.ID) {
				ids = append(ids, a.ID)
			}
		}
		slices.SortFunc(ids, func(a, b int64) int { return cmp.Compare(b, a) })
		for _, id := range ids {
			s := p.sits[[2]int64{id, personID}]
			ts := api.TraineeSitting{AssignmentID: id, Version: p.byID[s.CourseID].Version, Current: id == m.sitting, Ended: s.Ended, Result: s.Result, SignedBy: s.SignedBy}
			for _, n := range s.Submits {
				ts.Submits += n
			}
			if s.Result != "" {
				at := s.SignedAt
				ts.SignedAt = &at
			}
			out.Sittings = append(out.Sittings, ts)
		}
	}
	// Each unit's mark is of the measured version alone; the first pass of it ever, which made its XP, is history.
	for i, u := range out.Units {
		out.Units[i].EarnedAt, out.Units[i].PassedAt = u.PassedAt, nil
		if mk, ok := m.unit(u.Key); ok && mk.satisfied {
			at := mk.at
			out.Units[i].PassedAt = &at
		}
	}
	return out, hintUses(ctx, q, personID, m.version, out.Units)
}

// activitiesOf is the units of the measured version m played as activities, in package order, each with whether it
// counts and is satisfied, and a quiz's submissions in the person's registration with its best score. A page only to
// read, or one only to watch that counts nothing, is not one; a version with no package has none.
func (c *Catalog) activitiesOf(ctx context.Context, q *db.Queries, m measure, personID int64) ([]api.TraineeActivity, error) {
	out := []api.TraineeActivity{}
	pk, err := q.GetCoursePackage(ctx, m.version.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	var man Manifest
	if err := json.Unmarshal(pk.Manifest, &man); err != nil {
		return nil, err
	}
	scores, err := q.PersonQuizScores(ctx, db.PersonQuizScoresParams{CourseID: m.version.ID, PersonID: personID, Sitting: m.sitting})
	if err != nil {
		return nil, err
	}
	var labels, titles map[int]string
	for _, au := range man.AUs {
		mk, counted := m.unitAt(au.Index)
		if au.Kind == KindRange || (!counted && au.Kind == KindPage) {
			continue
		}
		if labels == nil {
			labels, titles = c.auNames(ctx, q, m.version.ID)
		}
		a := api.TraineeActivity{Key: labels[au.Index], Title: cmp.Or(titles[au.Index], labels[au.Index]), Kind: au.Kind, Counted: counted, Satisfied: mk.satisfied}
		if mk.satisfied && !mk.at.IsZero() {
			at := mk.at
			a.SatisfiedAt = &at
		}
		for _, s := range scores {
			if int(s.AuIndex) == au.Index {
				a.Submissions = int(s.Submissions)
				if s.Best >= 0 {
					best := int(math.Round(s.Best * 100))
					a.Best = &best
				}
			}
		}
		out = append(out, a)
	}
	return out, nil
}

// attemptsOf is every Attempt person who made in the Course co that keep keeps, by Range Unit.
func attemptsOf(ctx context.Context, q *db.Queries, co db.Course, who db.Person, bound bool, keep func(db.Attempt) bool) (api.TraineeAttempts, error) {
	personID := who.ID
	out := api.TraineeAttempts{Email: who.Email, Avatar: who.Avatar, Units: []api.TraineeUnit{}}
	courses, err := q.ListCourses(ctx)
	if err != nil {
		return out, err
	}
	version := map[int64]db.Course{}
	for _, v := range courses {
		version[v.ID] = v
	}
	// The units in the order of the version a Trainee sees now, or of this one if none was approved or it is bound
	// to this one, as a sitting of an Exam is.
	face := co
	if f, ok := latestApproved(courses, courseFace)[co.Slug]; ok && !bound {
		face = f
	}
	us, err := rangeUnits(face.Units)
	if err != nil {
		return out, err
	}
	index := map[string]int{}
	unit := func(key, title string) *api.TraineeUnit {
		i, ok := index[key]
		if !ok {
			i = len(out.Units)
			index[key] = i
			out.Units = append(out.Units, api.TraineeUnit{Key: key, Title: title, Attempts: []api.StaffAttempt{}})
		}
		return &out.Units[i]
	}
	for _, u := range us {
		unit(u.Key, u.Title)
	}
	passes, err := q.ListUnitPasses(ctx, personID)
	if err != nil {
		return out, err
	}
	rows, err := q.ListAttempts(ctx, db.ListAttemptsParams{PersonID: personID, Course: co.Slug})
	if err != nil {
		return out, err
	}
	for _, x := range rows {
		if !keep(x.Attempt) {
			continue
		}
		v := version[x.Attempt.CourseID]
		def, err := FindUnit(v.Units, x.Attempt.Unit)
		if err != nil {
			return out, fmt.Errorf("Course %s v%d: %w", v.Slug, v.Version, err)
		}
		at, err := staffAttempt(x, v.Version, def)
		if err != nil {
			return out, err
		}
		u := unit(def.Key, def.Title)
		u.Attempts = append(u.Attempts, at)
	}
	for _, x := range passes {
		if i, ok := index[x.Unit]; ok && x.Course == co.Slug {
			out.Units[i].PassedAt = &x.PassedAt.Time
		}
	}
	return out, nil
}

// staffAttempt puts each Check of the unit def beside its result in the Attempt x.
func staffAttempt(x db.ListAttemptsRow, version int32, def api.CourseUnit) (api.StaffAttempt, error) {
	a := x.Attempt
	out := api.StaffAttempt{ID: a.ID, Note: a.Note, GivenBack: a.GivenBack, CreatedAt: a.CreatedAt.Time, Points: int(a.Points), Total: int(a.Total), Passed: a.Passed, CourseVersion: version,
		Sitting: a.AssignmentID.Int64, Results: []api.StaffCheckResult{}}
	if x.Earned {
		out.XP = int(a.Xp)
	}
	if a.GradedAt.Valid {
		out.GradedAt = &a.GradedAt.Time
	}
	var results []api.CheckResult
	var answers map[string]string
	if err := json.Unmarshal(a.Results, &results); err != nil {
		return out, err
	}
	if err := json.Unmarshal(a.Answers, &answers); err != nil {
		return out, err
	}
	for _, r := range results {
		s := api.StaffCheckResult{Key: r.Key, Passed: r.Passed, Reason: r.Reason}
		if i := slices.IndexFunc(def.Checks, func(k api.Check) bool { return k.Key == r.Key }); i >= 0 {
			k := def.Checks[i]
			s.Kind, s.Description, s.Points, s.Expect, s.Required = k.Kind, k.Description, k.Points, cmp.Or(k.Expect, "match"), k.Required
			switch k.Kind {
			case "flag":
				s.Expected, s.Found = k.Answer, answers[k.Key]
			case "seeded_flag":
				s.Expected, s.Found = r.Expected, answers[k.Key]
			case "state":
				s.Expected, s.Found, s.VM, s.Command = "exit 0", r.Found, k.VM, k.Command
				if k.Output != "" {
					s.Expected += "\n" + k.Output
				}
			case "events":
				s.Found, s.VM = r.Found, k.VM
				s.Expected = k.Source
				if k.EventID != 0 {
					s.Expected += fmt.Sprintf(" event %d", k.EventID)
				}
				s.Expected += " matching " + k.Pattern
			}
		}
		out.Results = append(out.Results, s)
		for _, t := range r.Interrupted {
			if !slices.Contains(out.Interrupted, t) {
				out.Interrupted = append(out.Interrupted, t)
			}
		}
	}
	return out, nil
}

// ClassProgress returns the Class id's members against what the Class was assigned, on today: how far each is in a Course,
// whoever else asks for it too, and past due by this Class's days alone. Nothing of their other Classes is on it.
func (c *Catalog) ClassProgress(ctx context.Context, viewer db.Person, id int64, today string) (api.ClassProgress, error) {
	q := db.Or(ctx, c.pool)
	co, err := getClass(ctx, q, id)
	if err != nil {
		return api.ClassProgress{}, err
	}
	t, err := readTeachers(ctx, q)
	if err != nil {
		return api.ClassProgress{}, err
	}
	out := api.ClassProgress{ID: co.ID, Name: co.Name, Yours: t.choose(viewer, co.ID), Instructors: t.of(co.ID), Campaigns: []api.ClassCampaign{}, Courses: []api.ClassCourse{}, Members: []api.ClassMemberProgress{}}
	ms, err := q.ListClassMembers(ctx)
	if err != nil {
		return out, err
	}
	p, err := project(ctx, q, 0, today)
	if err != nil {
		return out, err
	}
	xp, err := q.ListXP(ctx, db.ListXPParams(db.Who(0)))
	if err != nil {
		return out, err
	}
	xpOf := map[int64]int{}
	for _, x := range xp {
		xpOf[x.PersonID] = int(x.Xp)
	}
	named, err := q.ListAssignmentClasses(ctx)
	if err != nil {
		return out, err
	}
	var asks []db.Assignment                 // the Assignments naming the Class
	assigned := map[string][]db.Assignment{} // by Course, those of this Class
	var campaigns []db.Assignment            // the Campaigns naming it
	for _, n := range named {
		a, ok := p.asg[n.AssignmentID]
		if !ok || n.ID != id {
			continue // another Class's, or made since
		}
		asks = append(asks, a)
		switch a.Kind {
		case "course":
			assigned[a.Slug] = append(assigned[a.Slug], a)
		case "campaign":
			campaigns = append(campaigns, a)
		}
	}
	reached, err := q.ListAssignmentPeople(ctx)
	if err != nil {
		return out, err
	}
	all := map[int64][]db.Assignment{} // by person, every Assignment that reaches them
	for _, x := range reached {
		if a, ok := p.asg[x.AssignmentID]; ok {
			all[x.ID] = append(all[x.ID], a)
		}
	}
	slices.SortFunc(campaigns, func(a, b db.Assignment) int { return cmp.Compare(a.ID, b.ID) })
	// Each Campaign as its members' Home shows it, from one read of its Courses and of every recorded opening.
	slugs := map[int64][]string{}
	var opens campaignOpenings
	var receipts campaignReceipts
	var portfolios map[[2]int64]string
	f := faces{course: p.face}
	steps, err := q.ListCampaignCourses(ctx)
	if err != nil {
		return out, err
	}
	for _, s := range steps {
		slugs[s.AssignmentID] = append(slugs[s.AssignmentID], s.Slug)
	}
	if len(campaigns) > 0 {
		if opens, err = readCampaignOpenings(ctx, q); err != nil {
			return out, err
		}
		if receipts, err = readCampaignReceipts(ctx, q, 0); err != nil {
			return out, err
		}
		if out.Yours {
			rows, err := q.ClassPortfolioMarks(ctx, db.ClassPortfolioMarksParams{ClassID: id, Admin: viewer.IsAdmin, Viewer: viewer.ID})
			if err != nil {
				return out, err
			}
			portfolios = make(map[[2]int64]string, len(rows))
			for _, row := range rows {
				var mark struct{ Released bool }
				if err := json.Unmarshal([]byte(row.Mark), &mark); err != nil {
					return out, err
				}
				status := "submitted"
				if mark.Released {
					status = "released"
				}
				portfolios[[2]int64{row.PersonID, row.AssignmentID}] = status
			}
		}
		// Removal cascades to the steps. Never show a removed Campaign as 0/0 finished.
		campaigns = slices.DeleteFunc(campaigns, func(r db.Assignment) bool { return len(slugs[r.ID]) == 0 })
	}
	for _, r := range campaigns {
		c := api.ClassCampaign{ID: r.ID, Title: r.Title, Steps: []api.CampaignStep{}, OpensOn: dayOf(r.OpensOn), ClosesOn: dayOf(r.ClosesOn), DueOn: dayOf(r.DueOn)}
		c.Open = open(c.OpensOn, c.ClosesOn, today)
		for i, slug := range slugs[r.ID] {
			c.Steps = append(c.Steps, api.CampaignStep{Position: i + 1, Slug: slug, Title: f.titleOf(slug)})
		}
		out.Campaigns = append(out.Campaigns, c)
	}
	held, err := q.ListHeldRanges(ctx)
	if err != nil {
		return out, err
	}
	settings, err := q.GetSettings(ctx)
	if err != nil {
		return out, err
	}
	yours, err := ReachedRanges(ctx, q, viewer, 0)
	if err != nil {
		return out, err
	}
	asked := func(by []db.Assignment, h db.ListHeldRangesRow) bool {
		return slices.ContainsFunc(by, func(a db.Assignment) bool { return launchedFor(h, a, slugs[a.ID]) })
	}
	cols := map[string]bool{} // the Courses assigned to the Class, and those of its Campaigns someone began
	for slug := range assigned {
		cols[slug] = false
	}
	for _, r := range campaigns {
		for _, slug := range slugs[r.ID] {
			cols[slug] = false
		}
	}
	for _, m := range ms {
		if m.ClassID != id || m.Deleting {
			continue
		}
		row := api.ClassMemberProgress{ID: m.ID, Email: m.Email, Avatar: m.Avatar, XP: xpOf[m.ID], Courses: map[string]api.CourseStanding{}, Campaigns: []api.CampaignProgress{}, Ranges: []api.AssignedRange{}}
		for _, h := range held {
			// One that only another Assignment asks for, by name or through another Class, is not this Class's.
			if h.PersonID == m.ID && yours(h.ID) && (asked(asks, h) || !asked(all[m.ID], h)) {
				row.Ranges = append(row.Ranges, f.heldRange(h, true, settings.RangeLifetimeOn))
			}
		}
		for _, r := range campaigns {
			progress := p.staffCampaign(m.ID, r, slugs[r.ID], opens, receipts, f.titleOf, today)
			progress.Portfolio = portfolios[[2]int64{m.ID, r.ID}]
			row.Campaigns = append(row.Campaigns, progress)
		}
		for slug := range cols {
			if k := (taker{m.ID, slug}); p.taking(k) {
				st, err := p.inReview(k, assigned[slug])
				if err != nil {
					return out, err
				}
				row.Courses[slug] = st
				cols[slug] = true
			}
		}
		out.Members = append(out.Members, row)
	}
	for slug, taken := range cols {
		if f := p.face[slug]; taken {
			out.Courses = append(out.Courses, api.ClassCourse{Slug: slug, Title: cmp.Or(f.Title, slug), Units: len(p.units(f)), Assigned: len(assigned[slug]) > 0})
		}
	}
	slices.SortFunc(out.Courses, func(a, b api.ClassCourse) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.Slug, b.Slug))
	})
	return out, nil
}
