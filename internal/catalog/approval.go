package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// Ranks from easiest to hardest.
var Ranks = []string{"E", "D", "C", "B", "A", "S", "S+"}

// xrdpRole is Guildhall's own role that lets remote desktop (the .rdp file) into a Linux Workstation.
const xrdpRole = "guildhall_xrdp"

var (
	ErrNoBlueprint  = errors.New("no such Range design")
	ErrNoDependency = errors.New("no such role, collection or template")
	ErrNotCandidate = errors.New("this version is already approved, and an approved version never changes")
	ErrReplaced     = errors.New("a newer version replaced this one, so it cannot be approved; review the newest version")
	ErrNotApproved  = errors.New("only an Approved Range design can be retired")
	// ErrNotApprovedDependency refuses to install a Dependency nobody approved.
	ErrNotApprovedDependency = errors.New("this version is not approved; approve it first, then install it")
	ErrBadRank               = errors.New("rank must be one of " + strings.Join(Ranks, ", "))
)

// BlockedError lists what stops an Approval.
type BlockedError struct{ Reasons []string }

func (e *BlockedError) Error() string { return "Approval is blocked: " + strings.Join(e.Reasons, " ") }

// DependencyClaim is held by whoever installs a role, collection or template on Ludus, or decides on what is installed.
func DependencyClaim(kind, name string) string { return "dependency " + kind + " " + name }

// Installation is what one Install did, for the audit lines.
type Installation struct {
	Dependency db.Dependency
	Affects    []string // the Approved Blueprints whose copy it replaced
	Installed  bool     // the version is installed on Ludus and recorded so, also when its build then failed
	BuildOnly  bool     // only a template build was asked for
	Adopted    bool     // an Admin confirmed the template Ludus holds is this version; nothing was written to Ludus
	// Removed is the folder template version Guildhall had installed and Ludus deleted to make room, set once the
	// delete succeeded, also when the install then failed; ID 0 when Guildhall recorded none installed.
	Removed *db.Dependency
}

// InstallBlockedError says why an Install could not go on.
type InstallBlockedError struct{ Reasons []string }

func (e *InstallBlockedError) Error() string {
	return "Install is blocked: " + strings.Join(e.Reasons, " ")
}

// Install installs an approved Dependency version on the Ludus server, replacing any other version of that name:
// a role or collection globally, a folder role from the copy taken at Submit, a folder template from its stored copy,
// whose build it then starts. It is an Admin's action, never part of Approval. Installing an installed
// role or collection installs it again, which puts back a copy changed on the server; for an installed or built-in
// template it starts the build again, for one whose build failed.
//
// Installs of one kind and name run one at a time, from reading what is installed to recording the result, so two
// never both count as installed. When reviewed is given, the install goes on only if the version it replaces and the
// Approved Blueprints it affects are still those the Admin reviewed.
func (c *Catalog) Install(ctx context.Context, id int64, reviewed *api.InstallRequest) (done Installation, err error) {
	d, err := db.New(c.pool).GetDependency(ctx, id)
	if err != nil {
		return done, db.NoRow(err, ErrNoDependency)
	}
	cl, err := c.pool.Claim(ctx, DependencyClaim(d.Kind, d.Name))
	if err != nil {
		return done, err
	}
	defer cl.Release()
	g, err := c.load(ctx)
	if err != nil {
		return done, err
	}
	i := slices.IndexFunc(g.deps, func(o db.Dependency) bool { return o.ID == id })
	if i < 0 {
		return done, ErrNoDependency
	}
	d = g.deps[i]
	done.Dependency = d
	x := g.dependency(d)
	switch {
	case g.historical(d):
		// Checked under the name's claim, whatever the request carries: a version replaced while this one waited is
		// refused too, before any Ludus call. First, so a historical Candidate is not told to approve and
		// install it.
		return done, &HistoricalError{Kind: d.Kind, Name: d.Name, Origin: d.Origin}
	case d.Status == "candidate":
		return done, ErrNotApprovedDependency
	case managed(d):
		return done, ErrManaged
	case x.Restores && (reviewed == nil || !reviewed.Restore):
		// A restore uploads a template the server no longer has: only a Restore the Admin confirmed does that, never a
		// Build again or Install from a page that showed it installed.
		return done, &InstallBlockedError{[]string{fmt.Sprintf("Ludus deleted the template %s for a replacement that failed since you looked: read the Admin page Roles and templates again and confirm Restore on Ludus to put this version back.", d.Name)}}
	case reviewed != nil && reviewed.Restore && !x.Restores:
		return done, &InstallBlockedError{[]string{fmt.Sprintf("the %s %s is no longer one to restore: read the Admin page Roles and templates again.", d.Kind, d.Name)}}
	case reviewed != nil && reviewed.Affects != nil && (reviewed.Replacing != x.Replacing || !sameSet(reviewed.Affects, x.Affects) || !sameSet(reviewed.AffectsIDs, x.AffectsIDs)):
		return done, &InstallBlockedError{[]string{fmt.Sprintf("what installing the %s %s replaces changed since you reviewed it: it now replaces %s. Read it again, then install.", d.Kind, d.Name, replacesText(x))}}
	}
	if d.Kind != "template" {
		if busy, err := db.New(c.pool).NameInUse(ctx, db.NameInUseParams{Kind: d.Kind, Name: d.Name, Tests: true, But: d.ID}); err != nil {
			return done, err
		} else if busy {
			return done, &InstallBlockedError{[]string{fmt.Sprintf("a test run is deploying with another version of the %s %s: try again once its Range is deployed.", d.Kind, d.Name)}}
		}
	}
	done.Affects = x.Affects
	switch {
	case reviewed != nil && reviewed.Adopt:
		// An Admin's confirmation that the copy Ludus holds is this version: it only records that. No
		// delete, upload, or build.
		err = c.adopt(ctx, d)
		done.Adopted = err == nil
	case d.Kind != "template":
		if !d.LentOver.Valid || !d.InstalledAt.Valid { // else it is there for a test run, and now stays
			err = c.put(ctx, d)
		}
	case d.Kind == "template" && !g.builtin(d) && !d.InstalledAt.Valid:
		prior := db.Dependency{Kind: d.Kind, Name: d.Name}
		if j := slices.IndexFunc(g.deps, func(o db.Dependency) bool { return o.ID == x.Replacing }); j >= 0 {
			prior = g.deps[j]
		}
		var removed bool
		removed, err = c.installTemplate(ctx, d)
		if removed {
			done.Removed = &prior
		}
	case d.Kind == "template":
		// Build again, under the name's claim until Ludus answers: Ludus builds by name, so an install of another
		// version must not land in between.
		done.BuildOnly, done.Affects = true, nil
		return done, c.ludus.BuildTemplate(ctx, d.Name)
	}
	if err != nil {
		return done, err
	}
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		// The installed copy of the name is cleared first, so the database holds at most one (one_installed_version).
		if err := q.ReplaceOtherVersions(ctx, db.ReplaceOtherVersionsParams{Kind: d.Kind, Name: d.Name, ID: id}); err != nil {
			return err
		}
		return q.InstallDependency(ctx, id)
	})
	if err != nil {
		return done, err
	}
	done.Installed = true
	if d.Kind == "template" && !done.Adopted {
		// Recorded installed before its build starts, so a build that cannot start leaves a template to build again,
		// not one that Guildhall installed and does not know of; the install is audited either way.
		err = c.ludus.BuildTemplate(ctx, d.Name)
	}
	return done, err
}

