package server_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
)

// builtPackage is the package a Course version's release built, as Guildhall stored it.
func (a *app) builtPackage(id int64) catalog.Package {
	a.t.Helper()
	q := db.New(a.pool)
	p, err1 := q.GetCoursePackage(a.t.Context(), id)
	z, err2 := q.GetCoursePackageZip(a.t.Context(), id)
	out := catalog.Package{Zip: z}
	if err := errors.Join(err1, err2, json.Unmarshal(p.Manifest, &out.Manifest)); err != nil {
		a.t.Fatal(err)
	}
	return out
}

// A release's package is built once: the same files build the same bytes again, and a later revision and
// release of the project leave it as it is.
func TestACourseVersionKeepsThePackageItsReleaseBuilt(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	files := mixedCourse()
	// The start of a real MP4 and MP3: a package carries only audio and video that are what their names say.
	files["media/demo.mp4"] = "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom\x00\x00\x00\x08free"
	files["media/talk.mp3"] = "ID3\x04\x00\x00\x00\x00\x00\x00\xff\xfb\x90\x64\x00"
	a.writeCourse("mixed", files)
	id := a.submitFolder(admin, "mixed")
	saved := a.builtPackage(id)
	if want, _ := a.packageOf(admin, id); want["fingerprint"] != saved.Manifest.Fingerprint || sha(string(saved.Zip)) != saved.Manifest.ZipSHA256 {
		t.Fatalf("the stored package: %+v", saved.Manifest)
	}
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "courses/mixed/intro.md"), []byte("# Changed\n"), 0o644))
	other := a.submitFolder(admin, "mixed")
	if !bytes.Equal(a.builtPackage(id).Zip, saved.Zip) {
		t.Fatal("a newer release changed the older one's package")
	}
	a.writeCourse("mixed", files) // the first content once more: another version, the same bytes
	back := a.submitFolder(admin, "mixed")
	same := a.builtPackage(back)
	if back == id || back == other || !bytes.Equal(same.Zip, saved.Zip) || same.Manifest.Fingerprint != saved.Manifest.Fingerprint {
		t.Fatalf("the same files build another package: %+v, %+v", same.Manifest, saved.Manifest)
	}
}

// The instructions an agent reads list each published Range design with its VMs, and none in review.
func TestTheInstructionsListEachPublishedRangeDesign(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	if got := a.instructions(admin); strings.Contains(got, "- kali-desktop") || strings.Contains(got, "- ad-basic") {
		t.Fatalf("a design in review is listed: %s", got)
	}
	if r := a.approveBlueprint(admin, bs["kali-desktop"]["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if got := a.instructions(admin); strings.Count(got, kaliListed) != 1 || strings.Contains(got, "- ad-basic") {
		t.Fatalf("the published designs: %s", got)
	}
	// Another design's newer version of a role it uses takes the older one's place on Ludus: it is still listed, once.
	if r := a.install(admin, a.newXrdpVersionElsewhere(admin, "Two")["id"]); r.status != 204 {
		t.Fatalf("install the newer version: %d %v", r.status, r.body)
	}
	if v1 := a.dependencyRows(admin, "role", "guildhall_xrdp")[0]; v1["status"] != "replaced" {
		t.Fatalf("v1: %v", v1)
	}
	if got := a.instructions(admin); strings.Count(got, kaliListed) != 1 {
		t.Fatalf("after the replacement: %s", got)
	}
}

const kaliListed = "- kali-desktop (Kali desktop), VMs: `{{ range_id }}-desktop`\n"

// instructions is what an agent reads before it writes content for this Guildhall.
func (a *app) instructions(cookie string) string {
	a.t.Helper()
	status, body, h := a.raw("GET", "/api/forge/instructions", cookie)
	if status != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/markdown") {
		a.t.Fatalf("the instructions: %d %v", status, h)
	}
	return body
}
