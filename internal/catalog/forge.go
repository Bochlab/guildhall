package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/source"
)

// The Forge: projects and their revisions. A project is one Course or one Range design. Its files are those of one
// layout, Ludus's source layout plus courses/, whether they were written here, uploaded or pulled, and every save is a
// revision that never changes. release.go makes a release of a revision.

// The kinds of project.
const (
	KindCourse = "course"
	KindDesign = "design"
)

const maxMessage = 4000 // characters of a note

var (
	ErrNoProject  = errors.New("no such project")
	ErrNoRevision = errors.New("this project has no such revision")
	ErrLinked     = errors.New("this project is linked to a Git repository, so it changes there: pull it, or unlink it to change it here")
	ErrNote       = fmt.Errorf("a note is at most %d characters, with no NUL", maxMessage)
)

// MovedError refuses a save based on a revision that is no longer the newest, or an upload over such projects (Over).
type MovedError struct {
	Revision int32
	By       string
	Over     []api.Moved
}

func (e *MovedError) Error() string {
	if len(e.Over) > 0 {
		var which []string
		for _, m := range e.Over {
			which = append(which, fmt.Sprintf("%s (revision %d by %s)", m.Project, m.Revision, m.By))
		}
		return "Guildhall has newer revisions than this upload was made from: " + strings.Join(which, ", ") + ". Read what changed, then upload on top of them"
	}
	return fmt.Sprintf("%s saved revision %d since you opened this project: compare it with yours, then save again", e.By, e.Revision)
}

// RefusedError is an action a person may not do, or not now.
type RefusedError struct {
	Reason    string
	Forbidden bool // it is the person, not the state
}

func (e *RefusedError) Error() string { return e.Reason }

func refused(format string, args ...any) error {
	return &RefusedError{Reason: fmt.Sprintf(format, args...)}
}
func forbidden(format string, args ...any) error {
	return &RefusedError{Reason: fmt.Sprintf(format, args...), Forbidden: true}
}

// Author reports whether p may work in the Forge.
func Author(p db.Person) bool { return p.IsAdmin || p.IsAuthor }

// root is the folder that makes a project the one it is.
func root(kind, slug string) string {
	if kind == KindCourse {
		return "courses/" + slug + "/"
	}
	return "blueprints/" + slug + "/"
}

// checkFiles refuses files a project of kind and slug cannot hold.
func checkFiles(kind, slug string, tree map[string]int) error {
	total := 0
	for p, size := range tree {
		ok := strings.HasPrefix(p, root(kind, slug)) || kind == KindDesign && (strings.HasPrefix(p, "ansible/roles/") || strings.HasPrefix(p, "templates/"))
		if !ok || !fs.ValidPath(p) || strings.ContainsAny(p, "\\\x00") || !utf8.ValidString(p) {
			return &FolderError{Reason: fmt.Sprintf("%q cannot be a file of this project, whose files are in %s", clip(p, maxQuoted), root(kind, slug))}
		}
		if size > source.MaxFile {
			return &FolderError{Reason: fmt.Sprintf("%s is over %d MB", p, source.MaxFile>>20)}
		}
		total += size
	}
	switch {
	case len(tree) > source.MaxFiles:
		return &FolderError{Reason: fmt.Sprintf("a project holds at most %d files", source.MaxFiles)}
	case total > source.MaxUnpacked:
		return &FolderError{Reason: fmt.Sprintf("a project holds at most %d MB", source.MaxUnpacked>>20)}
	}
	return nil
}

func checkNote(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxMessage || strings.ContainsRune(s, 0) {
		return "", ErrNote
	}
	return s, nil
}

// origin is where a revision comes from.
type origin struct {
	note, commit string
	emails       string // the commit's, a line each
	source       sql.NullInt64
	linkedBy     int64 // who had linked the repository
	linkedEmail  string
	leftOut      []string // links beside the content folders
	byKey        bool     // an API key saved it
	// base is the revision an upload was made from by project folder; nil when nothing can be run over.
	base map[string]int32
}

// left names what was left out, at most three of it.
func (o origin) left() string {
	out := strings.Join(o.leftOut[:min(3, len(o.leftOut))], ", ")
	if n := len(o.leftOut) - 3; n > 0 {
		out += fmt.Sprintf(" and %d more", n)
	}
	return clip(out, maxMessage)
}