// put has Ludus hold version d of a role or collection.
func (c *Catalog) put(ctx context.Context, d db.Dependency) error {
	if d.Origin == "galaxy" {
		if handled, err := c.putPinned(ctx, d); handled {
			return err
		}
	}
	switch {
	case d.Kind == "collection":
		return c.ludus.InstallCollection(ctx, d.Name, d.Version)
	case d.Origin != "folder":
		return c.ludus.InstallRole(ctx, d.Name, d.Version)
	}
	archive, err := db.New(c.pool).GetArchive(ctx, d.ID)
	if err != nil {
		return err
	}
	return c.ludus.UploadRole(ctx, d.Name, archive) // the copy taken at Submit, never the folder as it is now
}

// HistoricalError refuses to install a version of a role, collection, or folder template that a later install
// superseded: Ludus keeps one shared copy of each name, and putting an older one back would roll back every Blueprint
// that runs it.
type HistoricalError struct{ Kind, Name, Origin string }

func (e *HistoricalError) Error() string {
	return fmt.Sprintf("Install is blocked: a later version of the %s %s has been installed on Ludus, so this one is history and Guildhall never installs it over the current copy. %s", e.Kind, e.Name, comeBack(e.Origin))
}

// comeBack says how to run a historical version's content again: folder content changes to make a new version, while
// a galaxy pin names a version, so only another pin does.
func comeBack(origin string) string {
	if origin == "galaxy" {
		return "To run another version, pin one in requirements.yml that has not been installed here and publish a new release; or keep the installed version."
	}
	return "To go back to this content, change it in its project and publish a new release."
}

// historical reports whether d is history: replaced by a later install, or older than a version of its name that has
// been installed, so installing it would roll the shared copy back. The folder template removed last by a
// replacement that then failed is not: it restores what Ludus held (restores).
func (g graph) historical(d db.Dependency) bool {
	// The copy installed now, or perhaps installed when an install was cut off, is the current one whatever its age: an earlier release
	// could put an older version back.
	if g.restores(d) || g.builtin(d) || managed(d) {
		return false
	}
	if ludusCopy(d) { // replaced, or of a name Guildhall installed a folder version of: whatever installed_at says
		return true
	}
	if d.InstalledAt.Valid || d.InstalledUnsure || g.lentAway(d) {
		return false
	}
	if d.Status == "replaced" {
		return true
	}
	// A template copy Submit found on Ludus is never a newer version of the name.
	return slices.ContainsFunc(g.deps, func(o db.Dependency) bool {
		return o.ID > d.ID && o.Kind == d.Kind && o.Name == d.Name && (o.Kind != "template" || o.Origin == "folder") &&
			(o.InstalledAt.Valid && !o.LentOver.Valid || o.InstalledUnsure || o.Status == "replaced" || g.lentAway(o))
	})
}

// lentAway reports whether version d of a role or collection makes room for a test run's, and goes back to Ludus after it.
func (g graph) lentAway(d db.Dependency) bool {
	return slices.ContainsFunc(g.deps, func(o db.Dependency) bool { return o.LentOver.Valid && o.LentOver.Int64 == d.ID })
}

// installed reports whether version d is the one Ludus holds for good: one there for a test run only is not, one that
// makes room for it is.
func (g graph) installed(d db.Dependency) bool {
	return d.InstalledAt.Valid && !d.LentOver.Valid || g.lentAway(d)
}

