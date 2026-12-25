package catalog

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
)

// BuildRevision names the cmi5 package renderer. Raise it with any change to the bytes Build writes for the
// same input, so one input and one revision always give one ZIP.
const BuildRevision = "guildhall-cmi5/1"

// The publisher IRIs of generated packages: the Course's from its slug, an AU's from its unit key, so neither changes
// with the outline's order or Guildhall's address. .invalid never resolves (RFC 2606), so no one else can own it.
const publisherBase = "https://guildhall.invalid/cmi5/course/"

// Where a generated package keeps its parts: the first-party AU entries and their learner data under auRoot, the
// Course's own files (pages, images, media) under contentRoot, by their paths in the Course folder.
const (
	auRoot      = "guildhall/v1/au/"
	contentRoot = "content/"
	auEntry     = "index.html"
	auData      = "unit.json"
	unitFormat  = "guildhall-au/1"
	cmi5NS      = "https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd"
	// shortcut: course.yml has no language field yet, so every langstring is en-US, as Guildhall's own texts are.
	packageLang = "en-US"
)

// zipTime is every entry's timestamp, so a build depends only on the files' bytes and paths.
var zipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// entryHTML is each generated AU's launch entry. It runs no script: Guildhall's AU runtime serves the view for it. Opened
// anywhere else it says what it needs and records nothing, so an exported package grants nothing on its own.
const entryHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'">
<meta name="referrer" content="no-referrer">
<meta name="generator" content="` + BuildRevision + `">
<title>Guildhall activity</title>
</head>
<body>
<h1>This activity needs Guildhall</h1>
<p>This is a Guildhall activity. It plays only through the Guildhall server that published this Course, which shows it and records its results. Opened here, it records nothing and grants no progress or credit.</p>
</body>
</html>
`

// Package is a built cmi5 package: the ZIP its activities are played from, and the manifest that stays private beside it.
type Package struct {
	Zip      []byte
	Manifest Manifest
}

// Manifest describes a built package without being part of it: what was built from what, and the binding of each AU
// to the unit it plays, which only Guildhall holds.
type Manifest struct {
	Format        string `json:"format"`
	BuildRevision string `json:"build_revision"`
	Course        string `json:"course"`
	CourseID      string `json:"course_id"`
	Style         string `json:"style"`
	// InputDigest is the Course's Submit digest: every file it stores, with their paths.
	InputDigest string `json:"input_digest"`
	ZipSHA256   string `json:"zip_sha256"`
	// Fingerprint joins the input, the build revision and the ZIP.
	Fingerprint string        `json:"fingerprint"`
	AUs         []PackageAU   `json:"aus"`
	Files       []PackageFile `json:"files"`
	// An imported Course's: its title from cmi5.xml, the publisher's ZIP as delivered, and the sidecar's provenance.
	Title      string           `json:"title,omitempty"`
	Original   *PackageOriginal `json:"original,omitempty"`
	Provenance *Provenance      `json:"provenance,omitempty"`
	// Dropped lists the extension elements and attributes of other namespaces the effective cmi5.xml leaves out; the
	// original keeps them.
	Dropped []string `json:"dropped,omitempty"`
}

// PackageAU is one AU of a built package, in outline order, bound to its unit by key.
type PackageAU struct {
	Index int    `json:"index"`
	ID    string `json:"id"`
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	// MoveOn is the unit's rule as written; EffectiveMoveOn the one cmi5.xml carries (NotApplicable for a unit an Exam
	// or CTF does not assess).
	MoveOn          string   `json:"move_on"`
	EffectiveMoveOn string   `json:"effective_move_on"`
	MasteryScore    *float64 `json:"mastery_score,omitempty"`
	URL             string   `json:"url"`
	Data            string   `json:"data"`
	// Blocks are the ids of the blocks a publisher's AU is in, outermost first.
	Blocks []string `json:"blocks,omitempty"`
	// What a publisher's cmi5.xml says of the AU's launch: the window (AnyWindow or OwnWindow), and what the AU reads
	// from its LMS.LaunchData.
	LaunchMethod     string `json:"launch_method,omitempty"`
	LaunchParameters string `json:"launch_parameters,omitempty"`
	EntitlementKey   string `json:"entitlement_key,omitempty"`
	// External is true when URL is an address outside the package: Guildhall imports such a Course but does not play it.
	External bool `json:"external,omitempty"`
}

// PackageFile is one ZIP entry and its digest.
type PackageFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

// packageInput is what a package is built from: a Course folder read now, or a version Guildhall stored.
type packageInput struct {
	slug, title, description, style string
	objectives                      []string
	units                           []api.CourseUnit
	files                           map[string][]byte
	imp                             *imported // an imported Course's checked ZIP
	provenance                      *Provenance
}

// build builds the package of co, read from the folder slug: the publisher's ZIP composed, or course.yml generated.
func (co course) build(slug string) (Package, error) {
	in := packageInput{slug: slug, title: co.Title, description: co.Description, style: co.Style,
		objectives: co.Objectives, units: co.Units, files: co.files, imp: co.imp, provenance: co.provenance}
	if in.imp != nil {
		return buildImport(in)
	}
	return buildPackage(in)
}

// The cmi5.xml a package carries (CourseStructure.xsd).
type (
	xmlText struct {
		Lang string `xml:"lang,attr"`
		Text string `xml:",chardata"`
	}
	xmlLang struct {
		Strings []xmlText `xml:"langstring"`
	}
	xmlObjective struct {
		ID          string  `xml:"id,attr"`
		Title       xmlLang `xml:"title"`
		Description xmlLang `xml:"description"`
	}
	xmlAU struct {
		ID           string  `xml:"id,attr"`
		MoveOn       string  `xml:"moveOn,attr"`
		MasteryScore string  `xml:"masteryScore,attr,omitempty"`
		LaunchMethod string  `xml:"launchMethod,attr"`
		Title        xmlLang `xml:"title"`
		Description  xmlLang `xml:"description"`
		URL          string  `xml:"url"`
	}
	xmlCourseStructure struct {
		XMLName xml.Name `xml:"https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd courseStructure"`
		Course  struct {
			ID          string  `xml:"id,attr"`
			Title       xmlLang `xml:"title"`
			Description xmlLang `xml:"description"`
		} `xml:"course"`
		Objectives *struct {
			Objective []xmlObjective `xml:"objective"`
		} `xml:"objectives,omitempty"`
		AUs []xmlAU `xml:"au"`
	}
)

func lang(s string) xmlLang { return xmlLang{[]xmlText{{Lang: packageLang, Text: s}}} }

// learnerUnit is the typed learner data beside each AU entry: what a Trainee may see of the unit, never its answers,
// feedback, Checks, or Blueprint.
type learnerUnit struct {
	Format       string            `json:"format"`
	Kind         string            `json:"kind"`
	Key          string            `json:"key"`
	Title        string            `json:"title"`
	MoveOn       string            `json:"move_on"`
	Page         string            `json:"page,omitempty"`
	Media        []learnerMedia    `json:"media,omitempty"`
	Sheet        bool              `json:"sheet,omitempty"`
	Questions    []learnerQuestion `json:"questions,omitempty"`
	Cards        []api.Card        `json:"cards,omitempty"`
	PassMark     float64           `json:"pass_mark,omitempty"`
	Summary      string            `json:"summary,omitempty"`
	Minutes      int               `json:"minutes,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
}