// save records files as the project's next revision by p. The files not named in data are already held under their
// digest. Nothing is recorded when the newest revision holds the same.
func save(ctx context.Context, q *db.Queries, pr db.Project, last db.Revision, p db.Person, from origin, tree map[string]string, data map[string][]byte) (db.Revision, bool, error) {
	if last.ID != 0 {
		had, err := q.RevisionTree(ctx, last.ID)
		if err != nil {
			return last, false, err
		}
		if len(had) == len(tree) && !slices.ContainsFunc(had, func(f db.RevisionTreeRow) bool { return tree[f.Path] != f.Sha256 }) {
			return last, false, nil
		}
		if from.base != nil && from.base[strings.TrimSuffix(root(pr.Kind, pr.Slug), "/")] != last.Number {
			return last, false, &MovedError{Revision: last.Number, By: last.Email}
		}
	}
	left, err := forgeLeft(ctx, q)
	if err != nil {
		return last, false, err
	}
	// What a revision takes beside its files: its row and one for each file, with their indexes. CountProject counts the same.
	leftOut := from.left()
	more := int64(200 + len(from.note) + len(leftOut))
	for path := range tree {
		more += int64(200 + 2*len(path))
	}
	for sum, b := range data {
		if more > left.bytes {
			break
		}
		n, err := q.SaveProjectFile(ctx, db.SaveProjectFileParams{ProjectID: pr.ID, Sha256: sum, Size: int32(len(b)), Data: b})
		if err != nil {
			return last, false, err
		}
		more += n * int64(len(b)) // nothing for what the project has already
	}
	if more > left.bytes {
		return last, false, left.full()
	}
	if err := q.GrowProject(ctx, db.GrowProjectParams{ID: pr.ID, More: more}); err != nil {
		return last, false, err
	}
	title, err := titleOf(ctx, q, pr, last, tree, data)
	if err != nil {
		return last, false, err
	}
	r, err := q.AddRevision(ctx, db.AddRevisionParams{ProjectID: pr.ID, Number: last.Number + 1, Person: p.ID, Email: p.Email, Note: from.note, CommitID: from.commit, CommitEmails: from.emails, LeftOut: leftOut, Title: title, ByKey: from.byKey, LinkedBy: from.linkedBy, LinkedEmail: from.linkedEmail})
	if err != nil {
		return last, false, err
	}
	for _, path := range slices.Sorted(maps.Keys(tree)) {
		if err := q.AddRevisionFile(ctx, db.AddRevisionFileParams{RevisionID: r.ID, Path: path, Sha256: tree[path]}); err != nil {
			return last, false, err
		}
	}
	return r, true, nil
}

// titleOf is what the settings file in tree calls the project, and what the last revision's did while it cannot be read.
func titleOf(ctx context.Context, q *db.Queries, pr db.Project, last db.Revision, tree map[string]string, data map[string][]byte) (string, error) {
	name := "course.yml"
	if pr.Kind == KindDesign {
		name = "blueprint.yml"
	}
	digest, ok := tree[root(pr.Kind, pr.Slug)+name]
	if !ok {
		return "", nil // a publisher's package
	}
	b, ok := data[digest]
	if !ok {
		var err error
		if b, err = q.ProjectFile(ctx, db.ProjectFileParams{ProjectID: pr.ID, Sha256: digest}); err != nil {
			return "", err
		}
	}
	var says struct{ Title, Name string }
	if yaml.Unmarshal(b, &says) != nil {
		return last.Title, nil
	}
	title := strings.TrimSpace(says.Title)
	if pr.Kind == KindDesign {
		title = strings.TrimSpace(says.Name)
	}
	if !oneLine(title) {
		return last.Title, nil
	}
	return title, nil
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// projectOf is project id and its newest revision, of ID 0 when it has none.
func projectOf(ctx context.Context, q *db.Queries, id int64) (db.Project, db.Revision, error) {
	pr, err := q.GetProject(ctx, id)
	if err != nil {
		return pr, db.Revision{}, db.NoRow(err, ErrNoProject)
	}
	r, err := q.LastRevision(ctx, id)
	return pr, r, db.NoRow(err, nil)
}

func content(ctx context.Context, q *db.Queries, revision int64) (source.Files, error) {
	rows, err := q.RevisionContent(ctx, revision)
	out := source.Files{}
	for _, r := range rows {
		out[r.Path] = r.Data
	}
	return out, err
}

// Save makes a revision of project id from revision base with files written and deleted, and returns its number.
func (c *Catalog) Save(ctx context.Context, p db.Person, id int64, req api.ProjectSave, byKey bool) (int32, error) {
	note, err := checkNote(req.Note)
	if err != nil {
		return 0, err
	}
	var out db.Revision
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		pr, last, err := projectOf(ctx, q, id)
		switch {
		case err != nil:
			return err
		case pr.SourceID.Valid:
			return ErrLinked
		case last.Number != req.Base:
			return &MovedError{Revision: last.Number, By: last.Email}
		}
		rows, err := q.RevisionTree(ctx, last.ID)
		if err != nil {
			return err
		}
		tree, sizes, data := map[string]string{}, map[string]int{}, map[string][]byte{}
		for _, f := range rows {
			tree[f.Path], sizes[f.Path] = f.Sha256, int(f.Size)
		}
		for _, path := range req.Deleted {
			delete(tree, path)
			delete(sizes, path)
		}
		for path, b := range req.Files {
			s := sum(b)
			tree[path], sizes[path], data[s] = s, len(b), b
		}
		if err := checkFiles(pr.Kind, pr.Slug, sizes); err != nil {
			return err
		}
		out, _, err = save(ctx, q, pr, last, p, origin{note: note, byKey: byKey}, tree, data)
		return err
	})
	return out.Number, err
}

// Restore makes revision number the newest again, as a new revision.
func (c *Catalog) Restore(ctx context.Context, p db.Person, id int64, number, base int32, byKey bool) (int32, error) {
	var out db.Revision
	err := c.pool.Write(ctx, func(q *db.Queries) error {
		pr, last, err := projectOf(ctx, q, id)
		switch {
		case err != nil:
			return err
		case pr.SourceID.Valid:
			return ErrLinked
		case last.Number != base:
			return &MovedError{Revision: last.Number, By: last.Email}
		}
		old, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: id, Number: number})
		if err != nil {
			return db.NoRow(err, ErrNoRevision)
		}
		rows, err := q.RevisionTree(ctx, old.ID)
		if err != nil {
			return err
		}
		tree := map[string]string{}
		for _, f := range rows {
			tree[f.Path] = f.Sha256
		}
		out, _, err = save(ctx, q, pr, last, p, origin{note: fmt.Sprintf("Restored revision %d", number), byKey: byKey}, tree, nil)
		return err
	})
	return out.Number, err
}