// restores reports whether d is the folder template Ludus deleted last to make room for another version, while no
// version of its name is installed: the replacement failed, and installing d puts back the exact copy removed. Each
// deletion clears the marker of any earlier one (UninstallName), so the marker is the name's only one; should another
// row carry one, neither restores, whatever the clock said.
func (g graph) restores(d db.Dependency) bool {
	if d.Kind != "template" || d.Origin != "folder" || d.Status != "replaced" || !d.RemovedAt.Valid {
		return false
	}
	return !slices.ContainsFunc(g.deps, func(o db.Dependency) bool {
		return o.ID != d.ID && o.Kind == d.Kind && o.Name == d.Name && (o.InstalledAt.Valid || o.InstalledUnsure || o.RemovedAt.Valid)
	})
}

// ErrManaged refuses an Admin's Install of Guildhall's own grader role.
var ErrManaged = errors.New("Guildhall installs its own grader role itself, at the next launch that needs it, also when Ludus no longer holds it")

// sameSet reports whether a and b hold the same, in any order.
func sameSet[T cmp.Ordered](a, b []T) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// replacesText names what installing x replaces, for a refusal.
func replacesText(x api.Dependency) string {
	if len(x.Affects) == 0 {
		return "the copy of no live Range design"
	}
	return "the copy of " + strings.Join(x.Affects, ", ")
}

// installTemplate installs the copy of a folder template taken at Submit. Ludus never builds a template
// again once its VM exists (shouldBuild in buildVMsFromTemplates at 2.3.11), so one of this name already
// there is removed first, and only when Guildhall installed it. Once removed, no version of the name is recorded
// installed, whatever happens next, so the old version can be installed again from its stored copy.
// It reports whether Ludus deleted the template of that name.
func (c *Catalog) installTemplate(ctx context.Context, d db.Dependency) (removed bool, _ error) {
	archive, err := db.New(c.pool).GetArchive(ctx, d.ID)
	if err != nil {
		return false, err
	}
	// Ludus names the template from its packer file: a stored copy whose name Guildhall cannot read, or reads otherwise,
	// is refused before anything on Ludus changes.
	if got, err := archiveName(archive, d.Name); err != nil || got != d.Name {
		if err == nil {
			err = fmt.Errorf("its packer file names the template %s", got)
		}
		return false, &InstallBlockedError{[]string{fmt.Sprintf("Guildhall cannot install this version of %s: %v. Change vm_name in its project and publish a new release.", d.Name, err)}}
	}
	ts, err := c.ludus.Templates(ctx)
	if err != nil {
		return false, err
	}
	present := slices.ContainsFunc(ts, func(t ludus.Template) bool { return t.Name == d.Name })
	if present && d.InstalledUnsure {
		// An install that was cut off may have deleted this version, and anyone may have put a copy there since: only an Admin
		// can say which version it is.
		return false, &AmbiguousTemplateError{d.Name}
	}
	if present {
		// Only the copy Guildhall records installed now is Guildhall's to delete: a version replaced in the past says nothing
		// about what holds the name today.
		if ours, err := c.installedTemplate(ctx, d.Name); err != nil {
			return false, err
		} else if !ours {
			return false, &InstallBlockedError{[]string{fmt.Sprintf("a template of this name, %s, is on Ludus but not one that Guildhall installed; remove it from Ludus or give the folder's template another vm_name and submit again.", d.Name)}}
		}
		// Ranges are linked clones of their templates, so Ludus refuses while one made from it exists (seen live on 2.3.11).
		var refused *ludus.StatusError
		if err := c.ludus.DeleteTemplate(ctx, d.Name); errors.As(err, &refused) && refused.Status == http.StatusConflict {
			return false, &InstallBlockedError{[]string{fmt.Sprintf("Ludus cannot replace the template %s while a Range made from it exists, because Ranges are linked clones of it (Ludus answered: %s). Destroy those Ranges, then install it again from the Admin page Roles and templates.", d.Name, refused.Message)}}
		} else if err != nil {
			return false, err
		}
		// Recorded now, whatever happens next. The deleted version is replaced at once: its Blueprints are refused while
		// no version of the name is installed, and run whichever is installed next, a retry of this one included.
		if err := c.pool.Write(ctx, func(q *db.Queries) error {
			return q.UninstallName(ctx, db.UninstallNameParams{Kind: d.Kind, Name: d.Name})
		}); err != nil {
			return true, err
		}
		removed = true
	}
	// Uploaded without force: a template of the name that arrived since the first look is someone else's, and Ludus
	// refuses rather than overwrite it, so Guildhall neither overwrites it nor takes it as this version. Until Ludus
	// answers, which version it holds is unsure, and stays so if this stops here: then an Admin says.
	unsure := func(yes bool) error {
		return c.pool.Write(ctx, func(q *db.Queries) error {
			return q.SetInstallUnsure(ctx, db.SetInstallUnsureParams{ID: d.ID, InstalledUnsure: yes})
		})
	}
	if err := unsure(true); err != nil {
		return removed, err
	}
	err = c.ludus.InstallTemplate(ctx, d.Name, archive)
	var exists *ludus.TemplateExistsError
	if err != nil && (errors.As(err, &exists) || !ludus.Uncertain(err)) {
		if uerr := unsure(d.InstalledUnsure); uerr != nil {
			return removed, uerr
		}
	}
	if errors.As(err, &exists) {
		return removed, &InstallBlockedError{[]string{fmt.Sprintf("a template named %s appeared on Ludus while Guildhall uploaded this version, so nothing was installed; it is not one that Guildhall installed. Remove it from Ludus, then install again.", d.Name)}}
	}
	return removed, err
}

