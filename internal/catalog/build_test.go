package catalog_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// pkg builds the Course folder's package, and gives what the build says of it and the ZIP.
func pkg(t *testing.T, course string, configs map[string][]byte) (catalog.Manifest, []byte) {
	t.Helper()
	p, err := catalog.FolderPackage(course, configs)
	if err != nil {
		t.Fatal(err)
	}
	return p.Manifest, p.Zip
}

// canary marks what must never reach a package: answers, feedback, Checks, and the Blueprint's range config.
const canary = "CANARY7f3a"

// The start of real media files: an MP4's ftyp box, an MP3's ID3 tag and first frame header.
const (
	mp4Bytes = "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom\x00\x00\x00\x08free"
	mp3Bytes = "ID3\x04\x00\x00\x00\x00\x00\x00\xff\xfb\x90\x64\x00"
)

// mixedCourse writes a Course with every kind of unit, and gives its folder and the config of the Range design it uses.
// Every private field holds the canary.
func mixedCourse(t *testing.T, style, title string) (string, map[string][]byte) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"courses/mixed/course.yml": `title: '` + title + `'
description: Every kind of unit.
style: ` + style + `
objectives: ["Read a mode", "Change a mode"]
units:
  - page: intro.md
    title: Before you start
  - kind: page
    key: watch
    title: Watch first
    page: watch.md
    media:
      - file: media/demo.mp4
        alt: A terminal running ls -l
        captions: media/demo.vtt
      - file: media/talk.mp3
        alt: A short talk on permissions
        transcript: media/talk.md
  - kind: knowledge_check
    key: practice
    title: Practice
    questions:
      - key: run
        prompt: Which letter lets the owner run a file?
        choices:
          - {key: r, text: r, feedback: "No CANARY7f3a"}
          - {key: x, text: x, feedback: "Yes CANARY7f3a"}
        answer: x
  - page: intro.md
  - kind: quiz
    key: final
    title: Final quiz
    pass_mark: 0.75
    questions:
      - key: q1
        prompt: What does chmod 600 leave the group?
        weight: 3
        choices: [{key: none, text: Nothing}, {key: read, text: Read}]
        answer: none
      - key: q2
        prompt: Who may change a file's mode?
        choices: [{key: owner, text: Its owner}, {key: anyone, text: Anyone}]
        answer: owner
  - kind: range
    key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    summary: Leave a file for the grader.
    checks:
      - {key: fixed, kind: flag, description: A fixed flag, points: 5, answer: CANARY7f3a-flag, hints: [CANARY7f3a-hint]}
      - {key: root, kind: seeded_flag, description: The root flag, points: 5, vm: "{{ range_id }}-desktop", path: /root/CANARY7f3a.txt}
      - {key: file, kind: state, description: A file, points: 5, vm: "{{ range_id }}-desktop", command: cat /tmp/CANARY7f3a, output: CANARY7f3a-out}
      - {key: read, kind: events, description: Read it, points: 5, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'CANARY7f3a-pattern'}
`,
		"courses/mixed/intro.md":       "# Intro\n",
		"courses/mixed/watch.md":       "Watch this.\n",
		"courses/mixed/media/demo.mp4": mp4Bytes,
		"courses/mixed/media/demo.vtt": "WEBVTT\n\n00:00.000 --> 00:01.000\nls -l\n",
		"courses/mixed/media/talk.mp3": mp3Bytes,
		"courses/mixed/media/talk.md":  "The talk, word for word.\n",
		"courses/mixed/one.md":         "Do it.\n",
	}
	for p, s := range files {
		p = filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(root, "courses/mixed"), map[string][]byte{"kali-desktop": append(kaliConfig(t)["kali-desktop"], []byte("# CANARY7f3a-config\n")...)}
}

