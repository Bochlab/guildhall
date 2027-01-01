package catalog

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/source"
)

// A release is built once from a revision and never changes: what was tested is what is approved is what goes live.
// Its blueprints or courses row is what Ranges, Assignments and records point at. The path of one release is testing,
// review, approved, published. A newer one of the same project replaces it before it is approved.

// The states of a release.
const (
	stateTesting   = "testing"
	stateReview    = "review"
	stateApproved  = "approved"
	statePublished = "published"
	stateReturned  = "returned"
	stateReplaced  = "replaced"
)

var (
	ErrNoRelease = errors.New("no such release")
	// ErrOtherDigest refuses an approval of something other than what the approver was shown.
	ErrOtherDigest = errors.New("this is not the release you were shown: read it again, then approve")
)

// Freeze makes a release of project id's newest revision, which the caller names as base. The same content as the
// project's open release is that release. A new one ends the one before, which a key (byKey) may not do to a colleague's
// in review: nobody would have looked at the page that says so.
func (c *Catalog) Freeze(ctx context.Context, p db.Person, id int64, base int32, byKey bool) (db.Release, error) {
	q := db.New(c.pool)
	pr, last, err := projectOf(ctx, q, id)
	switch {
	case err != nil:
		return db.Release{}, err
	case last.Number != base || base == 0:
		return db.Release{}, &MovedError{Revision: last.Number, By: last.Email}
	}
	files, err := content(ctx, q, last.ID)
	if err != nil {
		return db.Release{}, err
	}
	rel := db.AddReleaseParams{ProjectID: id, Revision: last.Number, Person: p.ID, Email: p.Email}
	var insert func(ctx context.Context, q *db.Queries) error
	if pr.Kind == KindCourse {
		insert, err = c.freezeCourse(ctx, pr.Slug, files, &rel)
	} else {
		insert, err = c.freezeDesign(ctx, pr.Slug, files, &rel)
	}
	if err != nil {
		return db.Release{}, err
	}
	var out db.Release
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		// Still the newest, now that it is this write's turn: a clearing deletes what is neither that nor a release's.
		if _, last, err := projectOf(ctx, q, id); err != nil {
			return err
		} else if last.Number != base {
			return &MovedError{Revision: last.Number, By: last.Email}
		}
		if live, err := q.LastPublished(ctx, id); err == nil && live.Digest == rel.Digest {
			return refused("nothing in it changed since release %d", live.Number)
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		open, err := q.OpenRelease(ctx, id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case open.Digest == rel.Digest:
			out = open
			return nil
		case open.State == stateApproved:
			return refused("release %d is approved and not live yet: finish it or send it back first", open.Number)
		case open.State == stateReview && byKey && open.Person != p.ID:
			return refused("release %d by %s is in review, and a new release would end that: ask them, or make it signed in", open.Number, open.Email)
		default:
			if err := c.end(ctx, q, open, stateReplaced, ""); err != nil {
				return err
			}
		}
		if err := insert(ctx, q); err != nil {
			return err
		}
		if out, err = q.AddRelease(ctx, rel); err != nil {
			return err
		}
		left, err := forgeLeft(ctx, q) // with it
		if err == nil && left.bytes < 0 {
			err = left.full()
		}
		return err
	})
	return out, err
}