// AmbiguousTemplateError refuses to install an uncertain folder template (installed_unsure) while Ludus holds a
// template of its name: only an Admin can say whether that copy is this version (InstallRequest.Adopt).
type AmbiguousTemplateError struct{ Name string }

func (e *AmbiguousTemplateError) Error() string {
	return fmt.Sprintf("a template of this name, %s, is on Ludus and Guildhall cannot tell which version it is: an install that was cut off may have deleted this version. If you know the copy on Ludus is this version, confirm it; otherwise remove it from Ludus, then install, which restores this version.", e.Name)
}

// adopt checks that an Admin's confirmation still applies: d is an uncertain folder template and Ludus holds a template
// of its name. It writes nothing to Ludus.
func (c *Catalog) adopt(ctx context.Context, d db.Dependency) error {
	if d.Kind != "template" || d.Origin != "folder" || !d.InstalledUnsure {
		return &InstallBlockedError{[]string{fmt.Sprintf("there is nothing to confirm: Guildhall no longer doubts which version of the %s %s Ludus holds. Read the Admin page Roles and templates again.", d.Kind, d.Name)}}
	}
	ts, err := c.ludus.Templates(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ts, func(t ludus.Template) bool { return t.Name == d.Name }) {
		return &InstallBlockedError{[]string{fmt.Sprintf("Ludus holds no template %s to take as this version. Install it without confirming, which restores this version.", d.Name)}}
	}
	return nil
}

// installedTemplate reports whether Guildhall records a folder template of this name installed now. A version only
// perhaps installed (installed_unsure) never makes a copy Guildhall's to delete.
func (c *Catalog) installedTemplate(ctx context.Context, name string) (bool, error) {
	deps, err := db.Or(ctx, c.pool).ListDependencies(ctx)
	return slices.ContainsFunc(deps, func(o db.Dependency) bool {
		return o.Kind == "template" && o.Origin == "folder" && o.Name == name && o.InstalledAt.Valid
	}), err
}

// DependencyFiles returns every file of a folder role or template version as stored at Submit; none for another
// Dependency, whose code Guildhall does not hold.
func (c *Catalog) DependencyFiles(ctx context.Context, id int64) (api.DependencyFiles, error) {
	q := db.Or(ctx, c.pool)
	d, err := q.GetDependency(ctx, id)
	if err != nil {
		return api.DependencyFiles{}, db.NoRow(err, ErrNoDependency)
	}
	out := api.DependencyFiles{Kind: d.Kind, Name: d.Name, Version: d.Version, Files: []api.ContentFile{}}
	if d.Origin != "folder" {
		return out, nil
	}
	archive, err := q.GetArchive(ctx, d.ID)
	if err != nil {
		return out, err
	}
	out.Files, err = untar(archive, d.Kind, d.Name)
	return out, err
}

// Retire takes an Approved Blueprint out of the Catalog. Running Ranges are left alone.
func (c *Catalog) Retire(ctx context.Context, id int64) error {
	q := db.Or(ctx, c.pool)
	if _, err := q.GetBlueprint(ctx, id); err != nil {
		return db.NoRow(err, ErrNoBlueprint)
	}
	n, err := q.RetireBlueprint(ctx, id)
	if err != nil || n > 0 {
		return err
	}
	return ErrNotApproved
}

// Dependencies lists every Dependency version, with the
// Blueprints using each and a template's build state from Ludus.
func (c *Catalog) Dependencies(ctx context.Context) ([]api.Dependency, error) {
	g, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	// Ludus being unreachable leaves build states unknown; the Admin page Ludus says why.
	builds := map[string]string{}
	if ts, err := c.ludus.Templates(ctx); err == nil {
		for _, t := range ts {
			builds[t.Name] = "not built"
			if t.Built {
				builds[t.Name] = "built"
			}
		}
		building, _ := c.ludus.BuildingTemplates(ctx)
		for _, t := range building {
			builds[t] = "building"
		}
	}
	all := g.dependencies(builds)
	srv, _ := c.server(ctx, all)
	srv.compare(all)
	return all, nil
}

func (s serverState) compare(all []api.Dependency) {
	for i := range all {
		all[i].OnServer = s.onServer(all[i])
		s.drift(&all[i])
	}
}

func (g graph) dependencies(builds map[string]string) []api.Dependency {
	out := make([]api.Dependency, 0, len(g.deps))
	for _, d := range g.deps {
		x := g.dependency(d)
		if d.Kind == "template" {
			x.Build = builds[d.Name]
		}
		for _, b := range g.blueprints {
			if (b.Status == "candidate" || b.Status == "approved") && slices.Contains(g.links[b.ID], d.ID) {
				x.UsedBy = append(x.UsedBy, api.BlueprintRef{ID: b.ID, Slug: b.Slug, Name: b.Name, Version: b.Version, Status: b.Status})
			}
		}
		out = append(out, x)
	}
	return out
}

// graph is the Catalog's rows, read once.
type graph struct {
	blueprints []db.Blueprint
	deps       []db.Dependency
	links      map[int64][]int64 // Blueprint ID to its Dependency IDs
	tests      map[int64]db.TestRun
}

func (c *Catalog) load(ctx context.Context) (graph, error) {
	q := db.Or(ctx, c.pool)
	g := graph{links: map[int64][]int64{}, tests: map[int64]db.TestRun{}}
	var err error
	if g.blueprints, err = q.ListBlueprints(ctx); err != nil {
		return g, err
	}
	if g.deps, err = q.ListDependencies(ctx); err != nil {
		return g, err
	}
	links, err := q.ListBlueprintDependencies(ctx)
	for _, l := range links {
		g.links[l.BlueprintID] = append(g.links[l.BlueprintID], l.ID)
	}
	if err != nil {
		return g, err
	}
	tests, err := q.DesignTests(ctx)
	for _, t := range tests {
		g.tests[t.Blueprint] = t.TestRun
	}
	return g, err
}