type learnerMedia struct {
	File       string `json:"file"`
	Alt        string `json:"alt"`
	Captions   string `json:"captions,omitempty"`
	Transcript string `json:"transcript,omitempty"`
}

type learnerQuestion struct {
	Key     string          `json:"key"`
	Kind    string          `json:"kind,omitempty"`
	Prompt  string          `json:"prompt"`
	Weight  int             `json:"weight,omitempty"`
	Choices []learnerChoice `json:"choices,omitempty"`
}

type learnerChoice struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// The package limits, applied to the generated package as built.
const (
	maxPackageEntries = 10000
	maxPackageXML     = 4 << 20
	maxPackageBytes   = 64 << 20
)

// What a Course file is in a package, by how the units name it: a page's, instructions' or transcript's Markdown, a
// video's captions, a page's audio or video, or else an image a page shows (or the Course's banner).
const (
	roleText     = "Markdown text"
	roleCaptions = "WebVTT captions"
	roleMedia    = "audio or video"
	roleImage    = "image"
)

// mediaMagic tells audio and video by the bytes each format starts with, by extension: an MP4 or M4A file's ftyp box,
// WebM's EBML header, an MP3's ID3 tag or frame sync, Ogg's page header.
var mediaMagic = map[string]func([]byte) bool{
	".mp4":  func(b []byte) bool { return len(b) >= 12 && string(b[4:8]) == "ftyp" },
	".m4a":  func(b []byte) bool { return len(b) >= 12 && string(b[4:8]) == "ftyp" },
	".webm": func(b []byte) bool { return bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}) },
	".mp3": func(b []byte) bool {
		return bytes.HasPrefix(b, []byte("ID3")) || len(b) >= 2 && b[0] == 0xff && b[1]&0xe0 == 0xe0
	},
	".ogg": func(b []byte) bool { return bytes.HasPrefix(b, []byte("OggS")) },
}

