package catalog

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// unknownField is how the YAML reader names a field that a Go type does not have.
var unknownField = regexp.MustCompile(`field (\S+) not found in type (struct \{.*\}|\S+)`)

// What a release reads of a Course, and the most one file it stores may hold.
const (
	maxCourse     = 60 << 20
	maxCourseFile = 30 << 20
)

var (
	ErrNoCourseFolder    = errors.New("the project holds no Course")
	ErrNoCourse          = errors.New("no such Course")
	ErrExamDesign        = errors.New("an Exam launches this Range design, so it stays Private: anyone could else try it outside the Exam")
	ErrCourseNotApproved = errors.New("only an Approved Course can be retired")
	ErrNoCourseFile      = errors.New("no such file in this Course version")
	ErrCourseRetired     = errors.New("this Course is retired, so it cannot be started")
	ErrNoUnit            = errors.New("no such Range Unit in this Course")
	ErrExamPublic        = errors.New("an Exam is always Private: only those it is assigned to may see it")
)

// XP is what passing a Range Unit earns, by the Rank of the Blueprint version it launches.
var XP = map[string]int{"E": 10, "D": 20, "C": 40, "B": 80, "A": 160, "S": 320, "S+": 640}

// A Markdown image: ![alt](target "title"), or a reference-style one, ![alt][ref] or ![alt], whose target cannot be checked here.
var (
	mdImage    = regexp.MustCompile(`!\[[^\]]*\]\(\s*<?([^)\s>]+)`)
	mdRefImage = regexp.MustCompile(`!\[[^\]]*\](?:[^(]|$)`)
	// A link to another unit of the Course, by its key: [Take over the server](#take-over).
	mdUnitLink = regexp.MustCompile(`\]\(\s*<?#([^)\s>]*)`)
	// Code shows as written, so an image inside it is no image. shortcut: indented code blocks are still scanned.
	mdCode = regexp.MustCompile("(?s)```.*?(?:```|$)|~~~.*?(?:~~~|$)|`[^`\n]*`")
)

// course is one Course folder read into memory and checked.
type course struct {
	api.Course
	tags       []string          // topic tags from course.yml, for the Course card
	files      map[string][]byte // what Submit stores, by path in the Course folder
	imp        *imported         // an imported cmi5.zip, read and checked
	provenance *Provenance       // what the sidecar of an imported Course says of where it came from
}

// courseDigest is what Submit records a Course under: a digest of every file it stores, with their paths.
func courseDigest(co course) string {
	var parts [][]byte
	for _, p := range slices.Sorted(maps.Keys(co.files)) {
		parts = append(parts, []byte(p), co.files[p])
	}
	return digest(parts...)
}

// Courses lists every Course version, with what only staff may see, and for a Candidate what blocks
// and what warns about approving it.
func (c *Catalog) Courses(ctx context.Context) ([]api.Course, error) {
	q := db.Or(ctx, c.pool)
	rows, err := q.ListCourses(ctx)
	if err != nil {
		return nil, err
	}
	bs, err := q.ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	public, err := q.ListPublicCourses(ctx)
	if err != nil {
		return nil, err
	}
	scoreboard, err := q.ListScoreboardCourses(ctx)
	if err != nil {
		return nil, err
	}
	style := map[string]string{}            // what each Course is, from its first Approved version on
	were := map[string][][]api.CourseUnit{} // the units of each Course's versions that were live, newest first
	for _, r := range slices.Backward(rows) {
		if r.ApprovedAt.Valid {
			us, err := Units(r.Units)
			if err != nil {
				return nil, fmt.Errorf("Course %s v%d: %w", r.Slug, r.Version, err)
			}
			style[r.Slug], were[r.Slug] = cmp.Or(style[r.Slug], r.Style), append(were[r.Slug], us)
		}
	}
	private, err := q.ListPrivateBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	approved := map[string]bool{}
	for _, b := range bs {
		approved[b.Slug] = approved[b.Slug] || b.Status == "approved"
	}
	also := map[string][]string{} // the live Courses but Exams that launch each Range design
	for _, r := range rows {
		if r.Status == "approved" && r.Style != "exam" {
			us, err := Units(r.Units)
			if err != nil {
				return nil, fmt.Errorf("Course %s v%d: %w", r.Slug, r.Version, err)
			}
			for _, u := range us {
				if u.Kind == KindRange && !slices.Contains(also[u.Blueprint], r.Title) {
					also[u.Blueprint] = append(also[u.Blueprint], r.Title)
				}
			}
		}
	}
	srcs, err := q.CourseSources(ctx)
	if err != nil {
		return nil, err
	}
	var candidates []int64
	for _, r := range rows {
		if r.Status == "candidate" {
			candidates = append(candidates, r.ID)
		}
	}
	external, err := externalAUs(ctx, q, candidates)
	if err != nil {
		return nil, err
	}
	projects, err := projectsOf(ctx, q, func(r db.ReleaseProjectsRow) int64 { return r.CourseID })
	if err != nil {
		return nil, err
	}
	source, pubs := map[int64]string{}, map[int64]int{}
	for _, s := range srcs {
		source[s.CourseID], pubs[s.CourseID] = s.Source, int(s.PublisherAus)
	}
	out := make([]api.Course, 0, len(rows))
	for _, r := range rows {
		co := api.Course{ID: r.ID, ProjectID: projects[r.ID], Slug: r.Slug, Version: r.Version, Title: r.Title, Description: r.Description,
			Style: r.Style, Status: r.Status, WasLive: r.ApprovedAt.Valid, SubmittedBy: r.SubmittedBy, SubmittedAt: r.CreatedAt.Time, Public: slices.Contains(public, r.Slug), Scoreboard: slices.Contains(scoreboard, r.Slug), Blocks: []string{}, Warnings: []string{}, Objectives: r.Objectives}
		if co.Units, err = Units(r.Units); err != nil {
			return nil, fmt.Errorf("Course %s v%d: %w", r.Slug, r.Version, err)
		}
		if co.Units == nil {
			co.Units = []api.CourseUnit{} // a ZIP alone appends no Range Unit
		}
		co.Source = source[r.ID]
		co.Activities = pubs[r.ID]
		if r.Status == "candidate" {
			if r.Style == "exam" && co.Public {
				co.Blocks = append(co.Blocks, "This version is an Exam, which is always Private, and the Course is Public; make it Private first.")
			}
			if was := style[r.Slug]; was != "" && was != r.Style {
				co.Blocks = append(co.Blocks, fmt.Sprintf("%s was approved as style %s and this version is style %s. Records, days and Scoreboards go by it, so a release never changes it: make a new project.", r.Slug, was, r.Style))
			}
			for _, u := range co.Units {
				if u.Kind == KindRange && !approved[u.Blueprint] {
					co.Blocks = append(co.Blocks, fmt.Sprintf("Range Unit %q launches the Range design %s, which is not published: publish it first.", u.Key, u.Blueprint))
				}
				if u.Kind == KindRange && r.Style == "exam" && !slices.Contains(private, u.Blueprint) {
					co.Blocks = append(co.Blocks, fmt.Sprintf("This version is an Exam and its Range Unit %q launches the Range design %s, which is Public, so anyone could try it outside the Exam: make the Range design Private first.", u.Key, u.Blueprint))
				}
			}
			if r.Style == "exam" {
				for _, u := range co.Units {
					if in := also[u.Blueprint]; u.Kind == KindRange && len(in) > 0 {
						co.Warnings = append(co.Warnings, fmt.Sprintf("Range Unit %q launches the Range design %s, and so does %s: whoever takes that can try it outside the Exam.", u.Key, u.Blueprint, strings.Join(in, ", ")))
					}
				}
			}
			if n := external[r.ID]; n > 0 {
				co.Blocks = append(co.Blocks, fmt.Sprintf("%d of its activities open an address outside the package, which Guildhall does not play; import a package that holds its own files.", n))
			}
			co.Warnings = append(co.Warnings, lostKeys(were[r.Slug], co.Units)...)
			if r.Automatic {
				co.Warnings = append(co.Warnings, "Every unit is NotApplicable, so a person has nothing to do to finish this Course: add a unit they must complete or pass.")
			}
		}
		out = append(out, co)
	}
	return out, nil
}

