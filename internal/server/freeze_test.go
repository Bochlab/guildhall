package server_test

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// A publisher's ZIP alone is one Course: its project has no problem and its title, and its release keeps the original
// bytes for staff to download.
func TestAPublishersZipAloneIsReleasedAndKept(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	zipped := publisherZip(t)
	a.writeCourse("pub", map[string]string{"cmi5.zip": zipped})
	before := len(a.ludus.Calls())

	if msg := a.problem(admin, "pub"); msg != "" {
		t.Fatalf("Check of the draft: %s", msg)
	}
	r := a.submitCourse(admin, "pub")
	if r.status != 200 || r.body["state"] != "review" || r.body["number"] != 1.0 {
		t.Fatalf("the release: %d %v", r.status, r.body)
	}
	id := int64(r.body["courseId"].(float64))
	_, list := a.courses(admin)
	if len(list) != 1 || list[0]["source"] != "import" || list[0]["status"] != "candidate" || list[0]["title"] != "C" {
		t.Fatalf("the Course list: %v", list)
	}
	d := a.do("GET", fmt.Sprintf("/api/courses/%d/package", id), nil, "Cookie", admin)
	orig, _ := d.body["original"].(map[string]any)
	if d.status != 200 || d.body["source"] != "import" || len(fmt.Sprint(d.body["fingerprint"])) != 64 || orig == nil || orig["sha256"] != sha(zipped) || orig["size"] != float64(len(zipped)) {
		t.Fatalf("the package detail: %d %v", d.status, d.body)
	}
	status, body, h := a.raw("GET", fmt.Sprintf("/api/courses/%d/package/original", id), admin)
	if status != 200 || body != zipped || h.Get("Content-Type") != "application/zip" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("the original download: %d %v", status, h)
	}
	if h.Get("Cache-Control") != "no-store" {
		t.Fatalf("the original download may be cached: %v", h)
	}
	status, body, h = a.raw("GET", fmt.Sprintf("/api/courses/%d/package/effective", id), admin)
	if status != 200 || sha(body) != d.body["zipSha256"] || d.body["zipSize"] != float64(len(body)) || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("the effective download: %d %v", status, h)
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("the draft and its release made %d Ludus calls", n)
	}
}

// sidecar is a course.yml beside a cmi5.zip: a CTF with provenance and one appended Range Unit.
const sidecar = `style: ctf
provenance:
  source: https://publisher.example/c
  publisher: Example Publisher
  retrieved: 2026-12-17
units:
  - kind: range
    key: flag
    title: Find the flag
    blueprint: kali-desktop
    instructions: flag.md
    checks:
      - {key: f, kind: flag, description: The flag, points: 5, answer: secret-canary}
`

// A publisher's ZIP with a Range Unit appended beside it is one composed Course: its publisher AUs and the Range Unit
// are bound by key, two builds of it make the same bytes (internal/catalog holds what those are), and its source holds
// no ZIP.
func TestAComposedImportIsReleasedAsOnePackage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	zipped := publisherZip(t)
	a.writeCourse("pub", map[string]string{"cmi5.zip": zipped, "course.yml": sidecar, "flag.md": "Find it.\n"})
	r := a.submitCourse(admin, "pub")
	if r.status != 200 {
		t.Fatalf("the release: %d %v", r.status, r.body)
	}
	id := int64(r.body["courseId"].(float64))
	_, body, _ := a.raw("GET", fmt.Sprintf("/api/courses/%d/package/effective", id), admin)
	again := a.submitCourse(admin, "pub") // the same content is the same release
	if again.status != 200 || again.body["courseId"] != r.body["courseId"] || again.body["digest"] != r.body["digest"] {
		t.Fatalf("the same content again: %d %v", again.status, again.body)
	}
	d := a.do("GET", fmt.Sprintf("/api/courses/%d/package", id), nil, "Cookie", admin)
	if sha(body) != d.body["zipSha256"] {
		t.Fatalf("the package is not the one the manifest names: %v", d.body)
	}
	var m catalog.Manifest
	mb, _ := json.Marshal(d.body["manifest"])
	json.Unmarshal(mb, &m)
	if len(m.AUs) != 2 || m.AUs[0].Kind != "publisher" || m.AUs[1].Kind != "range" || m.AUs[1].Key != "flag" || m.Provenance == nil || m.Provenance.Publisher != "Example Publisher" {
		t.Fatalf("the manifest: %s", mb)
	}
	fs := a.do("GET", fmt.Sprintf("/api/courses/%d/files", id), nil, "Cookie", admin)
	var paths []string
	for _, x := range fs.body["files"].([]any) {
		paths = append(paths, x.(map[string]any)["path"].(string))
	}
	if strings.Join(paths, ",") != "course.yml,flag.md" {
		t.Fatalf("the source files: %v", paths)
	}
}