// split sorts the files of one layout into the projects it holds. A Range design takes the roles and templates it
// uses, or all of them while it cannot be read, so that Check can say why.
func split(files source.Files) (map[db.ProjectNamedParams]source.Files, error) {
	out := map[db.ProjectNamedParams]source.Files{}
	shared := source.Files{}
	for p, b := range files {
		parts := strings.SplitN(p, "/", 3)
		switch {
		case len(parts) == 3 && (parts[0] == "courses" || parts[0] == "blueprints"):
			k := db.ProjectNamedParams{Kind: KindCourse, Slug: parts[1]}
			if parts[0] == "blueprints" {
				k.Kind = KindDesign
			}
			if !folderName.MatchString(k.Slug) {
				return nil, &FolderError{Reason: fmt.Sprintf("%s/%s: a folder's name may hold only letters, digits, '.', '_', and '-'", parts[0], clip(k.Slug, maxQuoted))}
			}
			if out[k] == nil {
				out[k] = source.Files{}
			}
			out[k][p] = b
		case strings.HasPrefix(p, "ansible/roles/") || strings.HasPrefix(p, "templates/"):
			if len(parts) == 3 { // a file directly in the folder is part of no role or template
				shared[p] = b
			}
		}
	}
	if len(out) == 0 {
		return nil, &FolderError{Reason: "it holds no Course (courses/<name>/course.yml) and no Range design (blueprints/<name>/blueprint.yml)"}
	}
	for k, own := range out {
		if k.Kind != KindDesign {
			continue
		}
		all := maps.Clone(own)
		maps.Copy(all, shared)
		_, s, need, err := readDesign(all, k.Slug)
		for p, b := range shared {
			if err != nil || slices.ContainsFunc(need, func(d dep) bool { return d.dir != "" && strings.HasPrefix(p, d.dir+"/") }) || len(s.badTemplates) > 0 && strings.HasPrefix(p, "templates/") {
				own[p] = b
			}
		}
	}
	return out, nil
}

// Import saves the Courses and Range designs of files, an archive's or a repository's, each as a revision of the
// project of its name, which it makes when there is none. left is what was left out of them. base is the revision each
// was made from, by its folder: a change made from another than the newest is refused.
func (c *Catalog) Import(ctx context.Context, p db.Person, files source.Files, note string, left []string, base map[string]int32, byKey bool) ([]api.Imported, error) {
	found, err := split(files)
	if err != nil {
		return nil, err
	}
	var out []api.Imported
	err = c.pool.Write(ctx, func(q *db.Queries) (err error) {
		out, err = importAll(ctx, q, p, found, origin{note: note, leftOut: left, base: base, byKey: byKey})
		return err
	})
	return out, err
}

func importAll(ctx context.Context, q *db.Queries, p db.Person, found map[db.ProjectNamedParams]source.Files, from origin) ([]api.Imported, error) {
	out, over := []api.Imported{}, []api.Moved{}
	keys := slices.SortedFunc(maps.Keys(found), func(a, b db.ProjectNamedParams) int {
		return strings.Compare(a.Kind+" "+a.Slug, b.Kind+" "+b.Slug)
	})
	for _, k := range keys {
		pr, err := q.ProjectNamed(ctx, k)
		if errors.Is(err, sql.ErrNoRows) {
			pr, err = q.AddProject(ctx, db.AddProjectParams(k))
		}
		if err != nil {
			return nil, err
		}
		if pr.SourceID.Valid && pr.SourceID != from.source {
			return nil, refused("%s is linked to a Git repository: unlink it first", strings.TrimSuffix(root(k.Kind, k.Slug), "/"))
		}
		if from.source.Valid && !pr.SourceID.Valid {
			if err := q.LinkProject(ctx, db.LinkProjectParams{ID: pr.ID, SourceID: from.source}); err != nil {
				return nil, err
			}
		}
		tree, sizes, data := map[string]string{}, map[string]int{}, map[string][]byte{}
		for path, b := range found[k] {
			s := sum(b)
			tree[path], sizes[path], data[s] = s, len(b), b
		}
		if err := checkFiles(k.Kind, k.Slug, sizes); err != nil {
			return nil, err
		}
		_, last, err := projectOf(ctx, q, pr.ID)
		if err != nil {
			return nil, err
		}
		r, isNew, err := save(ctx, q, pr, last, p, from, tree, data)
		if m := new(MovedError); errors.As(err, &m) {
			over = append(over, api.Moved{Project: strings.TrimSuffix(root(k.Kind, k.Slug), "/"), Revision: m.Revision, By: m.By})
			continue
		} else if err != nil {
			return nil, err
		}
		out = append(out, api.Imported{ProjectID: pr.ID, Kind: k.Kind, Slug: k.Slug, Revision: r.Number, New: isNew})
	}
	if len(over) > 0 {
		return nil, &MovedError{Over: over}
	}
	return out, nil
}