// projectsOf maps versions to the projects they were released from; id picks a release's Course or Range design.
func projectsOf(ctx context.Context, q *db.Queries, id func(db.ReleaseProjectsRow) int64) (map[int64]int64, error) {
	rows, err := q.ReleaseProjects(ctx)
	out := make(map[int64]int64, len(rows))
	for _, r := range rows {
		out[id(r)] = r.ProjectID
	}
	return out, err
}

// externalAUs counts the AUs of each of versions ids that live outside their package.
func externalAUs(ctx context.Context, q *db.Queries, ids []int64) (map[int64]int, error) {
	rows, err := q.ListManifests(ctx, db.In(ids))
	if err != nil {
		return nil, err
	}
	out := map[int64]int{}
	for _, r := range rows {
		var m Manifest
		if err := json.Unmarshal(r.Manifest, &m); err != nil {
			return nil, err
		}
		for _, a := range m.AUs {
			if a.External {
				out[r.CourseID]++
			}
		}
	}
	return out, nil
}

// RetireCourse stops anyone new from starting a Course: its Approved version is retired, and every record kept. Who
// started it goes on. A
// CTF's boards stay as they stand (archiveBoards).
func (c *Catalog) RetireCourse(ctx context.Context, id int64) (db.RetireCourseRow, error) {
	var r db.RetireCourseRow
	err := c.pool.Tx(ctx, func(tx *db.Tx) (err error) {
		q := db.New(tx)
		if r, err = q.RetireCourse(ctx, id); err != nil {
			return err
		}
		return archiveBoards(ctx, q, r.Slug, 0)
	})
	if !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	q := db.Or(ctx, c.pool)
	if _, err := q.GetCourse(ctx, id); err != nil {
		return r, db.NoRow(err, ErrNoCourse)
	}
	return r, ErrCourseNotApproved
}

// CourseFiles returns every file of a Course version, for staff to read.
func (c *Catalog) CourseFiles(ctx context.Context, id int64) (api.CourseFiles, error) {
	q := db.Or(ctx, c.pool)
	var out api.CourseFiles
	if _, err := q.GetCourse(ctx, id); err != nil {
		return out, db.NoRow(err, ErrNoCourse)
	}
	rows, err := q.ListCourseFiles(ctx, id)
	out.Files = make([]api.ContentFile, len(rows))
	for i, f := range rows {
		out.Files[i] = contentFile(f.Path, f.Data)
	}
	return out, err
}

// Launchable is an Approved Blueprint as anyone may see it, on the Ranges page or a Course: without its
// Dependencies, what they run on Ludus, range config, and who submitted it.
func Launchable(b api.Blueprint) api.Blueprint {
	b.Dependencies, b.RangeConfig, b.SubmittedBy, b.TestDeploy = []api.Dependency{}, "", "", api.TestDeploy{}
	return b
}

// SetCourseVisibility makes the Course a version of which id is Public or Private, for every version. It returns the Course's slug.
func (c *Catalog) SetCourseVisibility(ctx context.Context, id int64, public bool) (slug string, err error) {
	r, err := db.Or(ctx, c.pool).GetCourse(ctx, id)
	if err != nil {
		return "", db.NoRow(err, ErrNoCourse)
	}
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if r, err = q.GetCourse(ctx, id); err != nil {
			return err
		}
		if r.Status != "candidate" && r.Status != "approved" {
			return ErrNotCurrent
		}
		if public {
			all, err := q.ListCourses(ctx)
			if err != nil {
				return err
			}
			// The version in use decides, as everywhere visibility counts; a Candidate Exam is blocked at approval instead.
			if slices.ContainsFunc(all, func(o db.Course) bool { return o.Slug == r.Slug && o.Style == "exam" && o.Status == "approved" }) {
				return ErrExamPublic
			}
		}
		return current(q.SetCoursePublic(ctx, db.SetCoursePublicParams{ID: id, Public: public}))
	})
	return r.Slug, err
}

// LearnCourses lists the Courses the person may start: the latest Approved version of each that is not retired
// and that they may see. They carry no page text.
func (c *Catalog) LearnCourses(ctx context.Context, v Viewer) ([]api.LearnCourse, error) {
	return c.learn(ctx, v, "")
}

// LearnCourse returns one Course as a person taking it sees it, with its pages' text. A retired Course is
// returned too, marked, so its page says why it cannot be started. ErrNoCourse when one may not see it.
func (c *Catalog) LearnCourse(ctx context.Context, v Viewer, slug string) (api.LearnCourse, error) {
	cs, err := c.learn(ctx, v, slug)
	if err != nil || len(cs) == 0 {
		return api.LearnCourse{}, cmp.Or(err, ErrNoCourse)
	}
	return cs[0], nil
}

