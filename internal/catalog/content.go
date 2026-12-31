package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// FolderError says why files cannot become a release.
type FolderError struct {
	Reason string
	cause  error // what Reason reports, for errors.As
	// Where it is, when that is known: the unit of a Course or the VM of a Range design by name, and the field by its
	// path in the YAML file, such as units/2/questions/0/prompt.
	unit, field string
	more        []*FolderError // the other problems found
}

func (e *FolderError) Error() string { return e.Reason }
func (e *FolderError) Unwrap() error { return e.cause }

// fieldError is an error about one field of a content file. file is empty when whoever reads it knows which.
type fieldError struct {
	file, field string
	error
}

func (e *fieldError) Unwrap() error { return e.error }

func on(field, format string, args ...any) error {
	return &fieldError{"", field, fmt.Errorf(format, args...)}
}

// within is err about something at the path at.
func within(at string, err error) error {
	if err == nil {
		return nil
	}
	return &fieldError{"", at + fieldOf(err), err}
}

// inFile says which file of its folder err is about.
func inFile(file, field string, err error) error { return &fieldError{file, field, err} }

func fieldOf(err error) string {
	if f := (*fieldError)(nil); errors.As(err, &f) {
		return f.field
	}
	return ""
}

// folderName is a project's folder name, which is its slug.
var folderName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// contentDigest is the digest a Range design is recorded under.
func contentDigest(b blueprint) string { return digest([]byte("content"), []byte(b.Digest)) }

// checkTemplates refuses a Blueprint naming a template neither the Ludus server nor the folder has,
// a folder template that cannot be installed, and one whose name a template the admin key sees already
// has (a built-in or one in its own templates) that Guildhall did not install: Ludus would keep using the
// template already built under that name. Another user's own template is not seen.
func (c *Catalog) checkTemplates(ctx context.Context, need []dep, s tree) error {
	ts, err := c.ludus.Templates(ctx)
	if err != nil {
		return err
	}
	var have, missing []string
	for _, t := range ts {
		have = append(have, t.Name)
	}
	for _, d := range need {
		switch {
		case d.Kind != "template":
		case d.Origin == "folder" && s.templateErrs[d.Name] != nil:
			return &FolderError{Reason: s.templateErrs[d.Name].Error()}
		case d.Origin == "folder" && slices.Contains(have, d.Name):
			if ours, err := c.installedTemplate(ctx, d.Name); err != nil {
				return err
			} else if ours {
				continue
			}
			return &FolderError{Reason: fmt.Sprintf("the template %s is already on the Ludus server, and Guildhall did not install it; give the one in %s another vm_name", d.Name, d.dir)}
		case d.Origin != "folder" && !slices.Contains(have, d.Name):
			missing = append(missing, d.Name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	vms, _ := checkVMs(s.blueprints[0].RangeConfig)
	unit, field := "", ""
	if i := slices.IndexFunc(vms, func(vm api.VM) bool { return vm.Template == missing[0] }); i >= 0 {
		unit, field = vms[i].Name, fmt.Sprintf("ludus/%d/template", i)
	}
	slices.Sort(have)
	msg := fmt.Sprintf("it names templates neither this Ludus server nor templates/ has: %s. The server has: %s.",
		strings.Join(missing, ", "), strings.Join(have, ", "))
	if len(s.badTemplates) > 0 {
		msg += " These folders in templates/ could not be read: " + strings.Join(s.badTemplates, "; ") + "."
	}
	return &FolderError{Reason: msg, cause: &fieldError{s.blueprints[0].config, field, errors.New(msg)}, unit: unit, field: field}
}

// Ludus 2.3.11 guesses Linux for a built Commando VM if this caller
// cannot see its Packer recipe. The standard image uses Windows and WinRM.
const commandoTemplate = "commando-vm-template"

// Templates are those of the Ludus server, built or not: what a Range design may use.
func (c *Catalog) Templates(ctx context.Context) ([]api.LudusTemplate, error) {
	ts, err := c.ludus.Templates(ctx)
	out := []api.LudusTemplate{}
	for _, t := range ts {
		out = append(out, api.LudusTemplate{Name: t.Name, Built: t.Built, Windows: strings.EqualFold(t.OS, "windows") || t.Name == commandoTemplate})
	}
	slices.SortFunc(out, func(a, b api.LudusTemplate) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

// ConfigSchema is the Ludus server's own description of a range config, which the Forge marks mistakes by while someone
// types; null where Ludus serves none. It is a hint alone: Check and Ludus decide.
func (c *Catalog) ConfigSchema(ctx context.Context) (json.RawMessage, error) {
	s, err := c.ludus.ConfigSchema(ctx)
	if e := new(ludus.StatusError); errors.As(err, &e) {
		return json.RawMessage("null"), nil
	}
	return s, err
}

// roleTar packs the role in dir as the ludus CLI does: a plain tar with every file under name/.
func roleTar(files fstest.MapFS, dir, name string) ([]byte, error) {
	var paths []string
	for p := range files {
		if strings.HasPrefix(p, dir+"/") {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths) // the same role makes the same bytes
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, p := range paths {
		data := files[p].Data
		hdr := &tar.Header{Name: name + "/" + strings.TrimPrefix(p, dir+"/"), Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := io.Copy(tw, bytes.NewReader(data)); err != nil {
			return nil, err
		}
	}
	err := tw.Close()
	return buf.Bytes(), err
}

// untar reads back the files of a role tar made by roleTar, or of a template source made by templateSource.
func untar(archive []byte, kind, name string) ([]api.ContentFile, error) {
	files := []api.ContentFile{}
	var r io.Reader = bytes.NewReader(archive)
	prefix := name + "/"
	if kind == "template" {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		r, prefix = gz, "templates/"+name+"/"
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files, nil
		} else if err != nil {
			return nil, err
		}
		rel, ok := strings.CutPrefix(hdr.Name, prefix)
		if !ok {
			continue // a template source's source.yml
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return nil, err
		}
		files = append(files, contentFile(rel, b))
	}
}

// contentFile is one stored file as the review shows it: its text, unless it is binary.
func contentFile(path string, b []byte) api.ContentFile {
	f := api.ContentFile{Path: path, Size: len(b), Digest: digest(b), Binary: !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0}
	if !f.Binary {
		f.Text = string(b)
	}
	return f
}
