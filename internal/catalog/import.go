package catalog

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ImportRevision names the composer of imported packages, as BuildRevision names the generator: raise it
// with any change to the bytes it writes for the same input.
const ImportRevision = "guildhall-cmi5-import/1"

// importZip is the file that makes a Course folder an imported Course.
const importZip = "cmi5.zip"

// importXML does too: a course structure delivered alone, whose AUs all live at addresses of their own.
const importXML = "cmi5.xml"

// importContentRoot is where the files of an imported Course's appended Range Units go: under the reserved root, so
// they never meet the publisher's.
const importContentRoot = reservedRoot + "v1/content/"

// Provenance is what the sidecar of an imported Course says of where its ZIP came from, for the staff who review it.
type Provenance struct {
	Source    string `yaml:"source" json:"source,omitempty"`
	Publisher string `yaml:"publisher" json:"publisher,omitempty"`
	Retrieved string `yaml:"retrieved" json:"retrieved,omitempty"`
	Note      string `yaml:"note" json:"note,omitempty"`
}

// validDate is a calendar date written as 2026-12-17.
func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func (p *Provenance) check() error {
	for name, v := range map[string]string{"source": p.Source, "publisher": p.Publisher, "retrieved": p.Retrieved} {
		if v != "" && !oneLine(v) {
			return fmt.Errorf("provenance %s is more than one line or longer than %d characters", name, maxLine)
		}
	}
	switch {
	case p.Retrieved != "" && !validDate(p.Retrieved):
		return fmt.Errorf("provenance retrieved %q is not a date such as 2026-12-17", p.Retrieved)
	case utf8.RuneCountInString(p.Note) > maxText:
		return fmt.Errorf("provenance note is longer than %d characters", maxText)
	}
	return nil
}

// sidecarOverrides refuses what the ZIP of an imported Course already says: its title, description and objectives
// come from its cmi5.xml, and two sources for one would be ambiguous.
func sidecarOverrides(tree *yaml.Node) error {
	if len(tree.Content) == 0 || tree.Content[0].Kind != yaml.MappingNode {
		return nil // the decoder says what is wrong
	}
	m := tree.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		switch k := m.Content[i].Value; k {
		case "title", "description", "objectives":
			return fmt.Errorf("line %d: the %s of an imported Course comes from its cmi5.xml; remove %s from the course.yml beside cmi5.zip (it takes style, provenance and Range Units)", m.Content[i].Line, k, k)
		}
	}
	return nil
}

// imported is a publisher's cmi5 ZIP that passed every check, and its outline.
type imported struct {
	archive *archive
	outline *outline
}

// openImport checks a publisher's ZIP and its cmi5.xml.
func openImport(raw []byte) (*imported, error) {
	a, err := readArchive(raw)
	if err != nil {
		return nil, err
	}
	root, err := parseCmi5(a.xml)
	if err != nil {
		return nil, fmt.Errorf("cmi5.zip: %w", err)
	}
	o, err := checkOutline(root, func(p string) bool { return a.files[p] != nil }, nil)
	if err != nil {
		return nil, fmt.Errorf("cmi5.zip: %w", err)
	}
	return &imported{a, o}, nil
}

// takeImport checks the publisher's ZIP raw and takes it as the Course's ZIP and title.
func (co *course) takeImport(raw []byte) error {
	imp, err := openImport(raw)
	if err != nil {
		return err
	}
	co.files[importZip], co.imp = raw, imp
	co.Title = strings.TrimSpace(cmpOr(imp.outline.title, imp.outline.courseID))
	if err := checkMeta(co.Title, ""); err != nil {
		co.Title = "" // never shown in full
		return fmt.Errorf("%s: cmi5.xml: %w", importZip, err)
	}
	return nil
}

// xmlPackage is a course structure delivered alone, without a ZIP (cmi5 14.0), as the ZIP that holds only it.
func xmlPackage(b []byte) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: importXML, Method: zip.Deflate, Modified: zipTime})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(b); err != nil {
		return nil, err
	}
	err = zw.Close()
	return out.Bytes(), err
}

// PackageOriginal is the publisher's ZIP an imported package was composed from, kept as delivered.
type PackageOriginal struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

// The cmi5.xml element of an appended AU, in the cmi5 namespace whatever prefix the publisher's file uses.
type xmlAppendedAU struct {
	XMLName xml.Name `xml:"https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd au"`
	xmlAU
}

