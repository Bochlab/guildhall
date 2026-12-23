package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// maxTemplate is what one folder template may hold: 50 MB, the most Ludus took in an uploaded source
// (maxSourceArchiveBytes in api_source_management.go at 2.3.11), which Guildhall used before it uploaded templates
// with PUT /templates; kept, as the stored copies stay small.
const maxTemplate = 50 << 20

var (
	parentPath = regexp.MustCompile(`(^|[/\\"'=\s])\.\.([/\\"]|$)`)
	// absoluteFile is a packer attribute naming a file on the Ludus host by an absolute path.
	absoluteFile = regexp.MustCompile(`(?m)^\s*(playbook_file|playbook_dir|galaxy_file|inventory_file|role_paths|collections_path|script|scripts|source|http_directory|floppy_files|floppy_dirs|cd_files|iso_file)\s*=\s*\[?\s*"(/|~)`)
	templateName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// packerName reads the template name Ludus gives a packer file, parsed as HCL. Ludus evaluates the first source
// block's vm_name it can, else takes the vm_name variable's default (extractPackerTemplateName in
// api_template_management.go at 2.3.11). Guildhall reads only the forms whose name it can know without evaluating:
// vm_name a plain string, or var.vm_name alone (bare or as "${var.vm_name}") with a variable "vm_name" whose default
// is a plain string, or no vm_name with that default. Anything else could name another template, so it is refused
// rather than guessed. The name returned with that refusal is the variable's
// plain default, if any, so a Blueprint naming it is blocked rather than taken for a template on Ludus.
func packerName(src []byte) (string, error) {
	const want = "give vm_name a plain string, or var.vm_name with a variable \"vm_name\" a plain string default"
	f, diags := hclsyntax.ParseConfig(src, "packer.pkr.hcl", hcl.InitialPos)
	if diags.HasErrors() {
		return "", fmt.Errorf("the packer file is not valid HCL: %s", diags.Error())
	}
	body := f.Body.(*hclsyntax.Body)
	def, defs := "", 0
	for _, b := range body.Blocks {
		if b.Type != "variable" || len(b.Labels) != 1 || b.Labels[0] != "vm_name" {
			continue
		}
		defs++
		if a, ok := b.Body.Attributes["default"]; ok {
			def, _ = plainString(a.Expr)
		}
	}
	if defs > 1 {
		return "", errors.New("the packer file declares the variable \"vm_name\" more than once; declare it once")
	}
	name := def
	for _, b := range body.Blocks {
		a, ok := b.Body.Attributes["vm_name"]
		if b.Type != "source" || !ok {
			continue
		}
		if s, ok := plainString(a.Expr); ok {
			name = s
		} else if !varRef(a.Expr) || def == "" {
			return def, fmt.Errorf("Guildhall cannot read the template's name from vm_name = %s; %s", a.Expr.Range().SliceBytes(src), want)
		}
		break // Ludus takes the first source that names it
	}
	if name == "" {
		return "", fmt.Errorf("Guildhall cannot read the template's name; %s", want)
	}
	if !templateName.MatchString(name) {
		return "", fmt.Errorf("the template's name %q may hold only letters, digits, '.', '_', and '-'", name)
	}
	return name, nil
}

// plainString is the value of a quoted string with no interpolation.
func plainString(e hclsyntax.Expression) (string, bool) {
	t, ok := e.(*hclsyntax.TemplateExpr)
	if !ok || len(t.Parts) != 1 {
		return "", false
	}
	l, ok := t.Parts[0].(*hclsyntax.LiteralValueExpr)
	if !ok || l.Val.Type() != cty.String || l.Val.IsNull() {
		return "", false
	}
	return l.Val.AsString(), true
}

// varRef reports whether e is var.vm_name, bare or as a template of that reference alone.
func varRef(e hclsyntax.Expression) bool {
	if w, ok := e.(*hclsyntax.TemplateWrapExpr); ok {
		e = w.Wrapped
	}
	s, ok := e.(*hclsyntax.ScopeTraversalExpr)
	if !ok || len(s.Traversal) != 2 || s.Traversal.RootName() != "var" {
		return false
	}
	attr, ok := s.Traversal[1].(hcl.TraverseAttr)
	return ok && attr.Name == "vm_name"
}

// archiveName is the template name the packer file in a stored template archive gives, as packerName reads it.
func archiveName(archive []byte, name string) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return "", fmt.Errorf("the stored copy of %s holds no packer file", name)
		}
		if strings.HasPrefix(hdr.Name, "templates/"+name+"/") && strings.HasSuffix(hdr.Name, ".pkr.hcl") {
			b, err := io.ReadAll(tr)
			if err != nil {
				return "", err
			}
			return packerName(b)
		}
	}
}