// The images a page may show, by the type their bytes sniff as.
var ImageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// fileRoles is every role each file of a package has, by its path in the archive: what the units name it, and an
// image wherever a Markdown file shows it, whatever else names it. A file has the checks of all its roles; one with
// none (the banner) is an image. read returns an archive file's bytes.
func fileRoles(units []learnerUnit, read func(string) []byte) map[string][]string {
	out := map[string][]string{}
	add := func(p, role string) {
		if p != "" && !slices.Contains(out[p], role) {
			out[p] = append(out[p], role)
		}
	}
	for _, u := range units {
		add(u.Page, roleText)
		add(u.Instructions, roleText)
		for _, m := range u.Media {
			add(m.File, roleMedia)
			add(m.Captions, roleCaptions)
			add(m.Transcript, roleText)
		}
	}
	for p, roles := range maps.Clone(out) {
		if !slices.Contains(roles, roleText) {
			continue
		}
		// The images the Course reader stored with this page: ![alt](path), relative to it, outside code.
		for _, m := range mdImage.FindAllSubmatch(mdCode.ReplaceAll(read(p), nil), -1) {
			add(path.Join(path.Dir(p), string(m[1])), roleImage)
		}
	}
	return out
}

// safeFile refuses a Course file a package must not carry as role: text that is not UTF-8, audio or video whose bytes
// are not that format, or an image that is not a PNG, JPEG, GIF, or WebP (so no HTML, SVG, or script).
func safeFile(p, role string, b []byte) error {
	switch role {
	case roleText, roleCaptions:
		if !utf8.Valid(b) {
			return fmt.Errorf("%s is %s, so it must be UTF-8 text; save it as UTF-8", p, role)
		}
	case roleMedia:
		if magic := mediaMagic[strings.ToLower(path.Ext(p))]; magic == nil || !magic(b) {
			return fmt.Errorf("%s is not the audio or video its name says: its bytes do not start as a %s file does; use a real media file", p, strings.TrimPrefix(strings.ToLower(path.Ext(p)), "."))
		}
	default:
		if sniffed, _, _ := strings.Cut(http.DetectContentType(b), ";"); !slices.Contains(ImageTypes, sniffed) {
			return fmt.Errorf("%s: a page may show only PNG, JPEG, GIF, or WebP images, and its bytes read as %s; nothing that runs in a browser, such as HTML or SVG, goes in a Course package", p, sniffed)
		}
	}
	return nil
}

// auDir is where a unit's entry and learner data sit: named by a digest of its key, so any key gives a short, plain
// path that no file system folds into another's.
func auDir(key string) string {
	s := sha256.Sum256([]byte(key))
	return auRoot + hex.EncodeToString(s[:8]) + "/"
}

var kindNames = map[string]string{KindPage: "Page", KindKnowledgeCheck: "Knowledge check", KindQuiz: "Quiz", KindFlashcards: "Flashcards", KindRange: "Range Unit"}

