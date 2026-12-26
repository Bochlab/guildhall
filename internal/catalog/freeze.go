package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"testing/fstest"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/source"
)

// Where a Course version came from: course.yml, or a publisher's cmi5.zip.
const (
	sourceFolder = "folder"
	sourceImport = "import"
)

// ErrNoPackage is an original a Course without a cmi5.zip does not have.
var ErrNoPackage = errors.New("this Course version has no such frozen package file")

func (co course) source() string {
	if co.imp != nil {
		return sourceImport
	}
	return sourceFolder
}

// buildSlots bounds the Course builds running at once: an imported one holds its ZIP and the composed package in
// memory, up to 64 MiB each.
var buildSlots = make(chan struct{}, 2)

// buildCourse reads and builds the Course slug from the files of a project: what a Preview plays, Check judges and a
// release freezes. A package the builder refuses is a FolderError, as files the reader refuses are.
func buildCourse(files source.Files, slug string, vms map[string][]api.VM) (course, Package, error) {
	buildSlots <- struct{}{}
	defer func() { <-buildSlots }()
	dir := "courses/" + slug
	snap, size := fstest.MapFS{}, 0
	for p, b := range files {
		if p != dir+"/"+importZip {
			snap[p] = &fstest.MapFile{Data: b}
			size += len(b)
		}
	}
	zip, imported := files[dir+"/"+importZip]
	var err error
	switch {
	case size > maxCourse:
		err = &FolderError{Reason: fmt.Sprintf("%s is over %d MB", dir, maxCourse>>20)}
	case !imported:
		zip = nil
	case len(zip) > maxPackageBytes:
		err = &FolderError{Reason: fmt.Sprintf("%s/%s is over %d MB", dir, importZip, maxPackageBytes>>20)}
	}
	var co course
	if err == nil {
		co, err = readCourse(snap, zip, imported, dir, slug, vms, "")
	}
	if err == nil {
		var p Package
		if p, err = co.build(slug); err == nil {
			return co, p, nil
		}
		err = &FolderError{Reason: dir + ": " + err.Error()}
	}
	// Quote no more than a short piece of what the files hold (a title or a value may be megabytes).
	var fe *FolderError
	if errors.As(err, &fe) {
		for _, x := range append(fe.more, fe) {
			x.Reason = shortDiag(x.Reason)
		}
	}
	return co, Package{}, err
}

// quoted is a Go-quoted value in a diagnostic, as %q writes it.
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// shortDiag cuts each quoted value in a diagnostic to maxQuoted characters and the whole to maxDiag, each with "...".
func shortDiag(s string) string {
	s = quoted.ReplaceAllStringFunc(s, func(q string) string {
		v, err := strconv.Unquote(q)
		if err != nil || utf8.RuneCountInString(v) <= maxQuoted {
			return q
		}
		return strconv.Quote(clip(v, maxQuoted))
	})
	return clip(s, maxDiag)
}

const (
	maxQuoted = 80  // characters of an offending value a diagnostic quotes
	maxDiag   = 500 // characters of a diagnostic in a list row
)

// clip is s cut to n characters, ending in "..." when cut.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-3]) + "..."
}

// rangeBlueprints are the Blueprints the Range Units launch, sorted, each once.
func rangeBlueprints(units []api.CourseUnit) []string {
	var out []string
	for _, u := range units {
		if u.Kind == KindRange && !slices.Contains(out, u.Blueprint) {
			out = append(out, u.Blueprint)
		}
	}
	slices.Sort(out)
	return out
}

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// CoursePackageDetail is what Course version id froze at Submit, without its ZIPs: for staff review.
func (c *Catalog) CoursePackageDetail(ctx context.Context, id int64) (api.CoursePackage, error) {
	q := db.Or(ctx, c.pool)
	out := api.CoursePackage{CourseID: id}
	if _, err := q.GetCourse(ctx, id); err != nil {
		return out, db.NoRow(err, ErrNoCourse)
	}
	p, err := q.GetCoursePackage(ctx, id)
	if err != nil {
		return out, err
	}
	out.Source, out.BuildRevision, out.Fingerprint, out.ZipSHA256, out.ZipSize, out.Manifest = p.Source, p.BuildRevision, p.Fingerprint, p.ZipSha256, int(p.ZipSize), p.Manifest
	if p.OriginalSha256.Valid {
		out.Original = &api.FileDigest{SHA256: p.OriginalSha256.String, Size: int(p.OriginalSize.Int32)}
	}
	var m Manifest
	if err := json.Unmarshal(p.Manifest, &m); err != nil {
		return out, err
	}
	z, err := c.packageZip(ctx, id)
	if err != nil {
		return out, err
	}
	if out.Outline, err = composedOutline(z.b, m); err != nil {
		return out, err
	}
	out.Exports, err = exports(ctx, q, id)
	return out, err
}

// CoursePackageFile is the effective ZIP Course version id froze at Submit, or with original its cmi5.zip as delivered,
// and the slug and version to name the download by.
func (c *Catalog) CoursePackageFile(ctx context.Context, id int64, original bool) ([]byte, db.Course, error) {
	q := db.Or(ctx, c.pool)
	r, err := q.GetCourse(ctx, id)
	if err != nil {
		return nil, r, db.NoRow(err, ErrNoCourse)
	}
	var b []byte
	if original {
		b, err = q.GetCoursePackageOriginal(ctx, id)
	} else {
		var z sharedZip
		z, err = c.packageZip(ctx, id)
		b = z.b
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, r, ErrNoPackage
	}
	return b, r, err
}

// allAutomatic: every AU of the package is satisfied at registration (effective moveOn NotApplicable), so a Trainee
// has nothing to do to finish the Course.
func allAutomatic(m Manifest) bool {
	return !slices.ContainsFunc(m.AUs, func(au PackageAU) bool { return au.EffectiveMoveOn != MoveOnNotApplicable })
}

// fingerprintOf is the Course fingerprint of an input digest, a build revision and a ZIP's SHA-256.
func fingerprintOf(input, revision, zipSHA256 string) string {
	return digest([]byte("guildhall course fingerprint"), []byte(input), []byte(revision), []byte(zipSHA256))
}

// checkMeta refuses a Course title or description longer than the lists and pages that show them take, for an authored
// and an imported Course alike: a title of one line, at most maxLine characters, a description of at most maxText.
func checkMeta(title, description string) error {
	switch {
	case title != "" && !oneLine(title):
		return on("title", "the Course title is more than one line or longer than %d characters (it has %d); shorten it", maxLine, utf8.RuneCountInString(title))
	case utf8.RuneCountInString(description) > maxText:
		return on("description", "the Course description is longer than %d characters (it has %d); shorten it", maxText, utf8.RuneCountInString(description))
	}
	return nil
}
