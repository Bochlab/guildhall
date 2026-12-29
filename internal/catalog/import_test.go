package catalog_test

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/source"
)

const cmi5NS = "https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd"

// entry is one file of a publisher's ZIP, in the order the archive holds it.
type entry struct{ name, body string }

// pubZip writes a publisher's ZIP holding entries, each deflated, in the order given.
func pubZip(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// importFolder writes courses/<slug>/cmi5.zip and the sidecar files beside it, and returns the Course folder.
func importFolder(t *testing.T, z []byte, sidecar map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "courses", "imported")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmi5.zip"), z, 0o644); err != nil {
		t.Fatal(err)
	}
	for p, s := range sidecar {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// unzipped returns a ZIP's files by name.
func unzipped(t *testing.T, z []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(b)
	}
	return out
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// geologyXML is a publisher's cmi5.xml in the shape of a real multi-AU Course: a nested block with its own objectives,
// two languages, launch parameters, an entitlement key, an extension element and attribute, and AU URLs with a space
// and a query.
const geologyXML = `<?xml version="1.0" encoding="utf-8"?>
<!-- exported by an authoring tool -->
<courseStructure xmlns="` + cmi5NS + `" xmlns:ext="https://publisher.example/ext">
  <course id="https://publisher.example/geology">
    <title><langstring lang="en-US">Introduction to Geology</langstring><langstring lang="fr">Introduction à la géologie</langstring></title>
    <description><langstring lang="en-US">Rocks &amp; minerals</langstring></description>
  </course>
  <objectives>
    <objective id="https://publisher.example/geology/objective/rocks"><title><langstring lang="en-US">Rocks</langstring></title><description><langstring lang="en-US">Know rocks</langstring></description></objective>
  </objectives>
  <block id="https://publisher.example/geology/block/intro">
    <title><langstring lang="en-US">Intro</langstring></title>
    <description><langstring lang="en-US">The start</langstring></description>
    <objectives><objective idref="https://publisher.example/geology/objective/rocks"/></objectives>
    <au id="https://publisher.example/geology/au/how" moveOn="Completed" launchMethod="OwnWindow" ext:tracking="on">
      <title><langstring lang="en-US">How rocks form</langstring></title>
      <description><langstring lang="en-US">Watch</langstring></description>
      <url>lesson one/index.html?section=1&amp;mode=framed</url>
      <launchParameters>{"slides": 7}</launchParameters>
      <entitlementKey>geo-101</entitlementKey>
    </au>
    <block id="https://publisher.example/geology/block/deeper">
      <title><langstring lang="en-US">Deeper</langstring></title>
      <description><langstring lang="en-US">More</langstring></description>
      <au id="https://publisher.example/geology/au/quiz" moveOn="Passed" masteryScore="0.8">
        <title><langstring lang="en-US">Quiz</langstring></title>
        <description><langstring lang="en-US">Test</langstring></description>
        <url>quiz two/index.html</url>
      </au>
    </block>
  </block>
  <au id="https://publisher.example/geology/au/wrap">
    <title><langstring lang="en-US">Wrap up</langstring></title>
    <description><langstring lang="en-US">Done</langstring></description>
    <url>wrap.html</url>
  </au>
  <ext:notes>kept as written</ext:notes>
</courseStructure>
`

// geology is the publisher's ZIP of geologyXML with its launch files, a directory entry and a shared script.
func geology(t *testing.T) []byte {
	return pubZip(t,
		entry{"cmi5.xml", geologyXML},
		entry{"lesson one/", ""},
		entry{"lesson one/index.html", "<script src=../shared/player.js></script>"},
		entry{"quiz two/index.html", "<p>quiz</p>"},
		entry{"wrap.html", "<p>bye</p>"},
		entry{"shared/player.js", "console.log(1)"},
	)
}

// A publisher's ZIP alone is one Course: its outline, identifiers and files as delivered, in a canonical archive.
func TestAZipAloneIsOneCourseWithItsTreeAndIdentifiersKept(t *testing.T) {
	t.Parallel()
	z := geology(t)
	dir := importFolder(t, z, nil)
	p, err := catalog.FolderPackage(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := unzipped(t, p.Zip)
	if canonical(t, files["cmi5.xml"]) != canonical(t, geologyXML) {
		t.Fatalf("cmi5.xml changed:\n%s", files["cmi5.xml"])
	}
	schemaValid(t, files["cmi5.xml"])
	// Only cmi5 elements and attributes: the publisher's extensions are left out, and listed.
	if strings.Contains(files["cmi5.xml"], "xmlns:") || strings.Contains(files["cmi5.xml"], "ext") || strings.Contains(files["cmi5.xml"], "<!--") {
		t.Errorf("the effective cmi5.xml holds a prefix, an extension or a comment:\n%s", files["cmi5.xml"])
	}
	if want := []string{
		`the attribute {https://publisher.example/ext}tracking on <au id="https://publisher.example/geology/au/how">`,
		`the element {https://publisher.example/ext}notes in <courseStructure>`,
	}; !slices.Equal(p.Manifest.Dropped, want) {
		t.Errorf("dropped: %q", p.Manifest.Dropped)
	}
	for name, want := range map[string]string{"lesson one/index.html": "<script src=../shared/player.js></script>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(1)"} {
		if files[name] != want {
			t.Errorf("%s: %q", name, files[name])
		}
	}
	if len(files) != 5 {
		t.Errorf("the effective package holds %d files, want the 5 the publisher's holds: %v", len(files), files)
	}
	m := p.Manifest
	if m.Original == nil || m.Original.SHA256 != sha(z) || m.Original.Size != len(z) || m.ZipSHA256 != sha(p.Zip) {
		t.Fatalf("original and effective digests: %+v, effective %s", m.Original, m.ZipSHA256)
	}
	if m.CourseID != "https://publisher.example/geology" || m.Course != "imported" || m.Style != "course" || m.Title != "Introduction to Geology" {
		t.Fatalf("course: %+v", m)
	}
	type au struct {
		index                                    int
		id, kind, moveOn, effective, url, blocks string
	}
	var got []au
	for _, a := range m.AUs {
		got = append(got, au{a.Index, a.ID, a.Kind, a.MoveOn, a.EffectiveMoveOn, a.URL, strings.Join(a.Blocks, " > ")})
	}
	want := []au{
		{0, "https://publisher.example/geology/au/how", "publisher", "Completed", "Completed", "lesson one/index.html?section=1&mode=framed", "https://publisher.example/geology/block/intro"},
		{1, "https://publisher.example/geology/au/quiz", "publisher", "Passed", "Passed", "quiz two/index.html", "https://publisher.example/geology/block/intro > https://publisher.example/geology/block/deeper"},
		{2, "https://publisher.example/geology/au/wrap", "publisher", "NotApplicable", "NotApplicable", "wrap.html", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("AUs: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("AU %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if s := m.AUs[1].MasteryScore; s == nil || *s != 0.8 {
		t.Errorf("mastery score: %v", s)
	}
	again, err := catalog.FolderPackage(dir, nil)
	if err != nil || !bytes.Equal(again.Zip, p.Zip) {
		t.Fatalf("a second build differs: %v", err)
	}
}

// findXMLLint is the path of xmllint, or "" on a machine without it. CI must have it.
func findXMLLint(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("xmllint")
	if err != nil && os.Getenv("CI") != "" {
		t.Fatal("xmllint is not installed, and CI must check against the schema")
	}
	return path
}

// schemaValid checks a cmi5.xml against the pinned CourseStructure.xsd with xmllint, in a subtest of its own, so a
// developer's machine without xmllint skips only that check.
func schemaValid(t *testing.T, x string) {
	t.Helper()
	t.Run("schema", func(t *testing.T) {
		xmllint := findXMLLint(t)
		if xmllint == "" {
			t.Skip("xmllint is not installed")
		}
		f := filepath.Join(t.TempDir(), "cmi5.xml")
		if err := os.WriteFile(f, []byte(x), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", "testdata/CourseStructure.xsd", f).CombinedOutput(); err != nil {
			t.Fatalf("cmi5.xml does not validate: %v\n%s\n%s", err, out, x)
		}
	})
}

// kaliConfig is the starter Range design's range config, the one a Range Unit appended to an import launches in the tests.
func kaliConfig(t *testing.T) map[string][]byte {
	t.Helper()
	cfg, err := os.ReadFile("../../starter/blueprints/kali-desktop/range-config.yml")
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"kali-desktop": cfg}
}

// appendix is a sidecar appending one Range Unit, whose private fields hold the canary.
func appendix(style string) map[string]string {
	return map[string]string{
		"course.yml": `style: ` + style + `
provenance:
  source: https://publisher.example/geology.zip
  publisher: Publisher Example
  retrieved: 2026-12-17
  note: As delivered.
units:
  - kind: range
    key: find-flag
    title: Find the flag
    blueprint: kali-desktop
    instructions: flag.md
    summary: Find a file on the Kali VM.
    checks:
      - {key: fixed, kind: flag, description: The flag, points: 5, answer: CANARY7f3a-flag, hints: [CANARY7f3a-hint]}
      - {key: file, kind: state, description: A file, points: 5, vm: "{{ range_id }}-desktop", command: cat /tmp/CANARY7f3a, output: CANARY7f3a-out}
`,
		"flag.md":     "# Find it\n\n![map](img/map.png)\n",
		"img/map.png": "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
	}
}

// A publisher's ZIP with a Range appendix is one Course: the publisher's outline as written with the Range Unit
// appended under Guildhall's reserved namespace, the original's digest, and, in a CTF, the publisher's AUs informational.
func TestAZipWithARangeAppendixIsOneComposedCourse(t *testing.T) {
	t.Parallel()
	z := geology(t)
	dir := importFolder(t, z, appendix("ctf"))
	p, err := catalog.FolderPackage(dir, kaliConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	files := unzipped(t, p.Zip)
	x := files["cmi5.xml"]
	schemaValid(t, x)
	if strings.Count(x, "<courseStructure") != 1 {
		t.Fatalf("not one course structure:\n%s", x)
	}
	// The publisher's outline, written afresh, but for its AUs' rules and the appended AU, after the root's last AU and
	// before the extension element.
	start := strings.Index(x, `<au id="https://guildhall.invalid/`)
	if start < 0 {
		t.Fatalf("no appended AU written as Guildhall writes it:\n%s", x)
	}
	end := start + strings.Index(x[start:], "</au>") + len("</au>")
	if strings.Index(x, "<url>wrap.html</url>") > start || strings.TrimSpace(x[end:]) != "</courseStructure>" {
		t.Fatalf("the appended AU is not after the last AU:\n%s", x)
	}
	publisher := strings.NewReplacer(`moveOn="Completed"`, `moveOn="NotApplicable"`, `moveOn="Passed"`, `moveOn="NotApplicable"`).Replace(geologyXML)
	if canonical(t, x[:start]+x[end:]) != canonical(t, publisher) {
		t.Fatalf("the publisher's outline is not kept:\n%s", x)
	}
	added := strings.Replace(x[start:end], "<au ", `<au xmlns="`+cmi5NS+`" `, 1)
	var au struct {
		XMLName      xml.Name
		ID           string `xml:"id,attr"`
		MoveOn       string `xml:"moveOn,attr"`
		MasteryScore string `xml:"masteryScore,attr"`
		Title        string `xml:"title>langstring"`
		URL          string `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(added), &au); err != nil || au.XMLName != (xml.Name{Space: cmi5NS, Local: "au"}) {
		t.Fatalf("the appended part is not one cmi5 au: %v\n%s", err, added)
	}
	if au.ID != "https://guildhall.invalid/cmi5/course/imported/au/find-flag" || au.MoveOn != "Passed" || au.MasteryScore != "" || au.Title != "Find the flag" || !strings.HasPrefix(au.URL, "guildhall/v1/au/") {
		t.Fatalf("appended AU: %+v", au)
	}
	if files[au.URL] == "" || !strings.Contains(files[au.URL], "needs Guildhall") {
		t.Fatalf("no entry at %s", au.URL)
	}
	data := files[strings.TrimSuffix(au.URL, "index.html")+"unit.json"]
	if !strings.Contains(data, `"instructions": "guildhall/v1/content/flag.md"`) || files["guildhall/v1/content/flag.md"] == "" || files["guildhall/v1/content/img/map.png"] == "" {
		t.Fatalf("the Range Unit's learner data and files: %s", data)
	}
	for name, b := range files {
		if strings.Contains(b, "CANARY7f3a") || strings.Contains(b, "range_id") || name == "course.yml" || strings.HasSuffix(name, "/course.yml") {
			t.Errorf("%s carries what a package must not", name)
		}
	}
	m := p.Manifest
	if m.Original == nil || m.Original.SHA256 != sha(z) || m.Style != "ctf" || m.Provenance == nil || m.Provenance.Source != "https://publisher.example/geology.zip" || m.Provenance.Retrieved != "2026-12-17" {
		t.Fatalf("manifest: %+v %+v", m.Original, m.Provenance)
	}
	if len(m.AUs) != 4 {
		t.Fatalf("AUs: %+v", m.AUs)
	}
	for i, want := range []struct{ kind, key, moveOn, effective string }{
		{"publisher", "", "Completed", "NotApplicable"}, {"publisher", "", "Passed", "NotApplicable"}, {"publisher", "", "NotApplicable", "NotApplicable"}, {"range", "find-flag", "Passed", "Passed"},
	} {
		a := m.AUs[i]
		if a.Index != i || a.Kind != want.kind || a.Key != want.key || a.MoveOn != want.moveOn || a.EffectiveMoveOn != want.effective {
			t.Errorf("AU %d: %+v, want %+v", i, a, want)
		}
	}
	if m.AUs[3].URL != au.URL || m.AUs[3].ID != au.ID {
		t.Errorf("the manifest binds %s at %s, cmi5.xml %s at %s", m.AUs[3].ID, m.AUs[3].URL, au.ID, au.URL)
	}
	again, err := catalog.FolderPackage(dir, kaliConfig(t))
	if err != nil || !bytes.Equal(again.Zip, p.Zip) || again.Manifest.Fingerprint != m.Fingerprint {
		t.Fatalf("a second build differs: %v", err)
	}
}

// geologyWith is the geology ZIP with one change to its cmi5.xml.
func geologyWith(t *testing.T, old, new string) []byte {
	t.Helper()
	if !strings.Contains(geologyXML, old) {
		t.Fatalf("geologyXML has no %q", old)
	}
	return geologyFiles(t, strings.Replace(geologyXML, old, new, 1))
}

// geologyFiles is the geology ZIP with x as its cmi5.xml, and more entries after its own.
func geologyFiles(t *testing.T, x string, more ...entry) []byte {
	t.Helper()
	return pubZip(t, append([]entry{
		{"cmi5.xml", x},
		{"lesson one/", ""},
		{"lesson one/index.html", "<p>one</p>"},
		{"quiz two/index.html", "<p>quiz</p>"},
		{"wrap.html", "<p>bye</p>"},
	}, more...)...)
}

// rawZip writes a ZIP whose single entry's header says what h says, whatever data holds.
func rawZip(t testing.TB, entries ...func(*zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		e(zw)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// raw adds an entry with the header h and the bytes data as they are stored.
func raw(h zip.FileHeader, data []byte) func(*zip.Writer) {
	return func(zw *zip.Writer) {
		w, err := zw.CreateRaw(&h)
		if err != nil {
			panic(err)
		}
		if _, err := w.Write(data); err != nil {
			panic(err)
		}
	}
}

// file adds a deflated entry, with its mode.
func file(name, body string, mode os.FileMode) func(*zip.Writer) {
	return func(zw *zip.Writer) {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if mode != 0 {
			h.SetMode(mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			panic(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			panic(err)
		}
	}
}

func deflated(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// minimal is a cmi5.xml with one AU launching index.html.
const minimal = `<courseStructure xmlns="` + cmi5NS + `"><course id="https://publisher.example/c"><title><langstring>C</langstring></title><description><langstring>D</langstring></description></course><au id="https://publisher.example/c/au"><title><langstring>A</langstring></title><description><langstring>B</langstring></description><url>index.html</url></au></courseStructure>`

// patch replaces the first old in z, keeping its length, as a hand-edited archive would.
func patch(t *testing.T, z []byte, old, new string) []byte {
	t.Helper()
	if len(old) != len(new) || !bytes.Contains(z, []byte(old)) {
		t.Fatalf("cannot patch %q", old)
	}
	return bytes.Replace(z, []byte(old), []byte(new), 1)
}

// Every way a publisher's ZIP can be unsafe, ambiguous or unsupported is refused with the path and the reason.
func TestAnImportedZipIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	geo := func(more ...entry) []byte { return geologyFiles(t, geologyXML, more...) }
	minimalWith := func(es ...func(*zip.Writer)) []byte {
		return rawZip(t, append([]func(*zip.Writer){file("cmi5.xml", minimal, 0), file("index.html", "x", 0)}, es...)...)
	}
	zeros := make([]byte, 1<<20)
	big := deflated(t, zeros)
	crc := func(b []byte) uint32 { return crc32.ChecksumIEEE(b) }
	deep := strings.Repeat("d/", 64) + "x.html"
	nest := strings.Repeat("<ext:x>", 64) + strings.Repeat("</ext:x>", 64)
	cases := []struct {
		name string
		zip  []byte
		want string
	}{
		// ZIP headers and limits
		{"not a ZIP", []byte("PK not really"), "is not a ZIP archive"},
		{"no cmi5.xml", rawZip(t, file("index.html", "x", 0)), "has no cmi5.xml at its root"},
		{"cmi5.xml in a folder", rawZip(t, file("course/cmi5.xml", minimal, 0), file("index.html", "x", 0)), "has no cmi5.xml at its root"},
		{"declared expansion over 256 MiB", minimalWith(raw(zip.FileHeader{Name: "huge.bin", Method: zip.Deflate, CRC32: 1, CompressedSize64: uint64(len(big)), UncompressedSize64: 257 << 20}, big)), "expands to"},
		{"more bytes than declared", minimalWith(raw(zip.FileHeader{Name: "bomb.bin", Method: zip.Deflate, CRC32: crc(zeros), CompressedSize64: uint64(len(big)), UncompressedSize64: 10}, big)), "bomb.bin does not hold the bytes its header declares"},
		{"fewer bytes than declared", minimalWith(raw(zip.FileHeader{Name: "short.bin", Method: zip.Store, CRC32: crc([]byte("abc")), CompressedSize64: 3, UncompressedSize64: 4}, []byte("abc"))), "short.bin does not hold the bytes"},
		{"CRC mismatch", minimalWith(raw(zip.FileHeader{Name: "bad.bin", Method: zip.Store, CRC32: 12345, CompressedSize64: 3, UncompressedSize64: 3}, []byte("abc"))), "bad.bin does not hold the bytes"},
		{"encrypted", minimalWith(raw(zip.FileHeader{Name: "secret.bin", Method: zip.Store, Flags: 0x1, CRC32: crc([]byte("abc")), CompressedSize64: 3, UncompressedSize64: 3}, []byte("abc"))), "secret.bin is encrypted"},
		{"unsupported method", minimalWith(raw(zip.FileHeader{Name: "b.bz2", Method: 12, CRC32: crc([]byte("abc")), CompressedSize64: 3, UncompressedSize64: 3}, []byte("abc"))), "compression method 12"},
		{"cmi5.xml over 4 MiB", rawZip(t, file("cmi5.xml", strings.Replace(minimal, "<course ", "<!--"+strings.Repeat("x", 4<<20)+"--><course ", 1), 0), file("index.html", "x", 0)), "its cmi5.xml is 4194"},
		{"local header names another file", patch(t, minimalWith(file("aaaa.html", "x", 0)), "aaaa.html", "bbbb.html"), "the local header of aaaa.html names another file"},
		{"data before the first entry", append([]byte("<html>polyglot</html>"), minimalWith()...), "ZIP headers do not agree"},
		// names
		{"traversal", geo(entry{"../evil.html", "x"}), "is not a plain relative path"},
		{"absolute", geo(entry{"/etc/evil.html", "x"}), "is not a plain relative path"},
		{"backslash", geo(entry{"a\\b.html", "x"}), "backslash or a colon"},
		{"drive letter", geo(entry{"C:/evil.html", "x"}), "backslash or a colon"},
		{"dot segment", geo(entry{"a/./b.html", "x"}), "is not a plain relative path"},
		{"empty segment", geo(entry{"a//b.html", "x"}), "is not a plain relative path"},
		{"control character", geo(entry{"a\x01.html", "x"}), "control character"},
		{"not UTF-8", geo(entry{"\xff.html", "x"}), "is not UTF-8"},
		{"same name twice", geo(entry{"wrap.html", "again"}), "is there twice"},
		{"case alias", geo(entry{"Wrap.html", "x"}), "differ only in case or Unicode form"},
		{"Unicode alias", geo(entry{"caf\u00e9.html", "x"}, entry{"cafe\u0301.html", "y"}), "differ only in case or Unicode form"},
		{"folder alias", geo(entry{"Lesson One/x.html", "x"}), "differ only in case or Unicode form"},
		{"file and folder", geo(entry{"wrap.html/x.html", "x"}), "is both a file and a folder"},
		{"folder entry over a file", geo(entry{"Wrap.html/", ""}), "is both a file and a folder"},
		{"too deep", geo(entry{deep, "x"}), "too long or too deep"},
		{"symlink", minimalWith(file("link.html", "/etc/passwd", os.ModeSymlink|0o777)), "link.html is a link"},
		{"reserved root", geo(entry{"guildhall/v1/au/0123456789abcdef/index.html", "x"}), "which Guildhall keeps for what it adds"},
		{"reserved root in another case", geo(entry{"GUILDHALL/x.html", "x"}), "which Guildhall keeps"},
		{"reserved folder entry", geo(entry{"guildhall/", ""}), "which Guildhall keeps"},
		// XML
		{"DTD", geologyWith(t, "<!-- exported", "<!DOCTYPE courseStructure SYSTEM \"courseStructure.dtd\">\n<!--"), "takes no DTD or entities"},
		{"external entity", geologyWith(t, "<!-- exported", "<!DOCTYPE c [<!ENTITY ext SYSTEM \"file:///etc/passwd\">]>\n<!--"), "takes no DTD or entities"},
		{"undefined entity", geologyWith(t, "Rocks &amp; minerals", "Rocks &nbsp; minerals"), "cmi5.xml"},
		{"processing instruction", geologyWith(t, "<!-- exported", "<?xml-stylesheet href=\"x.xsl\"?><!--"), "processing instruction"},
		{"another encoding", geologyWith(t, `encoding="utf-8"`, `encoding="ISO-8859-1"`), "save it as UTF-8"},
		{"duplicate attribute", geologyWith(t, `launchMethod="OwnWindow"`, `launchMethod="OwnWindow" launchMethod="AnyWindow"`), "gives the attribute launchMethod twice"},
		{"duplicate attribute by two prefixes", geologyWith(t, `ext:tracking="on"`, `ext:tracking="on" xmlns:dup="https://publisher.example/ext" dup:tracking="off"`), "gives the attribute tracking twice"},
		{"undeclared prefix", geologyWith(t, `ext:tracking="on"`, `nope:tracking="on"`), "never declares"},
		{"second root", geologyWith(t, "</courseStructure>", "</courseStructure><courseStructure/>"), "second root"},
		{"text after the root", geologyWith(t, "</courseStructure>", "</courseStructure>junk"), "outside its root element"},
		{"too deep XML", geologyWith(t, "</course>", nest+"</course>"), "nest more than 64 deep"},
		{"wrong root", geologyWith(t, "<courseStructure xmlns=", "<courseStructure xmlns:x="), "not <courseStructure>"},
		{"missing title", geologyWith(t, "<title><langstring lang=\"en-US\">Wrap up</langstring></title>", ""), "needs <title>"},
		{"out of order", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html</url><objectives><objective idref=\"https://publisher.example/geology/objective/rocks\"/></objectives>"), "does not take <objectives> there"},
		{"unknown cmi5 element", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html</url><launchMode>Normal</launchMode>"), "does not take <launchMode>"},
		{"element in no namespace", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html</url><x xmlns=\"\"/>"), "does not take <x>"},
		{"unknown attribute", geologyWith(t, `<au id="https://publisher.example/geology/au/wrap"`, `<au id="https://publisher.example/geology/au/wrap" weight="2"`), "has the attribute weight"},
		{"text where elements go", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html</url>stray"), "mixes text and elements"},
		{"bad moveOn", geologyWith(t, `moveOn="Completed"`, `moveOn="Mostly"`), "moveOn \"Mostly\" is not a cmi5 rule"},
		{"bad launchMethod", geologyWith(t, `launchMethod="OwnWindow"`, `launchMethod="NewTab"`), "launchMethod \"NewTab\""},
		{"bad language", geologyWith(t, `lang="fr"`, `lang="not a tag"`), "not a language tag"},
		{"duplicate id", geologyWith(t, "geology/au/wrap", "geology/au/how"), "the id is used twice"},
		{"block id used by an AU", geologyWith(t, "geology/au/wrap", "geology/block/deeper"), "the id is used twice"},
		{"unknown objective", geologyWith(t, `idref="https://publisher.example/geology/objective/rocks"`, `idref="https://publisher.example/geology/objective/stones"`), "not one of the course's objectives"},
		{"relative id", geologyWith(t, `id="https://publisher.example/geology/au/wrap"`, `id="au/wrap"`), "not an absolute IRI"},
		{"masteryScore over 1", geologyWith(t, `masteryScore="0.8"`, `masteryScore="1.5"`), "is not a decimal from 0 to 1"},
		{"masteryScore exponent", geologyWith(t, `masteryScore="0.8"`, `masteryScore="8e-1"`), "is not a decimal from 0 to 1"},
		// launch targets
		{"network path", geologyWith(t, "<url>wrap.html</url>", "<url>//cdn.publisher.example/wrap.html</url>"), "is neither a file in the package"},
		{"script URL", geologyWith(t, "<url>wrap.html</url>", "<url>javascript:alert(1)</url>"), "is neither a file in the package"},
		{"leaving the package", geologyWith(t, "<url>wrap.html</url>", "<url>../wrap.html</url>"), "does not name a file inside the package"},
		{"rooted", geologyWith(t, "<url>wrap.html</url>", "<url>/wrap.html</url>"), "does not name a file inside the package"},
		{"missing target", geologyWith(t, "<url>wrap.html</url>", "<url>gone.html</url>"), "launches gone.html, which is not a file in the package"},
		{"folder target", geologyWith(t, "<url>wrap.html</url>", "<url>lesson one/</url>"), "does not name a file inside the package"},
		{"percent-escaped path", geologyWith(t, "<url>quiz two/index.html</url>", "<url>quiz%20two/index.html</url>"), "has a percent-escape or a fragment"},
		{"fragment", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html#end</url>"), "has a percent-escape or a fragment"},
		{"a launch parameter in the query", geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html?mode=a&amp;registration=x</url>"), "sets registration, which every launch adds"},
		{"line break inside", geologyWith(t, "<url>wrap.html</url>", "<url>wrap\n.html</url>"), "holds a tab, line break or backslash"},
		// forged bindings
		{"AU id under Guildhall", geologyWith(t, "https://publisher.example/geology/au/wrap", "https://guildhall.invalid/cmi5/course/imported/au/find-flag"), "only Guildhall's own units use"},
		{"course id under Guildhall", geologyWith(t, `<course id="https://publisher.example/geology"`, `<course id="HTTPS://GUILDHALL.INVALID./cmi5/course/imported"`), "only Guildhall's own units use"},
		{"AU launching Guildhall's entry", geologyWith(t, "<url>wrap.html</url>", "<url>guildhall/v1/au/0123456789abcdef/index.html</url>"), "which is not a file in the package"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := catalog.FolderPackage(importFolder(t, c.zip, nil), nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error with %q", err, c.want)
			}
			if !strings.Contains(err.Error(), "imported/cmi5.zip: ") {
				t.Errorf("the error does not name the file: %v", err)
			}
		})
	}
}

// zip64 writes a ZIP64 archive of stored entries: every size and offset in its ZIP64 extra fields, and the ZIP64 end
// records, as a tool that always writes ZIP64 does.
func zip64(entries ...entry) []byte {
	var out, dir bytes.Buffer
	le := binary.LittleEndian
	u16 := func(b *bytes.Buffer, v uint16) { binary.Write(b, le, v) }
	u32 := func(b *bytes.Buffer, v uint32) { binary.Write(b, le, v) }
	u64 := func(b *bytes.Buffer, v uint64) { binary.Write(b, le, v) }
	for _, e := range entries {
		off, size, crc := uint64(out.Len()), uint64(len(e.body)), crc32.ChecksumIEEE([]byte(e.body))
		u32(&out, 0x04034b50)
		u16(&out, 45)
		u16(&out, 0)
		u16(&out, 0)
		u16(&out, 0)
		u16(&out, 0x21)
		u32(&out, crc)
		u32(&out, 0xffffffff)
		u32(&out, 0xffffffff)
		u16(&out, uint16(len(e.name)))
		u16(&out, 20)
		out.WriteString(e.name)
		u16(&out, 1)
		u16(&out, 16)
		u64(&out, size)
		u64(&out, size)
		out.WriteString(e.body)
		u32(&dir, 0x02014b50)
		u16(&dir, 45)
		u16(&dir, 45)
		u16(&dir, 0)
		u16(&dir, 0)
		u16(&dir, 0)
		u16(&dir, 0x21)
		u32(&dir, crc)
		u32(&dir, 0xffffffff)
		u32(&dir, 0xffffffff)
		u16(&dir, uint16(len(e.name)))
		u16(&dir, 28)
		u16(&dir, 0)
		u16(&dir, 0)
		u16(&dir, 0)
		u32(&dir, 0)
		u32(&dir, 0xffffffff)
		dir.WriteString(e.name)
		u16(&dir, 1)
		u16(&dir, 24)
		u64(&dir, size)
		u64(&dir, size)
		u64(&dir, off)
	}
	dirOff, dirLen, n := uint64(out.Len()), uint64(dir.Len()), uint64(len(entries))
	out.Write(dir.Bytes())
	end64 := uint64(out.Len())
	u32(&out, 0x06064b50)
	u64(&out, 44)
	u16(&out, 45)
	u16(&out, 45)
	u32(&out, 0)
	u32(&out, 0)
	u64(&out, n)
	u64(&out, n)
	u64(&out, dirLen)
	u64(&out, dirOff)
	u32(&out, 0x07064b50)
	u32(&out, 0)
	u64(&out, end64)
	u32(&out, 1)
	u32(&out, 0x06054b50)
	u16(&out, 0)
	u16(&out, 0)
	u16(&out, 0xffff)
	u16(&out, 0xffff)
	u32(&out, 0xffffffff)
	u32(&out, 0xffffffff)
	u16(&out, 0)
	return out.Bytes()
}

// stored writes a plain ZIP32 of stored entries.
func stored(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var fs []func(*zip.Writer)
	for _, e := range entries {
		fs = append(fs, func(zw *zip.Writer) {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Store})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, e.body); err != nil {
				t.Fatal(err)
			}
		})
	}
	return rawZip(t, fs...)
}

// A ZIP32 and a ZIP64 of the same files are the same Course: the same effective package, each with its own original.
func TestAZip32AndAZip64OfTheSameFilesComposeTheSamePackage(t *testing.T) {
	t.Parallel()
	files := []entry{{"cmi5.xml", minimal}, {"index.html", "<p>hi</p>"}, {"img/a b.png", "png"}}
	z32, z64 := stored(t, files...), zip64(files...)
	p32, err := catalog.FolderPackage(importFolder(t, z32, nil), nil)
	if err != nil {
		t.Fatalf("ZIP32: %v", err)
	}
	p64, err := catalog.FolderPackage(importFolder(t, z64, nil), nil)
	if err != nil {
		t.Fatalf("ZIP64: %v", err)
	}
	if !bytes.Equal(p32.Zip, p64.Zip) || p32.Manifest.ZipSHA256 != p64.Manifest.ZipSHA256 {
		t.Fatal("the effective packages differ")
	}
	if p32.Manifest.Original.SHA256 != sha(z32) || p64.Manifest.Original.SHA256 != sha(z64) || sha(z32) == sha(z64) {
		t.Fatalf("originals: %+v %+v", p32.Manifest.Original, p64.Manifest.Original)
	}
	if got := unzipped(t, p64.Zip); got["img/a b.png"] != "png" || canonical(t, got["cmi5.xml"]) != canonical(t, minimal) {
		t.Fatalf("files: %v", got)
	}
}

// A large outline in nested blocks is taken whole, in order: 1,001 AUs.
func TestAThousandAndOneAUsInNestedBlocksAreOneCourse(t *testing.T) {
	t.Parallel()
	var x strings.Builder
	x.WriteString(`<courseStructure xmlns="` + cmi5NS + `"><course id="https://publisher.example/big"><title><langstring>Big</langstring></title><description><langstring>Big</langstring></description></course>`)
	es := []entry{}
	n := 0
	text := func(s string) string {
		return "<title><langstring>" + s + "</langstring></title><description><langstring>" + s + "</langstring></description>"
	}
	for b := range 7 {
		fmt.Fprintf(&x, `<block id="https://publisher.example/big/b%d">%s<block id="https://publisher.example/big/b%d/inner">%s`, b, text("B"), b, text("I"))
		for range 143 {
			fmt.Fprintf(&x, `<au id="https://publisher.example/big/au/%d" moveOn="Completed">%s<url>units/%d/index.html?n=%d</url></au>`, n, text("AU"), n, n)
			es = append(es, entry{fmt.Sprintf("units/%d/index.html", n), "x"})
			n++
		}
		x.WriteString("</block></block>")
	}
	x.WriteString("</courseStructure>")
	if n != 1001 {
		t.Fatal(n)
	}
	p, err := catalog.FolderPackage(importFolder(t, pubZip(t, append([]entry{{"cmi5.xml", x.String()}}, es...)...), nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := p.Manifest
	if len(m.AUs) != 1001 || m.AUs[1000].Index != 1000 || m.AUs[1000].ID != "https://publisher.example/big/au/1000" || m.AUs[1000].URL != "units/1000/index.html?n=1000" ||
		strings.Join(m.AUs[1000].Blocks, " ") != "https://publisher.example/big/b6 https://publisher.example/big/b6/inner" {
		t.Fatalf("AUs: %d, last %+v", len(m.AUs), m.AUs[len(m.AUs)-1])
	}
	schemaValid(t, unzipped(t, p.Zip)["cmi5.xml"])
}

// The limits that need large archives: the size of the ZIP itself, its entry count, overlapping entries, and a
// composed package that only the appendix pushes over a limit.
func TestTheImportLimitsHoldForTheZipAndForWhatIsComposed(t *testing.T) {
	t.Parallel()
	refused := func(name string, dir string, configs map[string][]byte, want string) {
		t.Helper()
		if _, err := catalog.FolderPackage(dir, configs); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
	dir := importFolder(t, geology(t), nil)
	if err := os.Truncate(filepath.Join(dir, "cmi5.zip"), 64<<20+1); err != nil {
		t.Fatal(err)
	}
	refused("over 64 MiB", dir, nil, "cmi5.zip is over 64 MB")

	many := []entry{{"cmi5.xml", minimal}, {"index.html", "x"}}
	for i := range 9998 {
		many = append(many, entry{fmt.Sprintf("f/%d", i), ""})
	}
	if _, err := catalog.FolderPackage(importFolder(t, stored(t, many...), nil), nil); err != nil {
		t.Errorf("10,000 entries: %v", err)
	}
	refused("10,001 entries", importFolder(t, stored(t, append(many, entry{"one-more", ""})...), nil), nil, "holds 10001 entries, and a package holds at most 10000")

	// A cmi5.xml whose effective form is 300 bytes under 4 MiB fits alone; the appended AU takes it over.
	padded := func(n int) []byte {
		return geologyFiles(t, strings.Replace(geologyXML, ">Done<", ">"+strings.Repeat("x", n)+"<", 1))
	}
	small, err := catalog.FolderPackage(importFolder(t, padded(1), nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	near := padded(1 + 4<<20 - 300 - len(unzipped(t, small.Zip)["cmi5.xml"]))
	p, err := catalog.FolderPackage(importFolder(t, near, nil), nil)
	if err != nil || len(unzipped(t, p.Zip)["cmi5.xml"]) != 4<<20-300 {
		t.Fatalf("near the cmi5.xml limit alone: %v", err)
	}
	refused("composed over the cmi5.xml limit", importFolder(t, near, appendix("course")), kaliConfig(t), "the composed cmi5.xml would be")
}

// A sidecar can add style, provenance, card tags and Range Units. It cannot override the ZIP's metadata or append
// other kinds of units.
func TestASidecarThatOverridesTheZipOrIsNotAnAppendixIsRefused(t *testing.T) {
	t.Parallel()
	with := func(old, new string) map[string]string {
		s := appendix("ctf")
		if !strings.Contains(s["course.yml"], old) {
			t.Fatalf("no %q", old)
		}
		s["course.yml"] = strings.Replace(s["course.yml"], old, new, 1)
		return s
	}
	for _, c := range []struct {
		name    string
		sidecar map[string]string
		configs map[string][]byte
		want    string
	}{
		{"title", with("style: ctf", "title: Mine\nstyle: ctf"), kaliConfig(t), "line 1: the title of an imported Course comes from its cmi5.xml; remove title"},
		{"description", with("style: ctf", "style: ctf\ndescription: Mine"), kaliConfig(t), "the description of an imported Course comes from its cmi5.xml"},
		{"objectives", with("style: ctf", "style: ctf\nobjectives: [Mine]"), kaliConfig(t), "the objectives of an imported Course comes from its cmi5.xml"},
		{"a page", with("units:", "units:\n  - {kind: page, key: extra, title: Extra, page: flag.md}"), kaliConfig(t), "unit 1: the course.yml beside cmi5.zip only appends Range Units"},
		{"a unit without a kind", with("  - kind: range\n    key", "  - key"), kaliConfig(t), "only appends Range Units (kind: range)"},
		{"unknown field", with("style: ctf", "style: ctf\nlanguage: fr"), kaliConfig(t), "language"},
		{"duplicate key", with("units:", "units:\n  - {kind: range, key: find-flag, title: Again, blueprint: kali-desktop, instructions: flag.md, checks: [{key: k, kind: flag, description: d, points: 1, answer: a}]}"), kaliConfig(t), "the unit key \"find-flag\" is used twice"},
		{"no config", appendix("ctf"), nil, "launches the Range design \"kali-desktop\", which is not published here: publish it first"},
		{"a CTF without a Range Unit", map[string]string{"course.yml": "style: ctf\n"}, nil, "add a Range Unit (kind: range, with a blueprint and checks) to this course.yml"},
		{"an Exam without a Range Unit", map[string]string{"course.yml": "style: exam\n"}, nil, "an Exam (style: exam) is assessed only by Range Units"},
		{"a bad date", with("2026-12-17", "last week"), kaliConfig(t), "provenance retrieved \"last week\" is not a date"},
		{"a two-line source", with("source: https://publisher.example/geology.zip", "source: \"a\\nb\""), kaliConfig(t), "provenance source is more than one line"},
		{"instructions that are the ZIP", with("instructions: flag.md", "instructions: cmi5.zip"), kaliConfig(t), "cmi5.zip is missing"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := catalog.FolderPackage(importFolder(t, geology(t), c.sidecar), c.configs)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
	// Provenance belongs only beside a ZIP.
	if _, err := catalog.FolderPackage(writeCourse(t, "title: T\nprovenance: {source: x}\nunits:\n  - page: intro.md\n"), nil); err == nil || !strings.Contains(err.Error(), "provenance belongs in the course.yml beside an imported cmi5.zip") {
		t.Fatalf("provenance in an authored Course: %v", err)
	}
	// An Exam's appended Range Unit gets its one Submit, as an authored Exam's does, and the publisher's AUs inform.
	p, err := catalog.FolderPackage(importFolder(t, geology(t), appendix("exam")), kaliConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Manifest.AUs {
		if a.Kind == "publisher" && a.EffectiveMoveOn != "NotApplicable" || a.Kind == "range" && a.EffectiveMoveOn != "Passed" {
			t.Errorf("Exam AU %s: %s", a.ID, a.EffectiveMoveOn)
		}
	}
}

// handZip lays out a ZIP by hand: each record is a local header (with the CRC and sizes given for it, so they can
// disagree with the directory's), its data, and an optional data descriptor, at the next offset unless at says where;
// then the directory with the true CRC and sizes. It lets a test build what no ZIP writer would.
type handRecord struct {
	name, body     string
	flags          uint16
	lcrc           uint32 // the local header's
	lcsize, lusize uint32
	descriptor     []byte
	at             int // where its local header starts; 0 = after the previous record
}

func handZip(records ...handRecord) []byte {
	le := binary.LittleEndian
	var out, dir bytes.Buffer
	var offs []int
	for _, r := range records {
		if r.at > 0 {
			out.Truncate(r.at)
		}
		offs = append(offs, out.Len())
		h := make([]byte, 30)
		le.PutUint32(h, 0x04034b50)
		le.PutUint16(h[4:], 20)
		le.PutUint16(h[6:], r.flags)
		le.PutUint16(h[12:], 0x21)
		le.PutUint32(h[14:], r.lcrc)
		le.PutUint32(h[18:], r.lcsize)
		le.PutUint32(h[22:], r.lusize)
		le.PutUint16(h[26:], uint16(len(r.name)))
		out.Write(h)
		out.WriteString(r.name)
		out.WriteString(r.body)
		out.Write(r.descriptor)
	}
	for i, r := range records {
		h := make([]byte, 46)
		le.PutUint32(h, 0x02014b50)
		le.PutUint16(h[4:], 20)
		le.PutUint16(h[6:], 20)
		le.PutUint16(h[8:], r.flags)
		le.PutUint16(h[14:], 0x21)
		le.PutUint32(h[16:], crc32.ChecksumIEEE([]byte(r.body)))
		le.PutUint32(h[20:], uint32(len(r.body)))
		le.PutUint32(h[24:], uint32(len(r.body)))
		le.PutUint16(h[28:], uint16(len(r.name)))
		le.PutUint32(h[42:], uint32(offs[i]))
		dir.Write(h)
		dir.WriteString(r.name)
	}
	dirOff := out.Len()
	out.Write(dir.Bytes())
	e := make([]byte, 22)
	le.PutUint32(e, 0x06054b50)
	le.PutUint16(e[8:], uint16(len(records)))
	le.PutUint16(e[10:], uint16(len(records)))
	le.PutUint32(e[12:], uint32(dir.Len()))
	le.PutUint32(e[16:], uint32(dirOff))
	out.Write(e)
	return out.Bytes()
}

// rec is a stored record whose local header agrees with the directory.
func rec(name, body string) handRecord {
	return handRecord{name: name, body: body, lcrc: crc32.ChecksumIEEE([]byte(body)), lcsize: uint32(len(body)), lusize: uint32(len(body))}
}

// descriptor is a signed data descriptor for body.
func descriptor(body string) []byte {
	d := make([]byte, 16)
	binary.LittleEndian.PutUint32(d, 0x08074b50)
	binary.LittleEndian.PutUint32(d[4:], crc32.ChecksumIEEE([]byte(body)))
	binary.LittleEndian.PutUint32(d[8:], uint32(len(body)))
	binary.LittleEndian.PutUint32(d[12:], uint32(len(body)))
	return d
}

// Every reader must see the same package: the bytes match the CRC Guildhall computes (a 0 included), and the local
// header and any data descriptor agree with the directory and stay out of the next entry.
func TestZipHeadersAndBytesAgreeEverywhere(t *testing.T) {
	t.Parallel()
	base := []handRecord{rec("cmi5.xml", minimal), rec("index.html", "x")}
	with := func(more ...handRecord) []byte { return handZip(append(slices.Clone(base), more...)...) }
	ok := func(name string, z []byte) {
		t.Helper()
		if _, err := catalog.FolderPackage(importFolder(t, z, nil), nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	refused := func(name string, z []byte, want string) {
		t.Helper()
		if _, err := catalog.FolderPackage(importFolder(t, z, nil), nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
	ok("the hand layout", with())
	ok("an empty file, whose CRC is 0", with(rec("empty.txt", "")))
	streamed := handRecord{name: "s.html", body: "streamed", flags: 0x8, descriptor: descriptor("streamed")}
	ok("a streamed entry with a signed descriptor", with(streamed))
	infoZip := streamed
	infoZip.lusize = uint32(len("streamed")) // Info-ZIP's zip -fd fills in the size it knows, as the geology package has it
	ok("a streamed entry with only its size in the local header", with(infoZip))
	wrongStreamed := streamed
	wrongStreamed.lusize = 3
	refused("a streamed entry with another local size", with(wrongStreamed), "the local header of s.html gives another CRC or size")

	zeroCRC := rawZip(t, file("cmi5.xml", minimal, 0), file("index.html", "x", 0),
		raw(zip.FileHeader{Name: "z.bin", Method: zip.Store, CRC32: 0, CompressedSize64: 3, UncompressedSize64: 3}, []byte("abc")))
	refused("a cleared CRC", zeroCRC, "z.bin does not hold the bytes")
	short := rec("l.html", "local")
	short.lusize = 4
	refused("a local size the directory does not give", with(short), "the local header of l.html gives another CRC or size")
	badCRC := rec("c.html", "crc")
	badCRC.lcrc = 7
	refused("a local CRC the directory does not give", with(badCRC), "the local header of c.html gives another CRC or size")
	wrongDesc := streamed
	wrongDesc.descriptor = descriptor("other!!!")
	refused("a descriptor the directory does not give", with(wrongDesc), "the data descriptor of s.html gives another CRC or size")

	// b.html's record sits inside a.html's data: each header agrees, the two overlap.
	b := rec("b.html", "b")
	inner := handZip(b)[:30+len("b.html")+1]
	a := rec("a.html", string(inner))
	pre := handZip(base...)
	b.at = len(pre) - 22 - (46*2 + len("cmi5.xml") + len("index.html")) + 30 + len("a.html")
	refused("an entry inside another's data", with(a, b), "overlap")
	// c.html starts inside the last 4 bytes of s.html's signed descriptor.
	c := rec("c.html", "c")
	c.at = len(pre) - 22 - (46*2 + len("cmi5.xml") + len("index.html")) + 30 + len("s.html") + len("streamed") + 12
	refused("an entry inside a descriptor", with(streamed, c), "ZIP headers do not agree")
}

// The effective package's headers are Guildhall's own: every name read back as written (UTF-8 flagged), every entry
// dated 1980-01-01, alone and composed, by archive/zip and by an independent reader.
func TestTheEffectivePackageHasItsOwnValidHeaders(t *testing.T) {
	t.Parallel()
	x := strings.Replace(strings.Replace(geologyXML, "<url>wrap.html</url>", "<url>café.html</url>", 1), "<url>lesson one/", "<url>lesson one/", 1)
	z := geologyFiles(t, x, entry{"café.html", "<p>café</p>"})
	for name, dir := range map[string]string{"alone": importFolder(t, z, nil), "composed": importFolder(t, z, appendix("course"))} {
		var vms map[string][]byte
		if name == "composed" {
			vms = kaliConfig(t)
		}
		p, err := catalog.FolderPackage(dir, vms)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(p.Zip), int64(len(p.Zip)))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range zr.File {
			if f.ModifiedDate != 0x21 || f.ModifiedTime != 0 || f.ReaderVersion < 20 || f.Method != zip.Deflate {
				t.Errorf("%s: %s has date %#x time %#x version %d method %d", name, f.Name, f.ModifiedDate, f.ModifiedTime, f.ReaderVersion, f.Method)
			}
			if f.Name == "café.html" {
				found = true
				if f.Flags&0x800 == 0 {
					t.Errorf("%s: café.html has no UTF-8 flag", name)
				}
			}
		}
		if !found || unzipped(t, p.Zip)["café.html"] != "<p>café</p>" {
			t.Fatalf("%s: café.html is not in the package as written", name)
		}
		if m := p.Manifest.AUs[2]; m.URL != "café.html" {
			t.Errorf("%s: manifest URL %q", name, m.URL)
		}
		if python, err := exec.LookPath("python3"); err == nil {
			f := filepath.Join(t.TempDir(), "effective.zip")
			if err := os.WriteFile(f, p.Zip, 0o600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command(python, "-I", "-m", "zipfile", "-l", f).CombinedOutput()
			if err != nil || !strings.Contains(string(out), "café.html") || !strings.Contains(string(out), "1980-01-01 00:00:00") || strings.Contains(string(out), "1980-00-00") {
				t.Errorf("%s: python's zipfile lists:\n%s %v", name, out, err)
			}
		}
		if again, _ := catalog.FolderPackage(dir, vms); !bytes.Equal(again.Zip, p.Zip) {
			t.Errorf("%s: a second build differs", name)
		}
	}
}

// The final names of a composed package are checked as a publisher's are, Guildhall's own included.
func TestTheComposedPackageNamesAreCanonicalAndDistinct(t *testing.T) {
	t.Parallel()
	unit := func(key, instructions string) string {
		return "  - {kind: range, key: " + key + ", title: T, blueprint: kali-desktop, instructions: '" + instructions + "', checks: [{key: k, kind: flag, description: d, points: 1, answer: a}]}\n"
	}
	deep := func(n int) string { return strings.Repeat("d/", n) + "x.md" }
	for _, c := range []struct {
		name    string
		sidecar map[string]string
		want    string
	}{
		{"64 parts with guildhall/v1/content/", map[string]string{"course.yml": "units:\n" + unit("deep", deep(60)), deep(60): "# x\n"}, ""},
		{"65 parts", map[string]string{"course.yml": "units:\n" + unit("deep", deep(61)), deep(61): "# x\n"}, "too long or too deep"},
		{"two instructions one file apart in case", map[string]string{"course.yml": "units:\n" + unit("one", "A.md") + unit("two", "a.md"), "A.md": "# A\n", "a.md": "# a\n"}, "are one name on many systems"},
	} {
		dir := importFolder(t, geology(t), c.sidecar)
		if files, _ := filepath.Glob(filepath.Join(dir, "[aA].md")); c.sidecar["a.md"] != "" && len(files) != 2 {
			t.Logf("%s: skipped, as this disk keeps one file for both names", c.name)
			continue
		}
		_, err := catalog.FolderPackage(dir, kaliConfig(t))
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
	// ΐ folds to ΐ, which NFC composes back to ΐ; Ϊ́ folds to the same sequence.
	upsilon, iota := "\u0390", "\u03AA\u0301"
	for _, c := range []struct {
		name  string
		files []entry
		want  string
	}{
		{"σ and ς", []entry{{"σ.html", "a"}, {"ς.html", "b"}}, "are one name on many systems"},
		{"ΐ and Ϊ́", []entry{{upsilon + ".html", "a"}, {iota + ".html", "b"}}, "are one name on many systems"},
		{"ΐ alone", []entry{{upsilon + ".html", "a"}}, ""},
		{"Ϊ́ alone", []entry{{iota + ".html", "b"}}, ""},
		{"folders ΐ and Ϊ́", []entry{{upsilon + "/a.html", "a"}, {iota + "/b.html", "b"}}, "are one name on many systems"},
	} {
		_, err := catalog.FolderPackage(importFolder(t, geologyFiles(t, geologyXML, c.files...), nil), nil)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

// What Guildhall takes of cmi5.xml is a subset of what the pinned schema takes: whatever it accepts, xmllint accepts, and
// these schema violations are refused by both.
func TestTheXMLCheckAgreesWithThePinnedSchema(t *testing.T) {
	t.Parallel()
	xmllint := findXMLLint(t)
	sub := func(old, new string) string {
		if !strings.Contains(geologyXML, old) {
			t.Fatalf("no %q", old)
		}
		return strings.Replace(geologyXML, old, new, 1)
	}
	decl := `<?xml version="1.0" encoding="utf-8"?>`
	// lax: the schema takes it, Guildhall refuses it on purpose (its player could not honor it, or Guildhall could not write
	// it back as read).
	for _, c := range []struct {
		name string
		x    string
		ok   bool
		lax  bool
	}{
		{"the geology fixture", geologyXML, true, false},
		{"line breaks and tabs between attributes", sub(` masteryScore="0.8"`, "\n\t masteryScore=\"0.8\""), true, false},
		{"no space between attributes", sub(` masteryScore="0.8"`, `masteryScore="0.8"`), false, false},
		{"a character reference before the root", sub(decl, decl+"&#32;"), false, false},
		{"a comment holding --", sub("<!-- exported by", "<!-- exported -- by"), false, false},
		{"masteryScore 0.0", sub(`masteryScore="0.8"`, `masteryScore="0.0"`), true, false},
		{"masteryScore too small for a float64", sub(`masteryScore="0.8"`, `masteryScore="0.`+strings.Repeat("0", 323)+`1"`), true, false},
		{"text and elements mixed in an extension", sub("kept as written", "kept <ext:b>as</ext:b> written"), false, true},
		{"a byte 0xFF in a comment", sub("an authoring tool", "an authoring \xff tool"), false, false},
		{"a control character in a comment", sub("an authoring tool", "an authoring \x01 tool"), false, false},
		{"white space in an objective reference", sub(`<objective idref="https://publisher.example/geology/objective/rocks"/>`, `<objective idref="https://publisher.example/geology/objective/rocks"> </objective>`), false, false},
		{"an element in launchParameters", sub(`{"slides": 7}`, "<courseStructure/>"), false, false},
		{"an extension element in a langstring", sub("Wrap up", "Wrap <ext:b/>up"), false, false},
		{"an element in the xml namespace", sub("<ext:notes>kept as written</ext:notes>", "<xml:notes>kept as written</xml:notes>"), true, false},
		{"a cmi5 attribute with a prefix", sub(`<launchParameters>`, `<launchParameters xmlns:c="`+cmi5NS+`" c:mode="training">`), false, true},
		{"xml:lang on a langstring", sub(`<langstring lang="fr">`, `<langstring xml:lang="fr">`), true, false},
		{"a cmi5 element inside an extension", sub("<ext:notes>kept as written</ext:notes>", "<ext:notes><courseStructure/></ext:notes>"), false, false},
		{"a cmi5 element deep inside an extension", sub("<ext:notes>kept as written</ext:notes>", "<ext:notes><ext:x><url>a</url></ext:x></ext:notes>"), false, true},
		{"the XML namespace under another prefix", sub(`lang="fr"`, `xmlns:l="http://www.w3.org/XML/1998/namespace" l:lang="fr"`), false, false},
		{"the XML namespace as the default", sub("<ext:notes>kept as written</ext:notes>", `<ext:notes><n xmlns="http://www.w3.org/XML/1998/namespace"/></ext:notes>`), false, true},
		{"the xml prefix declared", sub(`<langstring lang="fr">`, `<langstring xmlns:xml="http://www.w3.org/XML/1998/namespace" xml:lang="fr">`), false, true},
		{"plain extension notes", sub("kept as written", "plain notes"), true, false},
		{"no declaration", strings.TrimPrefix(geologyXML, decl), true, false},
		{"standalone", sub(decl, `<?xml version='1.0' encoding='UTF-8' standalone="yes"?>`), true, false},
		{"masteryScore 1", sub(`masteryScore="0.8"`, `masteryScore="1"`), true, false},
		{"masteryScore 1.00", sub(`masteryScore="0.8"`, `masteryScore="1.00"`), true, false},
		{"masteryScore just over 1", sub(`masteryScore="0.8"`, `masteryScore="1.0000000000000001"`), false, false},
		{"masteryScore 1.5", sub(`masteryScore="0.8"`, `masteryScore="1.5"`), false, false},
		{"xsi:nil", sub(`<au id="https://publisher.example/geology/au/wrap"`, `<au xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true" id="https://publisher.example/geology/au/wrap"`), false, false},
		{"a declaration without version", sub(decl, `<?xml encoding="utf-8"?>`), false, false},
		{"version after encoding", sub(decl, `<?xml encoding="utf-8" version="1.0"?>`), false, false},
		{"missing title", sub("<title><langstring lang=\"en-US\">Wrap up</langstring></title>", ""), false, false},
		{"unknown cmi5 element", sub("<url>wrap.html</url>", "<url>wrap.html</url><launchMode>Normal</launchMode>"), false, false},
		{"element in no namespace", sub("<url>wrap.html</url>", "<url>wrap.html</url><x xmlns=\"\"/>"), false, false},
		{"unknown attribute", sub(`<au id="https://publisher.example/geology/au/wrap"`, `<au id="https://publisher.example/geology/au/wrap" weight="2"`), false, false},
		{"bad moveOn", sub(`moveOn="Completed"`, `moveOn="Mostly"`), false, false},
		{"bad language", sub(`lang="fr"`, `lang="not a tag"`), false, false},
		{"out of order", sub("<url>wrap.html</url>", "<url>wrap.html</url><objectives><objective idref=\"https://publisher.example/geology/objective/rocks\"/></objectives>"), false, false},
	} {
		// The xmllint of macOS takes no decimal as long as this one.
		lint := xmllint != "" && (runtime.GOOS != "darwin" || c.name != "masteryScore too small for a float64")
		p, err := catalog.FolderPackage(importFolder(t, geologyFiles(t, c.x), nil), nil)
		if c.ok != (err == nil) || err != nil && !strings.Contains(err.Error(), "cmi5.xml") {
			t.Errorf("%s: Guildhall says %v, want accepted=%v", c.name, err, c.ok)
		}
		if err == nil {
			// What is played is Guildhall's own writing of the outline, valid too, with the same cmi5 elements,
			// attributes and text as the source, and no prefix but xml.
			x := unzipped(t, p.Zip)["cmi5.xml"]
			if lint {
				schemaValid(t, x)
			}
			if canonical(t, x) != canonical(t, c.x) || strings.Contains(x, "xmlns:") {
				t.Errorf("%s: the effective cmi5.xml is not the source's outline:\n%s", c.name, x)
			}
		}
		if !lint {
			continue
		}
		f := filepath.Join(t.TempDir(), "cmi5.xml")
		if err := os.WriteFile(f, []byte(c.x), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", "testdata/CourseStructure.xsd", f).CombinedOutput()
		if (c.ok || c.lax) != (err == nil) {
			t.Errorf("%s: xmllint says %v %s, want valid=%v", c.name, err, out, c.ok || c.lax)
		}
	}
}

// A sidecar is one YAML document; its provenance date is a real one; a fragment is refused wherever it is in a URL.
func TestASidecarIsOneDocumentAndAURLHasNoFragment(t *testing.T) {
	t.Parallel()
	build := func(z []byte, sidecar map[string]string) error {
		var vms map[string][]byte
		if sidecar != nil {
			vms = kaliConfig(t)
		}
		_, err := catalog.FolderPackage(importFolder(t, z, sidecar), vms)
		return err
	}
	two := appendix("course")
	two["course.yml"] = "style: course\n---\nstyle: exam\n"
	if err := build(geology(t), two); err == nil || !strings.Contains(err.Error(), "imported/course.yml holds more than one YAML document") {
		t.Errorf("two documents: %v", err)
	}
	ended := appendix("course")
	ended["course.yml"] += "...\n"
	if err := build(geology(t), ended); err != nil {
		t.Errorf("one document with an end marker: %v", err)
	}
	for date, ok := range map[string]bool{"2026-02-30": false, "2028-02-29": true} {
		s := appendix("course")
		s["course.yml"] = strings.Replace(s["course.yml"], "2026-12-17", date, 1)
		if err := build(geology(t), s); ok != (err == nil) {
			t.Errorf("retrieved %s: %v", date, err)
		}
	}
	if err := build(geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html?section=1#start</url>"), nil); err == nil || !strings.Contains(err.Error(), "has a percent-escape or a fragment") {
		t.Errorf("a fragment after a query: %v", err)
	}
	if err := build(geologyWith(t, "<url>wrap.html</url>", "<url>wrap.html?tag=%23start</url>"), nil); err != nil {
		t.Errorf("an encoded # in the query: %v", err)
	}
}

// canonical is the cmi5 outline of an XML document as a reader sees it, for comparing a publisher's cmi5.xml with the
// effective one: each cmi5 element by namespace and name, its unprefixed attributes and xml:lang sorted, text that is
// not white space between elements; no comments, declarations, prefixes, or extensions of other namespaces.
func canonical(t *testing.T, doc string) string {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(doc))
	var b strings.Builder
	skip := 0 // inside an extension element, which the effective cmi5.xml leaves out
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return b.String()
		} else if err != nil {
			t.Fatalf("%v in:\n%s", err, doc)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			if skip > 0 || tok.Name.Space != cmi5NS {
				skip++
				continue
			}
			var attrs []string
			for _, a := range tok.Attr {
				if a.Name.Space == "" && a.Name.Local != "xmlns" || a.Name == (xml.Name{Space: "http://www.w3.org/XML/1998/namespace", Local: "lang"}) {
					attrs = append(attrs, fmt.Sprintf("{%s}%s=%q", a.Name.Space, a.Name.Local, a.Value))
				}
			}
			slices.Sort(attrs)
			fmt.Fprintf(&b, "<{%s}%s %s>", tok.Name.Space, tok.Name.Local, strings.Join(attrs, " "))
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			b.WriteString("</>")
		case xml.CharData:
			if s := string(tok); skip == 0 && strings.Trim(s, " \t\r\n") != "" {
				fmt.Fprintf(&b, "%q", s)
			}
		}
	}
}

// An AU's url is an xs:anyURI, whose white space the schema collapses: a publisher that writes it on lines of its own,
// as the LMS Test Suite's own packages do, imports, with the address read without the white space around it, as the
// player reads it.
func TestAnAUURLWrittenOnItsOwnLinesImports(t *testing.T) {
	p, err := catalog.FolderPackage(importFolder(t, geologyWith(t, "<url>wrap.html</url>", "<url>\n\t\t  wrap.html?part=2\r\n  </url>"), nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Manifest.AUs[2].URL; got != "wrap.html?part=2" {
		t.Fatalf("the AU's url reads %q, want wrap.html?part=2", got)
	}
}

// A ZIP that names places far past its end is refused with a reason, however near the largest number they are: adding to
// one must not come round to a place inside.
func TestAZip64ThatPointsPastItsEndIsRefused(t *testing.T) {
	good := zip64(entry{"cmi5.xml", "<courseStructure/>"}, entry{"index.html", "hello"})
	end64 := bytes.LastIndex(good, []byte{0x50, 0x4b, 0x06, 0x06})
	loc := bytes.LastIndex(good, []byte{0x50, 0x4b, 0x06, 0x07})
	dir := bytes.Index(good, []byte{0x50, 0x4b, 0x01, 0x02})
	extra := dir + 46 + len("cmi5.xml") + 4
	places := map[string]int{"the ZIP64 end record": loc + 8, "the directory": end64 + 48, "the size": extra, "the packed size": extra + 8, "the local header": extra + 16}
	for what, at := range places {
		for _, v := range []uint64{1 << 40, 1<<63 - 1, 1 << 63, 1<<64 - 1, 1<<64 - 8, 1<<64 - 30, 1<<64 - 46, 1<<64 - 56} {
			raw := slices.Clone(good)
			binary.LittleEndian.PutUint64(raw[at:], v)
			if err := catalog.CheckArchive(raw); err == nil || strings.Contains(err.Error(), "cannot be read: runtime error") {
				t.Errorf("%s at %d: %v", what, v, err)
			}
		}
	}
	if err := catalog.CheckArchive(good); err != nil {
		t.Errorf("the ZIP as it was: %v", err)
	}
}

// A file of a package is read from any place, back and forth, as a browser asks for a video.
func TestAPackageFileIsReadInParts(t *testing.T) {
	body := strings.Repeat("0123456789abcdef", 1<<16)
	for _, method := range []uint16{zip.Store, zip.Deflate} {
		raw := rawZip(t, func(zw *zip.Writer) {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: "big.mp4", Method: method})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, body); err != nil {
				t.Fatal(err)
			}
		})
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		f := catalog.NewEntryReader(t.Context(), zr.File[0])
		if n, err := f.Seek(0, io.SeekEnd); err != nil || n != int64(len(body)) {
			t.Fatalf("its size: %d %v", n, err)
		}
		for _, at := range []int64{900_000, 5, 6, int64(len(body)) - 3, 0} {
			if _, err := f.Seek(at, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(io.LimitReader(f, 100))
			if want := body[at:min(at+100, int64(len(body)))]; err != nil || string(got) != want {
				t.Fatalf("method %d from %d: %q %v", method, at, got, err)
			}
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// A publisher's package is read to its end or refused with a reason. readArchive turns a crash into an error, so that no
// page fails over it: here such an error is the fault to find. What it accepts, an unzipper reads the same way.
func FuzzPackage(f *testing.F) {
	course := entry{"cmi5.xml", "<courseStructure/>"}
	f.Add(pubZip(f, course, entry{"a/index.html", "<p>hello</p>"}))
	f.Add(rawZip(f, file("cmi5.xml", "<courseStructure/>", 0), file("l", "a", os.ModeSymlink|0o777)))
	f.Add(rawZip(f, raw(zip.FileHeader{Name: "cmi5.xml", CompressedSize64: 1, UncompressedSize64: 1 << 40}, []byte("x"))))
	f.Add(append(pubZip(f, course), pubZip(f, course)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		err := catalog.CheckArchive(data)
		if err != nil {
			if strings.HasPrefix(err.Error(), "cmi5.zip: cannot be read: ") { // a panic that CheckArchive caught
				t.Fatal(err)
			}
			return
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range zr.File {
			if source.CheckPath(strings.TrimSuffix(e.Name, "/")) != nil || !e.Mode().IsRegular() && !e.Mode().IsDir() {
				t.Errorf("%q, a %v, is accepted", e.Name, e.Mode())
			}
		}
	})
}