func (g graph) dependency(d db.Dependency) api.Dependency {
	x := api.Dependency{
		ID: d.ID, Kind: d.Kind, Name: d.Name, Version: d.Version, Origin: d.Origin, Status: d.Status,
		UsedBy: []api.BlueprintRef{}, SubmittedAt: d.CreatedAt.Time,
	}
	// Who submitted the first Blueprint version that brought it, the lowest ID (g.blueprints is in name order);
	// unknown when that version recorded nobody, though a later one did.
	first := int64(0)
	for _, b := range g.blueprints {
		if slices.Contains(g.links[b.ID], d.ID) && (first == 0 || b.ID < first) {
			first, x.SubmittedBy = b.ID, b.SubmittedBy
		}
	}
	x.Affects, x.AffectsIDs = g.affected(d)
	if d.ApprovedAt.Valid {
		x.ApprovedAt = &d.ApprovedAt.Time
	}
	if d.InstalledAt.Valid {
		x.InstalledAt = &d.InstalledAt.Time
	}
	x.Installed = g.builtin(d) || d.InstalledAt.Valid && !ludusCopy(d)
	x.Unsure = d.InstalledUnsure
	x.TestOnly = g.testOnly(d)
	x.Managed = managed(d)
	x.Historical = g.historical(d)
	x.Restores = g.restores(d)
	if x.Historical || x.Restores || d.Status == "replaced" {
		x.Recovery = g.recovery(d)
	}
	if x.Historical && (d.Kind == "role" || d.Kind == "collection") {
		for _, o := range g.deps {
			if o.Kind == d.Kind && o.Name == d.Name && o.InstalledAt.Valid {
				x.SharedVersion, x.SharedPinned = o.Version, o.Origin == "galaxy" && o.Version != ""
			}
		}
	}
	for _, o := range g.deps {
		if o.ID != d.ID && o.Kind == d.Kind && o.Name == d.Name && (o.InstalledAt.Valid || o.InstalledUnsure) {
			x.Replacing = o.ID
		}
	}
	return x
}

// testOnly says that Ludus holds version d for a test run only, and what comes after it; empty when it does not.
func (g graph) testOnly(d db.Dependency) string {
	if !d.LentOver.Valid {
		return ""
	}
	i := slices.IndexFunc(g.deps, func(o db.Dependency) bool { return o.ID == d.LentOver.Int64 })
	switch {
	case i < 0:
		return "On Ludus for a test run. Guildhall had installed no version of it before, so there is none to put back: it stays until another is installed."
	case d.Problem != "":
		return fmt.Sprintf("Ludus may still hold this version, which was there for a test run only: Guildhall could not put version %s back, and tries again every minute. An Admin can install that one here too. %s", g.deps[i].Version, d.Problem)
	}
	return fmt.Sprintf("On Ludus for a test run only: version %s goes back once its Range is deployed. Launches that need that one wait until then.", g.deps[i].Version)
}

// managed reports whether d is Guildhall's own grader role, which Guildhall installs itself at launch.
func managed(d db.Dependency) bool { return d.Origin == "guildhall" }

// builtin reports whether d is a template built into the Ludus server, which is on the server since Submit. One a
// folder version of its name replaced is not: Ludus holds that version under the name now, and building the name
// builds it.
func builtin(d db.Dependency) bool {
	return ludusCopy(d) && d.Status != "replaced"
}

// ludusCopy reports whether d is a template copy Submit found on Ludus rather than a folder version with an archive.
func ludusCopy(d db.Dependency) bool { return d.Kind == "template" && d.Origin != "folder" }

// builtin is builtin for the name as Guildhall records it: a copy found on Ludus of a name Guildhall has installed a folder
// version of is none, whatever its status, as Ludus holds Guildhall's copy under the name (ApproveDependency).
func (g graph) builtin(d db.Dependency) bool { return builtin(d) && !g.folderHistory(d) }

// folderHistory reports whether Guildhall has installed a folder version of d's template name: one is installed,
// uncertain, or replaced.
func (g graph) folderHistory(d db.Dependency) bool {
	return d.Kind == "template" && slices.ContainsFunc(g.deps, func(o db.Dependency) bool {
		return o.Kind == d.Kind && o.Name == d.Name && o.Origin == "folder" && (o.InstalledAt.Valid || o.InstalledUnsure || o.Status == "replaced")
	})
}

// recovery says, for a template of which Ludus holds no copy Guildhall installed, as after a failed replacement, what
// brings one back: Restore of the version removed, an Admin's confirmation of an uncertain copy, or an install of an
// approved version that is not history. Empty while a version of the name is installed, and for a role or collection,
// which Guildhall never deletes.
func (g graph) recovery(d db.Dependency) string {
	if d.Kind != "template" {
		return ""
	}
	var ways []string
	for _, o := range g.deps {
		if o.Kind != d.Kind || o.Name != d.Name {
			continue
		}
		switch {
		case o.InstalledAt.Valid:
			return ""
		case g.restores(o):
			ways = append(ways, "puts back version "+o.Version+" with Restore on Ludus")
		case o.InstalledUnsure:
			ways = append(ways, "installs version "+o.Version+" with Install on Ludus, which asks to confirm a template Ludus holds of that name only when there is one (confirm only when sure it is that version)")
		case o.Status == "approved" && o.Origin == "folder" && !g.historical(o):
			ways = append(ways, "installs version "+o.Version)
		}
	}
	if len(ways) == 0 {
		ways = append(ways, "publishes a release with a changed version of it, installed")
	}
	return "an Admin " + strings.Join(ways, ", or ") + " on the Admin page Roles and templates"
}