func TestPracticeRangePackage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		style     string
		checks    bool
		wantError string
	}{
		{"course", true, ""},
		{"course", false, "has no checks"},
		{"exam", true, "only an ordinary Course"},
		{"ctf", true, "only an ordinary Course"},
	} {
		t.Run(tc.style+tc.wantError, func(t *testing.T) {
			dir, cfg := mixedCourse(t, tc.style, "Mixed")
			yml := filepath.Join(dir, "course.yml")
			b, err := os.ReadFile(yml)
			if err != nil {
				t.Fatal(err)
			}
			body := strings.Replace(string(b), "    key: two", "    move_on: NotApplicable\n    key: two", 1)
			if !tc.checks {
				body, _, _ = strings.Cut(body, "    checks:")
			}
			if err := os.WriteFile(yml, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := catalog.FolderPackage(dir, cfg)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("build error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			au := p.Manifest.AUs[5]
			if au.Kind != "range" || au.MoveOn != "NotApplicable" || au.EffectiveMoveOn != "NotApplicable" {
				t.Fatalf("practice AU: %+v", au)
			}
			files := unzipped(t, p.Zip)
			if got := cmi5Of(t, files).AUs[5].MoveOn; got != "NotApplicable" {
				t.Fatalf("cmi5 moveOn = %q", got)
			}
			if strings.Contains(files[au.Data], canary) {
				t.Fatal("practice AU leaked a Check")
			}
		})
	}
}

// The same files make the same package, whatever their times, and what a Range design runs is no part of it.
func TestACoursePackageIsTheSameBytesOnEveryBuild(t *testing.T) {
	t.Parallel()
	course, cfg := mixedCourse(t, "course", "Mixed")
	r1, z1 := pkg(t, course, cfg)
	later := time.Now().Add(48 * time.Hour)
	filepath.Walk(course, func(p string, _ os.FileInfo, _ error) error { return os.Chtimes(p, later, later) })
	cfg["kali-desktop"] = append(cfg["kali-desktop"], []byte("# edited\n")...)
	r2, z2 := pkg(t, course, cfg)
	if !bytes.Equal(z1, z2) || r1.Fingerprint == "" || r1.Fingerprint != r2.Fingerprint {
		t.Fatal("two builds of the same Course differ")
	}
	zr, err := zip.NewReader(bytes.NewReader(z1), int64(len(z1)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		// One fixed time, 1980-01-01, not the files' or the build's.
		if !f.Modified.Equal(zr.File[0].Modified) || f.Modified.Year() != 1980 || f.Method != zip.Store {
			t.Fatalf("%s: time %v, method %d", f.Name, f.Modified, f.Method)
		}
		names = append(names, f.Name)
	}
	if !slices.IsSorted(names) {
		t.Fatalf("entries out of order: %v", names)
	}
}

// xmlAU is one AU of a parsed cmi5.xml.
type xmlAU struct {
	ID           string `xml:"id,attr"`
	MoveOn       string `xml:"moveOn,attr"`
	MasteryScore string `xml:"masteryScore,attr"`
	Title        string `xml:"title>langstring"`
	URL          string `xml:"url"`
}

type xmlCourse struct {
	Course struct {
		ID    string `xml:"id,attr"`
		Title string `xml:"title>langstring"`
	} `xml:"course"`
	Objectives []string `xml:"objectives>objective>title>langstring"`
	AUs        []xmlAU  `xml:"au"`
}

func cmi5Of(t *testing.T, files map[string]string) xmlCourse {
	t.Helper()
	var c xmlCourse
	if err := xml.Unmarshal([]byte(files["cmi5.xml"]), &c); err != nil {
		t.Fatalf("cmi5.xml: %v\n%s", err, files["cmi5.xml"])
	}
	return c
}

func TestAMixedCoursePackageIsValidCmi5WithExplicitRulesStableIRIsAndEscapedText(t *testing.T) {
	t.Parallel()
	title := `Perms <&> "quoted" ''n'' more`
	course, cfg := mixedCourse(t, "course", title)
	r, z := pkg(t, course, cfg)
	files := unzipped(t, z)
	schemaValid(t, string(files["cmi5.xml"]))
	c := cmi5Of(t, files)
	if c.Course.Title != `Perms <&> "quoted" 'n' more` || c.Course.ID != "https://guildhall.invalid/cmi5/course/mixed" {
		t.Fatalf("course: %+v", c.Course)
	}
	if !slices.Equal(c.Objectives, []string{"Read a mode", "Change a mode"}) {
		t.Fatalf("objectives: %v", c.Objectives)
	}
	want := []xmlAU{
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/page:intro.md", MoveOn: "NotApplicable", Title: "Before you start"},
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/watch", MoveOn: "Completed", Title: "Watch first"},
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/practice", MoveOn: "Completed", Title: "Practice"},
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/page:intro.md:2", MoveOn: "NotApplicable", Title: "page:intro.md:2"},
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/final", MoveOn: "CompletedAndPassed", MasteryScore: "0.75", Title: "Final quiz"},
		{ID: "https://guildhall.invalid/cmi5/course/mixed/au/two", MoveOn: "Passed", Title: "Two"},
	}
	if len(c.AUs) != len(want) {
		t.Fatalf("AUs: %+v", c.AUs)
	}
	for i, au := range c.AUs {
		w := want[i]
		w.URL = au.URL
		if au != w {
			t.Fatalf("AU %d: %+v, want %+v", i, au, w)
		}
		// A first-party entry: a local, versioned page with its learner data beside it, which runs nothing and says
		// what it needs.
		entry := string(files[au.URL])
		if !strings.HasPrefix(au.URL, "guildhall/v1/au/") || !strings.Contains(entry, "needs Guildhall") || !strings.Contains(entry, "records nothing") || strings.Contains(strings.ToLower(entry), "<script") {
			t.Fatalf("AU %d entry %s: %q", i, au.URL, entry)
		}
		if files[path.Dir(au.URL)+"/unit.json"] == "" {
			t.Fatalf("AU %d has no learner data beside %s", i, au.URL)
		}
		if r.AUs[i].ID != au.ID || r.AUs[i].URL != au.URL {
			t.Fatalf("the manifest's AU %d is %+v, cmi5.xml's %+v", i, r.AUs[i], au)
		}
	}
	// Moving a unit changes no AU's IRI or entry.
	yml := filepath.Join(course, "course.yml")
	b, _ := os.ReadFile(yml)
	s := string(b)
	before, quiz, _ := strings.Cut(s, "  - kind: quiz\n")
	quiz, after, _ := strings.Cut(quiz, "  - kind: range\n")
	s = strings.Replace(before, "units:\n", "units:\n  - kind: quiz\n"+quiz, 1) + "  - kind: range\n" + after
	if err := os.WriteFile(yml, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	r2, _ := pkg(t, course, cfg)
	if r2.AUs[0].Key != "final" {
		t.Fatalf("the quiz did not move first: %+v", r2.AUs)
	}
	for _, a := range r2.AUs {
		for _, b := range r.AUs {
			if a.Key == b.Key && (a.ID != b.ID || a.URL != b.URL) {
				t.Fatalf("moving the quiz changed %s: %+v, was %+v", a.Key, a, b)
			}
		}
	}
}

func TestAnExamOrCTFPackageMakesEveryUnitButItsRangeUnitsNotApplicable(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"exam", "ctf"} {
		course, cfg := mixedCourse(t, style, "Mixed")
		r, z := pkg(t, course, cfg)
		files := unzipped(t, z)
		schemaValid(t, string(files["cmi5.xml"]))
		for i, au := range cmi5Of(t, files).AUs {
			want := "NotApplicable"
			if r.AUs[i].Kind == "range" {
				want = "Passed"
			}
			if au.MoveOn != want || r.AUs[i].EffectiveMoveOn != want {
				t.Fatalf("%s AU %s: moveOn %s, effective %s, want %s", style, r.AUs[i].Key, au.MoveOn, r.AUs[i].EffectiveMoveOn, want)
			}
		}
		if r.AUs[4].Key != "final" || r.AUs[4].MoveOn != "CompletedAndPassed" {
			t.Fatalf("%s: the manifest lost the written rule: %+v", style, r.AUs[4])
		}
	}
}

func TestAPackageHoldsOnlyLearnerDataNeverAnswersChecksOrTheRangeConfig(t *testing.T) {
	t.Parallel()
	course, cfg := mixedCourse(t, "course", "Mixed")
	r, z := pkg(t, course, cfg)
	files := unzipped(t, z)
	for name, b := range files {
		if strings.Contains(b, canary) {
			t.Fatalf("%s holds the canary:\n%s", name, b)
		}
		if path.Base(name) == "course.yml" {
			t.Fatalf("the package holds %s", name)
		}
		if path.Base(name) == "unit.json" && (strings.Contains(b, `"answer"`) || strings.Contains(b, `"feedback"`) || strings.Contains(b, `"checks"`) || strings.Contains(b, "kali-desktop")) {
			t.Fatalf("%s holds more than learner data:\n%s", name, b)
		}
	}
	if files["content/media/demo.vtt"] == "" || files["content/one.md"] == "" {
		t.Fatalf("the Course's files are missing")
	}
	// The binding of each AU to its unit is the manifest's, beside the package, never in it.
	if len(r.AUs) != 6 || r.AUs[5].Key != "two" || r.AUs[5].Kind != "range" {
		t.Fatalf("manifest: %+v", r.AUs)
	}
}

func TestAPackageRefusesActiveOrMislabelledMedia(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, file, body, want string }{
		{"svg", "pic.svg", "<svg xmlns='http://www.w3.org/2000/svg'><script>alert(1)</script></svg>", "pic.svg: a page may show only PNG, JPEG, GIF, or WebP images"},
		{"html", "pic.html", "<html><script>alert(1)</script></html>", "pic.html: a page may show only"},
		{"png that is html", "pic.png", "<html><script>alert(1)</script></html>", "pic.png: a page may show only"},
		{"text in an mp4", "media/demo.mp4", "just some text, not a video", "media/demo.mp4 is not the audio or video its name says"},
		{"text in an mp3", "media/talk.mp3", "just some text, not audio", "media/talk.mp3 is not the audio or video its name says"},
		{"captions not UTF-8", "media/demo.vtt", "WEBVTT\n\n00:00.000 --> 00:01.000\nls \xff\xfe\n", "media/demo.vtt is WebVTT captions, so it must be UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			course, cfg := mixedCourse(t, "course", "Mixed")
			if err := os.WriteFile(filepath.Join(course, tc.file), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(tc.file, "media/") {
				if err := os.WriteFile(filepath.Join(course, "watch.md"), []byte("Watch this.\n\n![a picture]("+tc.file+")\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := catalog.FolderPackage(course, cfg); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// A page is Markdown by what the unit names it, not by its extension, and may hold a table.
func TestAPackageTakesMarkdownByWhatTheUnitNamesIt(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "courses", "pages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "course.yml"), []byte("title: Pages\nunits:\n  - {kind: page, key: intro, title: Intro, page: intro.markdown}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "intro.markdown"), []byte("# Übung\n\n| Mode | Meaning |\n| --- | :-: |\n| 600 | owner only |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, z := pkg(t, dir, nil); unzipped(t, z)["content/intro.markdown"] == "" {
		t.Fatal("the page is not in the package")
	}
}

// A file a page shows as an image is checked as an image even when another unit names it as its page.
func TestAnImageIsCheckedAsAnImageWhateverElseNamesIt(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "courses", "two")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "course.yml"), []byte("title: Two\nunits:\n  - {kind: page, key: intro, title: Intro, page: intro.md}\n  - {kind: page, key: notes, title: Notes, page: notes.html}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "intro.md"), []byte("# Intro\n\n![notes](notes.html)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.html"), []byte("<html><body><script>alert(1)</script></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.FolderPackage(dir, nil); err == nil || !strings.Contains(err.Error(), "notes.html: a page may show only") {
		t.Fatalf("got %v", err)
	}
}
