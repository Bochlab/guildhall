package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/source"
)

// The ready-made content: the Courses and Range designs this program holds. An Admin publishes them with one button,
// without a test run or a second person, because they were tested and reviewed where Guildhall is built. That is true of
// those files and no others, so what is ready-made is decided by comparing content each time, never by a name or a mark
// (shipped). docs/dev/forge.md says what the button skips and what it does not.

const (
	shippedNote   = "Comes with Guildhall"
	shippedReason = "It comes with this version of Guildhall, unchanged, and was tested there."
)

// shippedRanks are the Ranks of the ready-made Range designs; one that is not here is the easiest.
var shippedRanks = map[string]string{"ad-basic": "D", "office-domain": "D"}

// ErrOtherPlan refuses to publish something other than what the Admin was shown.
var ErrOtherPlan = &RefusedError{Reason: "what this would publish changed since you looked: read it again, then publish"}

// readyMade is one project of the ready-made content.
type readyMade struct {
	db.ProjectNamedParams
	files              source.Files
	tree               map[string]string // the digest of each file
	title, about, kind string
	uses               []string // the Range designs a Course launches
	// Of a Range design:
	digest string // of its release
	design blueprint
	need   []dep
}

// UseReadyMade takes files, in the layout of starter/, as the ready-made content.
func (c *Catalog) UseReadyMade(files source.Files) error {
	found, err := split(files)
	if err != nil {
		return err
	}
	var out []readyMade
	for k, own := range found {
		x := readyMade{ProjectNamedParams: k, files: own, tree: map[string]string{}, kind: k.Kind}
		for path, b := range own {
			x.tree[path] = sum(b)
		}
		if k.Kind == KindDesign {
			b, _, need, err := readDesign(own, k.Slug)
			if err != nil {
				return err
			}
			x.title, x.about, x.digest, x.design, x.need = b.Name, b.Description, contentDigest(b), b, need
		} else {
			var says struct {
				Title, Description, Style string
				Units                     []api.CourseUnit
			}
			if err := yaml.Unmarshal(own[root(k.Kind, k.Slug)+"course.yml"], &says); err != nil {
				return fmt.Errorf("courses/%s: %w", k.Slug, err)
			}
			x.title, x.about = says.Title, says.Description
			for _, u := range says.Units {
				if u.Blueprint != "" && !slices.Contains(x.uses, u.Blueprint) {
					x.uses = append(x.uses, u.Blueprint)
				}
			}
			if says.Style != "" {
				x.kind = says.Style
			}
		}
		out = append(out, x)
	}
	// Those that need no Ludus first.
	slices.SortFunc(out, func(a, b readyMade) int {
		return strings.Compare(a.Kind+" "+strconv.Itoa(len(a.uses))+" "+a.Slug, b.Kind+" "+strconv.Itoa(len(b.uses))+" "+b.Slug)
	})
	c.readyMade = out
	return nil
}

// starter is the content this program holds.
func starter() source.Files {
	files := source.Files{}
	if err := fs.WalkDir(guildhall.Starter, "starter", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[strings.TrimPrefix(path, "starter/")], err = guildhall.Starter.ReadFile(path)
		}
		return err
	}); err != nil {
		panic(err) // it is part of the program
	}
	return files
}

// readyMadeOf is the ready-made project of kind and slug, or nil.
func (c *Catalog) readyMadeOf(kind, slug string) *readyMade {
	i := slices.IndexFunc(c.readyMade, func(x readyMade) bool { return x.Kind == kind && x.Slug == slug })
	if i < 0 {
		return nil
	}
	return &c.readyMade[i]
}

// same reports whether revision id holds the files of x, all of them and no other.
func (x *readyMade) same(ctx context.Context, q *db.Queries, id int64) (bool, error) {
	rows, err := q.RevisionTree(ctx, id)
	return err == nil && len(rows) == len(x.tree) && !slices.ContainsFunc(rows, func(f db.RevisionTreeRow) bool { return x.tree[f.Path] != f.Sha256 }), err
}

// shipped reports whether release r is ready-made content of this program, unchanged: every file of its revision, and of
// a Course also each Range design it launches. A release without an ID is the one its revision would become now.
func (c *Catalog) shipped(ctx context.Context, q *db.Queries, r db.Release) (bool, error) {
	pr, err := q.GetProject(ctx, r.ProjectID)
	if err != nil {
		return false, err
	}
	x := c.readyMadeOf(pr.Kind, pr.Slug)
	if x == nil {
		return false, nil
	}
	rev, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: pr.ID, Number: r.Revision})
	if err != nil {
		return false, err
	}
	if yes, err := x.same(ctx, q, rev.ID); err != nil || !yes {
		return false, err
	}
	if x.Kind == KindDesign {
		return r.ID == 0 || r.Digest == x.digest, nil
	}
	for _, slug := range x.uses {
		var b db.Blueprint
		if r.ID == 0 {
			b, err = q.ApprovedBlueprint(ctx, slug)
		} else {
			b, err = q.CourseDesign(ctx, db.CourseDesignParams{CourseID: r.CourseID.Int64, Slug: slug})
		}
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		if d := c.readyMadeOf(KindDesign, slug); d == nil || b.Digest != d.digest {
			return false, nil
		}
	}
	return true, nil
}