// affected names the Approved Blueprints whose Ranges run the copy of d's role, collection, or folder template that
// Ludus holds now: those on the installed version and those on a version replaced since, which run the installed
// one. Ludus holds one copy of each name, so installing d, or installing it again, changes theirs. The IDs of
// those Blueprint versions tell apart two of one name and version.
func (g graph) affected(d db.Dependency) ([]string, []int64) {
	out, ids := []string{}, []int64{}
	if g.builtin(d) {
		return out, ids
	}
	for _, o := range g.deps {
		// An approved version older than d, never installed, is replaced by installing d and its Blueprints run d; so is
		// an approved template copy Submit found on Ludus, whatever its ID (ReplaceOtherVersions).
		skipped := o.Status == "approved" && (o.ID < d.ID || o.Kind == "template" && o.Origin != "folder")
		if o.Kind != d.Kind || o.Name != d.Name || (!o.InstalledAt.Valid && !o.InstalledUnsure && o.Status != "replaced" && !skipped && !g.lentAway(o)) {
			continue
		}
		for _, b := range g.blueprints {
			if b.Status == "approved" && slices.Contains(g.links[b.ID], o.ID) {
				out = append(out, b.Name+" v"+b.Version)
				ids = append(ids, b.ID)
			}
		}
	}
	return out, ids
}

const needsXRDP = "Linux Workstation needs Guildhall's " + xrdpRole + " role, or its .rdp file cannot open it."

// noXRDP reports whether w is a Linux Workstation without the role that lets remote desktop in, and which VM of the range
// config it is.
func noXRDP(config string, w *api.Workstation) (int, bool, error) {
	if w == nil || !slices.ContainsFunc(w.Allowed, linux) {
		return 0, false, nil
	}
	var rc rangeConfig
	if err := yaml.Unmarshal([]byte(config), &rc); err != nil {
		return 0, false, err
	}
	i := slices.IndexFunc(rc.Ludus, func(v vmConfig) bool { return v.VMName == w.VM })
	return i, i < 0 || !slices.ContainsFunc(rc.Ludus[i].Roles, func(r any) bool { return roleName(r) == xrdpRole }), nil
}

// review fills in what blocks and what warns about approving a Candidate.
func (g graph) review(b *api.Blueprint) error {
	b.Blocks, b.Warnings, b.Unverified = []string{}, []string{}, []api.Unverified{}
	if b.Status != "candidate" {
		return nil
	}
	b.Unverified = unverified(*b, g.tests[b.ID])
	if _, closed, err := noXRDP(b.RangeConfig, b.Workstation); err != nil {
		return err
	} else if closed {
		b.Blocks = append(b.Blocks, "Its "+needsXRDP)
	}
	if b.Workstation == nil {
		b.Warnings = append(b.Warnings, "It has no Workstation, so people reach it over WireGuard only.")
	}
	if b.Description == "" {
		b.Warnings = append(b.Warnings, "It has no description.")
	}
	b.Warnings = append(b.Warnings, notes(b.RangeConfig)...)
	for _, d := range b.Dependencies {
		if d.Historical && d.Status == "candidate" && d.Kind == "template" && d.Origin != "folder" {
			// A copy Submit found on Ludus of a name Guildhall installed a folder version of runs Guildhall's copy.
			if d.Recovery != "" {
				b.Warnings = append(b.Warnings, fmt.Sprintf("Its template %s is the copy the release found on Ludus, of a name Guildhall installs from a project, and Ludus holds no copy of that name Guildhall installed: once approved, it cannot launch until %s.", d.Name, d.Recovery))
			} else {
				b.Warnings = append(b.Warnings, fmt.Sprintf("Its template %s is the copy the release found on Ludus, of a name Guildhall installs from a project: Guildhall never builds it, and once approved, its Ranges run the version Guildhall installed.", d.Name))
			}
			continue
		}
		if d.Historical && (d.Kind == "role" || d.Kind == "collection") {
			continue // composed with what Ludus holds of the name (Review, driftWarnings)
		}
		if d.Historical && d.Status == "candidate" && d.Recovery != "" {
			b.Warnings = append(b.Warnings, fmt.Sprintf("Its %s %s is older than a version installed on Ludus since, so Guildhall never installs it, and Ludus holds no copy of that name Guildhall installed: once approved, it cannot launch until %s.", d.Kind, d.Name, d.Recovery))
			continue
		}
		if d.Historical && d.Status == "candidate" {
			b.Warnings = append(b.Warnings, fmt.Sprintf("Its %s %s is older than the version installed on Ludus since, so Guildhall never installs it: once approved, its Ranges run the installed version. To run this content, change it in its project and publish a new release.", d.Kind, d.Name))
			continue
		}
		if d.Historical || d.Restores { // its own warning, below (driftWarnings): no install to describe
			continue
		}
		if len(d.Affects) > 0 && !d.Installed {
			b.Warnings = append(b.Warnings, fmt.Sprintf("Installing its %s %s on Ludus updates the copy these Approved Range designs also use: %s.", d.Kind, d.Name, strings.Join(d.Affects, ", ")))
		}
	}
	return nil
}

