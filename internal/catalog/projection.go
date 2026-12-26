package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// The one standing. Every read that shows how far a person is in a Course, staff progress, the person
// read, the Class grid, Assignments, Home and Next, the Learn list and the Course page, measures it here, from
// Guildhall's own records.
//
// A person is measured on one release of the Course (release): the one they started, else the one their Assignment
// gives, else its face (the active Approved version, else the one approved last); for an Exam the one their sitting is
// taken on, or for staff any version they ask for. Its counted units
// are those whose effective moveOn is not NotApplicable, as that version's frozen package says. A counted unit is
// satisfied by its registration's progress (cmi5.Progress), by a committed graded pass on that exact version, or, in an
// Exam, by that very sitting signed off passed. Started and activity are that version's work alone: its Attempts and
// launches, a sitting on it. A new release moves nobody (MoveCourse does); lifetime XP and unit passes stay history of
// their own.

// pvu names a person's unit of a Course version; pvs a person's registration of a version and sitting.
type pvu struct {
	person, course int64
	unit           string
}

type pvs struct{ person, course, sitting int64 }

// unitMark is one counted unit of a version, and once measured whether the person satisfied it, and when.
type unitMark struct {
	key, kind string
	index     int // the AU's index in the package; -1 for a version with no package
	satisfied bool
	at        time.Time
}

// measure is one person's standing in one Course.
type measure struct {
	version db.Course
	sitting int64
	units   []unitMark
	api.CourseStanding
}

// projection holds what the standing is measured from, read once per request; a version's package is read when
// first measured.
type projection struct {
	ctx      context.Context
	q        *db.Queries
	today    string
	byID     map[int64]db.Course
	face     map[string]db.Course
	given    map[taker]int64 // the release each person started or was given
	started  map[taker]bool  // and whether they started it
	counted  map[int64][]unitMark
	passes   map[pvu]time.Time
	regs     map[pvs]db.ListRegistrationStandingsRow
	activity map[[3]int64]db.ListVersionActivityRow // by person, version and sitting (0 outside an Exam)
	worked   map[taker]bool                         // history: a lifetime pass, or work on any version
	reach    map[taker][]db.Assignment
	asg      map[int64]db.Assignment
	sits     map[[2]int64]Sitting
}

// project reads everything the standing is measured from: of one person, or everyone when person is 0.
func project(ctx context.Context, q *db.Queries, person int64, today string) (*projection, error) {
	who := db.Who(person)
	courses, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	p := &projection{ctx: ctx, q: q, today: today, byID: map[int64]db.Course{}, face: latestApproved(courses, courseFace), given: map[taker]int64{}, started: map[taker]bool{}, counted: map[int64][]unitMark{},
		passes: map[pvu]time.Time{}, regs: map[pvs]db.ListRegistrationStandingsRow{},
		activity: map[[3]int64]db.ListVersionActivityRow{}, worked: map[taker]bool{}, reach: map[taker][]db.Assignment{}, asg: map[int64]db.Assignment{}}
	for _, c := range courses {
		p.byID[c.ID] = c
	}
	releases, err := q.ListPersonReleases(ctx, db.ListPersonReleasesParams{FromPerson: who.FromPerson, ToPerson: who.ToPerson, Today: today})
	if err != nil {
		return nil, err
	}
	for _, x := range releases {
		k := taker{x.PersonID, x.Slug}
		p.given[k], p.started[k] = x.CourseID, x.Rule == ruleStarted
	}
	passes, err := q.ListVersionPasses(ctx, db.ListVersionPassesParams(who))
	if err != nil {
		return nil, err
	}
	for _, x := range passes {
		p.passes[pvu{x.PersonID, x.CourseID, x.Unit}] = x.At.Time
	}
	regs, err := q.ListRegistrationStandings(ctx, db.ListRegistrationStandingsParams(who))
	if err != nil {
		return nil, err
	}
	for _, x := range regs {
		p.regs[pvs{x.PersonID, x.CourseID, x.Sitting}] = x
	}
	activity, err := q.ListVersionActivity(ctx, db.ListVersionActivityParams(who))
	if err != nil {
		return nil, err
	}
	for _, x := range activity {
		p.activity[[3]int64{x.PersonID, x.CourseID, x.Sitting}] = x
		p.worked[taker{x.PersonID, p.byID[x.CourseID].Slug}] = true
	}
	lifetime, err := q.ListAllUnitPasses(ctx, db.ListAllUnitPassesParams(who))
	if err != nil {
		return nil, err
	}
	for _, x := range lifetime {
		p.worked[taker{x.PersonID, x.Course}] = true
	}
	if err := p.assignments(person); err != nil {
		return nil, err
	}
	if p.sits, err = sittings(ctx, q, 0, person); err != nil {
		return nil, err
	}
	for key, s := range p.sits { // a sitting is work on the Exam, kept should its Assignment no longer reach them
		if a, ok := p.asg[key[0]]; ok && (s.CourseID != 0 || s.Result != "" || len(s.Submits) > 0) {
			p.worked[taker{key[1], a.Slug}] = true
		}
	}
	// The counted units of every version anyone may be measured on: the faces, the releases people are on, and those
	// Assignments give and sittings are on.
	ids := []int64{}
	for _, f := range p.face {
		ids = append(ids, f.ID)
	}
	for _, id := range p.given {
		ids = append(ids, id)
	}
	for _, a := range p.asg {
		ids = append(ids, a.CourseID.Int64)
	}
	for _, s := range p.sits {
		if s.CourseID != 0 {
			ids = append(ids, s.CourseID)
		}
	}
	slices.Sort(ids)
	if err := p.load(slices.Compact(ids)); err != nil {
		return nil, err
	}
	return p, nil
}