// LearnCourseFile returns an image of the Course version id, when it is the version one taking the Course sees:
// the release they are on, or for a Trainee in an Exam the one their sitting is taken on, and only on its days.
func (c *Catalog) LearnCourseFile(ctx context.Context, v Viewer, id int64, path string) ([]byte, error) {
	q := db.Or(ctx, c.pool)
	r, err := q.GetCourse(ctx, id)
	if err != nil {
		return nil, db.NoRow(err, ErrNoCourseFile)
	}
	acc, err := c.access(ctx, v)
	if err != nil {
		return nil, err
	}
	if !acc.see("course", r.Slug) {
		return nil, ErrNoCourseFile
	}
	face, err := q.FaceCourse(ctx, r.Slug)
	if err != nil {
		return nil, db.NoRow(err, ErrNoCourseFile)
	}
	sees := face.ID
	releases, err := q.ListPersonReleases(ctx, db.ListPersonReleasesParams{FromPerson: v.ID, ToPerson: v.ID, Today: v.Today})
	if err != nil {
		return nil, err
	}
	for _, x := range releases {
		if x.Slug == r.Slug && face.Style != "exam" {
			sees = x.CourseID
		}
	}
	if face.Style == "exam" && !v.Staff {
		asg := acc.exam(face.Slug)
		if asg == nil {
			return nil, ErrNoCourseFile
		}
		sits, err := sittings(ctx, q, asg.ID, v.ID)
		if err != nil {
			return nil, err
		}
		s := sits[[2]int64{asg.ID, v.ID}]
		sees = examOn(*asg, s)
		if t := examTake(*asg, v.Today, nil, s); !inWindow(&t, v.Today) {
			return nil, ErrNoCourseFile
		}
	}
	if sees != id {
		return nil, ErrNoCourseFile
	}
	return c.CourseFile(ctx, id, path)
}