// Why a Candidate's Dependency is unverified.
const (
	notInstalled     = "not installed on the Ludus server yet"
	historyReason    = "history: a later version was installed, so Guildhall never installs this one"
	notTested        = "no passing test deploy used it"
	otherWorkstation = "the passing test deploy used another Workstation template"
)

// unverified lists the Candidate's Dependencies its latest test deploy did not prove: a folder role or
// template, or a galaxy one, not let onto Ludus yet, which none can have used; any Dependency installed
// after the test deploy was launched or when it did not pass; and a template it did not run, such as another allowed Workstation.
// A built-in template is on the server since Submit, so only a test deploy verifies it. A role or collection let in
// before the test run is what that ran, though Ludus may hold another by now (MarkCreateAttempt).
func unverified(b api.Blueprint, t db.TestRun) []api.Unverified {
	out := []api.Unverified{}
	passed := t.State == "passed"
	ran := map[string]bool{t.Workstation: t.Workstation != ""}
	for _, vm := range b.VMs {
		if !vm.Workstation || t.Workstation == "" {
			ran[vm.Template] = true
		}
	}
	for _, d := range b.Dependencies {
		builtin := d.Kind == "template" && d.Origin != "folder"
		reason, in := "", d.InstalledAt
		if d.Kind != "template" {
			in = d.ApprovedAt
		}
		switch {
		case d.Historical:
			reason = historyReason
		case !d.Installed && (in == nil || !passed):
			reason = notInstalled
		case !passed:
			reason = notTested
		case !builtin && in.After(t.CreatedAt.Time):
			reason = notTested
		case ranOther(t.Drift, d) == "?":
			reason = "Guildhall could not read which version the Ludus server held when the passing test deploy was sent"
		case ranOther(t.Drift, d) != "":
			reason = "the passing test deploy ran version " + ranOther(t.Drift, d) + " from the Ludus server, not " + d.Version
		case d.Kind == "template" && !ran[d.Name]:
			reason = otherWorkstation
		}
		if reason != "" {
			out = append(out, api.Unverified{Kind: d.Kind, Name: d.Name, Version: d.Version, Reason: reason})
		}
	}
	return out
}

// ranOther is the version of d's name the test deploy found on Ludus instead of d's pinned one; empty when none.
func ranOther(drift []string, d api.Dependency) string {
	for _, s := range drift {
		if v, ok := strings.CutPrefix(s, d.Kind+" "+d.Name+" "); ok {
			return v
		}
	}
	return ""
}

// linux reports whether a template is a Linux one, by its name as Ludus guesses
// it (osFromTemplateName in api_template_management.go at 2.3.11).
func linux(template string) bool {
	t := strings.ToLower(template)
	return !strings.Contains(t, "win") && !strings.Contains(t, "macos") && !strings.Contains(t, "osx")
}