// assignments reads the Assignments, and which of a Course reach whom; for one person only what is theirs.
func (p *projection) assignments(person int64) error {
	reach := func(person int64, a db.Assignment) {
		if a.Kind == "course" {
			k := taker{person, a.Slug}
			p.reach[k] = append(p.reach[k], a)
		}
	}
	if person != 0 {
		every, err := p.q.PersonEveryAssignment(p.ctx, person)
		if err != nil {
			return err
		}
		for _, a := range every {
			p.asg[a.ID] = a
		}
		reached, err := p.q.PersonAssignments(p.ctx, person)
		for _, a := range reached {
			reach(person, a)
		}
		return err
	}
	every, err := p.q.ListAssignments(p.ctx)
	if err != nil {
		return err
	}
	for _, a := range every {
		p.asg[a.ID] = a
	}
	reached, err := p.q.ListAssignmentPeople(p.ctx)
	for _, x := range reached {
		reach(x.ID, p.asg[x.AssignmentID]) // none, when it was made since
	}
	return err
}

// load reads the counted units of versions ids from their frozen packages.
func (p *projection) load(ids []int64) error {
	manifests, err := p.q.ListManifests(p.ctx, db.In(ids))
	if err != nil {
		return err
	}
	for _, x := range manifests {
		var m Manifest
		if err := json.Unmarshal(x.Manifest, &m); err != nil {
			return err
		}
		marks := []unitMark{}
		for _, au := range m.AUs {
			if au.EffectiveMoveOn != MoveOnNotApplicable {
				marks = append(marks, unitMark{key: au.Key, kind: au.Kind, index: au.Index})
			}
		}
		p.counted[x.CourseID] = marks
	}
	return nil
}

// units is the counted units of version co: from its own package.
func (p *projection) units(co db.Course) []unitMark {
	if _, ok := p.counted[co.ID]; !ok { // one nobody is measured on, looked at for itself
		_ = p.load([]int64{co.ID})
	}
	return slices.Clone(p.counted[co.ID])
}

// sittingOf is the sitting a person's standing in the Exam slug is read from: their latest one, started or not (an
// Assignment reaching them now is a sitting not started yet, taken on the release it gives once it starts); on version
// when it is non-zero, so a sitting on another version is skipped.
// None (0) when there is none. An earlier sitting, passed or not, stays its own.
func (p *projection) sittingOf(k taker, version int64) int64 {
	var last int64
	on := func(id, course int64) {
		if version == 0 || cmp.Or(course, p.asg[id].CourseID.Int64) == version {
			last = max(last, id)
		}
	}
	for key, s := range p.sits {
		if key[1] == k.person && p.asg[key[0]].Slug == k.slug {
			on(key[0], s.CourseID)
		}
	}
	for _, a := range p.reach[k] {
		if _, ok := p.sits[[2]int64{a.ID, k.person}]; !ok {
			on(a.ID, 0)
		}
	}
	return last
}