// buildPackage renders in as a cmi5 package and checks the result with VerifyPackage.
func buildPackage(in packageInput) (Package, error) {
	style := cmpOr(in.style, "course")
	courseID := publisherBase + url.PathEscape(in.slug)
	zfiles := map[string][]byte{}
	var learners []learnerUnit
	for _, u := range in.units {
		learners = append(learners, learnerOf(u, ""))
	}
	roles := fileRoles(learners, func(ap string) []byte { return in.files[strings.TrimPrefix(ap, contentRoot)] })
	for ap := range roles {
		switch p := strings.TrimPrefix(ap, contentRoot); {
		case p == "course.yml":
			return Package{}, errors.New("a unit names course.yml, which holds the Course's answers and commands, as its page, instructions, or media; name another file")
		case in.files[p] == nil:
			return Package{}, fmt.Errorf("a unit names %s, which is not among the Course's files", p)
		}
	}
	for p, b := range in.files {
		if p == "course.yml" {
			continue // the answers, Checks and commands: never in a package
		}
		for _, role := range cmpOrSlice(roles[contentRoot+p], []string{roleImage}) {
			if err := safeFile(p, role, b); err != nil {
				return Package{}, err
			}
		}
		zfiles[contentRoot+p] = b
	}
	var cs xmlCourseStructure
	cs.Course.ID = courseID
	cs.Course.Title, cs.Course.Description = lang(in.title), lang(cmpOr(in.description, in.title))
	if len(in.objectives) > 0 {
		cs.Objectives = &struct {
			Objective []xmlObjective `xml:"objective"`
		}{}
		for _, o := range in.objectives {
			s := sha256.Sum256([]byte(o))
			cs.Objectives.Objective = append(cs.Objectives.Objective, xmlObjective{ID: courseID + "/objective/" + hex.EncodeToString(s[:6]), Title: lang(o), Description: lang(o)})
		}
	}
	m := Manifest{Format: "guildhall-cmi5-manifest/1", BuildRevision: BuildRevision, Course: in.slug, CourseID: courseID, Style: style}
	for i, u := range in.units {
		dir := auDir(u.Key)
		effective := u.MoveOn
		if style != "course" && u.Kind != KindRange {
			effective = MoveOnNotApplicable // an Exam or a CTF assesses only its Range Units
		}
		au := PackageAU{Index: i, ID: courseID + "/au/" + url.PathEscape(u.Key), Key: u.Key, Kind: u.Kind, MoveOn: u.MoveOn,
			EffectiveMoveOn: effective, URL: dir + auEntry, Data: dir + auData}
		x := xmlAU{ID: au.ID, MoveOn: effective, LaunchMethod: "OwnWindow", Title: lang(cmpOr(u.Title, u.Key)), URL: au.URL,
			Description: lang(cmpOr(u.Summary, kindNames[u.Kind]+": "+cmpOr(u.Title, u.Key)))}
		if u.Kind == KindQuiz {
			score := u.PassMark
			au.MasteryScore, x.MasteryScore = &score, strconv.FormatFloat(score, 'f', -1, 64)
		}
		data, err := json.MarshalIndent(learnerOf(u, effective), "", "  ")
		if err != nil {
			return Package{}, err
		}
		if _, dup := zfiles[au.URL]; dup {
			return Package{}, fmt.Errorf("unit %q: its package path %s is taken", u.Key, dir)
		}
		zfiles[au.URL], zfiles[au.Data] = []byte(entryHTML), append(data, '\n')
		m.AUs, cs.AUs = append(m.AUs, au), append(cs.AUs, x)
	}
	if len(zfiles)+1 > maxPackageEntries {
		return Package{}, fmt.Errorf("the package would hold %d files, and a package holds at most %d: use fewer units or files", len(zfiles)+1, maxPackageEntries)
	}
	// Compact: whitespace between elements reads as text, such as empty langstrings, to some importers.
	xb, err := xml.Marshal(cs)
	if err != nil {
		return Package{}, err
	}
	zfiles["cmi5.xml"] = append([]byte(xml.Header), append(xb, '\n')...)
	if n := len(zfiles["cmi5.xml"]); n > maxPackageXML {
		return Package{}, fmt.Errorf("the package's cmi5.xml would be %d bytes, and it may be at most %d: shorten the titles, descriptions, and objectives, or use fewer units", n, maxPackageXML)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(zfiles)) {
		fh := &zip.FileHeader{Name: name, Method: zip.Store, Modified: zipTime}
		fh.SetMode(0o644)
		w, err := zw.CreateHeader(fh)
		if err != nil {
			return Package{}, err
		}
		if _, err := w.Write(zfiles[name]); err != nil {
			return Package{}, err
		}
		s := sha256.Sum256(zfiles[name])
		m.Files = append(m.Files, PackageFile{Path: name, SHA256: hex.EncodeToString(s[:]), Size: len(zfiles[name])})
	}
	if err := zw.Close(); err != nil {
		return Package{}, err
	}
	if buf.Len() > maxPackageBytes {
		return Package{}, fmt.Errorf("the package would be %d bytes, and a package is at most %d", buf.Len(), maxPackageBytes)
	}
	if err := VerifyPackage(buf.Bytes()); err != nil {
		return Package{}, fmt.Errorf("the built package failed its own structural check: %w", err)
	}
	zs := sha256.Sum256(buf.Bytes())
	m.InputDigest = courseDigest(course{files: in.files})
	m.ZipSHA256 = hex.EncodeToString(zs[:])
	m.Fingerprint = fingerprintOf(m.InputDigest, BuildRevision, m.ZipSHA256)
	return Package{Zip: buf.Bytes(), Manifest: m}, nil
}