// A draft that fails the import checks, or that the builder refuses, is saved with the reason as its problem, and no
// release of it is made: nothing is recorded in the catalog and nobody is called.
func TestAnImportOrCourseThatDoesNotBuildIsRefusedBeforeAnyCall(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("dtd", map[string]string{"cmi5.zip": zipOf(t, map[string]string{
		"cmi5.xml":   "<!DOCTYPE x SYSTEM \"http://127.0.0.1:1/x.dtd\">" + publisherXML,
		"index.html": "<p>hi</p>",
	})})
	notImage := goodCourse()
	notImage["img/map.png"] = "<svg onload=alert(1)>"
	a.writeCourse("notimage", notImage)
	before := len(a.ludus.Calls())
	for folder, want := range map[string]string{"dtd": "DOCTYPE", "notimage": "img/map.png"} {
		msg := a.problem(admin, folder)
		if !strings.Contains(msg, want) {
			t.Fatalf("Check of %s: %q", folder, msg)
		}
		if r := a.submitCourse(admin, folder); r.status != 422 || r.body["error"] != msg {
			t.Fatalf("a release of %s: %d %v, Check said %q", folder, r.status, r.body, msg)
		}
	}
	if _, cs := a.courses(admin); len(cs) != 0 {
		t.Fatalf("a refused Course was recorded: %v", cs)
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("the refusals made %d Ludus calls", n)
	}
}

// An import whose activity opens an address of its own, as cmi5 allows, is taken and read, but never approved: Guildhall
// plays only what a package holds. Nothing asks that address for anything.
func TestAnImportThatOpensAnotherSiteIsNeverApproved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	a.writeCourse("remote", map[string]string{"cmi5.zip": zipOf(t, map[string]string{
		"cmi5.xml": strings.Replace(publisherXML, "<url>index.html</url>", "<url>"+srv.URL+"/au</url>", 1), "index.html": "<p>hi</p>"})})
	id := a.submitFolder(admin, "remote")
	if r := a.approveCourse(admin, id); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "outside the package") {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if hits.Load() != 0 {
		t.Fatal("the address was asked for something")
	}
}

// A release is bound to the revision its maker saw, and an approval to the digest: an edit after it, even to an answer
// only course.yml holds, needs another look, and the refusal records nothing.
func TestAnEditAfterTheReviewNeedsAnotherLook(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	zipped := publisherZip(t)
	a.writeCourse("pub", map[string]string{"cmi5.zip": zipped, "course.yml": sidecar, "flag.md": "Find it.\n"})
	seen := a.upload(admin, "courses/pub").body
	path := fmt.Sprintf("/api/forge/projects/%v/release", seen["projectId"])
	a.writeCourse("pub", map[string]string{"cmi5.zip": zipped, "course.yml": strings.Replace(sidecar, "secret-canary", "other-answer", 1), "flag.md": "Find it.\n"})
	now := a.upload(admin, "courses/pub").body
	for name, body := range map[string]any{"no revision": map[string]any{}, "the revision seen": map[string]any{"base": seen["revision"]}, "one to come": map[string]any{"base": 3}} {
		if r := a.do("POST", path, body, "Cookie", admin); r.status != 409 || r.body["code"] != "moved" {
			t.Fatalf("a release of %s: %d %v", name, r.status, r.body)
		}
	}
	if r := a.do("POST", path, nil, "Cookie", admin); r.status != 400 {
		t.Fatalf("a release with no body: %d %v", r.status, r.body)
	}
	if _, cs := a.courses(admin); len(cs) != 0 {
		t.Fatalf("the refused release recorded %v", cs)
	}
	r := a.do("POST", path, map[string]any{"base": now["revision"]}, "Cookie", admin)
	if r.status != 200 || r.body["number"] != 1.0 {
		t.Fatalf("a release after another look: %d %v", r.status, r.body)
	}
	first := r.body
	if r := a.do("POST", path, map[string]any{"base": now["revision"]}, "Cookie", admin); r.status != 200 || r.body["id"] != first["id"] {
		t.Fatalf("the same release again: %d %v", r.status, r.body)
	}
	// An approval names what its approver was shown.
	a.must(200, a.step(admin, first["id"], "submit", map[string]any{"note": ""}))
	for _, digest := range []any{nil, "", strings.Repeat("0", 64)} {
		if r := a.step(admin, first["id"], "approve", map[string]any{"digest": digest, "reason": "fine"}); r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "not the release you were shown") {
			t.Fatalf("an approval of digest %v: %d %v", digest, r.status, r.body)
		}
	}
	if c := a.courseVersions(admin, "pub"); len(c) != 1 || c[0]["status"] != "candidate" {
		t.Fatalf("after the refused approvals: %v", c)
	}
}