// learn builds what a person taking Courses sees: of every Course they may see, or of the one named slug with its text.
func (c *Catalog) learn(ctx context.Context, v Viewer, slug string) ([]api.LearnCourse, error) {
	q := db.Or(ctx, c.pool)
	acc, err := c.access(ctx, v)
	if err != nil {
		return nil, err
	}
	// The person's standing, the same as every other read shows it.
	proj, err := acc.standing(ctx, q)
	if err != nil {
		return nil, err
	}
	latest := proj.face
	if slug != "" {
		latest = map[string]db.Course{slug: latest[slug]}
		if latest[slug].ID == 0 {
			delete(latest, slug)
		}
	}
	var bs []api.Blueprint
	if len(latest) > 0 {
		if bs, err = c.Blueprints(ctx); err != nil {
			return nil, err
		}
	}
	// A Range Unit launches the design release its Course release holds, shown as the Ranges page shows it.
	held, err := q.ListCourseDesigns(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*api.Blueprint{}
	for _, b := range bs {
		b = Launchable(b)
		byID[b.ID] = &b
	}
	type design struct {
		course int64
		slug   string
	}
	designs := map[design]*api.Blueprint{}
	for _, d := range held {
		designs[design{d.CourseID, d.Slug}] = byID[d.BlueprintID]
	}
	scoreboard, err := q.ListScoreboardCourses(ctx)
	if err != nil {
		return nil, err
	}
	banners := map[int64]bool{}
	if len(latest) > 0 {
		ids, err := q.ListCourseBanners(ctx)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			banners[id] = true
		}
	}
	out := []api.LearnCourse{}
	for _, r := range latest {
		pub, k := acc.public("course", r.Slug), taker{v.ID, r.Slug}
		if !acc.see("course", r.Slug) {
			continue
		}
		closed := acc.blocked("course", r.Slug)
		// A Trainee sits an Exam through their Assignment of it, on the version their sitting started on, and sees its
		// pages and Range Units only on its days.
		var asg *db.Assignment
		var sit Sitting
		if r.Style != "exam" {
			r, _ = proj.release(k)
		} else if !v.Staff {
			if asg = acc.exam(r.Slug); asg == nil {
				continue
			}
			sit = proj.sits[[2]int64{asg.ID, v.ID}]
			r = proj.byID[examOn(*asg, sit)]
		}
		var signed *api.SignOff
		if own := acc.exam(r.Slug); v.Staff && slug != "" && own != nil { // no Assignment of their own decides anything else for staff
			if s := proj.sits[[2]int64{own.ID, v.ID}]; s.Result != "" {
				signed = &api.SignOff{Result: s.Result, Note: s.Note}
			}
		}
		retired := sit.CourseID == 0 && proj.gone(k, r)
		if retired && slug == "" {
			continue
		}
		co := api.LearnCourse{ID: r.ID, Slug: r.Slug, Version: r.Version, Title: r.Title, Description: r.Description,
			Style: r.Style, Public: pub, Retired: retired, Banner: banners[r.ID], Units: []api.LearnUnit{}, Objectives: r.Objectives, Signed: signed,
			Tags: r.Tags, Scoreboard: r.Style == "ctf" && slices.Contains(scoreboard, r.Slug)}
		if slug != "" {
			co.Campaigns = acc.campaignsOf(slug)
		}
		if r.Style != "exam" {
			co.State, co.OpensOn, co.ClosesOn = acc.state(r.Slug)
		}
		us, err := units(r)
		if err != nil {
			return nil, err
		}
		var take *api.ExamTake
		if asg != nil {
			t := examTake(*asg, v.Today, us, sit)
			take, co.Exam, co.Public = &t, &t, false
			if !inWindow(take, v.Today) {
				co.Description, co.Objectives = "", []string{}
				co.Tags = nil
				out = append(out, co)
				continue
			}
		}
		text := map[string]string{}
		if slug != "" { // only the pages and instructions, not the images they show
			var paths []string
			for _, u := range us {
				paths = append(paths, textFile(u))
			}
			files, err := q.ListCourseFilesIn(ctx, db.ListCourseFilesInParams{CourseID: r.ID, Paths: db.In(paths)})
			if err != nil {
				return nil, err
			}
			for _, f := range files {
				text[f.Path] = string(f.Data)
			}
		}
		// On one Course, each generated unit's AU in the frozen package, which the Course player launches.
		aus := map[string]int{}
		if slug != "" {
			p, err := c.playable(ctx, q, r.ID)
			if err != nil {
				return nil, err
			}
			for _, au := range p.m.AUs {
				if slices.Contains(generated, au.Kind) {
					aus[au.Key] = au.Index
				}
			}
		}
		// Why an AU cannot be launched today, as its launch would refuse it (target):
		// every kind, so Continue never offers one.
		auBlocked := func(publisher bool) string {
			switch {
			case retired:
				return ErrCourseRetired.Error()
			case take != nil && take.Blocked != "":
				return take.Blocked
			case closed != "":
				return closed
			case publisher && !c.delivery.Ready():
				return deliveryClosed
			}
			return ""
		}
		// A publisher's AUs, in its outline's order, come before the Range Units appended to it.
		pubs, err := c.publisherAUs(ctx, q, r.ID)
		if err != nil {
			return nil, err
		}
		sitting := int64(0)
		if asg != nil {
			sitting = asg.ID
		}
		m := proj.measure(k, sitting)
		co.Progress, co.PassedAt = &m.CourseStanding, m.PassedAt
		// A private CTF seat opens just its selected unit. Independent Course
		// grants still apply, including when another grant ends mid-run.
		seatOnly := r.Style == "ctf" && slices.ContainsFunc(acc.simulations, func(row db.LiveChallengesRow) bool { return row.Slug == r.Slug }) && len(acc.grantsOf(r.Slug, "")) == 0
		for _, au := range pubs {
			if seatOnly {
				continue
			}
			lu := publisherUnit(au)
			if mk, ok := m.unitAt(au.index); ok {
				lu.Satisfied = &mk.satisfied
			}
			lu.Blocked = auBlocked(true)
			co.Units = append(co.Units, lu)
		}
		for _, u := range us {
			if seatOnly && len(acc.grantsOf(r.Slug, u.Key)) == 0 {
				continue
			}
			lu := api.LearnUnit{Kind: u.Kind, Page: u.Page, Key: u.Key, Title: u.Title, Instructions: u.Instructions, Text: text[textFile(u)],
				Summary: u.Summary, Minutes: u.Minutes, PassMark: u.PassMark, Submits: u.Submits, MoveOn: u.MoveOn}
			// An activity a Trainee opens in the Course player: not a Range Unit, which launches from its own page, nor a
			// page there only to read, which the Course page shows, unless it has media or is a cheat sheet, which only the player hands out.
			if i, ok := aus[u.Key]; ok && u.Kind != KindRange && (u.Kind != KindPage || u.MoveOn != MoveOnNotApplicable || len(u.Media) > 0 || u.Sheet) {
				lu.AU = &i
			}
			if i, ok := aus[u.Key]; ok && u.Kind == KindRange {
				lu.RangeAU = &i
			}
			if mk, ok := m.unit(u.Key); ok {
				lu.Satisfied = &mk.satisfied
				// A counted activity is an AU of the package, which the Course player launches: Home's Continue may
				// point at it from the list too.
				if lu.AU == nil && u.Kind != KindRange {
					i := mk.index
					lu.AU = &i
				}
				if mk.satisfied && !mk.at.IsZero() && u.Kind == KindRange {
					lu.PassedAt = &mk.at
				}
			}
			if take != nil {
				lu.SubmitsUsed = sit.Submits[u.Key]
			}
			co.Minutes += u.Minutes
			for _, k := range u.Checks {
				if slug == "" {
					break // only on one Course, as the text
				}
				lc := api.LearnCheck{Key: k.Key, Kind: k.Kind, Description: k.Description, Points: k.Points, Required: k.Required}
				if v.Staff && k.Kind == "state" {
					lc.VM, lc.Command, lc.Output = k.VM, k.Command, k.Output
				}
				if v.Staff && k.Kind == "events" {
					lc.VM, lc.Source, lc.EventID, lc.Pattern = k.VM, k.Source, k.EventID, k.Pattern
				}
				lu.Checks = append(lu.Checks, lc)
			}
			if u.Kind != KindRange && lu.AU != nil {
				lu.Blocked = auBlocked(false)
			}
			if u.Kind == KindRange {
				lu.Blueprint = designs[design{r.ID, u.Blueprint}]
				switch {
				case retired:
					lu.Blocked = ErrCourseRetired.Error()
				case lu.Blueprint == nil: // staff look at an Exam or Course never approved
					lu.Blocked = fmt.Sprintf("This version holds no Range design %s, so this Range Unit cannot be launched.", u.Blueprint)
				case take != nil && take.Blocked != "":
					lu.Blocked = take.Blocked
				case take != nil && lu.SubmitsUsed >= u.Submits:
					lu.Blocked = UsedSubmits(u.Submits)
				case closed != "":
					lu.Blocked = closed
				}
				if lu.Blueprint != nil && u.MoveOn != MoveOnNotApplicable {
					lu.XP = XP[lu.Blueprint.Rank]
					co.XP += lu.XP
				}
			}
			co.Units = append(co.Units, lu)
		}
		out = append(out, co)
	}
	slices.SortFunc(out, func(a, b api.LearnCourse) int {
		return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.Slug, b.Slug))
	})
	return out, nil
}

// RangeUnit returns the Range Unit key of Course version id with its Checks, answers and all: for Guildhall to
// launch and grade it, never for a Trainee.
func (c *Catalog) RangeUnit(ctx context.Context, id int64, key string) (api.CourseUnit, error) {
	r, err := db.Or(ctx, c.pool).GetCourse(ctx, id)
	if err != nil {
		return api.CourseUnit{}, db.NoRow(err, ErrNoCourse)
	}
	return FindUnit(r.Units, key)
}

// FindUnit returns the Range Unit key of a Course version's stored units; never a unit of another kind.
func FindUnit(units []byte, key string) (api.CourseUnit, error) {
	us, err := rangeUnits(units)
	if err != nil {
		return api.CourseUnit{}, err
	}
	if i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Key == key }); i >= 0 {
		return us[i], nil
	}
	return api.CourseUnit{}, ErrNoUnit
}

// blueprintVMs maps each published Range design to the VMs of its live release, which a Course release holds.
func (c *Catalog) blueprintVMs(ctx context.Context) (map[string][]api.VM, error) {
	bs, err := db.Or(ctx, c.pool).ListBlueprints(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]api.VM{}
	for _, b := range bs {
		if b.Status != "approved" {
			continue
		}
		if out[b.Slug], err = checkVMs(b.RangeConfig); err != nil {
			return nil, fmt.Errorf("Range design %s: %w", b.Slug, err)
		}
	}
	return out, nil
}