// buildImport composes the effective package of an imported Course: the publisher's checked files as a canonical
// archive (sorted, no folder entries, each entry read, checked and written again: deflated, UTF-8 names, 1980-01-01),
// its cmi5.xml written afresh from the checked outline with two changes, and the appended Range Units' entries,
// learner data and files under guildhall/. The changes: the appended AUs go after the root's last au or block, and in an
// Exam or a CTF every publisher AU's written moveOn becomes NotApplicable, since only Range Units assess. The composed
// package passes the same checks as the ZIP.
func buildImport(in packageInput) (Package, error) {
	a, o := in.imp.archive, in.imp.outline
	style := cmpOr(in.style, "course")
	base := publisherBase + url.PathEscape(in.slug)
	m := Manifest{Format: "guildhall-cmi5-manifest/1", BuildRevision: ImportRevision, Course: in.slug, CourseID: o.courseID,
		Title: in.title, Style: style, Provenance: in.provenance}
	orig := sha256.Sum256(in.files[importZip])
	m.Original = &PackageOriginal{File: importZip, SHA256: hex.EncodeToString(orig[:]), Size: len(in.files[importZip])}

	moveOn, after := map[*xnode]string{}, map[*xnode][]*xnode{}
	for i, au := range o.aus {
		pa := PackageAU{Index: i, ID: au.id, Kind: "publisher", MoveOn: au.moveOn, EffectiveMoveOn: au.moveOn,
			MasteryScore: au.masteryScore, URL: au.url, Blocks: au.blocks, LaunchMethod: au.launchMethod, LaunchParameters: au.launchParameters,
			EntitlementKey: au.entitlementKey, External: au.external}
		if style != "course" && au.moveOn != MoveOnNotApplicable {
			pa.EffectiveMoveOn = MoveOnNotApplicable // an Exam or a CTF assesses only its Range Units
			moveOn[au.node] = MoveOnNotApplicable
		}
		m.AUs = append(m.AUs, pa)
	}

	zfiles := map[string][]byte{}
	var learners []learnerUnit
	for _, u := range in.units {
		learners = append(learners, learnerIn(u, "", importContentRoot))
	}
	roles := fileRoles(learners, func(ap string) []byte { return in.files[strings.TrimPrefix(ap, importContentRoot)] })
	for ap := range roles {
		switch p := strings.TrimPrefix(ap, importContentRoot); {
		case p == "course.yml" || p == importZip:
			return Package{}, fmt.Errorf("a unit names %s as its instructions or an image; name another file", p)
		case in.files[p] == nil:
			return Package{}, fmt.Errorf("a unit names %s, which is not among the Course's files", p)
		}
	}
	for p, b := range in.files {
		if p == "course.yml" || p == importZip {
			continue
		}
		for _, role := range cmpOrSlice(roles[importContentRoot+p], []string{roleImage}) {
			if err := safeFile(p, role, b); err != nil {
				return Package{}, err
			}
		}
		zfiles[importContentRoot+p] = b
	}
	for i, u := range in.units {
		dir := auDir(u.Key)
		id := base + "/au/" + url.PathEscape(u.Key)
		if o.ids[id] {
			return Package{}, fmt.Errorf("Range Unit %q: its AU id %s is already in the package", u.Key, id)
		}
		au := PackageAU{Index: len(o.aus) + i, ID: id, Key: u.Key, Kind: u.Kind, MoveOn: u.MoveOn, EffectiveMoveOn: u.MoveOn,
			URL: dir + auEntry, Data: dir + auData}
		x := xmlAppendedAU{xmlAU: xmlAU{ID: id, MoveOn: u.MoveOn, LaunchMethod: "OwnWindow", Title: lang(u.Title), URL: au.URL,
			Description: lang(cmpOr(u.Summary, kindNames[u.Kind]+": "+u.Title))}}
		b, err := xml.Marshal(x)
		if err != nil {
			return Package{}, err
		}
		node, err := parseCmi5(b)
		if err != nil {
			return Package{}, err
		}
		after[o.lastItem] = append(after[o.lastItem], node)
		data, err := json.MarshalIndent(learnerIn(u, u.MoveOn, importContentRoot), "", "  ")
		if err != nil {
			return Package{}, err
		}
		if _, dup := zfiles[au.URL]; dup {
			return Package{}, fmt.Errorf("unit %q: its package path %s is taken", u.Key, dir)
		}
		zfiles[au.URL], zfiles[au.Data] = []byte(entryHTML), append(data, '\n')
		m.AUs = append(m.AUs, au)
	}
	// cmi5.xml is written afresh from what Guildhall parsed and checked, never copied, so an AU is what Guildhall
	// read; the original, extensions and comments included, stays in cmi5.zip as delivered.
	xmlOut, dropped, err := writeCmi5(o.root, moveOn, after)
	m.Dropped = dropped
	if err != nil {
		return Package{}, fmt.Errorf("cmi5.zip: cmi5.xml: %w", err)
	}
	zfiles["cmi5.xml"] = xmlOut

	// The limits again, on the package as composed.
	names := slices.Sorted(func(yield func(string) bool) {
		for n := range maps.Keys(a.files) {
			if zfiles[n] == nil && !yield(n) {
				return
			}
		}
		for n := range maps.Keys(zfiles) {
			if !yield(n) {
				return
			}
		}
	})
	var expanded uint64
	for _, n := range names {
		if b, ok := zfiles[n]; ok {
			expanded += uint64(len(b))
		} else {
			expanded += a.files[n].UncompressedSize64
		}
	}
	switch {
	case len(names) > maxPackageEntries:
		return Package{}, fmt.Errorf("the composed package would hold %d files, and a package holds at most %d: append fewer Range Units", len(names), maxPackageEntries)
	case len(xmlOut) > maxPackageXML:
		return Package{}, fmt.Errorf("the composed cmi5.xml would be %d bytes, and it may be at most %d: append fewer Range Units", len(xmlOut), maxPackageXML)
	case expanded > maxExpanded:
		return Package{}, fmt.Errorf("the composed package would expand to %d bytes, and a package may expand to at most %d", expanded, maxExpanded)
	}

	// The final names pass the checks a publisher's names do, Guildhall's own under the reserved root included: canonical,
	// at most maxPathDepth deep, no two one name once folded.
	final := pathSet{ours: true}
	for _, name := range names {
		if err := final.add(name, false); err != nil {
			return Package{}, fmt.Errorf("the composed package: %w", err)
		}
	}
	// Every entry is written fresh by archive/zip's writer (its own headers, UTF-8 names flagged, 1980-01-01, deflated),
	// never copied: its headers are Guildhall's own, of bytes it read and checked.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		fh := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zipTime}
		fh.SetMode(0o644)
		w, err := zw.CreateHeader(fh)
		if err != nil {
			return Package{}, err
		}
		if b, ok := zfiles[name]; ok {
			if _, err := w.Write(b); err != nil {
				return Package{}, err
			}
			s := sha256.Sum256(b)
			m.Files = append(m.Files, PackageFile{Path: name, SHA256: hex.EncodeToString(s[:]), Size: len(b)})
			continue
		}
		f, h := a.files[name], sha256.New()
		if err := readEntry(f, io.MultiWriter(w, h)); err != nil {
			return Package{}, err
		}
		if sum := hex.EncodeToString(h.Sum(nil)); sum != a.sums[name] {
			return Package{}, archiveError("%s read differently the second time", name)
		}
		m.Files = append(m.Files, PackageFile{Path: name, SHA256: a.sums[name], Size: int(f.UncompressedSize64)})
	}
	if err := zw.Close(); err != nil {
		return Package{}, err
	}
	if buf.Len() > maxPackageBytes {
		return Package{}, fmt.Errorf("the composed package would be %d bytes, and a package is at most %d (64 MiB)", buf.Len(), maxPackageBytes)
	}
	// The composed cmi5.xml passes the checks the publisher's did, its appended AUs and their entries included.
	ours := map[string]bool{}
	for _, au := range m.AUs[len(o.aus):] {
		ours[au.ID] = true
	}
	if root, err := parseCmi5(xmlOut); err != nil {
		return Package{}, fmt.Errorf("the composed package failed its own check: %w", err)
	} else if _, err := checkOutline(root, func(p string) bool { return slices.Contains(names, p) }, ours); err != nil {
		return Package{}, fmt.Errorf("the composed package failed its own check: %w", err)
	}
	zs := sha256.Sum256(buf.Bytes())
	m.InputDigest = courseDigest(course{files: in.files})
	m.ZipSHA256 = hex.EncodeToString(zs[:])
	m.Fingerprint = fingerprintOf(m.InputDigest, ImportRevision, m.ZipSHA256)
	return Package{Zip: buf.Bytes(), Manifest: m}, nil
}