const publisherXML = `<courseStructure xmlns="https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd"><course id="https://publisher.example/c"><title><langstring>C</langstring></title><description><langstring>D</langstring></description></course><au id="https://publisher.example/c/au"><title><langstring>A</langstring></title><description><langstring>B</langstring></description><url>index.html</url></au></courseStructure>`

// publisherZip is a one-AU cmi5 package, the same bytes on every call.
func publisherZip(t *testing.T) string {
	t.Helper()
	return zipOf(t, map[string]string{"cmi5.xml": publisherXML, "index.html": "<p>hi</p>"})
}

// zipOf zips files.
func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		w, err := zw.Create(name)
		checkFixture(t, err)
		_, err = io.WriteString(w, files[name])
		checkFixture(t, err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// What a release froze never changes: a newer revision, and a release of that, leave every download, the manifest and
// the source files of the version byte for byte as they were.
func TestAFrozenVersionKeepsItsBytesWhateverTheProjectDoes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	zipped := publisherZip(t)
	a.writeCourse("pub", map[string]string{"cmi5.zip": zipped, "course.yml": sidecar, "flag.md": "Find it.\n"})
	id := a.submitFolder(admin, "pub")
	read := func() []string {
		var out []string
		for _, p := range []string{"package", "package/original", "package/effective", "files", "files/course.yml", "files/flag.md"} {
			status, body, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/%s", id, p), admin)
			if status != 200 {
				t.Fatalf("%s: %d %s", p, status, body)
			}
			out = append(out, body)
		}
		return out
	}
	before := read()
	other := zipOf(t, map[string]string{"cmi5.xml": strings.Replace(publisherXML, "<langstring>C</langstring>", "<langstring>Changed</langstring>", 1), "index.html": "<p>changed</p>"})
	a.writeCourse("pub", map[string]string{"cmi5.zip": other, "course.yml": strings.Replace(sidecar, "secret-canary", "changed", 1), "flag.md": "Changed.\n"})
	a.must(200, a.upload(admin, "courses/pub"))
	if !slices.Equal(read(), before) {
		t.Fatal("a newer revision changed the frozen version")
	}
	if next := a.submitFolder(admin, "pub"); next == id {
		t.Fatal("the changed Course is the same version")
	}
	if after := read(); !slices.Equal(after, before) || after[1] != zipped {
		t.Fatal("a newer release changed the frozen version")
	}
}