// seedTemplate returns a folder template's name as Ludus installs it and a digest of all its files,
// with why it cannot be installed. Ludus needs exactly one packer file in it (installTemplateDir in
// source_install.go at 2.3.11). The name is empty when it cannot be read.
// shortcut: only .pkr.hcl templates are read; a .. path in any HCL file, or an absolute path in an attribute naming a file, counts as a file outside
// the folder; paths inside scripts and playbooks are not checked, but the approver reads them.
func seedTemplate(fsys fs.FS, dir string) (name, sum string, err error) {
	var packer, hcl []string
	var parts [][]byte
	err = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		parts = append(parts, []byte(p), b)
		if strings.HasSuffix(p, ".pkr.hcl") || strings.HasSuffix(p, ".pkr.json") {
			packer = append(packer, p)
		}
		if strings.HasSuffix(p, ".hcl") {
			hcl = append(hcl, p)
		}
		return err
	})
	switch {
	case err != nil:
		return "", "", fmt.Errorf("%s: %w", dir, err)
	case len(packer) == 0:
		return "", "", fmt.Errorf("%s has no *.pkr.hcl file", dir)
	case len(packer) > 1:
		return "", "", fmt.Errorf("%s has more than one packer file: %s", dir, strings.Join(packer, ", "))
	case strings.HasSuffix(packer[0], ".pkr.json"):
		return "", "", fmt.Errorf("%s: Guildhall reads only .pkr.hcl templates", dir)
	}
	b, _ := fs.ReadFile(fsys, packer[0])
	sum = digest(parts...)
	if name, err = packerName(b); err != nil {
		if name == "" {
			sum = ""
		}
		return name, sum, fmt.Errorf("%s: %w", dir, err)
	}
	if !templateName.MatchString(name) {
		return "", "", fmt.Errorf("%s: the template's name %q may hold only letters, digits, '.', '_', and '-'", dir, name)
	}
	for _, p := range hcl {
		if b, _ := fs.ReadFile(fsys, p); parentPath.Match(b) || absoluteFile.Match(b) {
			return name, sum, fmt.Errorf("%s names a file outside the template's folder; a template must carry every file it uses", p)
		}
	}
	return name, sum, nil
}

// templateSource packs a folder template as Submit stores it: a gzipped tar in the form of a Ludus source, with
// source.yml and the template under templates/<name>/ (walkSource in source_walker.go at 2.3.11), which Install
// repacks for PUT /templates (ludus.InstallTemplate).
func templateSource(files fstest.MapFS, dir, name string) ([]byte, error) {
	var paths []string
	for p := range files {
		if strings.HasPrefix(p, dir+"/") {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths) // the same template makes the same bytes
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	put := func(name string, data []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	if err := put("source.yml", []byte("manifest_version: 1\nname: guildhall-"+name+"\ndescription: A template published in Guildhall.\n")); err != nil {
		return nil, err
	}
	for _, p := range paths {
		if err := put("templates/"+name+"/"+strings.TrimPrefix(p, dir+"/"), files[p].Data); err != nil {
			return nil, err
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return nil, err
	}
	if buf.Len() > maxTemplate {
		return nil, &FolderError{Reason: fmt.Sprintf("%s packs to over %d MB, the most Guildhall takes for one folder template", dir, maxTemplate>>20)}
	}
	return buf.Bytes(), nil
}