// Create makes a project with a first draft to change.
func (c *Catalog) Create(ctx context.Context, p db.Person, req api.ProjectCreate, byKey bool) (api.Imported, error) {
	title := strings.TrimSpace(req.Title)
	if !folderName.MatchString(req.Slug) || len(req.Slug) > 64 {
		return api.Imported{}, &FolderError{Reason: "a project's name may hold only letters, digits, '.', '_', and '-', and at most 64 of them"}
	}
	if !oneLine(title) || title == "" {
		return api.Imported{}, &FolderError{Reason: fmt.Sprintf("a title is one line of at most %d characters", maxLine)}
	}
	k := db.ProjectNamedParams{Kind: KindCourse, Slug: req.Slug}
	files := source.Files{}
	add := func(name string, v any) error {
		b, err := yaml.Marshal(v)
		files[root(k.Kind, k.Slug)+name] = b
		return err
	}
	var err error
	switch req.Kind {
	case "course", "ctf", "exam":
		err = add("course.yml", struct {
			Title, Description, Style string
			Objectives                []string
			Units                     []map[string]string
		}{title, "Say what people learn here.", req.Kind, []string{}, []map[string]string{{"key": "start", "kind": "page", "title": "Start here", "page": "start.md"}}})
		files[root(k.Kind, k.Slug)+"start.md"] = []byte("# Start here\n\nWrite the first page.\n")
	case KindDesign:
		k.Kind = KindDesign
		type m = map[string]any
		vm := m{"vm_name": "{{ range_id }}-server", "hostname": "{{ range_id }}-server", "template": routerTemplate,
			"vlan": 10, "ip_last_octet": 10, "ram_gb": 2, "cpus": 2, "linux": true}
		if req.Template != "" {
			templates, err := c.Templates(ctx)
			if err != nil {
				return api.Imported{}, refused("Could not check Ludus. Refresh the Range Library and try again.")
			}
			i := slices.IndexFunc(templates, func(t api.LudusTemplate) bool { return t.Name == req.Template && t.Built })
			if i < 0 || !templateName.MatchString(req.Template) {
				return api.Imported{}, refused("That template is no longer built. Choose a built template in the Range Library.")
			}
			vm["template"] = req.Template
			if templates[i].Windows || strings.HasPrefix(strings.ToLower(req.Template), "win") {
				delete(vm, "linux")
				vm["windows"] = m{"sysprep": false}
			}
		}
		err = errors.Join(add("blueprint.yml", struct{ ID, Name, Version, Description, Config string }{req.Slug, title, "1.0.0", "Say what this Range is for.", "range-config.yml"}),
			add("range-config.yml", m{"ludus": []m{vm}}))
	default:
		err = &FolderError{Reason: "a project is a course, ctf, exam or design"}
	}
	if err != nil {
		return api.Imported{}, err
	}
	var out []api.Imported
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if _, err := q.ProjectNamed(ctx, k); err == nil {
			return refused("there is a project named %s already", k.Slug)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		out, err = importAll(ctx, q, p, map[db.ProjectNamedParams]source.Files{k: files}, origin{note: "First draft", byKey: byKey})
		return err
	})
	if err != nil {
		return api.Imported{}, err
	}
	return out[0], nil
}

// DeleteProject removes a project with all its revisions and releases, while none is live and nothing uses any of them.
// One that never had a live release is deleted by who made it or an Admin, any other by an Admin.
func (c *Catalog) DeleteProject(ctx context.Context, p db.Person, id int64) error {
	err := c.pool.Write(ctx, func(q *db.Queries) error {
		if _, _, err := projectOf(ctx, q, id); err != nil {
			return err
		}
		live, err := q.ProjectLive(ctx, id)
		if err != nil {
			return err
		}
		first, err := q.FirstRevision(ctx, id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := q.LastPublished(ctx, id); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		} else if err == nil && !p.IsAdmin {
			return forbidden("a project that was ever published is deleted by an Admin")
		} else if !p.IsAdmin && first.Person != p.ID {
			return forbidden("it was made by %s, so they or an Admin delete it", first.Email)
		}
		if live != 0 {
			return refused("release %d is live: retire it first", live)
		}
		uses, err := q.ProjectUses(ctx, id)
		if err != nil {
			return err
		}
		if n := len(uses); n > 0 {
			more := ""
			if n > 10 {
				more = fmt.Sprintf(" and %d more", n-10)
				uses = uses[:10]
			}
			return refused("it is in use by %s%s. Retired, it is hidden and their work stays", strings.Join(uses, ", "), more)
		}
		c.checks.Delete(id)
		return errors.Join(q.ForgetCourseSettings(ctx, id), q.ForgetBlueprintSettings(ctx, id), q.ForgetBlueprintLaunches(ctx, id), q.DeleteProjectCourses(ctx, id), q.DeleteProjectBlueprints(ctx, id), q.DeleteProject(ctx, id))
	})
	if err == nil { // nor does a copy in memory outlast it
		c.files.clear()
		c.packages.clear()
	}
	return err
}

// Projects lists every project, one entry each, with where it stands and whether it waits for by. A named reviewer
// gets the queue entry. Other qualified reviewers keep their existing rights.
func (c *Catalog) Projects(ctx context.Context, by identity.Person, second bool) ([]api.Project, error) {
	rows, err := db.Or(ctx, c.pool).ListProjects(ctx, 0)
	out := make([]api.Project, 0, len(rows))
	for _, r := range rows {
		p, own := toProject(r), r.Submitter == by.Email
		switch p.State {
		case stateReview:
			p.Waits = (!own || !second) && (r.Reviewer == "" || r.Reviewer == by.Email)
		case stateApproved:
			p.Waits = own || by.IsAdmin
		case stateReturned: // until a new revision answers it
			p.Waits = own && p.ReleaseRevision == p.Revision
		}
		out = append(out, p)
	}
	if err != nil {
		return nil, err
	}
	cards, err := c.designCards(ctx)
	if err != nil || len(cards) == 0 {
		return out, err
	}
	people, err := db.Or(ctx, c.pool).ListPeople(ctx)
	faces := make(map[string]*api.OrgFace, len(people))
	for _, p := range people {
		faces[p.Email] = faceOf(p.ID, p.Email, p.Name, p.Avatar)
	}
	for i := range out {
		if d := cards[out[i].ID]; d != nil {
			d.By = faces[out[i].SavedBy]
			out[i].Design = d
		}
	}
	return out, err
}