// An Author reads and downloads what staff do of every release, one not published and a Private one too, and nobody's
// results: who takes it, their Attempts and how many it reaches stay with staff. A Trainee gets none of it.
func TestAnAuthorReadsEveryReleaseAndNobodysResults(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("pub", map[string]string{"cmi5.zip": publisherZip(t), "course.yml": sidecar, "flag.md": "Find it.\n"})
	id := a.submitFolder(admin, "pub")
	banner := pngOf(t, 384, 128, color.RGBA{0x4d, 0xa3, 0xff, 0xff})
	a.writeBlueprint("bannered", "debian-13-x64-server-template")
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "bannered", "banner.png"), banner, 0o644))
	a.submit(admin, "bannered")
	_, designs := a.blueprints(admin)
	reads := []string{"/api/courses", "/api/blueprints", fmt.Sprintf("/api/blueprints/%v/banner", designs["bannered"]["id"])}
	for _, p := range []string{"package", "package/original", "package/effective", "files", "files/course.yml", "files/flag.md"} {
		reads = append(reads, fmt.Sprintf("/api/courses/%v/%s", id, p))
	}
	results := []string{"trainees", "trainees/1", "trainees/1/timeline", "report", "reach"}
	roles := map[string]string{"author": a.author("author@example.com"), "instructor": a.addPerson("instructor@example.com", false, true), "trainee": a.addPerson("trainee@example.com", false, false)}
	for role, cookie := range roles {
		for _, p := range reads {
			_, want, _ := a.raw("GET", p, admin)
			status, body, _ := a.raw("GET", p, cookie)
			if role != "trainee" && (status != 200 || body != want) {
				t.Errorf("%s GET %s: %d, or not what an Admin reads", role, p, status)
			} else if role == "trainee" && status != 403 && status != 404 {
				t.Errorf("a Trainee GET %s: %d", p, status)
			}
		}
		for _, p := range results {
			if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/%s", id, p), cookie); (status == 403) != (role != "instructor") {
				t.Errorf("%s GET %s: %d", role, p, status)
			}
		}
	}
}

// Releases of one revision racing each other make exactly one version.
func TestRacingReleasesMakeOneVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("pub", map[string]string{"cmi5.zip": publisherZip(t)})
	up := a.must(200, a.upload(admin, "courses/pub"))
	results := make(chan resp, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			results <- a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", up["projectId"]), map[string]any{"base": up["revision"]}, "Cookie", admin)
		})
	}
	wg.Wait()
	close(results)
	ids := map[any]bool{}
	for r := range results {
		if r.status != 200 || r.body["number"] != 1.0 {
			t.Fatalf("a racing release: %d %v", r.status, r.body)
		}
		ids[r.body["id"]] = true
	}
	if _, cs := a.courses(admin); len(ids) != 1 || len(cs) != 1 {
		t.Fatalf("releases %v, versions %v", ids, cs)
	}
}

// A Course's source is a detail: a project that turns from course.yml into a cmi5.zip and back makes new versions of
// one Course, each replacing the open one before it; going back to earlier content makes a new version, and the same
// content again records nothing.
func TestChangingSourceAndRevertingMakeVersionsOfOneCourse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	authored := map[string]string{"course.yml": "title: Authored\nunits:\n  - kind: page\n    key: intro\n    title: Intro\n    page: intro.md\n", "intro.md": "# Intro\n"}
	var digests, releases []any
	for i, files := range []map[string]string{authored, {"cmi5.zip": publisherZip(t)}, authored, authored} {
		a.writeCourse("c", files)
		r := a.submitCourse(admin, "c")
		if r.status != 200 || r.body["number"] != 1.0 { // none went live, so each is the first to
			t.Fatalf("step %d: %d %v", i, r.status, r.body)
		}
		digests, releases = append(digests, r.body["digest"]), append(releases, r.body["id"])
	}
	if digests[0] != digests[2] || digests[0] == digests[1] {
		t.Fatalf("the digests: %v", digests)
	}
	if releases[0] == releases[2] || releases[2] != releases[3] {
		t.Fatalf("the releases: %v", releases)
	}
	if _, body := a.list(admin, "/api/courses"); len(body) != 3 {
		t.Fatalf("the versions: %v", body)
	}
	var got []string
	for _, v := range a.courseVersions(admin, "c") {
		got = append(got, fmt.Sprintf("%v %v", v["source"], v["status"]))
	}
	slices.Sort(got)
	if strings.Join(got, ", ") != "folder candidate, folder replaced, import replaced" {
		t.Fatalf("the versions: %v", got)
	}
	if p := a.do("GET", "/api/forge", nil, "Cookie", admin); len(sliceOf(p.body["projects"])) != 1 {
		t.Fatalf("the projects: %v", p.body)
	}
}