// learnerOf is unit u as its learner data: paths into the package, questions without answers or feedback.
func learnerOf(u api.CourseUnit, moveOn string) learnerUnit { return learnerIn(u, moveOn, contentRoot) }

// learnerIn is learnerOf with the Course's files under root in the package.
func learnerIn(u api.CourseUnit, moveOn, root string) learnerUnit {
	in := func(p string) string {
		if p == "" {
			return ""
		}
		return root + p
	}
	l := learnerUnit{Format: unitFormat, Kind: u.Kind, Key: u.Key, Title: u.Title, MoveOn: moveOn, Sheet: u.Sheet, Cards: u.Cards}
	if u.Kind == KindPage {
		l.Page = in(textFile(u))
	}
	for _, md := range u.Media {
		l.Media = append(l.Media, learnerMedia{File: in(md.File), Alt: md.Alt, Captions: in(md.Captions), Transcript: in(md.Transcript)})
	}
	for _, q := range u.Questions {
		lq := learnerQuestion{Key: q.Key, Kind: q.Kind, Prompt: q.Prompt}
		if u.Kind == KindQuiz && q.Weight != nil {
			lq.Weight = *q.Weight
		}
		for _, c := range offered(q) {
			lq.Choices = append(lq.Choices, learnerChoice{Key: c.Key, Text: c.Text})
		}
		l.Questions = append(l.Questions, lq)
	}
	switch u.Kind {
	case KindQuiz:
		l.PassMark = u.PassMark
	case KindRange:
		l.Summary, l.Minutes, l.Instructions = u.Summary, u.Minutes, in(textFile(u))
	}
	return l
}