// designCards is what the list of Range designs says of each, by project. One whose range config does not read has none:
// its page says what is wrong with it.
func (c *Catalog) designCards(ctx context.Context) (map[int64]*api.DesignCard, error) {
	q, out := db.Or(ctx, c.pool), map[int64]*api.DesignCard{}
	rows, err := q.DesignCards(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if d := designCard(r.RangeConfig); d != nil {
			d.BlueprintID, d.Banner, d.Tags = r.ID, r.Banner, append(d.Tags, r.Tags...)
			d.Courses, d.Scenarios = r.Courses, r.Scenarios
			out[r.ProjectID] = d
		}
	}
	drafts, err := q.DraftConfigs(ctx)
	for _, r := range drafts {
		if d := designCard(string(r.Data)); d != nil {
			out[r.ProjectID] = d
		}
	}
	return out, err
}

func designCard(config string) *api.DesignCard {
	vms, _, err := Network(config, nil)
	if err != nil || len(vms) == 0 {
		return nil
	}
	d := &api.DesignCard{Tags: []string{}, Templates: []string{}}
	for _, vm := range vms {
		d.VMs++
		d.RAM += vm.RAMGB
		if !vm.Router && !slices.Contains(d.Templates, vm.Template) {
			d.Templates = append(d.Templates, vm.Template)
		}
	}
	return d
}

// WaitingProjects counts what Projects marks as waiting for by.
func (c *Catalog) WaitingProjects(ctx context.Context, by identity.Person, second bool) (int, error) {
	n, err := db.Or(ctx, c.pool).CountForgeWaits(ctx, db.CountForgeWaitsParams{Email: by.Email, Second: second, Admin: by.IsAdmin})
	return int(n), err
}

func toProject(r db.ListProjectsRow) api.Project {
	return api.Project{Banner: r.Banner, ID: r.ID, Kind: r.Kind, Slug: r.Slug, Title: r.Title, SourceID: r.SourceID.Int64, Revision: r.Revision, SavedBy: r.SavedBy, SavedAt: r.SavedAt.Time, SavedByKey: r.SavedByKey,
		ReleaseID: r.ReleaseID, State: r.State, Number: r.Number, ReleaseRevision: r.ReleaseRevision, Live: r.Live, Testing: r.Testing, Reports: r.Reports}
}

// Revisions is a page of project id's revisions, newest first, older than below when that is not 0.
func (c *Catalog) Revisions(ctx context.Context, id int64, below int32) ([]api.Revision, error) {
	q := db.Or(ctx, c.pool)
	if _, _, err := projectOf(ctx, q, id); err != nil {
		return nil, err
	}
	rows, err := q.ListRevisions(ctx, db.ListRevisionsParams{ProjectID: id, Below: below})
	out := []api.Revision{}
	for _, r := range rows {
		out = append(out, api.Revision{Number: r.Number, By: r.Email, ByKey: r.ByKey, Note: r.Note, Commit: r.CommitID, At: r.CreatedAt.Time, Before: r.Before})
	}
	return out, err
}

// checked is what Check found in a revision, which holds while the same Range designs are live, and for a design, whose
// templates Ludus answers for, until at.
type checked struct {
	card     *api.LearnCourse
	revision int64
	designs  []int64
	at       time.Time
	problems []api.Problem
	units    []api.CourseUnit    // of a Course, as its files say, also when Check found problems
	keys     map[string][]string // of each course.yml it ever had, by its digest
	warnings []string            // of a Range design
	ram      float64             // the most GB one of its test Ranges takes
	exam     bool
}