// The states of a ready-made project.
const (
	readyNow       = "ready"
	readyLudus     = "ludus"     // Ludus is not connected, or does not answer
	readyTemplate  = "template"  // Ludus has not built a template it needs
	readyBusy      = "busy"      // approved, and not live yet
	readyDesign    = "design"    // a Course whose Range design is approved, and not live yet
	readyPublished = "published" // live, as it came
	readyOther     = "other"     // people have something else under its name, so it is published from its project or not at all
)

// ReadyMade is the ready-made content, where each project of it stands, and what Publish would do now.
func (c *Catalog) ReadyMade(ctx context.Context) (api.ReadyMade, error) {
	q := db.Or(ctx, c.pool)
	out := api.ReadyMade{Items: []api.ReadyItem{}, Code: []string{}, Replaces: []string{}, Templates: []api.ReadyTemplate{}}
	templates, building, held, err := c.onLudus(ctx)
	if errors.Is(err, ludus.ErrNotConnected) {
		out.Ludus = "none"
	} else if err != nil {
		out.Ludus, out.Problem = "down", err.Error()
	}
	g, err := c.load(ctx)
	if err != nil {
		return out, err
	}
	parts := [][]byte{}
	designs := map[string]api.ReadyItem{}
	stand := func(x *readyMade) error {
		it := api.ReadyItem{Kind: x.kind, Slug: x.Slug, Title: x.title, Description: x.about, State: readyNow, Uses: []string{}}
		known, err := c.standing(ctx, q, x, &it)
		if err != nil {
			return err
		}
		switch {
		case known:
		case x.Kind == KindDesign && out.Ludus != "":
			it.State = readyLudus
		case x.Kind == KindDesign:
			for _, d := range x.need {
				if d.Kind != "template" || d.Origin == "folder" {
					continue
				}
				i := slices.IndexFunc(templates, func(t ludus.Template) bool { return t.Name == d.Name })
				if i >= 0 && templates[i].Built {
					continue
				}
				it.State = readyTemplate
				state := "missing"
				if i >= 0 && slices.Contains(building, d.Name) {
					state = "building"
				} else if i >= 0 {
					state = "unbuilt"
				}
				if t := (api.ReadyTemplate{Name: d.Name, State: state}); !slices.Contains(out.Templates, t) {
					out.Templates = append(out.Templates, t)
				}
			}
		default:
			for _, slug := range x.uses {
				d := designs[slug]
				it.Uses = append(it.Uses, d.Title)
				it.Code = append(it.Code, d.Code...)
				it.Replaces = append(it.Replaces, d.Replaces...)
				switch d.State {
				case readyNow, readyPublished:
				case readyBusy:
					if it.State == readyNow {
						it.State = readyDesign
					}
				case readyOther:
					it.State, it.Why = readyOther, fmt.Sprintf("It runs on the Range design %s, and yours is not the one that comes with Guildhall.", d.Title)
				default:
					if it.State != readyOther {
						it.State = d.State
					}
				}
			}
		}
		if it.State == readyNow {
			parts = append(parts, []byte(x.Kind), []byte(x.Slug))
			for _, path := range slices.Sorted(maps.Keys(x.tree)) {
				parts = append(parts, []byte(path), []byte(x.tree[path]))
			}
			if x.Kind == KindDesign {
				code, replaces, err := g.brings(x, held)
				if err != nil {
					return err
				}
				for _, l := range [][]string{code, replaces} {
					for _, s := range l {
						parts = append(parts, []byte(s))
					}
				}
				it.Code, it.Replaces = code, replaces
				out.Code, out.Replaces = append(out.Code, code...), append(out.Replaces, replaces...)
			}
		}
		if x.Kind == KindDesign {
			designs[x.Slug] = it
		}
		out.Items = append(out.Items, it)
		return nil
	}
	// The Range designs before the Courses that launch them.
	for _, kind := range []string{KindDesign, KindCourse} {
		for i := range c.readyMade {
			if x := &c.readyMade[i]; x.Kind == kind {
				if err := stand(x); err != nil {
					return out, err
				}
			}
		}
	}
	courses := slices.IndexFunc(out.Items, func(x api.ReadyItem) bool { return x.Kind != KindDesign })
	out.Items = append(slices.Clone(out.Items[max(courses, 0):]), out.Items[:max(courses, 0)]...) // people look for those first
	for _, l := range []*[]string{&out.Code, &out.Replaces} {                                     // two designs may bring the same role
		slices.Sort(*l)
		*l = slices.Compact(*l)
	}
	out.Digest = digest(parts...)
	return out, nil
}