// work is the person's work on version v in sitting (0 outside an Exam).
func (p *projection) work(person int64, v db.Course, sitting int64) (db.ListVersionActivityRow, bool) {
	a, ok := p.activity[[3]int64{person, v.ID, sitting}]
	return a, ok
}

// taking reports whether the person is taking the Course: an Assignment of it reaches them, or they worked on any
// version of it, a sitting of an Exam included.
func (p *projection) taking(k taker) bool {
	return len(p.reach[k]) > 0 || p.worked[k]
}

// ruleStarted is the rule of ListPersonReleases for the release a person started on.
const ruleStarted = 2

// release is the release of the Course k.slug the person is on: the one they started, else the newest an Assignment or
// Campaign that has not closed gives them, else its face. None for a Course never approved.
func (p *projection) release(k taker) (db.Course, bool) {
	if v, ok := p.byID[p.given[k]]; ok {
		return v, true
	}
	v, ok := p.face[k.slug]
	return v, ok
}

// gone reports whether release v of the Course is retired to the person: nobody starts it, whatever names it, and who
// started it goes on. One a newer release replaced is not retired.
func (p *projection) gone(k taker, v db.Course) bool {
	return !p.started[k] && (p.face[k.slug].Status != "approved" || v.Status == "retired")
}

// examOn is the version a sitting s of the Exam Assignment a gives is taken on: the one it started on, else the one
// the Assignment gives.
func examOn(a db.Assignment, s Sitting) int64 { return cmp.Or(s.CourseID, a.CourseID.Int64) }

// measure is the person's standing in the Course k.slug, on their release of it; for an Exam, through the sitting of Assignment
// sitting, or when it is 0 their last, on the version it is taken on.
func (p *projection) measure(k taker, sitting int64) measure {
	v, ok := p.release(k)
	if !ok {
		return measure{CourseStanding: api.CourseStanding{Status: "not_started"}}
	}
	if v.Style == "exam" {
		if sitting == 0 {
			sitting = p.sittingOf(k, 0)
		}
		if on, ok := p.byID[examOn(p.asg[sitting], p.sits[[2]int64{sitting, k.person}])]; ok {
			v = on
		}
	} else {
		sitting = 0
	}
	return p.measureOn(k.person, v, sitting)
}

// versionFor is the version a staff read of version co measures: co itself once it was ever approved, else the
// Course's face, else co (a Course never approved).
func (p *projection) versionFor(co db.Course) db.Course {
	if f, ok := p.face[co.Slug]; ok && !co.ApprovedAt.Valid {
		return f
	}
	return co
}

// staff is what a staff read of version v shows of the person: on the Course's current version everyone on the release
// they are on, on an earlier one, or an Exam's, exactly on it.
func (p *projection) staff(person int64, v db.Course) measure {
	if v.Style != "exam" && v.ID == p.face[v.Slug].ID {
		return p.measure(taker{person, v.Slug}, 0)
	}
	return p.on(person, v)
}

// on is the person's standing on version v exactly, for an Exam in their latest sitting on it (sittingOf).
func (p *projection) on(person int64, v db.Course) measure {
	sitting := int64(0)
	if v.Style == "exam" {
		sitting = p.sittingOf(taker{person, v.Slug}, v.ID)
	}
	return p.measureOn(person, v, sitting)
}