// checkOf is what Check finds in revision r of project pr now. It reads the files only when what it found before no
// longer holds.
func (c *Catalog) checkOf(ctx context.Context, q *db.Queries, pr db.Project, r db.Revision) (out checked, err error) {
	designs, err := q.LiveDesigns(ctx)
	if err != nil {
		return out, err
	}
	if x, ok := c.checks.Load(pr.ID); ok {
		x := x.(checked)
		out.keys = x.keys
		if x.revision == r.ID && slices.Equal(x.designs, designs) && (pr.Kind == KindCourse || c.Now().Before(x.at)) {
			return x, nil
		}
	}
	files, err := content(ctx, q, r.ID)
	if err != nil {
		return out, err
	}
	out = checked{revision: r.ID, designs: designs, at: c.Now().Add(time.Minute), keys: maps.Clone(out.keys)}
	var built course
	if out.problems, err = c.checkProjectFiles(ctx, pr, files, &built); err != nil {
		return out, err
	}
	if at := root(pr.Kind, pr.Slug); pr.Kind == KindCourse {
		var course struct {
			Style string
			Units []api.CourseUnit
		}
		_ = yaml.Unmarshal(files[at+"course.yml"], &course) // what is wrong with it is a problem already
		out.units, out.exam = course.Units, course.Style == "exam"
		designs := make(map[string]*api.Blueprint)
		for _, u := range out.units {
			if u.Blueprint == "" || designs[u.Blueprint] != nil {
				continue
			}
			b, err := q.ApprovedBlueprint(ctx, u.Blueprint)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return out, err
			}
			face := api.Blueprint{RangeConfig: b.RangeConfig}
			if err := describe(&face); err != nil {
				return out, err
			}
			out.ram = max(out.ram, face.RAMGB)
			// Only the templates affect the artwork. Leave guest names, addresses and the configuration out.
			card := &api.Blueprint{ID: b.ID, Slug: b.Slug, Name: b.Name, Rank: b.Rank.String, Tags: b.Tags, Banner: len(b.Banner) > 0, VMs: []api.VM{}}
			for _, vm := range face.VMs {
				card.VMs = append(card.VMs, api.VM{Template: vm.Template})
			}
			designs[b.Slug] = card
		}
		if len(out.problems) == 0 && built.imp == nil {
			out.card = learnerCard(pr.Slug, built, designs)
		}
		if err := out.history(ctx, q, pr.ID, at+"course.yml"); err != nil {
			return out, err
		}
	} else {
		var m struct{ Config string }
		_ = yaml.Unmarshal(files[at+"blueprint.yml"], &m)
		out.warnings = notes(string(files[at+m.Config]))
		out.ram, _ = RAMGB(string(files[at+m.Config]))
	}
	c.checks.Store(pr.ID, out)
	return out, nil
}

// learnerCard uses the normalized Course from Check. Keep only what the card and outline show.
func learnerCard(slug string, co course, designs map[string]*api.Blueprint) *api.LearnCourse {
	card := &api.LearnCourse{Slug: slug, Title: co.Title, Description: co.Description, Style: co.Style,
		Tags: co.tags, Banner: co.files["banner.png"] != nil, Objectives: co.Objectives,
		Progress: &api.CourseStanding{Status: "not_started"}}
	for _, u := range co.Units {
		unit := api.LearnUnit{Key: u.Key, Kind: u.Kind, Title: cmpOr(u.Title, u.Key), MoveOn: u.MoveOn, Minutes: u.Minutes}
		if co.Style != "course" && u.Kind != KindRange {
			unit.MoveOn = MoveOnNotApplicable
		}
		if u.Kind == KindRange {
			unit.Blueprint = designs[u.Blueprint]
			if unit.Blueprint != nil && unit.MoveOn != MoveOnNotApplicable {
				card.XP += XP[unit.Blueprint.Rank]
			}
		}
		if unit.MoveOn != MoveOnNotApplicable {
			card.Progress.Units++
		}
		card.Minutes += unit.Minutes
		card.Units = append(card.Units, unit)
	}
	return card
}

// history adds the keys of each version of a project's course.yml that x has not read yet.
func (x *checked) history(ctx context.Context, q *db.Queries, project int64, path string) error {
	versions, err := q.FileVersions(ctx, db.FileVersionsParams{ProjectID: project, Path: path})
	if err != nil {
		return err
	}
	var unread []string
	for _, v := range versions {
		if _, ok := x.keys[v.Sha256]; !ok {
			unread = append(unread, v.Sha256)
		}
	}
	files, err := q.ProjectFilesIn(ctx, db.ProjectFilesInParams{ProjectID: project, Digests: db.In(unread)})
	if err != nil {
		return err
	}
	if x.keys == nil {
		x.keys = map[string][]string{}
	}
	for _, f := range files {
		var course struct{ Units []api.CourseUnit }
		_ = yaml.Unmarshal(f.Data, &course) // of one that cannot be read, what can be
		x.keys[f.Sha256] = keysOf(course.Units)
	}
	return nil
}