// An imported Candidate stays private until it is approved, and its package and source are for staff only: a Trainee,
// even with the Course Public, reads none of it, and the lists carry no package bytes.
func TestAnImportedCandidateStaysPrivateAndItsPackageIsForStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	// A package over 3 MiB: a SHA-256 chain, which the deflater cannot shrink, beside the outline.
	noise := make([]byte, 0, 3<<20)
	for block := sha256.Sum256([]byte("noise")); len(noise) < 3<<20; block = sha256.Sum256(block[:]) {
		noise = append(noise, block[:]...)
	}
	big := zipOf(t, map[string]string{"cmi5.xml": strings.Replace(publisherXML, "<langstring>C</langstring>", "<langstring>"+strings.Repeat("R", 200)+"</langstring>", 1), "index.html": "<p>hi</p>", "media/noise.bin": string(noise)})
	if len(big) < 3<<20 {
		t.Fatalf("the package is %d bytes, not over 3 MiB", len(big))
	}
	// v1, authored, Approved and assigned to the Trainee; v2 the imported Candidate.
	a.writeCourse("pub", map[string]string{"course.yml": "title: Pub\nunits:\n  - kind: page\n    key: a\n    title: A\n    page: a.md\n    move_on: NotApplicable\n", "a.md": "# A\n"})
	v1 := a.submitCourse(admin, "pub").body["courseId"]
	if r := a.approveCourse(admin, v1); r.status != 200 {
		t.Fatalf("approve v1: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "pub", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 && r.status != 200 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.writeCourse("pub", map[string]string{"cmi5.zip": big, "course.yml": sidecar, "flag.md": "Find it.\n"})
	id := a.submitFolder(admin, "pub")
	if r := a.do("POST", fmt.Sprintf("/api/courses/%v/visibility", id), map[string]bool{"public": true}, "Cookie", admin); r.status != 204 {
		t.Fatalf("make it Public: %d %v", r.status, r.body)
	}

	for _, path := range []string{"/api/courses", "/api/forge", fmt.Sprintf("/api/forge/projects/%v", a.projectID("courses/pub"))} {
		if status, body, _ := a.raw("GET", path, admin); status != 200 || len(body) > 16<<10 || strings.Contains(body, "manifest") {
			t.Fatalf("%s: %d, %d bytes", path, status, len(body))
		}
	}
	// Still a Candidate: the Trainee takes v1.
	if r := a.learn(trainee, "pub"); r.status != 200 || r.body["id"] != v1 {
		t.Fatalf("the Trainee sees another version than the Approved v1: %d %v", r.status, r.body)
	}
	for _, path := range []string{"package", "package/original", "package/effective", "files"} {
		if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/%s", v1, path), trainee); status != 403 {
			t.Fatalf("the assigned Trainee GET v1 %s: %d", path, status)
		}
	}
	for path, want := range map[string]int{
		"package": 403, "package/original": 403, "package/effective": 403,
		"files": 403, "files/cmi5.zip": 404, "files/course.yml": 404, "files/flag.md": 404,
	} {
		if status, body, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/%s", id, path), trainee); status != want {
			t.Fatalf("a Trainee GET %s: %d %.200s", path, status, body)
		}
		if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/%s", id, path), ""); status != 401 {
			t.Fatalf("signed out GET %s: %d", path, status)
		}
	}
	// To staff: no ZIP in the source files, and nothing served there runs in a browser.
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/cmi5.zip", id), admin); status != 404 {
		t.Fatalf("the ZIP among the source files: %d", status)
	}
	status, _, h := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/flag.md", id), admin)
	if status != 200 || h.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("a source file to staff: %d %v", status, h)
	}
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/package/other", id), admin); status != 404 {
		t.Fatalf("an unknown package file: %d", status)
	}
}

// Two projects with the same files are two Courses, each with the fingerprint of its own build: an appended Range
// Unit's AU id holds the slug.
func TestTwoProjectsWithTheSameFilesEachHaveTheirOwnPackage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	files := map[string]string{"cmi5.zip": publisherZip(t), "course.yml": sidecar, "flag.md": "Find it.\n"}
	prints := map[any]bool{}
	for _, slug := range []string{"alpha", "beta"} {
		a.writeCourse(slug, files)
		d, m := a.packageOf(admin, a.submitFolder(admin, slug))
		if m.Course != slug || !strings.Contains(m.AUs[1].ID, slug) {
			t.Fatalf("the manifest of %s: %+v", slug, m)
		}
		prints[d["fingerprint"]] = true
	}
	if len(prints) != 2 {
		t.Fatalf("two Courses share a fingerprint: %v", prints)
	}
}