// readCourse reads the Course folder at dir in snap, with only as readCourseIn. imported says it has a cmi5.zip, zip.
func readCourse(snap fstest.MapFS, zip []byte, imported bool, dir, folder string, vms map[string][]api.VM, only string) (course, error) {
	var co course
	fail := func(format string, args ...any) (course, error) {
		return co, &FolderError{Reason: dir + "/" + fmt.Sprintf(format, args...)}
	}
	if !folderName.MatchString(folder) {
		return co, &FolderError{Reason: dir + ": a Course folder's name may hold only letters, digits, '.', '_', and '-'"}
	}
	co.files = map[string][]byte{}
	if imported { // the ZIP has limits of its own, and a course.yml beside it is the optional sidecar
		if err := co.takeImport(zip); err != nil {
			return fail("%v", err)
		}
	} else if x := snap[dir+"/"+importXML]; x != nil {
		imported = true
		raw, err := xmlPackage(x.Data)
		if err == nil {
			err = co.takeImport(raw)
		}
		if err != nil {
			return fail("%v", err)
		}
	}
	// take stores a file of the Course folder named from the folder dir in it, and returns its path in the Course folder.
	take := func(from, ref string) (string, error) {
		p := path.Join(from, ref)
		if ref == "" || strings.ContainsAny(ref, ":\\") || strings.HasPrefix(ref, "/") || p == ".." || strings.HasPrefix(p, "../") {
			return "", fmt.Errorf("%q is not a file in the Course folder; a Course uses only its own files", ref)
		}
		if p == "course.yml" && co.files[p] != nil {
			return "", errors.New("course.yml holds the Course's answers and commands, so no page, instructions, image, or media may be it")
		}
		f, ok := snap[dir+"/"+p]
		switch {
		case !ok:
			return "", fmt.Errorf("%s is missing: write that file in the Course folder, or correct the name", p)
		case len(f.Data) > maxCourseFile:
			return "", fmt.Errorf("%s is %.1f MB; a Course file may be at most %d MB", p, float64(len(f.Data))/(1<<20), maxCourseFile>>20)
		}
		co.files[p] = f.Data
		return p, nil
	}
	// markdown stores a page and every image it shows, and returns its path in the Course folder.
	markdown := func(ref string) (string, error) {
		p, err := take("", ref)
		if err != nil {
			return "", err
		}
		if err := checkDiagrams(co.files[p]); err != nil {
			return "", fmt.Errorf("%s: %w", p, err)
		}
		text := mdCode.ReplaceAll(co.files[p], nil)
		if m := mdRefImage.Find(text); m != nil {
			return "", fmt.Errorf("%s shows an image as %q; write it as ![alt](path) with a file in the Course folder", p, bytes.TrimSpace(m))
		}
		for _, m := range mdImage.FindAllSubmatch(text, -1) {
			if _, err := take(path.Dir(p), string(m[1])); err != nil {
				return "", fmt.Errorf("%s shows an image: %w", p, err)
			}
		}
		return p, nil
	}

	if _, err := take("", "course.yml"); err != nil && snap[dir+"/course.yml"] != nil {
		return fail("%v", err) // there, but over the file cap
	} else if err != nil && !imported {
		return co, &FolderError{Reason: dir + " has no course.yml: write one, with a title and units"}
	}
	// A banner.png beside course.yml is the Course card's art, held to the same limits as a Blueprint's.
	if b, err := readBanner(snap, dir+"/banner.png"); err != nil {
		return fail("%v", err)
	} else if b != nil {
		co.files["banner.png"] = b
	}
	if imported && co.files["course.yml"] == nil {
		co.Style, co.Objectives = "course", []string{} // a ZIP alone: its outline as delivered
		return co, nil
	}
	var file struct {
		Title, Description, Style string
		Objectives                []string
		Tags                      []string
		Units                     []api.CourseUnit
		Provenance                *Provenance
	}
	var tree yaml.Node
	if err := yaml.Unmarshal(co.files["course.yml"], &tree); err != nil {
		return fail("course.yml: %v", err)
	} else if err := plainYAML(&tree); err != nil {
		return fail("course.yml: %v", err)
	}
	if imported {
		if err := sidecarOverrides(&tree); err != nil {
			return fail("course.yml: %v", err)
		}
	}
	dec := yaml.NewDecoder(bytes.NewReader(co.files["course.yml"]))
	dec.KnownFields(true) // a misspelled field is an error, not a silent default
	if err := dec.Decode(&file); err != nil {
		return fail("course.yml: %s", unknownField.ReplaceAllString(err.Error(), `there is no setting "$1" here`))
	}
	// One document: a second one (after ---) would never reach the checks, so a style or units in it would be lost.
	var more yaml.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return fail("course.yml holds more than one YAML document (a --- line after its first); write it as one document")
	}
	// The units as written, to tell a field set to zero from one left out.
	var written struct{ Units []map[string]yaml.Node }
	if err := yaml.Unmarshal(co.files["course.yml"], &written); err != nil || len(written.Units) != len(file.Units) {
		return fail("course.yml: each unit must be a mapping of fields")
	}
	co.Style, co.Units = file.Style, file.Units
	if !imported {
		co.Title, co.Description = strings.TrimSpace(file.Title), strings.TrimSpace(file.Description)
	}
	if file.Provenance != nil {
		if !imported {
			return fail("course.yml: provenance belongs in the course.yml beside an imported cmi5.zip; remove it")
		}
		if err := file.Provenance.check(); err != nil {
			return fail("course.yml: %v", err)
		}
		co.provenance = file.Provenance
	}
	// Everything after this is said together: the first problem of the settings, and of each unit.
	var found []*FolderError
	settings := func() error {
		if len(file.Tags) > 16 {
			return on("tags", "a Course lists at most 16 tags")
		}
		for i, tag := range file.Tags {
			tag = strings.TrimSpace(tag)
			if !oneLine(tag) || len(tag) > 64 {
				return on(fmt.Sprintf("tags/%d", i), "tag %d must be one line of at most 64 bytes", i+1)
			}
			co.tags = append(co.tags, tag)
		}
		if len(file.Objectives) > maxObjectives {
			return on("objectives", "%d objectives; a Course lists at most %d", len(file.Objectives), maxObjectives)
		}
		co.Objectives = []string{}
		for i, o := range file.Objectives {
			if o = strings.TrimSpace(o); !oneLine(o) {
				return on(fmt.Sprintf("objectives/%d", i), "objective %d is empty, more than one line, or longer than %d characters", i+1, maxLine)
			} else if slices.Contains(co.Objectives, o) {
				return on(fmt.Sprintf("objectives/%d", i), "objective %d repeats an earlier one", i+1)
			}
			co.Objectives = append(co.Objectives, o)
		}
		if err := checkMeta(co.Title, co.Description); err != nil {
			co.Title, co.Description = "", "" // never shown in full
			return err
		}
		switch {
		case co.Title == "":
			return on("title", "the Course needs a title")
		case co.Style == "":
			co.Style = "course"
		case co.Style != "course" && co.Style != "ctf" && co.Style != "exam":
			return on("style", "style %q is not course, ctf, or exam", co.Style)
		}
		for i, u := range co.Units {
			if imported && u.Kind != KindRange {
				return on(fmt.Sprintf("units/%d", i), "unit %d: the course.yml beside cmi5.zip only appends Range Units (kind: range); a page, knowledge check or quiz belongs in the package itself", i+1)
			}
		}
		switch {
		case len(co.Units) == 0 && !imported:
			return on("units", "the Course has no units; it needs at least one")
		case co.Style != "course" && imported && !slices.ContainsFunc(co.Units, func(u api.CourseUnit) bool { return u.Kind == KindRange }):
			// A publisher's AU reports its own results, which never count for an Exam or a CTF.
			return on("units", "%s is assessed only by Range Units, and the package's own AUs never count: add a Range Unit (kind: range, with a blueprint and checks) to this course.yml, or make it style: course", map[string]string{"exam": "an Exam (style: exam)", "ctf": "a CTF (style: ctf)"}[co.Style])
		case co.Style != "course" && !slices.ContainsFunc(co.Units, func(u api.CourseUnit) bool { return u.Kind == KindRange || (u.Kind == "" && u.Page == "") }):
			// Only a graded Range Unit assesses: a page, knowledge check, or quiz never earns Exam credit or CTF points.
			return on("units", "%s is assessed only by its Range Units, and it has none: add a Range Unit (kind: range, with a blueprint and checks), or make it style: course", map[string]string{"exam": "an Exam (style: exam)", "ctf": "a CTF (style: ctf)"}[co.Style])
		}
		return nil
	}
	err := settings()
	if err != nil {
		found = append(found, &FolderError{Reason: dir + "/course.yml: " + err.Error(), field: fieldOf(err)})
	}
	styled := co.Style == "course" || co.Style == "ctf" || co.Style == "exam"
	bad := func(i int, err error) {
		u := co.Units[i]
		found = append(found, &FolderError{Reason: fmt.Sprintf("%s/course.yml: unit %d: %v", dir, i+1, err), cause: err,
			unit: cmp.Or(u.Key, strconv.Itoa(i+1)), field: strings.TrimSuffix(fmt.Sprintf("units/%d/%s", i, fieldOf(err)), "/")})
	}
	keys, pages := map[string]bool{}, map[string]int{}
	for i := range co.Units {
		u := &co.Units[i]
		if err := checkActivity(u, written.Units[i], keys, pages, co.files, markdown, take); err != nil {
			bad(i, err)
			continue
		}
		if u.Kind != KindRange {
			continue
		}
		if u.MoveOn == MoveOnNotApplicable && co.Style != "course" {
			bad(i, on("move_on", "only an ordinary Course can make a Range Unit optional practice"))
			continue
		}
		bvms := vms
		if only != "" {
			if u.Key != only {
				continue
			}
			bvms = map[string][]api.VM{u.Blueprint: vms[""]}
		}
		if err := checkRangeUnit(u, keys, bvms, markdown); err != nil {
			bad(i, err)
			continue
		}
		switch {
		case u.RequireDomain != "" && co.Style != "course":
			bad(i, on("require_domain", "only an ordinary Course can require a domain connection before Submit"))
		case co.Style != "exam" && styled && u.Submits != 0:
			bad(i, on("submits", "Range Unit %q sets submits, which only an Exam (style: exam) takes", u.Key))
		case u.Submits < 0 || u.Submits > maxSubmits:
			bad(i, on("submits", "Range Unit %q: submits %d is not between 1 and %d; leave it out for 1", u.Key, u.Submits, maxSubmits))
		case co.Style == "exam" && u.Submits == 0:
			u.Submits = 1
		}
	}
	// The units are all known now, so a page's links to them can be checked; a package's own are not listed here.
	for i, u := range co.Units {
		if imported {
			break
		}
		for _, in := range []struct {
			field string
			text  []byte
		}{{"page", co.files[u.Page]}, {"instructions", co.files[u.Instructions]}, {"debrief", []byte(u.Debrief)}} {
			for _, m := range mdUnitLink.FindAllSubmatch(mdCode.ReplaceAll(in.text, nil), -1) {
				if key := string(m[1]); !slices.ContainsFunc(co.Units, func(x api.CourseUnit) bool { return x.Key == key }) {
					bad(i, on(in.field, "%q links to the unit #%s, and this Course has no unit with that key", cmp.Or(u.Title, u.Key), key))
					break
				}
			}
		}
	}
	if len(found) > 0 {
		found[0].more = found[1:]
		return co, found[0]
	}
	return co, nil
}