// Project is project id with its files, its releases, and what Check finds in it now.
func (c *Catalog) Project(ctx context.Context, p db.Person, id int64) (api.ProjectDetail, error) {
	var out api.ProjectDetail
	q := db.Or(ctx, c.pool)
	pr, last, err := projectOf(ctx, q, id)
	if err != nil {
		return out, err
	}
	row, err := q.ListProjects(ctx, id)
	if err != nil {
		return out, err
	} else if len(row) == 0 { // deleted since
		return out, ErrNoProject
	}
	out.Project = toProject(row[0])
	out.Bytes = pr.Bytes
	out.Files, out.Releases = []api.ProjectFile{}, []api.Release{}
	tree, err := q.RevisionTree(ctx, last.ID)
	if err != nil {
		return out, err
	}
	for _, f := range tree {
		out.Files = append(out.Files, api.ProjectFile{Path: f.Path, Size: int(f.Size), SHA256: f.Sha256})
	}
	if pr.SourceID.Valid {
		s, err := q.GetSource(ctx, pr.SourceID.Int64)
		if err != nil {
			return out, err
		}
		x := toSource(s)
		out.Source = &x
	}
	rels, err := q.ListReleases(ctx, id)
	if err != nil {
		return out, err
	}
	for _, r := range rels {
		x, err := c.release(ctx, q, p, pr, r.Release)
		if err != nil {
			return out, err
		}
		if x.State == statePublished && r.Status != "approved" { // it was live
			x.State = map[string]string{"replaced": "past", "retired": "retired"}[r.Status]
		}
		if x.State == statePublished && x.CourseID != 0 { // the one live release
			if x.Exports, err = exports(ctx, q, x.CourseID); err != nil {
				return out, err
			}
		}
		out.Releases = append(out.Releases, x)
	}
	if out.Units, err = reviewUnits(ctx, q, rels); err != nil {
		return out, err
	}
	if out.Comments, err = comments(ctx, q, id); err != nil {
		return out, err
	}
	if out.CommentChanges, err = q.CommentChanges(ctx, id); err != nil {
		return out, err
	}
	out.Warnings = []string{}
	if last.LeftOut != "" {
		out.Warnings = append(out.Warnings, "Guildhall leaves out links, submodules and Git LFS files. It left out "+last.LeftOut+". It reads none of these folders, so nothing here needs them.")
	}
	found, err := c.checkOf(ctx, q, pr, last)
	if err != nil {
		return out, err
	}
	out.Problems, out.Warnings = found.problems, append(out.Warnings, found.warnings...)
	out.TestUnits, out.TestRAMGB, out.Exam = 1, found.ram, found.exam
	if pr.Kind == KindCourse {
		out.LearnerView = found.card
		if out.Project.Live != 0 {
			public, err := q.ListPublicCourses(ctx)
			if err != nil {
				return out, err
			}
			out.LivePublic = slices.Contains(public, pr.Slug)
		}
		out.TestUnits = len(slices.DeleteFunc(slices.Clone(found.units), func(u api.CourseUnit) bool { return u.Blueprint == "" }))
	}
	set, err := q.GetSettings(ctx)
	if err != nil {
		return out, err
	}
	out.SecondPerson = set.SecondPerson
	next := db.Release{ProjectID: pr.ID, Revision: last.Number, Person: p.ID, Email: p.Email}
	ms, commits, err := makers(ctx, q, next)
	if err != nil {
		return out, err
	}
	if out.Approvers, err = c.approvers(ctx, q, next, ms, commits, false); err != nil {
		return out, err
	}
	out.Keys, out.Released = []string{}, []string{}
	if pr.Kind == KindCourse {
		versions, err := q.FileVersions(ctx, db.FileVersionsParams{ProjectID: id, Path: root(pr.Kind, pr.Slug) + "course.yml"})
		if err != nil {
			return out, err
		}
		for _, v := range versions {
			out.Keys = append(out.Keys, found.keys[v.Sha256]...)
			if slices.ContainsFunc(out.Releases, func(r api.Release) bool { return r.Revision == v.Number }) {
				out.Released = append(out.Released, found.keys[v.Sha256]...)
			}
		}
		were, err := q.LiveUnits(ctx, pr.Slug)
		if err != nil {
			return out, err
		}
		had := make([][]api.CourseUnit, len(were))
		for i, raw := range were {
			if had[i], err = Units(raw); err != nil {
				return out, err
			}
			out.Released = append(out.Released, keysOf(had[i])...)
		}
		out.Keys = append(out.Keys, out.Released...)
		for _, l := range []*[]string{&out.Keys, &out.Released} {
			slices.Sort(*l)
			*l = slices.Compact(*l)
		}
		if len(found.units) > 0 {
			out.Warnings = append(out.Warnings, lostKeys(had, found.units)...)
		}
	}
	return out, nil
}

// ProjectFile is the content of path in revision number of project id.
func (c *Catalog) ProjectFile(ctx context.Context, id int64, number int32, path string) ([]byte, error) {
	q := db.Or(ctx, c.pool)
	r, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: id, Number: number})
	if err != nil {
		return nil, db.NoRow(err, ErrNoRevision)
	}
	tree, err := q.RevisionTree(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tree, func(f db.RevisionTreeRow) bool { return f.Path == path })
	if i < 0 {
		return nil, ErrNoCourseFile
	}
	return q.ProjectFile(ctx, db.ProjectFileParams{ProjectID: id, Sha256: tree[i].Sha256})
}

const (
	maxShown    = 256 << 10 // bytes of one file a comparison shows
	maxShownAll = 8 << 20   // and of all of them
)

