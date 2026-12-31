package catalog

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"testing/fstest"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/source"
)

var (
	ErrRecipe      = errors.New("Choose a Packer .pkr.hcl file or an archive with one template and its text files. Check the name, remove links, binary files and hidden text direction controls, then try again.")
	ErrRecipeTaken = errors.New("This template name is already in use. Check the existing template or choose a new name. No files were replaced.")
	ErrReviewAgain = errors.New("This review expired or the files or server changed. Review the template again.")
)

type templateReview struct {
	token, server, address, trust string
	hash                          [32]byte
	expires                       time.Time
}

// Parse the same folder format and apply the same Packer checks as a Forge release.
// Only accept files the approver can read here. A full machine image is never uploaded.
func recipe(raw []byte) (api.TemplateReview, []byte, error) {
	var out api.TemplateReview
	files, skipped, err := source.Archive(raw)
	if err != nil {
		// seedTemplate parses a single loose file after the same checks as an archive.
		files = source.Files{"machine.pkr.hcl": raw}
	} else if len(skipped) > 0 {
		return out, nil, ErrRecipe
	}
	tree := fstest.MapFS{}
	total := 0
	for path, b := range files {
		total += len(b)
		// Direction overrides can hide the order of commands in the review.
		if total > maxTemplate || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 ||
			bytes.IndexFunc(b, func(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }) >= 0 || !readablePath(path) {
			return out, nil, ErrRecipe
		}
		tree["template/"+path] = &fstest.MapFile{Data: b}
	}
	out.Name, out.Digest, err = seedTemplate(tree, "template")
	if err != nil {
		return out, nil, ErrRecipe
	}
	archive, err := templateSource(tree, "template", out.Name)
	if err != nil {
		return out, nil, ErrRecipe
	}
	out.Files, err = untar(archive, "template", out.Name)
	return out, archive, err
}

func readablePath(path string) bool {
	for _, r := range path {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return false
		}
	}
	return utf8.ValidString(path)
}

func (c *Catalog) templateAvailable(ctx context.Context, name string) (string, error) {
	q := db.New(c.pool)
	deps, err := q.ListDependencies(ctx)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(deps, func(d db.Dependency) bool { return d.Kind == "template" && d.Name == name }) {
		return "", ErrRecipeTaken
	}
	server, err := q.LudusServer(ctx)
	if err != nil || server == "" {
		return "", ErrGalaxyInventory
	}
	items, err := c.ludus.Templates(ctx)
	if err != nil {
		return "", ErrGalaxyInventory
	}
	if slices.ContainsFunc(items, func(t ludus.Template) bool { return t.Name == name }) {
		return "", ErrRecipeTaken
	}
	return server, nil
}

func (c *Catalog) ReviewTemplate(ctx context.Context, admin int64, raw []byte) (api.TemplateReview, error) {
	out, _, err := recipe(raw)
	if err != nil {
		return out, err
	}
	server, err := c.templateAvailable(ctx, out.Name)
	if err != nil {
		return out, err
	}
	out.Approval = rand.Text()
	trust, _, _ := c.ludus.Certificate()
	c.templateReviews.Store(admin, &templateReview{
		token: out.Approval, server: server, address: c.ludus.URL(), trust: trust,
		hash: sha256.Sum256(raw), expires: c.Now().Add(15 * time.Minute),
	})
	return out, nil
}

// Approval only stores a new version. Installation uses the normal dependency
// confirmation and name claim, including the checks for a new external copy.
func (c *Catalog) ApproveTemplate(ctx context.Context, admin int64, raw []byte, token string, allowed func() bool) (int64, api.TemplateReview, error) {
	var out api.TemplateReview
	v, ok := c.templateReviews.Load(admin)
	if !ok {
		return 0, out, ErrReviewAgain
	}
	seen := v.(*templateReview)
	if token != seen.token || !c.templateReviews.CompareAndDelete(admin, seen) || !c.Now().Before(seen.expires) || sha256.Sum256(raw) != seen.hash {
		return 0, out, ErrReviewAgain
	}
	out, archive, err := recipe(raw)
	if err != nil {
		return 0, out, err
	}
	claim, err := c.pool.Claim(ctx, DependencyClaim("template", out.Name))
	if err != nil {
		return 0, out, err
	}
	defer claim.Release()
	server, err := c.templateAvailable(ctx, out.Name)
	if err != nil {
		return 0, out, err
	}
	trust, _, _ := c.ludus.Certificate()
	if server != seen.server || trust != seen.trust || c.ludus.URL() != seen.address || !c.Now().Before(seen.expires) {
		return 0, out, ErrReviewAgain
	}
	if !allowed() {
		return 0, out, ErrGalaxyAccess
	}
	var id int64
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		deps, err := q.ListDependencies(ctx)
		if err != nil {
			return err
		}
		for _, d := range deps {
			if d.Kind == "template" && d.Name == out.Name {
				return ErrRecipeTaken
			}
		}
		space, err := forgeLeft(ctx, q)
		if err != nil {
			return err
		}
		if int64(len(archive)) > space.bytes {
			return space.full()
		}
		id, err = q.AddDependency(ctx, db.AddDependencyParams{Kind: "template", Name: out.Name, Origin: "folder", Version: out.Digest[:12], Digest: out.Digest})
		if err != nil {
			return err
		}
		if err = q.SaveArchive(ctx, db.SaveArchiveParams{DependencyID: id, Archive: archive}); err != nil {
			return err
		}
		return q.ApproveDependency(ctx, id)
	})
	return id, out, err
}