func cmpOrSlice(a, b []string) []string {
	if len(a) > 0 {
		return a
	}
	return b
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// auFile is an AU entry or its learner data, the only files under auRoot.
var auFile = regexp.MustCompile("^" + regexp.QuoteMeta(auRoot) + "[0-9a-f]{16}/(?:" + regexp.QuoteMeta(auEntry) + "|" + regexp.QuoteMeta(auData) + ")$")

// The moveOn rules cmi5 defines.
var cmi5MoveOns = []string{MoveOnNotApplicable, MoveOnPassed, MoveOnCompleted, MoveOnCompletedAndPassed, MoveOnCompletedOrPassed}

// VerifyPackage checks the structure of a package Guildhall generated: canonical, sorted, unique stored entries; cmi5.xml
// at the root naming at least one AU; unique AU IRIs under the Course's; a known moveOn and a mastery score from 0 to 1;
// each AU's URL a relative path to its entry in the archive with its learner data beside it, naming only files the
// archive holds; and no course.yml or any file a package must not carry. It runs nothing: whether the entries play is
// a runtime check.
func VerifyPackage(z []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return fmt.Errorf("not a ZIP: %w", err)
	}
	files := map[string][]byte{}
	prev := ""
	for _, f := range zr.File {
		switch {
		case !fs.ValidPath(f.Name) || strings.Contains(f.Name, "\\") || f.Mode().IsDir() || !f.Mode().IsRegular():
			return fmt.Errorf("entry %q is not a plain file at a canonical path", f.Name)
		case files[f.Name] != nil:
			return fmt.Errorf("entry %q is in the archive twice", f.Name)
		case f.Name <= prev:
			return fmt.Errorf("entry %q is out of order", f.Name)
		case f.Method != zip.Store:
			return fmt.Errorf("entry %q is compressed; a generated package stores its entries", f.Name)
		case path.Base(f.Name) == "course.yml":
			return fmt.Errorf("entry %q: course.yml holds answers and commands and is never packaged", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("entry %q: %w", f.Name, err)
		}
		files[f.Name], prev = b, f.Name
		switch {
		case f.Name == "cmi5.xml":
		case strings.HasPrefix(f.Name, auRoot):
			if !auFile.MatchString(f.Name) {
				return fmt.Errorf("entry %q is not an AU entry or its learner data", f.Name)
			}
		case strings.HasPrefix(f.Name, contentRoot): // checked by role once the learner data is read
		default:
			return fmt.Errorf("entry %q is neither cmi5.xml, an AU entry, nor a Course file", f.Name)
		}
	}
	raw, ok := files["cmi5.xml"]
	switch {
	case !ok:
		return errors.New("no cmi5.xml at the root")
	case len(zr.File) > maxPackageEntries:
		return fmt.Errorf("the package holds %d entries; a package holds at most %d", len(zr.File), maxPackageEntries)
	case len(raw) > maxPackageXML:
		return fmt.Errorf("cmi5.xml is %d bytes; it may be at most %d", len(raw), maxPackageXML)
	case len(z) > maxPackageBytes:
		return fmt.Errorf("the package is %d bytes; a package is at most %d", len(z), maxPackageBytes)
	}
	var cs xmlCourseStructure
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = true
	if err := dec.Decode(&cs); err != nil {
		return fmt.Errorf("cmi5.xml: %w", err)
	}
	if cs.Course.ID == "" || len(cs.Course.Title.Strings) == 0 || len(cs.AUs) == 0 {
		return errors.New("cmi5.xml needs a course with an id and a title, and at least one au")
	}
	ids := map[string]bool{}
	var learners []learnerUnit
	for i, au := range cs.AUs {
		where := fmt.Sprintf("cmi5.xml au %d (%s)", i+1, au.ID)
		u, err := url.Parse(au.URL)
		switch {
		case !strings.HasPrefix(au.ID, cs.Course.ID+"/au/"):
			return fmt.Errorf("%s: the id is not under the course's %s", where, cs.Course.ID)
		case ids[au.ID]:
			return fmt.Errorf("%s: the id is used twice", where)
		case !slices.Contains(cmi5MoveOns, au.MoveOn):
			return fmt.Errorf("%s: moveOn %q is not a cmi5 rule", where, au.MoveOn)
		case err != nil || u.Scheme != "" || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || !fs.ValidPath(au.URL) || path.Base(au.URL) != auEntry || !strings.HasPrefix(au.URL, auRoot):
			return fmt.Errorf("%s: url %q is not a local AU entry in the archive", where, au.URL)
		case files[au.URL] == nil:
			return fmt.Errorf("%s: its entry %s is not in the archive", where, au.URL)
		}
		if au.MasteryScore != "" {
			if f, err := strconv.ParseFloat(au.MasteryScore, 64); err != nil || f < 0 || f > 1 {
				return fmt.Errorf("%s: masteryScore %q is not from 0 to 1", where, au.MasteryScore)
			}
		}
		ids[au.ID] = true
		dataPath := path.Dir(au.URL) + "/" + auData
		data, ok := files[dataPath]
		if !ok {
			return fmt.Errorf("%s: its learner data %s is not in the archive", where, dataPath)
		}
		var l learnerUnit
		dj := json.NewDecoder(bytes.NewReader(data))
		dj.DisallowUnknownFields() // nothing but learner data: no answers, feedback, or Checks
		if err := dj.Decode(&l); err != nil {
			return fmt.Errorf("%s: learner data %s: %w", where, dataPath, err)
		}
		if l.Format != unitFormat || kindNames[l.Kind] == "" || cs.Course.ID+"/au/"+url.PathEscape(l.Key) != au.ID {
			return fmt.Errorf("%s: learner data %s does not describe this AU", where, dataPath)
		}
		refs := []string{l.Page, l.Instructions}
		for _, md := range l.Media {
			refs = append(refs, md.File, md.Captions, md.Transcript)
		}
		for _, r := range refs {
			if r != "" && (!strings.HasPrefix(r, contentRoot) || files[r] == nil) {
				return fmt.Errorf("%s: learner data names %s, which the archive does not hold", where, r)
			}
		}
		learners = append(learners, l)
	}
	roles := fileRoles(learners, func(name string) []byte { return files[name] })
	for name, b := range files {
		if strings.HasPrefix(name, contentRoot) {
			for _, role := range cmpOrSlice(roles[name], []string{roleImage}) {
				if err := safeFile(strings.TrimPrefix(name, contentRoot), role, b); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