// onLudus is what Ludus holds: its templates, those it is building, and its global roles and collections.
func (c *Catalog) onLudus(ctx context.Context) (ts []ludus.Template, building []string, held []ludus.Installed, err error) {
	if ts, err = c.ludus.Templates(ctx); err != nil {
		return
	}
	if building, err = c.ludus.BuildingTemplates(ctx); err != nil {
		return
	}
	held, err = c.ludus.Global(ctx)
	return
}

// standing says where the project of x stands here, and whether that keeps it from being published with the others.
func (c *Catalog) standing(ctx context.Context, q *db.Queries, x *readyMade, it *api.ReadyItem) (known bool, err error) {
	pr, err := q.ProjectNamed(ctx, x.ProjectNamedParams)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	it.ProjectID = pr.ID
	other := func(why string) (bool, error) {
		it.State, it.Why = readyOther, why
		return true, nil
	}
	live, err := q.ProjectLive(ctx, pr.ID)
	if err != nil {
		return false, err
	}
	last, err := q.LastPublished(ctx, pr.ID)
	was := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	switch {
	case live != 0:
		yes, err := c.shipped(ctx, q, last)
		if err != nil {
			return false, err
		} else if yes {
			it.State = readyPublished
			return true, nil
		}
		return other("Another version of it is published here.")
	case was:
		return other("It is retired. Bring it back in the Library.")
	case pr.SourceID.Valid:
		return other("It comes from a Git repository here, so it is published from its project.")
	}
	rev, err := q.LastRevision(ctx, pr.ID)
	if err != nil {
		return false, db.NoRow(err, nil)
	}
	if yes, err := x.same(ctx, q, rev.ID); err != nil {
		return false, err
	} else if !yes {
		return other("It was changed here, so it is published from its project.")
	}
	if open, err := q.OpenRelease(ctx, pr.ID); err == nil && open.State == stateApproved {
		it.State, it.Why = readyBusy, open.Problem
		return true, nil
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	return false, nil
}

// brings says what Range design x, which has no release yet, would newly run on the Ludus host, and what it would take the
// place of there: newCode and replaces of the release it would become.
func (g graph) brings(x *readyMade, held []ludus.Installed) (code, replaces []string, err error) {
	const id = -1 // of no Range design
	g.links = maps.Clone(g.links)
	g.links[id] = nil
	g.deps = slices.Clone(g.deps)
	for i, d := range x.need {
		at := slices.IndexFunc(g.deps, func(o db.Dependency) bool {
			return o.Kind == d.Kind && o.Name == d.Name && o.Version == d.Version && o.Digest == d.Digest
		})
		if at < 0 {
			at = len(g.deps)
			g.deps = append(g.deps, db.Dependency{ID: int64(-1 - i), Kind: d.Kind, Name: d.Name, Version: d.Version, Origin: d.Origin, Digest: d.Digest, Status: "candidate"})
		}
		g.links[id] = append(g.links[id], g.deps[at].ID)
	}
	if code, err = g.newCode(db.Blueprint{ID: id, RangeConfig: x.design.RangeConfig}, nil); err != nil {
		return nil, nil, err
	}
	return code, g.replaces(db.Release{BlueprintID: sql.NullInt64{Int64: id, Valid: true}}, held), nil
}

// PublishReadyMade publishes what is ready of the ready-made content for Admin p, who names the digest of what they were
// shown (ReadyMade), and makes its Courses Public. The Range designs go first. One that fails keeps back only the Courses
// that launch it. A nil selection publishes the whole Library plan. did hears of each step that was done.
func (c *Catalog) PublishReadyMade(ctx context.Context, p db.Person, digest string, courses []string, did func(step, slug string, r db.Release, done []Installation)) error {
	if !p.IsAdmin {
		return forbidden("an Admin publishes what comes with Guildhall")
	}
	cl, err := c.pool.Claim(ctx, "ready-made")
	if err != nil {
		return err
	}
	defer cl.Release()
	plan, err := c.ReadyMade(ctx)
	if err != nil {
		return err
	}
	var ready []*readyMade
	for _, kind := range []string{KindDesign, KindCourse} {
		for i := range c.readyMade {
			x := &c.readyMade[i]
			if x.Kind == kind && slices.ContainsFunc(plan.Items, func(it api.ReadyItem) bool {
				return it.Slug == x.Slug && it.Kind == x.kind && it.State == readyNow
			}) {
				ready = append(ready, x)
			}
		}
	}
	if digest != plan.Digest || len(ready) == 0 {
		return ErrOtherPlan
	}
	// The Library publishes the whole plan. Setup chooses Courses, never individual designs.
	if courses != nil {
		plan.Code = nil
		for _, item := range plan.Items {
			if item.State == readyNow && item.Kind != KindDesign && slices.Contains(courses, item.Slug) {
				plan.Code = append(plan.Code, item.Code...)
			}
		}
		designs := map[string]bool{}
		found := 0
		for _, x := range ready {
			if x.Kind == KindCourse && slices.Contains(courses, x.Slug) {
				found++
				for _, slug := range x.uses {
					designs[slug] = true
				}
			}
		}
		if found == 0 || found != len(courses) {
			return ErrOtherPlan
		}
		ready = slices.DeleteFunc(ready, func(x *readyMade) bool {
			if x.Kind == KindDesign {
				return !designs[x.Slug]
			}
			return !slices.Contains(courses, x.Slug)
		})
	}
	failed, held := []error{}, map[string]bool{}
	for _, x := range ready {
		if slices.ContainsFunc(x.uses, func(slug string) bool { return held[slug] }) {
			continue
		}
		if err := c.publishShipped(ctx, p, x, plan.Code, did); err != nil {
			held[x.Slug] = true
			failed = append(failed, fmt.Errorf("%s: %w", x.title, err))
		}
	}
	return errors.Join(failed...)
}

// publishShipped publishes x, whose code is among shown.
func (c *Catalog) publishShipped(ctx context.Context, p db.Person, x *readyMade, shown []string, did func(step, slug string, r db.Release, done []Installation)) error {
	var out []api.Imported
	err := c.pool.Write(ctx, func(q *db.Queries) (err error) {
		// An empty base: it never goes on top of other files.
		out, err = importAll(ctx, q, p, map[db.ProjectNamedParams]source.Files{x.ProjectNamedParams: x.files}, origin{note: shippedNote, base: map[string]int32{}})
		return err
	})
	if err != nil {
		return err
	}
	if out[0].New {
		did("save", x.Slug, db.Release{ProjectID: out[0].ProjectID, Revision: out[0].Revision}, nil)
	}
	r, err := c.Freeze(ctx, p, out[0].ProjectID, out[0].Revision, false)
	if err != nil {
		return err
	}
	did("release", x.Slug, r, nil)
	// All that decides is looked at again, now that it is fixed: it is what came with Guildhall, and brings no code that
	// the Admin was not shown.
	yes, err := c.shipped(ctx, db.New(c.pool), r)
	if err != nil {
		return err
	}
	code, err := c.code(ctx, r)
	if err != nil {
		return err
	}
	if !yes || slices.ContainsFunc(code, func(s string) bool { return !slices.Contains(shown, s) }) {
		return ErrOtherPlan
	}
	req := api.ReleaseApprove{Digest: r.Digest, Reason: shippedReason}
	if x.Kind == KindDesign {
		if req.Rank = shippedRanks[x.Slug]; req.Rank == "" {
			req.Rank = Ranks[0]
		}
	} else {
		public := true
		req.Public = &public
	}
	r, done, err := c.Approve(ctx, p, r.ID, req)
	if r.ID != 0 { // approved also when it cannot go live yet
		did("approve", x.Slug, r, done)
	}
	if err == nil && x.Kind == KindCourse { // live by this press, so Public by it
		did("public", x.Slug, r, nil)
	}
	return err
}

// BuildReadyMade has Ludus build the templates that the ready-made content waits for, and names those it started.
func (c *Catalog) BuildReadyMade(ctx context.Context) ([]string, error) {
	plan, err := c.ReadyMade(ctx)
	if err != nil {
		return nil, err
	}
	var started []string
	for _, t := range plan.Templates {
		if t.State != "unbuilt" {
			continue
		}
		if err := c.buildTemplate(ctx, t.Name); err != nil {
			return started, err
		}
		started = append(started, t.Name)
	}
	if started == nil {
		return nil, refused("there is no template to build now: look again")
	}
	return started, nil
}

func (c *Catalog) buildTemplate(ctx context.Context, name string) error {
	cl, err := c.pool.Claim(ctx, DependencyClaim("template", name)) // no install of another version lands in between
	if err != nil {
		return err
	}
	defer cl.Release()
	return c.ludus.BuildTemplate(ctx, name)
}