// Limits on what course.yml says about a Course for its page: one-line texts and a work-time estimate.
const (
	maxObjectives = 12
	maxLine       = 200
	maxMinutes    = 24 * 60
	maxSubmits    = 100
)

// oneLine: a non-empty text of one line, at most maxLine characters.
func oneLine(s string) bool {
	return s != "" && !strings.ContainsAny(s, "\r\n") && utf8.RuneCountInString(s) <= maxLine
}

// textFile is the file a unit's page or instructions name.
func textFile(u api.CourseUnit) string { return cmp.Or(u.Page, u.Instructions) }

// flagFile is a seeded flag's path as the VM's file system sees it: a Windows path (a drive letter) in any case and
// with any run of separators, a Linux path cleaned.
func flagFile(p string) string {
	if p[0] != '/' {
		return strings.ToLower(path.Clean(strings.ReplaceAll(p, "\\", "/")))
	}
	return path.Clean(p)
}

// absPath is a whole path on Linux or Windows, where the grader role writes a seeded flag.
var absPath = regexp.MustCompile(`^(/|[A-Za-z]:\\)[^/\\]`)

var kinds = map[string]bool{"flag": true, "seeded_flag": true, "state": true, "events": true}

// sources are the logs an events Check reads, by whether they are on Windows.
var sources = map[string]bool{"sysmon": true, "security": true, "powershell": true, "auditd": false, "journal": false}