// Compare lists the files that differ between two revisions of project id; from 0 is a project with no files.
func (c *Catalog) Compare(ctx context.Context, id int64, from, to int32) ([]api.FileChange, error) {
	q := db.Or(ctx, c.pool)
	trees := [2]map[string]db.RevisionTreeRow{{}, {}}
	paths := map[string]bool{}
	for i, n := range []int32{from, to} {
		if n == 0 {
			continue
		}
		r, err := q.GetRevision(ctx, db.GetRevisionParams{ProjectID: id, Number: n})
		if err != nil {
			return nil, db.NoRow(err, ErrNoRevision)
		}
		rows, err := q.RevisionTree(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		for _, f := range rows {
			trees[i][f.Path], paths[f.Path] = f, true
		}
	}
	out, left := []api.FileChange{}, maxShownAll
	show := func(f db.RevisionTreeRow) (*api.FileText, error) {
		if f.Path == "" {
			return nil, nil
		}
		x := &api.FileText{Size: int(f.Size), SHA256: f.Sha256}
		if int(f.Size) > maxShown || int(f.Size) > left {
			x.Hidden = "too large to show here"
			return x, nil
		}
		b, err := q.ProjectFile(ctx, db.ProjectFileParams{ProjectID: id, Sha256: f.Sha256})
		if t := contentFile(f.Path, b); t.Binary {
			x.Hidden = "not text"
		} else {
			x.Text = t.Text
			left -= len(b)
		}
		return x, err
	}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		a, b := trees[0][path], trees[1][path]
		if a.Sha256 == b.Sha256 {
			continue
		}
		ch := api.FileChange{Path: path}
		var err1, err2 error
		ch.Before, err1 = show(a)
		ch.After, err2 = show(b)
		if err := errors.Join(err1, err2); err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, nil
}

// Check says what keeps files from being a release of project pr: nothing when it is empty.
func (c *Catalog) Check(ctx context.Context, pr db.Project, files source.Files) ([]api.Problem, error) {
	return c.checkProjectFiles(ctx, pr, files, &course{})
}

func (c *Catalog) checkProjectFiles(ctx context.Context, pr db.Project, files source.Files, built *course) ([]api.Problem, error) {
	out := []api.Problem{}
	var err error
	if pr.Kind == KindCourse {
		var vms map[string][]api.VM
		if vms, err = c.blueprintVMs(ctx); err == nil {
			*built, _, err = buildCourse(files, pr.Slug, vms)
		}
	} else {
		_, _, _, err = c.design(ctx, files, pr.Slug)
	}
	var fe *FolderError
	if errors.As(err, &fe) {
		for _, e := range append([]*FolderError{fe}, fe.more...) {
			x := problemOf(e.Reason, files)
			x.Unit, x.Field = e.unit, e.field
			if ub := (*unknownBlueprint)(nil); errors.As(e, &ub) {
				x.Needs = ub.blueprint
			}
			if in := (*fieldError)(nil); x.Path == "" && errors.As(e, &in) && in.file != "" {
				x.Path = "blueprints/" + pr.Slug + "/" + in.file
				x.Message = strings.TrimPrefix(x.Message, "blueprints/"+pr.Slug+": ")
			}
			out = append(out, x)
		}
		return out, nil
	} else if errors.Is(err, ErrNoCourseFolder) {
		return append(out, api.Problem{Message: err.Error()}), nil
	}
	return out, err
}

var lineOf = regexp.MustCompile(`\bline (\d+)\b`)

// problemOf splits a refusal into the file it names first, the line, and the rest.
func problemOf(reason string, files source.Files) api.Problem {
	out := api.Problem{Message: reason}
	if m := lineOf.FindStringSubmatch(reason); m != nil {
		fmt.Sscan(m[1], &out.Line)
	}
	if path, rest, ok := strings.Cut(reason, ": "); ok && files[path] != nil {
		out.Path, out.Message = path, rest
	}
	return out
}

// readDesign reads the Range design slug from files: with what it needs of roles, collections and templates.
func readDesign(files source.Files, slug string) (blueprint, tree, []dep, error) {
	dir := "blueprints/" + slug
	snap := fstest.MapFS{}
	size := 0
	for p, b := range files {
		snap[p] = &fstest.MapFile{Data: b}
		if !strings.HasPrefix(p, "templates/") {
			size += len(b)
		}
	}
	if size > maxDesign {
		return blueprint{}, tree{}, nil, &FolderError{Reason: fmt.Sprintf("the Range design and its roles are over %d MB together", maxDesign>>20)}
	}
	s, err := parseTree(snap)
	s.files = snap
	if err != nil {
		return blueprint{}, s, nil, &FolderError{Reason: shortDiag(err.Error()), cause: err, field: fieldOf(err)}
	}
	if len(s.blueprints) != 1 {
		return blueprint{}, s, nil, &FolderError{Reason: dir + " has no blueprint.yml"}
	}
	b := s.blueprints[0]
	if b.Slug != slug {
		return b, s, nil, &FolderError{Reason: fmt.Sprintf("%s/blueprint.yml: the id %q must be the folder's name, %q", dir, b.Slug, slug)}
	}
	var need []dep
	for _, d := range s.deps {
		if slices.Contains(b.deps, d.key()) {
			need = append(need, d)
		}
	}
	return b, s, need, nil
}

// maxDesign caps a Range design with its roles; each template has a cap of its own (maxTemplate).
const maxDesign = 32 << 20

// design reads and checks the Range design slug and packs its roles and templates as Ludus takes them.
func (c *Catalog) design(ctx context.Context, files source.Files, slug string) (blueprint, []dep, map[depKey][]byte, error) {
	fail := func(err error) (blueprint, []dep, map[depKey][]byte, error) { return blueprint{}, nil, nil, err }
	b, s, need, err := readDesign(files, slug)
	if err != nil {
		return fail(err)
	}
	if _, err := hostKeys(b.RangeConfig); err != nil {
		return fail(&FolderError{Reason: "blueprints/" + slug + ": " + err.Error()})
	}
	if err := c.checkTemplates(ctx, need, s); err != nil {
		return fail(err)
	}
	archives := map[depKey][]byte{}
	for _, d := range need {
		switch {
		case d.Origin != "folder":
			continue
		case d.Kind == "template":
			archives[d.key()], err = templateSource(s.files, d.dir, d.Name)
		case s.files[d.dir+"/meta/main.yml"] == nil:
			err = &FolderError{Reason: d.dir + " has no meta/main.yml, which Ludus needs to install a role"}
		default:
			archives[d.key()], err = roleTar(s.files, d.dir, d.Name)
		}
		if err != nil {
			return fail(err)
		}
	}
	if i, closed, err := noXRDP(b.RangeConfig, b.Workstation); err != nil {
		return fail(err)
	} else if closed {
		return fail(&FolderError{Reason: "blueprints/" + slug + "/range-config.yml: Its " + needsXRDP, unit: b.Workstation.VM, field: fmt.Sprintf("ludus/%d/roles", max(i, 0))})
	}
	b.Digest = contentDigest(b)
	return b, need, archives, nil
}