// freezeCourse builds the Course slug, and returns what stores it with the live release of each Range design it uses.
func (c *Catalog) freezeCourse(ctx context.Context, slug string, files source.Files, rel *db.AddReleaseParams) (func(context.Context, *db.Queries) error, error) {
	vms, err := c.blueprintVMs(ctx)
	if err != nil {
		return nil, err
	}
	co, p, err := buildCourse(files, slug, vms)
	if err != nil {
		return nil, err
	}
	m := p.Manifest
	if co.Units == nil {
		co.Units = []api.CourseUnit{}
	}
	units, err := json.Marshal(co.Units)
	if err != nil {
		return nil, err
	}
	manifest, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	designs := map[string]int64{}
	parts := [][]byte{[]byte(m.Fingerprint)}
	for _, s := range rangeBlueprints(co.Units) {
		b, err := db.New(c.pool).ApprovedBlueprint(ctx, s)
		if err != nil {
			return nil, err
		}
		designs[s] = b.ID
		parts = append(parts, []byte(s), []byte(b.Digest))
	}
	rel.Digest = digest(parts...)
	return func(ctx context.Context, q *db.Queries) error {
		row, err := q.InsertCourse(ctx, db.InsertCourseParams{Slug: slug, Digest: m.InputDigest, Title: co.Title, Description: co.Description, Style: co.Style,
			Units: units, SubmittedBy: rel.Email, Objectives: co.Objectives, Automatic: allAutomatic(m), Tags: co.tags})
		if err != nil {
			return err
		}
		rel.CourseID, rel.Number = sql.NullInt64{Int64: row.ID, Valid: true}, row.Version
		for path, b := range co.files {
			if path == importZip {
				continue // kept as the package's original
			}
			if err := q.SaveCourseFile(ctx, db.SaveCourseFileParams{CourseID: row.ID, Path: path, Data: b}); err != nil {
				return err
			}
			rel.Bytes += int64(len(b))
		}
		pkg := db.InsertCoursePackageParams{CourseID: row.ID, Source: co.source(), BuildRevision: m.BuildRevision, Fingerprint: m.Fingerprint,
			ZipSha256: m.ZipSHA256, ZipSize: int32(len(p.Zip)), Zip: p.Zip, Manifest: manifest, ActivityKey: cmi5.UUID()}
		for _, a := range m.AUs {
			if a.Kind == "publisher" && pkg.Source == sourceImport {
				pkg.PublisherAus++
			}
		}
		if m.Original != nil {
			pkg.OriginalSha256 = sql.NullString{String: m.Original.SHA256, Valid: true}
			pkg.OriginalSize = sql.NullInt32{Int32: int32(m.Original.Size), Valid: true}
			pkg.Original = co.files[importZip]
		}
		rel.Bytes += int64(len(units) + len(manifest) + len(pkg.Zip) + len(pkg.Original))
		if err := q.InsertCoursePackage(ctx, pkg); err != nil {
			return err
		}
		for s, b := range designs {
			if err := q.AddCourseDesign(ctx, db.AddCourseDesignParams{CourseID: row.ID, Slug: s, BlueprintID: b}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// freezeDesign checks the Range design slug, and returns what stores it with the roles, collections and templates it
// needs.
func (c *Catalog) freezeDesign(ctx context.Context, slug string, files source.Files, rel *db.AddReleaseParams) (func(context.Context, *db.Queries) error, error) {
	b, need, archives, err := c.design(ctx, files, slug)
	if err != nil {
		return nil, err
	}
	rel.Digest, rel.Bytes = b.Digest, int64(len(b.RangeConfig)+len(b.Banner)) // the archives are shared, and counted by themselves
	var ws []byte
	if b.Workstation != nil {
		if ws, err = json.Marshal(b.Workstation); err != nil {
			return nil, err
		}
	}
	return func(ctx context.Context, q *db.Queries) error {
		id, err := q.InsertBlueprint(ctx, db.InsertBlueprintParams{Slug: b.Slug, Digest: b.Digest, Version: b.Version, Name: b.Name, Description: b.Description, Tags: b.Tags,
			RangeConfig: b.RangeConfig, Requirements: b.Requirements, Workstation: ws, SubmittedBy: rel.Email, Banner: b.Banner})
		if err != nil {
			return err
		}
		live, err := q.LastPublished(ctx, rel.ProjectID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		rel.BlueprintID, rel.Number = sql.NullInt64{Int64: id, Valid: true}, live.Number+1
		for _, d := range need {
			dep, err := q.AddDependency(ctx, db.AddDependencyParams{Kind: d.Kind, Name: d.Name, Version: d.Version, Origin: d.Origin, Digest: d.Digest})
			if errors.Is(err, sql.ErrNoRows) { // known already
				var known db.Dependency
				known, err = q.GetDependencyVersion(ctx, db.GetDependencyVersionParams{Kind: d.Kind, Name: d.Name, Version: d.Version, Digest: d.Digest})
				dep = known.ID
			}
			if err != nil {
				return err
			}
			if a := archives[d.key()]; a != nil {
				if err := q.SaveArchive(ctx, db.SaveArchiveParams{DependencyID: dep, Archive: a}); err != nil {
					return err
				}
			}
			if err := q.LinkDependency(ctx, db.LinkDependencyParams{BlueprintID: id, DependencyID: dep}); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// end takes a release that is not live out of the way: its row is kept, and nobody can launch or start it.
func (c *Catalog) end(ctx context.Context, q *db.Queries, r db.Release, state, reason string) error {
	n, err := q.ReleaseState(ctx, db.ReleaseStateParams{ID: r.ID, Was: r.State, State: state, Reason: reason})
	if err != nil {
		return err
	} else if n == 0 {
		return refused("release %d changed meanwhile: read it again", r.Number)
	}
	if r.CourseID.Valid {
		return q.DropCourse(ctx, r.CourseID.Int64)
	}
	return q.DropBlueprint(ctx, r.BlueprintID.Int64)
}

func (c *Catalog) getRelease(ctx context.Context, q *db.Queries, id int64) (db.Release, error) {
	r, err := q.GetRelease(ctx, id)
	err = db.NoRow(err, ErrNoRelease)
	return r, err
}

// lastDesign is the Range design release that went live last before release r, nil for none.
func lastDesign(ctx context.Context, q *db.Queries, r db.Release) (*db.Blueprint, error) {
	live, err := q.LastPublished(ctx, r.ProjectID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && live.ID == r.ID {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	b, err := q.GetBlueprint(ctx, live.BlueprintID.Int64)
	return &b, err
}

// code says what release r would newly run on the Ludus host; empty for a Course, which runs nothing there.
func (c *Catalog) code(ctx context.Context, r db.Release) ([]string, error) {
	if !r.BlueprintID.Valid || r.PublishedAt.Valid {
		return []string{}, nil
	}
	q := db.Or(ctx, c.pool)
	g, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	b, err := q.GetBlueprint(ctx, r.BlueprintID.Int64)
	if err != nil {
		return nil, err
	}
	last, err := lastDesign(ctx, q, r)
	if err != nil {
		return nil, err
	}
	return g.newCode(b, last)
}

// makers lists by ID and email who made what release r holds: they cannot be its second person. commits are the emails
// that Git commits pulled for it name: nobody checked those, so they make nobody a maker and only rule people out.
func makers(ctx context.Context, q *db.Queries, r db.Release) (out []db.ContributorsRow, commits []string, err error) {
	live, err := q.LastPublished(ctx, r.ProjectID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	rows, err := q.CommitEmails(ctx, db.CommitEmailsParams{ProjectID: r.ProjectID, Number: r.Revision, Published: live.Revision})
	if err != nil {
		return nil, nil, err
	}
	for _, x := range rows {
		commits = append(commits, strings.Split(x, "\n")...)
	}
	out, err = q.Contributors(ctx, db.ContributorsParams{ProjectID: r.ProjectID, Number: r.Revision, Published: live.Revision})
	if !slices.ContainsFunc(out, func(m db.ContributorsRow) bool { return m.Person == r.Person }) {
		out = append(out, db.ContributorsRow{Person: r.Person, Email: r.Email})
	}
	slices.SortFunc(out, func(a, b db.ContributorsRow) int { return strings.Compare(a.Email, b.Email) })
	return out, commits, err
}

// helped reports whether the person id with email is one of them.
func helped(id int64, email string, makers []db.ContributorsRow) bool {
	return slices.ContainsFunc(makers, func(m db.ContributorsRow) bool { return m.Person == id || m.Email == email })
}

// mayApprove refuses person id as the approver of release r, by who they are now and what r holds now.
func (c *Catalog) mayApprove(ctx context.Context, q *db.Queries, id int64, r db.Release, code []string) error {
	p, err := q.GetPerson(ctx, id)
	if err != nil {
		return db.NoRow(err, forbidden("who approved this release is gone from Guildhall"))
	}
	s, err := q.GetSettings(ctx)
	if err != nil {
		return err
	}
	switch {
	case p.Disabled || p.Deleting || !Author(p):
		return forbidden("%s may not approve releases: that takes an Author or an Admin", p.Email)
	case len(code) > 0 && !p.IsAdmin:
		return needsAdmin(code)
	case !s.SecondPerson:
		return nil
	case p.IsAdmin:
		if yes, err := c.shipped(ctx, q, r); err != nil || yes { // others tested and reviewed it, where Guildhall is built
			return err
		}
	}
	ms, commits, err := makers(ctx, q, r)
	switch {
	case err != nil:
		return err
	case helped(p.ID, p.Email, ms):
		return forbidden("%s helped to make this release, so someone else approves it", p.Email)
	case slices.Contains(commits, p.Email):
		return forbidden("a commit in this release names %s as its author or committer, so someone else approves it", p.Email)
	case !p.IsAdmin && erasedMaker(ms, commits):
		return forbidden("a person who was erased helped to make this release, and may be back with another account, so an Admin approves it")
	}
	return nil
}

// alone reports whether p needs no second person for release r. Whether they may approve it is mayApprove's to say.
func (c *Catalog) alone(ctx context.Context, q *db.Queries, r db.Release, p db.Person) (bool, error) {
	s, err := q.GetSettings(ctx)
	if err != nil || !s.SecondPerson {
		return err == nil, err
	}
	if !p.IsAdmin {
		return false, nil
	}
	return c.shipped(ctx, q, r)
}

// erasedMaker reports whether someone who helped is known no more: a new account of theirs looks like anybody's.
func erasedMaker(makers []db.ContributorsRow, commits []string) bool {
	return slices.Contains(commits, db.Erased) || slices.ContainsFunc(makers, func(m db.ContributorsRow) bool { return m.Email == db.Erased })
}

// mayApproveNow is mayApprove for person p, who asks: an Admin who works as an Author lets no code in either.
func (c *Catalog) mayApproveNow(ctx context.Context, q *db.Queries, p db.Person, r db.Release, code []string) error {
	if len(code) > 0 && !p.IsAdmin {
		return needsAdmin(code)
	}
	return c.mayApprove(ctx, q, p.ID, r, code)
}

func needsAdmin(code []string) error {
	return forbidden("it brings new code to the Ludus server (%s), so an Admin approves it", strings.Join(code, "; "))
}

// Submit sends release id to review.
func (c *Catalog) Submit(ctx context.Context, p db.Person, id int64, req api.ReleaseNote) (db.Release, error) {
	note, err := checkNote(req.Note)
	if err != nil {
		return db.Release{}, err
	}
	var r db.Release
	err = c.pool.Tx(ctx, func(tx *db.Tx) (err error) {
		ctx := db.InTx(ctx, tx)
		q := db.New(tx)
		if r, err = c.getRelease(ctx, q, id); err != nil {
			return err
		}
		if n, err := q.SubmitRelease(ctx, db.SubmitReleaseParams{ID: id, Note: note, Person: p.ID, Email: p.Email}); err != nil {
			return err
		} else if n == 0 {
			return refused("release %d is not one to send to review: it is %s", r.Number, r.State)
		}
		if req.Reviewer == "" {
			return nil
		}
		invalid := refused("choose another eligible Author or Admin for review")
		reviewer, err := q.GetPersonByEmail(ctx, req.Reviewer)
		if errors.Is(err, sql.ErrNoRows) || err == nil && reviewer.ID == p.ID {
			return invalid
		}
		if err != nil {
			return err
		}
		code, err := c.code(ctx, r)
		if err != nil {
			return err
		}
		// Validate inside the same transaction, including any change of role since the picker opened.
		if err := c.mayApprove(ctx, q, reviewer.ID, r, code); err != nil {
			var no *RefusedError
			if errors.As(err, &no) {
				return invalid
			}
			return err
		}
		return q.RequestReviewer(ctx, db.RequestReviewerParams{ReleaseID: id, PersonID: reviewer.ID})
	})
	return r, err
}

// Return sends release id back to its makers, or takes it back, with by's comments.
func (c *Catalog) Return(ctx context.Context, by string, id int64, req api.ReleaseNote) (db.Release, error) {
	reason, err := checkNote(req.Note)
	if err != nil {
		return db.Release{}, err
	}
	var r db.Release
	err = c.pool.Write(ctx, func(q *db.Queries) (err error) {
		if r, err = c.getRelease(ctx, q, id); err != nil {
			return err
		}
		if !slices.Contains([]string{stateTesting, stateReview, stateApproved}, r.State) {
			return refused("release %d is %s", r.Number, r.State)
		}
		if err := comment(ctx, q, by, r, req.Comments); err != nil {
			return err
		}
		return c.end(ctx, q, r, stateReturned, reason)
	})
	return r, err
}

// tested says what keeps the test runs of release r from having shown that it works; empty when they did.
func (c *Catalog) tested(ctx context.Context, q *db.Queries, r db.Release) (string, error) {
	runs, err := q.ListTestRuns(ctx, r.ID)
	if err != nil {
		return "", err
	}
	passed := func(unit string) bool {
		i := slices.IndexFunc(runs, func(t db.ListTestRunsRow) bool { return t.TestRun.Unit == unit && finished(t) })
		return i >= 0 && runs[i].TestRun.State == "passed"
	}
	if r.BlueprintID.Valid {
		if passed("") {
			return "", nil
		}
		return "No passed test run of this release", nil
	}
	co, err := q.GetCourse(ctx, r.CourseID.Int64)
	if err != nil {
		return "", err
	}
	units, err := rangeUnits(co.Units)
	if err != nil {
		return "", err
	}
	var missing []string
	for _, u := range units {
		if !passed(u.Key) {
			missing = append(missing, u.Key)
		}
	}
	if len(missing) == 0 {
		return "", nil
	}
	return "These Range Units have no passed test run: " + strings.Join(missing, ", "), nil
}

// LetCode lets the new code of release id onto the Ludus server for a test run, before its review: an Admin's
// approval of that code, by the same rules as the release's.
func (c *Catalog) LetCode(ctx context.Context, p db.Person, id int64, digest string) (db.Release, []Installation, error) {
	r, err := c.getRelease(ctx, db.New(c.pool), id)
	if err != nil {
		return r, nil, err
	}
	code, err := c.code(ctx, r)
	if err != nil {
		return r, nil, err
	}
	switch {
	case r.State != stateTesting && r.State != stateReview:
		return r, nil, refused("release %d is %s", r.Number, r.State)
	case len(code) == 0:
		return r, nil, refused("release %d brings no new code", r.Number)
	case digest != r.Digest:
		return r, nil, ErrOtherDigest
	}
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		if err := c.mayApproveNow(ctx, q, p, r, code); err != nil {
			return err
		}
		if err := c.approveCode(ctx, q, r); err != nil {
			return err
		}
		g, err := c.load(db.InTx(ctx, tx))
		if err != nil {
			return err
		}
		return q.LetCode(ctx, db.LetCodeParams{ID: id, CodeBy: p.Email, CodeAt: db.At(c.Now()), CodeAffects: g.affectedBy(r)})
	})
	if err != nil {
		return r, nil, err
	}
	done, err := c.installCode(ctx, r, true)
	return r, done, err
}

// letFor is how long an Admin's decision to let code in for test runs holds.
const letFor = 7 * 24 * time.Hour

// letIn reports whether an Admin let the code of release r in for a test run, not long ago, and it takes the place of
// code of no live design that Admin was not shown.
func (c *Catalog) letIn(g graph, r db.Release) bool {
	return r.CodeBy != "" && c.Now().Sub(r.CodeAt.Time) <= letFor &&
		!slices.ContainsFunc(g.affectedBy(r), func(id int64) bool { return !slices.Contains(r.CodeAffects, id) })
}

// affectedBy lists the live designs that the code of Range design release r would take the place of code of.
func (g graph) affectedBy(r db.Release) []int64 {
	out := []int64{}
	for _, d := range g.deps {
		if slices.Contains(g.links[r.BlueprintID.Int64], d.ID) && !g.settled(d) {
			_, ids := g.affected(d)
			out = append(out, ids...)
		}
	}
	return out
}

// settled reports whether nothing is to be installed for version d: Ludus holds it for good, it is Guildhall's or Ludus's
// own, or it is history.
func (g graph) settled(d db.Dependency) bool {
	return g.installed(d) || managed(d) || g.builtin(d) || g.historical(d)
}

// replaces says whose copy on Ludus each new piece of code of release r takes the place of: which live designs run it,
// or that Guildhall did not install it, and so cannot put it back. held is what Ludus has.
func (g graph) replaces(r db.Release, held []ludus.Installed) []string {
	out := []string{}
	for _, d := range g.deps {
		if !slices.Contains(g.links[r.BlueprintID.Int64], d.ID) || g.settled(d) {
			continue
		}
		if live, _ := g.affected(d); len(live) > 0 {
			out = append(out, fmt.Sprintf("%s %s: %s", d.Kind, d.Name, strings.Join(live, ", ")))
		} else if slices.ContainsFunc(held, func(x ludus.Installed) bool { return x.Kind == d.Kind && x.Name == d.Name }) &&
			!slices.ContainsFunc(g.deps, func(o db.Dependency) bool { return o.Kind == d.Kind && o.Name == d.Name && o.InstalledAt.Valid }) {
			out = append(out, fmt.Sprintf("%s %s: a copy on Ludus that Guildhall did not install and cannot put back", d.Kind, d.Name))
		}
	}
	return out
}

func (c *Catalog) approveCode(ctx context.Context, q *db.Queries, r db.Release) error {
	links, err := q.ListBlueprintDependencies(ctx)
	if err != nil {
		return err
	}
	for _, l := range links {
		if l.BlueprintID == r.BlueprintID.Int64 && l.Status == "candidate" {
			if err := q.ApproveDependency(ctx, l.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Approve records that person p approves release id as they were shown it, by digest, and makes it live. req.Reason is
// theirs when its test runs did not pass. A release that was not sent to review goes there by the same press when p needs
// nobody else: with the second person off, or for ready-made content. Whom a Course is for, req.Public, is an Admin's to
// say, and counts from the moment it goes live by this press: one that does not stays as it was.
func (c *Catalog) Approve(ctx context.Context, p db.Person, id int64, req api.ReleaseApprove) (db.Release, []Installation, error) {
	why, err := checkNote(req.Reason)
	if err != nil {
		return db.Release{}, nil, err
	}
	if req.Public != nil && !p.IsAdmin {
		return db.Release{}, nil, forbidden("an Admin decides whether everyone can take a Course")
	}
	var r db.Release
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		q, ctx := db.New(tx), db.InTx(ctx, tx)
		var err error
		if r, err = c.getRelease(ctx, q, id); err != nil {
			return err
		}
		code, err := c.code(ctx, r)
		if err != nil {
			return err
		}
		if err := c.mayApproveNow(ctx, q, p, r, code); err != nil {
			return err
		}
		if r.State == stateTesting {
			if yes, err := c.alone(ctx, q, r, p); err != nil {
				return err
			} else if yes {
				if _, err := q.SubmitRelease(ctx, db.SubmitReleaseParams{ID: id, Note: r.Note, Person: p.ID, Email: p.Email}); err != nil {
					return err
				}
				if r, err = c.getRelease(ctx, q, id); err != nil {
					return err
				}
			}
		}
		untested, err := c.tested(ctx, q, r)
		switch {
		case err != nil:
			return err
		case r.State != stateReview:
			return refused("release %d is %s, not in review", r.Number, r.State)
		case req.Digest != r.Digest:
			return ErrOtherDigest
		case untested != "" && why == "":
			return refused("say why it can be published without passed test runs. %s", untested)
		case untested == "":
			why = ""
		}
		if r.BlueprintID.Valid {
			if !slices.Contains(Ranks, req.Rank) {
				return ErrBadRank
			}
			if err := c.approveCode(ctx, q, r); err != nil {
				return err
			}
		} else {
			req.Rank = ""
			if req.Public != nil && *req.Public {
				if co, err := q.GetCourse(ctx, r.CourseID.Int64); err != nil {
					return err
				} else if co.Style == "exam" {
					return ErrExamPublic
				}
			}
		}
		if err := c.blocks(ctx, r); err != nil {
			return err
		}
		if n, err := q.ApproveRelease(ctx, db.ApproveReleaseParams{ID: id, Approver: p.ID, ApproverEmail: p.Email, Rank: req.Rank, Reason: why}); err != nil {
			return err
		} else if n == 0 {
			return refused("release %d changed meanwhile: read it again", r.Number)
		}
		return nil
	})
	if err != nil {
		return db.Release{}, nil, err // nothing was approved
	}
	now, done, err := c.publish(ctx, id, req.Public)
	if now.ID == 0 {
		now = r
	}
	return now, done, err
}

// blocks refuses release r for what the catalog finds wrong with its Course or Blueprint.
func (c *Catalog) blocks(ctx context.Context, r db.Release) error {
	found, _, err := c.findings(ctx, r, c.Blueprints)
	if err == nil && len(found) > 0 {
		err = &BlockedError{found}
	}
	return err
}

// findings are what stops release r and what its approver should know: a shared copy on Ludus its code replaces, a
// version its test run did not use, a copy that is not what was approved.
// designs is Review, or Blueprints in a transaction, which must not ask Ludus.
func (c *Catalog) findings(ctx context.Context, r db.Release, designs func(context.Context) ([]api.Blueprint, error)) (blocks, warnings []string, err error) {
	if r.CourseID.Valid {
		cs, err := c.Courses(ctx)
		if err != nil {
			return nil, nil, err
		}
		co := cs[slices.IndexFunc(cs, func(x api.Course) bool { return x.ID == r.CourseID.Int64 })]
		return co.Blocks, co.Warnings, nil
	}
	bs, err := designs(ctx)
	if err != nil {
		return nil, nil, err
	}
	b := bs[slices.IndexFunc(bs, func(x api.Blueprint) bool { return x.ID == r.BlueprintID.Int64 })]
	for _, u := range b.Unverified {
		b.Warnings = append(b.Warnings, fmt.Sprintf("Not proved by a test run: %s %s %s (%s).", u.Kind, u.Name, u.Version, u.Reason))
	}
	return b.Blocks, b.Warnings, nil
}

// Publish makes an approved release live: it installs on Ludus what the release needs, and then changes the catalog
// in one step. Until then the old release stays live. What stops it is kept with the release, and calling it again
// goes on from there. Its approver must still be one who may approve it.
func (c *Catalog) Publish(ctx context.Context, id int64) (r db.Release, done []Installation, err error) {
	return c.publish(ctx, id, nil)
}

// publish is Publish, and makes a Course Public or Private as it goes live; public nil leaves that as it is.
func (c *Catalog) publish(ctx context.Context, id int64, public *bool) (r db.Release, done []Installation, err error) {
	cl, err := c.pool.Claim(ctx, fmt.Sprintf("release %d", id))
	if err != nil {
		return r, nil, err
	}
	defer cl.Release()
	q := db.New(c.pool)
	if r, err = c.getRelease(ctx, q, id); err != nil {
		return r, nil, err
	}
	if r.State != stateApproved {
		return r, nil, refused("release %d is %s", r.Number, r.State)
	}
	if err = c.stillApproved(ctx, q, r); err == nil && r.BlueprintID.Valid {
		done, err = c.installCode(ctx, r, false)
	}
	if err == nil {
		err = c.pool.Tx(ctx, func(tx *db.Tx) error { return c.goLive(ctx, tx, r, public) })
	}
	if err != nil {
		// Kept also when the request that asked is gone.
		keep := context.WithoutCancel(ctx)
		return r, done, errors.Join(err, c.pool.Write(keep, func(q *db.Queries) error {
			return q.ReleaseProblem(keep, db.ReleaseProblemParams{ID: id, Problem: err.Error(), Tries: r.Tries + 1, TryAt: db.At(c.Now().Add(retryAfter(r.Tries)))})
		}))
	}
	r, err = q.GetRelease(ctx, id)
	return r, done, err
}

// retryAfter is how long after its tries+1st failure an approved release is tried again: 1, 2, 4, 8, then 15 minutes.
func retryAfter(tries int32) time.Duration { return min(time.Minute<<min(tries, 4), 15*time.Minute) }

// stillApproved refuses a release whose approver lost the right to approve it. The code it brings was approved with
// it, so it is judged as when it was: an Author's approval never covered any.
func (c *Catalog) stillApproved(ctx context.Context, q *db.Queries, r db.Release) error {
	code, err := c.code(ctx, r)
	if err != nil {
		return err
	}
	if err := c.mayApprove(ctx, q, r.Approver, r, code); err != nil {
		return fmt.Errorf("its approval no longer counts: %w. Send it back, and send it to review again", err)
	}
	return nil
}

func (c *Catalog) goLive(ctx context.Context, tx *db.Tx, r db.Release, public *bool) error {
	q, ctx := db.New(tx), db.InTx(ctx, tx)
	if err := c.stillApproved(ctx, q, r); err != nil {
		return err
	}
	if public != nil && r.CourseID.Valid { // before blocks, which refuses a Public Exam
		if _, err := q.SetCoursePublic(ctx, db.SetCoursePublicParams{ID: r.CourseID.Int64, Public: *public}); err != nil {
			return err
		}
	}
	if err := c.blocks(ctx, r); err != nil {
		return err
	}
	if n, err := q.PublishRelease(ctx, r.ID); err != nil {
		return err
	} else if n == 0 {
		return refused("release %d changed meanwhile: read it again", r.Number)
	}
	if r.CourseID.Valid {
		co, err := q.GetCourse(ctx, r.CourseID.Int64)
		if err != nil {
			return err
		}
		if err := q.ReplaceLiveCourse(ctx, co.Slug); err != nil {
			return err
		}
		if n, err := q.ApproveCourse(ctx, co.ID); err != nil || n == 0 {
			return cmp.Or(err, ErrNotCandidate)
		}
		return nil
	}
	b, err := q.GetBlueprint(ctx, r.BlueprintID.Int64)
	if err != nil {
		return err
	}
	if err := q.ApproveBlueprint(ctx, db.ApproveBlueprintParams{ID: b.ID, Rank: sql.NullString{String: r.Rank, Valid: true}}); err != nil {
		return err
	}
	_, err = q.ReplaceLiveBlueprints(ctx, db.ReplaceLiveBlueprintsParams{Slug: b.Slug, ID: b.ID})
	return err
}

// installCode installs on Ludus the approved roles, collections and templates of Range design release r that are not
// there yet, one after another, and refuses while a template is not built. For a test run it stops at the templates,
// which take a build of an hour and then stay: a role or collection is there only while the test Range deploys (ReadyTest).
func (c *Catalog) installCode(ctx context.Context, r db.Release, test bool) ([]Installation, error) {
	var done []Installation
	g, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	var templates []string
	for _, d := range g.deps {
		if !slices.Contains(g.links[r.BlueprintID.Int64], d.ID) || d.Kind != "template" && (test || g.settled(d)) || managed(d) || g.builtin(d) || g.historical(d) {
			continue
		}
		if d.Kind == "template" {
			templates = append(templates, d.Name)
		}
		if g.installed(d) {
			continue
		}
		x := g.dependency(d)
		in, err := c.Install(ctx, d.ID, &api.InstallRequest{Replacing: x.Replacing, Affects: x.Affects, AffectsIDs: x.AffectsIDs, Restore: x.Restores})
		done = append(done, in)
		if err != nil {
			return done, fmt.Errorf("the %s %s is not installed on Ludus: %w", d.Kind, d.Name, err)
		}
	}
	if len(templates) == 0 {
		return done, nil
	}
	ts, err := c.ludus.Templates(ctx)
	if err != nil {
		return done, err
	}
	building, err := c.ludus.BuildingTemplates(ctx)
	if err != nil {
		return done, err
	}
	for _, name := range templates {
		i := slices.IndexFunc(ts, func(t ludus.Template) bool { return t.Name == name })
		switch {
		case i < 0:
			return done, refused("Ludus no longer holds the template %s: an Admin installs it again on the Admin page Roles and templates", name)
		case ts[i].Built:
			continue
		case !slices.Contains(building, name):
			if err := c.ludus.BuildTemplate(ctx, name); err != nil {
				return done, err
			}
		}
		return done, refused("Ludus is still building the template %s: the release can be tested, and goes live, once it is built", name)
	}
	return done, nil
}

// GoOn tries again to make every approved release live that is due for it, each on its own.
func (c *Catalog) GoOn(ctx context.Context, audits *audit.Log) error {
	ids, err := db.New(c.pool).WaitingReleases(ctx, db.At(c.Now()))
	var failed []error
	for _, id := range ids {
		_, done, err := c.Publish(ctx, id)
		if err != nil && !errors.As(err, new(*RefusedError)) { // a refusal is on the release's page
			failed = append(failed, fmt.Errorf("release %d: %w", id, err))
		}
		note := func(action, kind string, id int64) {
			failed = append(failed, audits.Record(ctx, audit.Event{Action: action, Principal: "guildhall", Target: fmt.Sprintf("%s:%d", kind, id), Outcome: audit.OK, Correlation: "release-" + rand.Text()}))
		}
		for _, d := range done {
			if d.Installed {
				note("catalog.install_dependency", "dependency", d.Dependency.ID)
			} else if d.Removed != nil {
				note("catalog.remove_template", "dependency", d.Removed.ID)
			}
		}
		if err == nil {
			note("forge.publish", "release", id)
		}
	}
	return errors.Join(append(failed, err)...)
}

// HostCodeError refuses to bring back a Range design whose code must go onto the Ludus host again, until an Admin
// confirms that by the release's digest.
type HostCodeError struct {
	Digest   string
	Installs []string
}

func (e *HostCodeError) Error() string {
	return "Ludus no longer holds all that this release runs there, so bringing it back installs code on the Ludus host again: " + strings.Join(e.Installs, ", ")
}

// missing lists what of Range design release r must be installed on Ludus, or built there, before it can launch.
func (c *Catalog) missing(ctx context.Context, r db.Release) ([]string, error) {
	g, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	var out, templates []string
	for _, d := range g.deps {
		if !slices.Contains(g.links[r.BlueprintID.Int64], d.ID) {
			continue
		}
		if !g.settled(d) {
			out = append(out, d.Kind+" "+d.Name)
		} else if d.Kind == "template" && g.installed(d) {
			templates = append(templates, d.Name)
		}
	}
	if len(templates) == 0 {
		return out, nil
	}
	ts, err := c.ludus.Templates(ctx)
	for _, name := range templates {
		if !slices.ContainsFunc(ts, func(t ludus.Template) bool { return t.Name == name && t.Built }) {
			out = append(out, "template "+name)
		}
	}
	return out, err
}

// BringBack makes the retired version id of a Course or Range design live again for person p: the release that was
// approved, so nobody reviews it anew. What of its code Ludus no longer holds is installed first, as it was approved;
// that takes an Admin, who names the release's digest once they were shown what goes there.
func (c *Catalog) BringBack(ctx context.Context, p db.Person, course bool, id int64, digest string) (r db.Release, done []Installation, err error) {
	row, err := db.New(c.pool).ReleaseOfVersion(ctx, db.ReleaseOfVersionParams{Course: course, ID: id})
	if err != nil {
		return r, nil, db.NoRow(err, ErrNoRelease)
	}
	r = row.Release
	cl, err := c.pool.Claim(ctx, fmt.Sprintf("release %d", r.ID))
	if err != nil {
		return r, nil, err
	}
	defer cl.Release()
	if !course {
		needs, err := c.missing(ctx, r)
		switch {
		case err != nil:
			return r, nil, err
		case len(needs) > 0 && !p.IsAdmin:
			return r, nil, forbidden("Ludus no longer holds all that release %d runs there (%s), and an Admin alone installs code on the Ludus host: ask one to bring it back", r.Number, strings.Join(needs, ", "))
		case len(needs) > 0 && digest != r.Digest:
			return r, nil, &HostCodeError{Digest: r.Digest, Installs: needs}
		case len(needs) > 0:
			if done, err = c.installCode(ctx, r, false); err != nil {
				return r, done, err
			}
		}
	}
	return r, done, c.pool.Tx(ctx, func(tx *db.Tx) error {
		q := db.New(tx)
		row, err := q.ReleaseOfVersion(ctx, db.ReleaseOfVersionParams{Course: course, ID: id})
		if err != nil {
			return err
		}
		if !row.Newest {
			return refused("a newer release took the place of release %d since", r.Number)
		}
		back := q.BringBackBlueprint
		if course {
			back = q.BringBackCourse
		}
		if n, err := back(ctx, id); err != nil {
			return err
		} else if n == 0 {
			return refused("release %d is not retired", r.Number)
		}
		if !course {
			return nil
		}
		if err := examClosed(ctx, q, id); err != nil {
			return refused("%s", err)
		}
		return q.OpenArchivedBoards(ctx, id)
	})
}

// examClosed says why version id of a Course may not be taken as an Exam now: a Range design it launches is Public, so
// anyone could try it outside. nil for any other Course.
func examClosed(ctx context.Context, q *db.Queries, id int64) error {
	open, err := q.ExamOpenDesigns(ctx, id)
	if err == nil && len(open) > 0 {
		return &AssignmentError{fmt.Sprintf("this Exam launches a Range design that is Public now (%s), so anyone could try it outside the Exam: make that Private first", strings.Join(open, ", "))}
	}
	return err
}

// ReadyTest has Ludus hold the roles and collections that the test run of Range design release id runs, right before
// its Range is made, and keeps which version was there before. busy says what it waits for: Ludus holds one of a name, so
// no deploy that reads another version may be running. An Admin let this code in (letIn).
func (c *Catalog) ReadyTest(ctx context.Context, audits *audit.Log, id int64) (busy string, err error) {
	r, err := c.getRelease(ctx, db.New(c.pool), id)
	if err != nil || !r.BlueprintID.Valid {
		return "", err
	}
	if _, _, err := c.TestOf(ctx, id, ""); err != nil || r.CodeBy == "" {
		return "", err
	}
	g, err := c.load(ctx)
	if err != nil {
		return "", err
	}
	for _, d := range g.deps {
		if !slices.Contains(g.links[r.BlueprintID.Int64], d.ID) || d.Kind == "template" || g.settled(d) {
			continue
		}
		if ready, err := c.lend(ctx, audits, d.ID); err != nil {
			return "", fmt.Errorf("the %s %s is not installed on Ludus: %w", d.Kind, d.Name, err)
		} else if !ready {
			return fmt.Sprintf("Another Range is deploying with another version of the %s %s, and Ludus holds one at a time. This test run goes on by itself after it.", d.Kind, d.Name), nil
		}
	}
	return "", nil
}

// lend puts version id of a role or collection on Ludus for a test run, unless a deploy reads another.
func (c *Catalog) lend(ctx context.Context, audits *audit.Log, id int64) (ready bool, err error) {
	d, err := db.New(c.pool).GetDependency(ctx, id)
	if err != nil {
		return false, err
	}
	cl, err := c.pool.Claim(ctx, DependencyClaim(d.Kind, d.Name))
	if err != nil {
		return false, err
	}
	defer cl.Release()
	held := false
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		now, err := q.OnLudus(ctx, db.OnLudusParams{Kind: d.Kind, Name: d.Name})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if held = now.ID == id && now.InstalledAt.Valid; held {
			ready = true
			return nil
		}
		before := now.ID // 0 when Guildhall installed none
		if now.LentOver.Valid {
			before = now.LentOver.Int64
		}
		if busy, err := q.NameInUse(ctx, db.NameInUseParams{Kind: d.Kind, Name: d.Name, But: id}); err != nil || busy || before == id {
			return err
		}
		ready = true
		if err := q.EndLoan(ctx, db.EndLoanParams{Kind: d.Kind, Name: d.Name}); err != nil {
			return err
		}
		return q.Lend(ctx, db.LendParams{ID: id, LentOver: sql.NullInt64{Int64: before, Valid: true}})
	})
	if err != nil || !ready || held {
		return ready, err
	}
	if err := c.put(ctx, d); err != nil {
		return false, err
	}
	return true, errors.Join(c.pool.Write(ctx, func(q *db.Queries) error { return q.Lent(ctx, id) }),
		audits.Record(ctx, audit.Event{Action: "catalog.lend_dependency", Principal: "guildhall", Target: fmt.Sprintf("dependency:%d", id), Outcome: audit.OK, Correlation: "test-" + rand.Text()}))
}

// PutBack puts back on Ludus the version of each role and collection that a test run's took the place of, once no
// deploy reads that one: a Range that is deployed has no more use of it. It also ends what a crash or a failed call left
// half done. A template stays, as each way takes a build of an hour: the Admin was told of that.
func (c *Catalog) PutBack(ctx context.Context, audits *audit.Log) error {
	lent, err := db.New(c.pool).LentDependencies(ctx)
	failed := []error{err}
	for _, l := range lent {
		failed = append(failed, c.putBack(ctx, audits, l))
	}
	return errors.Join(failed...)
}

func (c *Catalog) putBack(ctx context.Context, audits *audit.Log, l db.Dependency) error {
	cl, err := c.pool.Claim(ctx, DependencyClaim(l.Kind, l.Name))
	if err != nil {
		return err
	}
	defer cl.Release()
	var before db.Dependency
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		now, err := q.GetDependency(ctx, l.ID)
		if err != nil || !now.LentOver.Valid {
			return err
		}
		l = now
		if l.LentOver.Int64 == 0 { // nothing was there, so what came stays; a failed install left nothing
			if l.InstalledAt.Valid {
				return nil
			}
			return q.EndLoan(ctx, db.EndLoanParams{Kind: l.Kind, Name: l.Name})
		}
		if busy, err := q.NameInUse(ctx, db.NameInUseParams{Kind: l.Kind, Name: l.Name, But: l.LentOver.Int64}); err != nil || busy {
			return err
		}
		if before, err = q.GetDependency(ctx, l.LentOver.Int64); err != nil {
			return err
		}
		return q.GiveBack(ctx, db.GiveBackParams{ID: l.ID, Problem: l.Problem})
	})
	if err != nil || before.ID == 0 {
		return err
	}
	note := func(outcome string) error {
		return audits.Record(ctx, audit.Event{Action: "catalog.put_back", Principal: "guildhall", Target: fmt.Sprintf("dependency:%d", before.ID), Outcome: outcome, Correlation: "back-" + rand.Text()})
	}
	if err := c.put(ctx, before); err != nil {
		if l.Problem == err.Error() {
			return err
		}
		return errors.Join(err, note(audit.Failed), c.pool.Write(ctx, func(q *db.Queries) error {
			return q.GiveBack(ctx, db.GiveBackParams{ID: l.ID, Problem: err.Error()})
		}))
	}
	return errors.Join(note(audit.OK), c.pool.Write(ctx, func(q *db.Queries) error {
		return errors.Join(q.EndLoan(ctx, db.EndLoanParams{Kind: l.Kind, Name: l.Name}), q.InstallDependency(ctx, before.ID))
	}))
}

// KeepPublishing runs GoOn and PutBack until ctx ends.
func (c *Catalog) KeepPublishing(ctx context.Context, every time.Duration, audits *audit.Log, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		if err := jobs.Safely(ctx, func(ctx context.Context) error { return c.GoOn(ctx, audits) }); err != nil && ctx.Err() == nil {
			log.Warn("an approved release is not live yet", "err", err)
		}
		if err := jobs.Safely(ctx, func(ctx context.Context) error { return c.PutBack(ctx, audits) }); err != nil && ctx.Err() == nil {
			log.Warn("Ludus holds the code of a test run in the place of a live version", "err", err)
		}
	}
}

// Release is release id as person p sees it.
func (c *Catalog) Release(ctx context.Context, p db.Person, id int64) (api.Release, error) {
	q := db.Or(ctx, c.pool)
	r, err := c.getRelease(ctx, q, id)
	if err != nil {
		return api.Release{}, err
	}
	pr, err := q.GetProject(ctx, r.ProjectID)
	if err != nil {
		return api.Release{}, err
	}
	return c.release(ctx, q, p, pr, r)
}

// Progress is what changes on the page of project id by itself or by someone else. It reads neither its files nor Ludus.
func (c *Catalog) Progress(ctx context.Context, p db.Person, id int64) (api.ProjectProgress, error) {
	q, out := db.Or(ctx, c.pool), api.ProjectProgress{Tests: []api.TestRun{}}
	row, err := q.ListProjects(ctx, id)
	if err != nil {
		return out, err
	} else if id == 0 || len(row) == 0 { // 0 lists them all
		return out, ErrNoProject
	}
	if out.CommentChanges, err = q.CommentChanges(ctx, id); err != nil {
		return out, err
	}
	if out.Project = toProject(row[0]); out.Project.ReleaseID == 0 {
		return out, nil
	}
	r, err := c.getRelease(ctx, q, out.Project.ReleaseID)
	if err != nil {
		return out, err
	}
	out.Problem = r.Problem
	out.Tests, err = tests(ctx, q, p, r)
	return out, err
}

// tests are the newest test runs of release r as p sees them.
func tests(ctx context.Context, q *db.Queries, p db.Person, r db.Release) ([]api.TestRun, error) {
	out := []api.TestRun{}
	runs, err := q.ListTestRuns(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	for i, first := range runs {
		if i > 0 && runs[i-1].TestRun.Unit == first.TestRun.Unit {
			continue
		}
		var unit []db.ListTestRunsRow // newest first
		for _, x := range runs[i:] {
			if x.TestRun.Unit == first.TestRun.Unit {
				unit = append(unit, x)
			}
		}
		// Their own newest run, which a colleague's never takes the place of, and beside it the one that counts.
		counts := slices.IndexFunc(unit, finished)
		shown := []int{max(0, slices.IndexFunc(unit, func(x db.ListTestRunsRow) bool { return x.TestRun.Person == p.ID }))}
		if counts >= 0 && counts != shown[0] {
			shown = append(shown, counts)
		}
		for _, i := range shown {
			x, err := testRun(p, unit[i])
			if err != nil {
				return nil, err
			}
			x.Counts = i == counts
			out = append(out, x)
		}
	}
	return out, nil
}

// finished reports whether a test run has its result; the newest of a Range Unit that has is the one an approval counts.
func finished(x db.ListTestRunsRow) bool {
	return x.Gone || x.TestRun.State == "passed" || x.TestRun.State == "failed"
}

func testRun(p db.Person, row db.ListTestRunsRow) (api.TestRun, error) {
	t := row.TestRun
	x := api.TestRun{ID: t.ID, Unit: t.Unit, By: t.Email, State: t.State, At: t.CreatedAt.Time, Problem: t.Problem}
	// The Range of a test, its solution and its end are for whoever started it, and for an Admin.
	if x.Mine = t.Person == p.ID || p.IsAdmin; x.Mine && row.LookUntil.Valid {
		x.RangeID, x.RangeNumber, x.RangeEnds = t.RangeID, int(row.RangeNumber), &row.LookUntil.Time
	}
	if row.Gone && (t.State == "launching" || t.State == "solve") {
		x.State, x.Problem = "failed", "Its Range did not deploy, or is gone."
	}
	if err := errors.Join(json.Unmarshal(t.Untouched, &x.Untouched), json.Unmarshal(t.Solved, &x.Solved)); err != nil {
		return x, err
	}
	if x.State == "failed" && len(x.Untouched) > 0 && !slices.ContainsFunc(x.Untouched, func(k api.CheckResult) bool { return !k.Meant }) {
		x.Problem = "Every Check passes on the untouched Range, as each is for what must not happen. So the test run proves nothing: add a Check that only the solution passes."
	}
	return x, nil
}

func (c *Catalog) release(ctx context.Context, q *db.Queries, p db.Person, pr db.Project, r db.Release) (api.Release, error) {
	out := api.Release{ID: r.ID, ProjectID: r.ProjectID, Kind: pr.Kind, Slug: pr.Slug, Revision: r.Revision, Number: r.Number, CourseID: r.CourseID.Int64, BlueprintID: r.BlueprintID.Int64,
		Digest: r.Digest, State: r.State, Note: r.Note, SubmittedBy: r.Email, CreatedAt: r.CreatedAt.Time, CodeBy: r.CodeBy, Rank: r.Rank, ApprovedBy: r.ApproverEmail,
		Reason: r.Reason, Problem: r.Problem, Code: []string{}, Replaces: []string{}, Warnings: []string{}, Stops: []api.ReleaseStop{}, Makers: []string{}, Approvers: []string{}, Tests: []api.TestRun{}}
	if r.PublishedAt.Valid {
		out.PublishedAt = &r.PublishedAt.Time
	} else if r.State == stateApproved && r.TryAt.Valid {
		out.TriesAt = &r.TryAt.Time
	}
	if !slices.Contains([]string{stateTesting, stateReview, stateApproved}, r.State) {
		return out, nil
	}
	live, err := q.LastPublished(ctx, r.ProjectID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return out, err
	}
	out.Since = live.Revision
	stops, err := q.ScenariosOn(ctx, db.ScenariosOnParams{Kind: pr.Kind, Slug: pr.Slug})
	if err != nil {
		return out, err
	}
	for _, s := range stops {
		out.Stops = append(out.Stops, api.ReleaseStop{ID: s.ID, Name: s.Name, Waiting: s.Waiting, Trains: s.Trains})
	}
	if out.Code, err = c.code(ctx, r); err != nil {
		return out, err
	}
	if out.Untested, err = c.tested(ctx, q, r); err != nil {
		return out, err
	}
	if _, out.Warnings, err = c.findings(ctx, r, c.Review); err != nil {
		return out, err
	}
	g, err := c.load(ctx)
	if err != nil {
		return out, err
	}
	var held []ludus.Installed // on an error empty: the page still says the rest
	if r.BlueprintID.Valid {
		held, _ = c.ludus.Global(ctx)
	}
	out.Replaces = g.replaces(r, held)
	if !c.letIn(g, r) {
		out.CodeBy = "" // so the page asks an Admin again
	}
	ms, commits, err := makers(ctx, q, r)
	if err != nil {
		return out, err
	}
	for _, m := range ms { // in order, so two who were erased are one
		if !slices.Contains(out.Makers, m.Email) {
			out.Makers = append(out.Makers, m.Email)
		}
	}
	if out.Tests, err = tests(ctx, q, p, r); err != nil {
		return out, err
	}
	var no *RefusedError
	if err := c.mayApproveNow(ctx, q, p, r, out.Code); errors.As(err, &no) {
		out.WhyNot = no.Reason
	} else if err != nil {
		return out, err
	}
	if r.State == stateReview {
		out.Reviewer, err = q.RequestedReviewer(ctx, r.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
	}
	out.Approvers, err = c.approvers(ctx, q, r, ms, commits, len(out.Code) > 0)
	return out, err
}

// approvers names those who may approve release r, which ms and commits made, when it brings code or not.
func (c *Catalog) approvers(ctx context.Context, q *db.Queries, r db.Release, ms []db.ContributorsRow, commits []string, code bool) ([]string, error) {
	people, err := q.ListApprovers(ctx)
	if err != nil {
		return nil, err
	}
	s, err := q.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	shipped, err := c.shipped(ctx, q, r)
	out := []string{}
	for _, x := range people {
		switch {
		case code && !x.IsAdmin:
		case !s.SecondPerson, shipped && x.IsAdmin, !helped(x.ID, x.Email, ms) && !slices.Contains(commits, x.Email) && (x.IsAdmin || !erasedMaker(ms, commits)):
			out = append(out, x.Email)
		}
	}
	return out, err
}

// TestTemplates has Ludus hold and build the templates of release id, which a test run waits for: each is a build of an hour.
func (c *Catalog) TestTemplates(ctx context.Context, id int64) ([]Installation, error) {
	r, err := c.getRelease(ctx, db.New(c.pool), id)
	if err != nil || !r.BlueprintID.Valid || r.CodeBy == "" {
		return nil, err
	}
	return c.installCode(ctx, r, true)
}

// TestOf is what a test run of release id launches: its Range design, or with unit the design and Checks of that Range
// Unit of a Course. New code waits for an Admin to let it onto the Ludus server.
func (c *Catalog) TestOf(ctx context.Context, id int64, unit string) (blueprint int64, u api.CourseUnit, err error) {
	q := db.Or(ctx, c.pool)
	r, err := c.getRelease(ctx, q, id)
	if err != nil {
		return 0, u, err
	}
	if r.State != stateTesting && r.State != stateReview {
		return 0, u, refused("release %d is %s, so there is nothing left to test", r.Number, r.State)
	}
	if r.BlueprintID.Valid {
		code, err := c.code(ctx, r)
		if err != nil || len(code) == 0 {
			return r.BlueprintID.Int64, u, err
		}
		g, err := c.load(ctx)
		switch {
		case err != nil || c.letIn(g, r):
		case r.CodeBy == "":
			err = forbidden("it brings new code to the Ludus server (%s): an Admin lets that in before a test run", strings.Join(code, "; "))
		default:
			err = forbidden("the Admin who let its code in did so over 7 days ago, or for fewer live designs than it now takes the place of code of: an Admin lets that in again before a test run")
		}
		return r.BlueprintID.Int64, u, err
	}
	co, err := q.GetCourse(ctx, r.CourseID.Int64)
	if err != nil {
		return 0, u, err
	}
	if u, err = FindUnit(co.Units, unit); err != nil {
		return 0, u, err
	}
	b, err := q.CourseDesign(ctx, db.CourseDesignParams{CourseID: co.ID, Slug: u.Blueprint})
	return b.ID, u, err
}