// Review is Blueprints for the approver: each Candidate's folder roles are checked against the
// global roles already on the Ludus server, with a warning for one installing would replace, and each
// Blueprint not retired is warned of its roles and collections that are not what it was approved with.
func (c *Catalog) Review(ctx context.Context) ([]api.Blueprint, error) {
	bs, err := c.Blueprints(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := projectsOf(ctx, db.Or(ctx, c.pool), func(r db.ReleaseProjectsRow) int64 { return r.BlueprintID })
	if err != nil {
		return nil, err
	}
	var deps []api.Dependency
	for i, b := range bs {
		bs[i].ProjectID = projects[b.ID]
		if b.Status == "candidate" || b.Status == "approved" {
			deps = append(deps, b.Dependencies...)
		}
	}
	srv, err := c.server(ctx, deps)
	for i := range bs {
		b := &bs[i]
		if b.Status != "candidate" && b.Status != "approved" {
			continue
		}
		for j := range b.Dependencies {
			d := &b.Dependencies[j]
			srv.drift(d)
			srv.sharedDrift(d)
			if b.Status != "candidate" {
				continue
			}
			switch {
			case err != nil && replacesRole(*d):
				b.Warnings = append(b.Warnings, fmt.Sprintf("Guildhall could not ask Ludus whether the role %s is already on the server: %v", d.Name, err))
			case srv.onServer(*d) && len(d.Affects) == 0:
				d.OnServer = true
				b.Warnings = append(b.Warnings, fmt.Sprintf("Installing its role %s on Ludus replaces the role of that name already on the Ludus server. No Approved Range design here uses it, but any Range made outside Guildhall that does gets this version.", d.Name))
			case srv.onServer(*d):
				d.OnServer = true
			}
		}
		b.Warnings = append(b.Warnings, driftWarnings(*b)...)
	}
	return bs, nil
}

// driftWarnings says where what Blueprint b runs on the Ludus server now is not what it was approved with: a version
// Guildhall replaced since, one an Admin has not installed yet, or one changed or removed outside Guildhall.
func driftWarnings(b api.Blueprint) []string {
	var out []string
	for _, d := range b.Dependencies {
		switch {
		case d.Status == "replaced" && d.Recovery != "":
			out = append(out, fmt.Sprintf("Ludus holds no copy of its %s %s that Guildhall installed, as after a replacement that failed, so it cannot launch until %s.", d.Kind, d.Name, d.Recovery))
		case sharedHistory(d):
			out = append(out, sharedWarning(d))
		case d.Status == "replaced":
			out = append(out, fmt.Sprintf("Its %s %s was replaced on the Ludus server by another version Guildhall installed since, which its Ranges now run; Guildhall never installs it again.", d.Kind, d.Name))
		case b.Status == "approved" && d.Status == "approved" && !d.Installed:
			out = append(out, fmt.Sprintf("It cannot launch until an Admin installs its %s %s on Ludus from the Admin page Roles and templates.", d.Kind, d.Name))
		case d.Drift == "missing":
			out = append(out, fmt.Sprintf("Its %s %s is no longer on the Ludus server, though Guildhall installed it; launches fail until an Admin installs it again.", d.Kind, d.Name))
		case d.Drift == "differs":
			out = append(out, fmt.Sprintf("The Ludus server reports its %s %s at version %s, not %s, which Guildhall installed; an Admin can install the approved version again.", d.Kind, d.Name, d.LudusVersion, d.Version))
		}
	}
	return out
}

// sharedWarning is the one warning for a historical role or collection: its Ranges run the version of its name Guildhall
// installed, so what Ludus holds of that name is what counts.
func sharedWarning(d api.Dependency) string {
	current, which := "the current version", ""
	if d.SharedVersion != "" {
		current, which = "version "+d.SharedVersion, " ("+d.SharedVersion+")"
	}
	once, base := "", fmt.Sprintf("Its %s %s was replaced on the Ludus server by another version Guildhall installed since%s", d.Kind, d.Name, which)
	if d.Status == "candidate" {
		once, base = "once approved, ", fmt.Sprintf("Its %s %s is older than the version installed on Ludus since%s, so Guildhall never installs it", d.Kind, d.Name, which)
	} else if d.Drift != "" {
		base += "; Guildhall never installs it again"
	}
	switch {
	case d.Drift == "missing":
		return fmt.Sprintf("%s. The Ludus server no longer holds that %s, so %sit cannot launch until an Admin installs %s again from the Admin page Roles and templates.", base, d.Kind, once, current)
	case d.Drift == "differs":
		return fmt.Sprintf("%s. Its Ranges run the copy Ludus holds, which the Ludus server reports at %s, not %s; an Admin can install %s again from the Admin page Roles and templates.", base, d.LudusVersion, d.SharedVersion, current)
	case d.Status == "candidate":
		return base + ": once approved, its Ranges run the installed version. " + comeBack(d.Origin)
	}
	return base + ", which its Ranges now run; Guildhall never installs it again."
}

// replacesRole reports whether installing d uploads a folder role, replacing any role of its name on the server.
func replacesRole(d api.Dependency) bool {
	return d.Kind == "role" && d.Origin == "folder" && !d.Installed && !d.Historical
}

// serverState is what the Ludus server reports of its global roles and collections; ok is false when Ludus was not
// asked or did not answer, so nothing is claimed about drift.
type serverState struct {
	items []ludus.Installed
	ok    bool
}

// server asks Ludus for its global roles and collections when deps hold one to compare: a folder role not installed
// by Guildhall, or an installed role or collection.
func (c *Catalog) server(ctx context.Context, deps []api.Dependency) (serverState, error) {
	if !slices.ContainsFunc(deps, func(d api.Dependency) bool { return replacesRole(d) || compared(d) || sharedHistory(d) }) {
		return serverState{}, nil
	}
	items, err := c.ludus.Global(ctx)
	return serverState{items, err == nil}, err
}

// compared reports whether d is a role or collection Guildhall installed, whose copy on the server it compares.
func compared(d api.Dependency) bool {
	return d.Installed && (d.Kind == "role" || d.Kind == "collection")
}

// sharedHistory reports whether d is a historical role or collection, whose Blueprints run the installed version of
// its name: Ludus must still hold the name.
func sharedHistory(d api.Dependency) bool {
	return d.Historical && (d.Kind == "role" || d.Kind == "collection")
}

// sharedDrift fills in, for a historical role or collection, how the copy of its name on Ludus compares with the
// version Guildhall installed, which its Ranges run: "missing" when Ludus no longer holds the name, "differs" when Ludus
// reports another version of a pinned galaxy one. Nothing when Ludus was not asked or did not answer.
func (s serverState) sharedDrift(d *api.Dependency) {
	if !s.ok || !sharedHistory(*d) {
		return
	}
	i := slices.IndexFunc(s.items, func(x ludus.Installed) bool { return x.Kind == d.Kind && x.Name == d.Name })
	switch {
	case i < 0:
		d.Drift = "missing"
	case d.SharedPinned && s.items[i].Version != "" && s.items[i].Version != d.SharedVersion:
		d.Drift, d.LudusVersion = "differs", s.items[i].Version
	}
}

// onServer reports whether d is a folder role, not installed by Guildhall, whose name a global role on the server has.
func (s serverState) onServer(d api.Dependency) bool {
	return replacesRole(d) && slices.ContainsFunc(s.items, func(x ludus.Installed) bool { return x.Kind == "role" && x.Name == d.Name })
}

// drift fills in how an installed role or collection compares with the copy on the Ludus server. Nothing is
// filled in when Ludus was not asked or did not answer. Only a pinned galaxy version is comparable with what Ludus
// reports: a folder role's or the grader's version is a content digest, and the version Ludus may read from a role's
// meta/version.yml says nothing about that content.
func (s serverState) drift(d *api.Dependency) {
	if !s.ok || !compared(*d) {
		return
	}
	i := slices.IndexFunc(s.items, func(x ludus.Installed) bool { return x.Kind == d.Kind && x.Name == d.Name })
	if i < 0 {
		d.Drift = "missing"
		return
	}
	d.LudusVersion = s.items[i].Version
	switch {
	case d.LudusVersion == "" || d.Origin != "galaxy" || d.Version == "":
		d.Drift = "unknown"
	case d.LudusVersion != d.Version:
		d.Drift = "differs"
	}
}