// sysmonTemplates are the Ludus templates known to run Sysmon, which supports Windows 11 and Windows Server 2019 and
// later: a Windows 10 or Server 2016 VM cannot.
var sysmonTemplates = regexp.MustCompile(`^win(11|2019|2022|2025)-`)

// MaxAnswer is the longest answer, in bytes, Submit takes for one flag Check.
const MaxAnswer = 1024

// Limits on what a Range Unit says after a Submit: a Check's hints, the length of one, and of the unit's debrief.
const (
	maxHints   = 5
	maxHint    = 500
	maxDebrief = 8000
)

// maxPattern is the longest pattern an events Check takes.
const maxPattern = 1000

// unknownBlueprint is a Range Unit naming a Blueprint the reader was given no VMs for.
type unknownBlueprint struct{ unit, blueprint string }

func (e *unknownBlueprint) Error() string {
	return fmt.Sprintf("Range Unit %q launches the Range design %q, which is not published here: publish it first", e.unit, e.blueprint)
}

// checkRangeUnit checks one Range Unit and fills in its defaults.
func checkRangeUnit(u *api.CourseUnit, keys map[string]bool, bvms map[string][]api.VM, markdown func(string) (string, error)) error {
	var names []string
	for _, vm := range bvms[u.Blueprint] {
		names = append(names, vm.Name)
	}
	switch {
	case !folderName.MatchString(u.Key):
		return on("key", "a Range Unit needs a key of letters, digits, '.', '_', and '-', or a page needs page")
	case keys[u.Key]:
		return on("key", "the unit key %q is used twice", u.Key)
	case u.Title == "":
		return on("title", "Range Unit %q needs a title", u.Key)
	case u.Blueprint == "":
		return on("blueprint", "Range Unit %q needs a blueprint, the id of a published Range design", u.Key)
	case bvms[u.Blueprint] == nil:
		return within("blueprint", &unknownBlueprint{u.Key, u.Blueprint})
	case u.Instructions == "":
		return on("instructions", "Range Unit %q needs instructions, a Markdown file", u.Key)
	case !(u.PassMark >= 0 && u.PassMark <= 1): // NaN too
		return on("pass_mark", "Range Unit %q: pass_mark %v is not a share of points above 0 and at most 1; leave it out for 1, all of them", u.Key, u.PassMark)
	case len(u.Checks) == 0:
		return on("checks", "Range Unit %q has no checks: it needs at least one, or nothing could pass it", u.Key)
	case u.Summary != "" && !oneLine(strings.TrimSpace(u.Summary)):
		return on("summary", "Range Unit %q: summary is more than one line or longer than %d characters", u.Key, maxLine)
	case u.Minutes < 0 || u.Minutes > maxMinutes:
		return on("minutes", "Range Unit %q: minutes %d is not between 0 and %d", u.Key, u.Minutes, maxMinutes)
	}
	u.Summary = strings.TrimSpace(u.Summary)
	if u.Debrief = strings.TrimSpace(u.Debrief); utf8.RuneCountInString(u.Debrief) > maxDebrief {
		return on("debrief", "Range Unit %q: the debrief is longer than %d characters", u.Key, maxDebrief)
	}
	if text := mdCode.ReplaceAll([]byte(u.Debrief), nil); mdImage.Match(text) || mdRefImage.Match(text) {
		return on("debrief", "Range Unit %q: the debrief shows an image, and it is text only; put the image on a page", u.Key)
	}
	if err := checkDiagrams([]byte(u.Debrief)); err != nil {
		return on("debrief", "Range Unit %q: %w", u.Key, err)
	}
	keys[u.Key] = true
	if u.PassMark == 0 {
		u.PassMark = 1
	}
	var err error
	if u.Instructions, err = markdown(u.Instructions); err != nil {
		return on("instructions", "Range Unit %q: %v", u.Key, err)
	}
	if name := u.RequireDomain; name != "" {
		if !slices.ContainsFunc(bvms[u.Blueprint], func(vm api.VM) bool {
			return vm.Name == name && vm.Windows && vm.DomainRole == "member" && vm.Domain != "" && !vm.Router
		}) ||
			!slices.ContainsFunc(u.Checks, func(k api.Check) bool { return k.Kind == "state" && k.VM == name }) {
			return on("require_domain", "Range Unit %q: require_domain must name a Windows domain member with a state Check in this unit", u.Key)
		}
	}
	checks := map[string]bool{}
	seeded := map[string]string{} // a seeded flag's VM and file, normalized, to the Check that writes it
	for i := range u.Checks {
		k := &u.Checks[i]
		where, field := fmt.Sprintf("Range Unit %q, check %q", u.Key, k.Key), fmt.Sprintf("checks/%d/", i)
		switch {
		case !folderName.MatchString(k.Key):
			return on(field+"key", "Range Unit %q: check %d needs a key of letters, digits, '.', '_', and '-'", u.Key, i+1)
		case checks[k.Key]:
			return on(field+"key", "Range Unit %q: the check key %q is used twice", u.Key, k.Key)
		case !kinds[k.Kind]:
			return on(field+"kind", "%s: kind %q is not flag, seeded_flag, state, or events", where, k.Kind)
		case strings.TrimSpace(k.Description) == "":
			return on(field+"description", "%s needs a description, which the learner sees", where)
		case k.Points < 1:
			return on(field+"points", "%s needs points, at least 1", where)
		case k.Expect != "" && k.Expect != "match" && k.Expect != "no_match":
			return on(field+"expect", "%s: expect %q is neither match nor no_match", where, k.Expect)
		case k.Kind == "flag" && k.Answer == "":
			return on(field+"answer", "%s: a flag check needs an answer, what the learner must type", where)
		case k.Kind == "flag" && len(strings.TrimSpace(k.Answer)) > MaxAnswer:
			return on(field+"answer", "%s: the answer is %d bytes, and Submit takes at most %d", where, len(strings.TrimSpace(k.Answer)), MaxAnswer)
		case k.Kind == "seeded_flag" && k.Path == "":
			return on(field+"path", "%s: a seeded_flag check needs a path, the file Guildhall writes the secret to, such as /root/flag.txt", where)
		case k.Kind == "seeded_flag" && strings.ContainsAny(k.Path, "{}\r\n\x00"):
			// The path reaches Ansible on the Ludus host as a role variable, which would run a {{ }} in it there.
			return on(field+"path", "%s: a seeded_flag path may not hold braces or line breaks", where)
		case k.Kind == "seeded_flag" && !absPath.MatchString(k.Path):
			return on(field+"path", "%s: path %q is not a whole path, such as /root/flag.txt or C:\\Users\\Public\\flag.txt", where, k.Path)
		case k.Kind == "state" && k.Command == "":
			return on(field+"command", "%s: a state check needs a command, which exits 0 once the work is done", where)
		case k.Kind != "flag" && !slices.Contains(names, k.VM):
			return on(field+"vm", "%s: the VM %q is not in the Range design %s, whose VMs are %s", where, k.VM, u.Blueprint, strings.Join(names, ", "))
		case foreign(*k) != "":
			return on(field+"kind", "%s has fields a %s check does not take: remove %s, or change its kind", where, k.Kind, foreign(*k))
		case k.Kind == "events":
			if err := checkEvents(*k, bvms[u.Blueprint]); err != nil {
				return within(field, fmt.Errorf("%s: %w", where, err))
			}
		}
		if len(k.Hints) > maxHints {
			return on(field+"hints", "%s has %d hints, more than %d", where, len(k.Hints), maxHints)
		}
		for n, h := range k.Hints {
			h = strings.TrimSpace(h)
			switch at := fmt.Sprintf("%shints/%d", field, n); {
			case h == "":
				return on(at, "%s: hint %d is empty", where, n+1)
			case utf8.RuneCountInString(h) > maxHint:
				return on(at, "%s: hint %d is longer than %d characters", where, n+1, maxHint)
			case slices.Contains(k.Hints[:n], h):
				return on(at, "%s: hint %d says what an earlier one does", where, n+1)
			}
			k.Hints[n] = h
		}
		if k.Kind == "seeded_flag" {
			// The grader writes each in Course order or by key, so two on one file leave a different flag.
			dst := k.VM + "\x00" + flagFile(k.Path)
			if other, ok := seeded[dst]; ok {
				return on(field+"path", "%s writes its flag to the same file as check %q on %s: give each seeded_flag a file of its own", where, other, k.VM)
			}
			seeded[dst] = k.Key
		}
		checks[k.Key] = true
		if k.Expect == "" {
			k.Expect = "match"
		}
	}
	return nil
}