// measureOn is the person's standing on version v exactly: for an Exam in the sitting of Assignment sitting, which
// counts only if it is taken on v.
func (p *projection) measureOn(person int64, v db.Course, sitting int64) measure {
	k := taker{person, v.Slug}
	exam := v.Style == "exam"
	m := measure{version: v, sitting: sitting}
	var sit Sitting
	if exam {
		if s := p.sits[[2]int64{sitting, person}]; s.CourseID == v.ID {
			sit = s
		}
	}
	m.units = p.units(v)
	reg, hasReg := p.regs[pvs{person, v.ID, sitting}]
	var done cmi5.Progress
	if hasReg && reg.Progress != nil {
		_ = json.Unmarshal(reg.Progress, &done)
	}
	st := api.CourseStanding{Status: "not_started", Units: len(m.units)}
	var last time.Time
	for i := range m.units {
		u := &m.units[i]
		var at time.Time
		if exam {
			// An Exam's units are satisfied only by this sitting signed off passed.
			if sit.Result == "passed" {
				at = sit.SignedAt
			}
			u.satisfied = !at.IsZero()
		} else {
			t := done.AUs[u.index]
			if u.satisfied = t.Satisfied; u.satisfied && t.Since != nil {
				at = *t.Since
			}
			if p := p.passes[pvu{person, v.ID, u.key}]; u.kind == KindRange && !p.IsZero() {
				u.satisfied = true
				if at.IsZero() || !p.Truncate(time.Millisecond).After(at) { // a statement's time has no more than milliseconds
					at = p
				}
			}
		}
		if u.satisfied {
			u.at = at
			st.UnitsPassed++
			if at.After(last) {
				last = at
			}
		}
	}
	_, active := p.work(person, v, sitting) // an Exam's work is this sitting's alone: a new sitting starts fresh
	started := active || st.UnitsPassed > 0 || sit.CourseID != 0
	switch {
	case st.Units > 0 && st.UnitsPassed == st.Units:
		st.Status, st.PassedAt = "passed", &last
	case st.Units == 0 && reg.SatisfiedAt.Valid:
		// Nothing counts: the Course is passed once its registration is satisfied, as its first launch makes it.
		at := reg.SatisfiedAt.Time
		st.Status, st.PassedAt = "passed", &at
	case started:
		st.Status = "in_progress"
	}
	if st.PassedAt == nil {
		st.PastDue = pastDue(p.reach[k], p.today)
	}
	m.CourseStanding = st
	return m
}

// standing is the person's standing in the Course k.slug, as every read shows it.
func (p *projection) standing(k taker) api.CourseStanding { return p.measure(k, 0).CourseStanding }

// pastDue reports whether a due date of asgs has gone by and none is still ahead.
func pastDue(asgs []db.Assignment, today string) bool {
	last := ""
	for _, a := range asgs {
		last = max(last, dayOf(a.DueOn))
	}
	return last != "" && last < today
}

// inReview is k's standing as those who made asgs, a Class's Assignments of the Course, see it: past due by their days
// alone, and in the sitting of the last of them for an Exam. An Exam that waits for review has the Submits used.
func (p *projection) inReview(k taker, asgs []db.Assignment) (api.CourseStanding, error) {
	sitting := int64(0)
	for _, a := range asgs {
		sitting = max(sitting, a.ID)
	}
	m := p.measure(k, sitting)
	st := m.CourseStanding
	st.PastDue = st.PassedAt == nil && pastDue(asgs, p.today)
	if a, ok := p.asg[m.sitting]; ok && m.version.Style == "exam" {
		us, err := units(m.version)
		if err != nil {
			return st, err
		}
		s := p.sits[[2]int64{a.ID, k.person}]
		if t := examTake(a, p.today, us, s); t.State == "review" {
			r := sitter{asg: a, co: m.version, units: us, sit: s, take: t}.review(p.today)
			st.Submits, st.SubmitsAllowed = r.Submits, r.SubmitsAllowed
		}
	}
	return st, nil
}

// unitAt is the measured counted unit at AU index i of the package, if it counts: a publisher's AU has no key.
func (m measure) unitAt(i int) (unitMark, bool) {
	j := slices.IndexFunc(m.units, func(u unitMark) bool { return u.index == i })
	if j < 0 {
		return unitMark{}, false
	}
	return m.units[j], true
}

// unit is the measured counted unit key, if it counts.
func (m measure) unit(key string) (unitMark, bool) {
	i := slices.IndexFunc(m.units, func(u unitMark) bool { return u.key == key })
	if i < 0 {
		return unitMark{}, false
	}
	return m.units[i], true
}