// A publisher title longer than a list shows is refused with a short reason, and what the Forge says of it stays small.
func TestALongCourseTitleIsRefusedWithAShortReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	long := strings.Repeat("Rocks ", 200_000)
	a.writeCourse("long", map[string]string{"cmi5.zip": zipOf(t, map[string]string{
		"cmi5.xml": strings.Replace(publisherXML, "<langstring>C</langstring>", "<langstring>"+long+"</langstring>", 1), "index.html": "<p>hi</p>"})})
	a.writeCourse("authored", map[string]string{"course.yml": "title: " + strings.Repeat("x", 201) + "\nunits:\n  - kind: page\n    key: a\n    title: A\n    page: a.md\n", "a.md": "# A\n"})
	// Refused for another reason first: a huge title with an empty objective, and a huge lang on the title.
	a.writeCourse("objective", map[string]string{"course.yml": "title: " + long + "\nobjectives: ['']\nunits:\n  - kind: page\n    key: a\n    title: A\n    page: a.md\n", "a.md": "# A\n"})
	a.writeCourse("lang", map[string]string{"cmi5.zip": zipOf(t, map[string]string{
		"cmi5.xml": strings.Replace(publisherXML, "<langstring>C</langstring>", `<langstring lang="`+strings.Repeat("x", 1<<20)+`">C</langstring>`, 1), "index.html": "<p>hi</p>"})})
	const tooLong = "the Course title is more than one line or longer than 200 characters"
	for slug, want := range map[string]string{"objective": "", "lang": "xxx...\"", "long": tooLong, "authored": tooLong} {
		up := a.must(200, a.upload(admin, "courses/"+slug))
		status, body, _ := a.raw("GET", fmt.Sprintf("/api/forge/projects/%v", up["projectId"]), admin)
		if status != 200 || len(body) > 16<<10 {
			t.Fatalf("the project %s: %d, %d bytes", slug, status, len(body))
		}
		msg := a.problem(admin, slug)
		if msg == "" || len(msg) > 500 || !strings.Contains(msg, want) || slug == "lang" && !strings.Contains(msg, `has lang "xxx`) {
			t.Fatalf("Check of %s: %.600q", slug, msg)
		}
		if r := a.submitCourse(admin, slug); r.status != 422 || len(fmt.Sprint(r.body["error"])) > 500 {
			t.Fatalf("a release of %s: %d %.600v", slug, r.status, r.body)
		}
	}
	if status, body, _ := a.raw("GET", "/api/forge", admin); status != 200 || len(body) > 16<<10 {
		t.Fatalf("the list of projects: %d, %d bytes", status, len(body))
	}
}

// Staff are warned when every AU of a version is satisfied at registration, worked out from the package's effective
// rules at Submit, imports included.
func TestAnAllAutomaticImportWarnsStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	completed := zipOf(t, map[string]string{"cmi5.xml": strings.Replace(publisherXML, `<au id="https://publisher.example/c/au">`, `<au id="https://publisher.example/c/au" moveOn="Completed">`, 1), "index.html": "<p>hi</p>"})
	for slug, files := range map[string]map[string]string{
		"automatic": {"cmi5.zip": publisherZip(t)},
		"completed": {"cmi5.zip": completed},
		"appended":  {"cmi5.zip": publisherZip(t), "course.yml": strings.Replace(sidecar, "style: ctf\n", "", 1), "flag.md": "Find it.\n"},
	} {
		a.writeCourse(slug, files)
		if r := a.submitCourse(admin, slug); r.status != 200 {
			t.Fatalf("Submit %s: %d %v", slug, r.status, r.body)
		}
	}
	for slug, warns := range map[string]bool{"automatic": true, "completed": false, "appended": false} {
		c := a.courseVersions(admin, slug)[0]
		if got := strings.Contains(fmt.Sprint(c["warnings"]), "Every unit is NotApplicable"); got != warns {
			t.Fatalf("%s warns %v: %v", slug, got, c["warnings"])
		}
	}
}