// foreign names the fields of k that only another kind of Check takes.
func foreign(k api.Check) string {
	var out []string
	for _, x := range []struct {
		name  string
		set   bool
		kinds string
	}{
		{"answer", k.Answer != "", "flag"}, {"vm", k.VM != "", "seeded_flag state events"}, {"path", k.Path != "", "seeded_flag"},
		{"command", k.Command != "", "state"}, {"output", k.Output != "", "state"},
		{"source", k.Source != "", "events"}, {"event_id", k.EventID != 0, "events"}, {"pattern", k.Pattern != "", "events"},
	} {
		if x.set && !slices.Contains(strings.Fields(x.kinds), k.Kind) {
			out = append(out, x.name)
		}
	}
	return strings.Join(out, ", ")
}

// ChecksFit reports why a Range Unit's Checks cannot run on a Blueprint's range config, as at Course approval: a
// Check names a VM the config lacks, or an events Check reads a log its VM cannot give. Nil when they all can.
func ChecksFit(checks []api.Check, rangeConfig string) error {
	vms, err := checkVMs(rangeConfig)
	if err != nil {
		return err
	}
	for _, k := range checks {
		if k.Kind == "flag" {
			continue
		}
		if !slices.ContainsFunc(vms, func(vm api.VM) bool { return vm.Name == k.VM }) {
			return fmt.Errorf("check %q: the VM %s is not in the Range design", k.Key, k.VM)
		}
		if k.Kind == "events" {
			if err := checkEvents(k, vms); err != nil {
				return fmt.Errorf("check %q: %v", k.Key, err)
			}
		}
	}
	return nil
}

// checkEvents checks an events Check's source against its VM, and its pattern.
func checkEvents(k api.Check, vms []api.VM) error {
	windows, known := sources[k.Source]
	vm := vms[slices.IndexFunc(vms, func(vm api.VM) bool { return vm.Name == k.VM })]
	switch {
	case !known:
		return on("source", "source %q is not one of sysmon, security, powershell, auditd, or journal", k.Source)
	case windows && !vm.Windows:
		return on("source", "source %s reads a Windows VM, and %s is Linux", k.Source, k.VM)
	case !windows && vm.Windows:
		return on("source", "source %s reads a Linux VM, and %s is Windows", k.Source, k.VM)
	case k.Source == "sysmon" && !sysmonTemplates.MatchString(vm.Template):
		return on("source", "Sysmon does not run on the VM %s (template %s): it runs on Windows 11 and Windows Server 2019 and later. Read process starts from source security, event_id 4688, instead", k.VM, vm.Template)
	case windows && (k.EventID < 0 || k.EventID > 65535):
		return on("event_id", "event_id %d is not between 1 and 65535; leave it out to read every event of the log", k.EventID)
	case !windows && k.EventID != 0:
		return on("event_id", "event_id is for the Windows sources; leave it out")
	case strings.TrimSpace(k.Pattern) == "":
		return on("pattern", "an events check needs a pattern, a regular expression matched against each event's text")
	case len(k.Pattern) > maxPattern:
		return on("pattern", "pattern is longer than %d characters", maxPattern)
	}
	if _, err := regexp.Compile(k.Pattern); err != nil {
		return on("pattern", "pattern %q does not compile: %v", k.Pattern, err)
	}
	return nil
}

// checkVMs lists every VM a range config makes but the router, its name as written there: what a Check may name.
func checkVMs(rangeConfig string) ([]api.VM, error) {
	vms, _, err := Network(rangeConfig, nil)
	return slices.DeleteFunc(vms, func(vm api.VM) bool { return vm.Router }), err
}

// vmNames lists the vm_name of every VM a range config makes but the router, as written there: what a Check may name.
func vmNames(rangeConfig string) ([]string, error) {
	vms, err := checkVMs(rangeConfig)
	names := []string{}
	for _, vm := range vms {
		names = append(names, vm.Name)
	}
	return names, err
}
