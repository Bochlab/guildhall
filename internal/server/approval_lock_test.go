package server_test

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// geologyXML is a publisher's cmi5.xml in the shape of a real multi-AU Course: nested blocks, URLs with a space and a
// query, a mastery score.
const geologyXML = `<?xml version="1.0" encoding="utf-8"?>
<courseStructure xmlns="https://w3id.org/xapi/profiles/cmi5/v1/CourseStructure.xsd">
  <course id="https://publisher.example/geology">
    <title><langstring lang="en-US">Introduction to Geology</langstring></title>
    <description><langstring lang="en-US">Rocks</langstring></description>
  </course>
  <block id="https://publisher.example/geology/block/intro">
    <title><langstring lang="en-US">Intro</langstring></title>
    <description><langstring lang="en-US">The start</langstring></description>
    <au id="https://publisher.example/geology/au/how" moveOn="Completed" launchMethod="OwnWindow">
      <title><langstring lang="en-US">How rocks form</langstring></title>
      <description><langstring lang="en-US">Watch</langstring></description>
      <url>lesson one/index.html?section=1&amp;mode=framed</url>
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
</courseStructure>
`

// geologyZip is a publisher's ZIP of geologyXML with its launch files and a shared script.
func geologyZip(t *testing.T) string {
	t.Helper()
	return zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<script src=../shared/player.js></script>",
		"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(1)"})
}

// packageOf is the package detail of version id, with its manifest decoded.
func (a *app) packageOf(cookie string, id int64) (map[string]any, catalog.Manifest) {
	a.t.Helper()
	d := a.do("GET", fmt.Sprintf("/api/courses/%d/package", id), nil, "Cookie", cookie)
	if d.status != 200 {
		a.t.Fatalf("package of %d: %d %v", id, d.status, d.body)
	}
	var m catalog.Manifest
	mb, _ := json.Marshal(d.body["manifest"])
	json.Unmarshal(mb, &m)
	return d.body, m
}

// Only an Admin approves, retires and sets the Visibility of a Course. An imported Course starts Private, reaches
// only those it is assigned to, and nothing of it reaches Ludus.
func TestOnlyAnAdminApprovesAndTheCourseStartsPrivate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.writeCourse("geo", map[string]string{"cmi5.zip": geologyZip(t)})
	id := a.submitFolder(admin, "geo")
	if c := a.courseVersions(admin, "geo")[0]; len(c["blocks"].([]any)) != 0 {
		t.Fatalf("an imported Candidate is blocked: %v", c["blocks"])
	}
	before := len(a.ludus.Calls())
	for _, who := range []string{trainee, instructor} {
		for _, r := range []resp{
			a.approveCourse(who, id),
			a.do("POST", fmt.Sprintf("/api/courses/%d/visibility", id), map[string]bool{"public": true}, "Cookie", who),
		} {
			if r.status != 403 {
				t.Fatalf("a non-Admin approves or sets Visibility: %d %v", r.status, r.body)
			}
		}
	}

	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	c := a.courseVersions(admin, "geo")[0]
	if c["status"] != "approved" || c["public"] != false {
		t.Fatalf("after Approval: %v", c)
	}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%d/retire", id), nil, "Cookie", instructor); r.status != 403 {
		t.Fatalf("an Instructor retires: %d %v", r.status, r.body)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("a Private Course reaches an unassigned Trainee: %v", cs)
	}
	if r := a.assign(instructor, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); len(cs) != 1 || cs[0]["slug"] != "geo" {
		t.Fatalf("the assigned Trainee's Courses: %v", cs)
	}
	if _, cs := a.list(other, "/api/learn/courses"); len(cs) != 0 {
		t.Fatalf("another Trainee's Courses: %v", cs)
	}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%d/retire", id), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("an Admin retires: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Calls()) - before; n != 0 {
		t.Fatalf("Approval made %d Ludus calls", n)
	}
}

// geoV1Approved approves the geology import as v1, assigns it to the Trainee, and writes a changed v2 into its folder,
// submitted; it returns v1's and v2's IDs.
func (a *app) geoV1Approved(admin, trainee string) (int64, int64) {
	a.t.Helper()
	a.writeCourse("geo", map[string]string{"cmi5.zip": geologyZip(a.t)})
	v1 := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, v1); r.status != 200 {
		a.t.Fatalf("approve v1: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
		a.t.Fatalf("assign: %d %v", r.status, r.body)
	}
	z := zipOf(a.t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>new</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(2)"})
	a.writeCourse("geo", map[string]string{"cmi5.zip": z})
	return v1, a.submitFolder(admin, "geo")
}

// A release that replaces v2 while v2's approval waits for its turn to write wins: the approval is refused in its
// transaction and v1 stays. One made while a release goes live waits for it: v3 is live, then v4 is the open one.
func TestAConcurrentReplacementIsSeenUnderTheLock(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	v1, v2 := a.geoV1Approved(admin, trainee)

	reached, release := a.holdQuery("turn")
	done := make(chan resp)
	go func() { done <- a.approveCourse(admin, v2) }()
	<-reached
	a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>v3</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(3)"})})
	v3 := a.submitFolder(admin, "geo")
	release()
	if r := <-done; r.status != 409 || !strings.Contains(r.body["error"].(string), "is replaced, not in review") {
		t.Fatalf("approve the replaced v2: %d %v", r.status, r.body)
	}
	is := func(when string, want map[int64]string) {
		t.Helper()
		got := map[int64]string{}
		for _, v := range a.courseVersions(admin, "geo") {
			got[int64(v["id"].(float64))] = v["status"].(string)
		}
		if !maps.Equal(got, want) {
			t.Fatalf("the versions %s: %v, want %v", when, got, want)
		}
	}
	is("after the refusal", map[int64]string{v1: "approved", v2: "replaced", v3: "candidate"})

	// Now v3 goes live while v4 is released.
	reached, release = a.holdQuery("ReplaceLiveCourse")
	go func() { done <- a.approveCourse(admin, v3) }()
	<-reached
	submitted := make(chan int64)
	a.writeCourse("geo", map[string]string{"cmi5.zip": geologyZip(t)})
	go func() {
		submitted <- a.submitFolder(admin, "geo")
	}()
	select {
	case <-submitted:
		t.Fatal("the release did not wait for the one going live")
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if r := <-done; r.status != 200 {
		t.Fatalf("approve v3: %d %v", r.status, r.body)
	}
	v4 := <-submitted
	is("at the end", map[int64]string{v1: "replaced", v2: "replaced", v3: "approved", v4: "candidate"})
}

// A Blueprint retired while an Approval waits for its turn to write: the Approval checks the blocks again in its
// transaction and is refused.
func TestABlueprintRetiredDuringApprovalBlocksIt(t *testing.T) {
	t.Parallel()
	a := noSweepApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	id := a.submitFolder(admin, "good")
	kali := a.blueprintVersions(admin, "kali-desktop")
	reached, release := a.holdQuery("turn")
	done := make(chan resp)
	go func() { done <- a.approveCourse(admin, id) }()
	<-reached
	if r := a.do("POST", fmt.Sprintf("/api/blueprints/%v/retire", kali[len(kali)-1]["id"]), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire kali-desktop: %d %v", r.status, r.body)
	}
	release()
	if r := <-done; r.status != 409 || !strings.Contains(r.body["error"].(string), "kali-desktop") {
		t.Fatalf("approve after its Range design was retired: %d %v", r.status, r.body)
	}
	if c := a.courseVersions(admin, "good")[0]; c["status"] != "candidate" {
		t.Fatalf("the Course: %v", c)
	}
}

// While a Course's Approval writes, retiring a Blueprint it launches waits for the Approval to commit.
func TestABlueprintRetirementWaitsForACourseApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	id := a.submitFolder(admin, "good")
	kali := a.blueprintVersions(admin, "kali-desktop")
	reached, release := a.holdQuery("ReplaceLiveCourse")
	done := make(chan resp)
	go func() { done <- a.approveCourse(admin, id) }()
	<-reached
	retired := make(chan resp)
	go func() {
		retired <- a.do("POST", fmt.Sprintf("/api/blueprints/%v/retire", kali[len(kali)-1]["id"]), nil, "Cookie", admin)
	}()
	select {
	case r := <-retired:
		t.Fatalf("the retirement did not wait for the Approval: %d %v", r.status, r.body)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if r := <-done; r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if r := <-retired; r.status != 204 {
		t.Fatalf("retire after the Approval: %d %v", r.status, r.body)
	}
}

// An undated Assignment made while an Exam's Approval writes waits for it, and is then refused: an
// Exam is never left with an Assignment without days.
func TestAnUndatedAssignmentWaitsForAnExamsApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.writeCourse("x", examCourse())
	exam := a.submitFolder(admin, "x")
	reached, release := a.holdQuery("ReplaceLiveCourse")
	done := make(chan resp)
	go func() { done <- a.approveCourse(admin, exam) }()
	<-reached
	assigned := make(chan resp)
	go func() {
		assigned <- a.assign(admin, map[string]any{"kind": "course", "slug": "x", "personIds": []any{a.personID(admin, "trainee@example.com")}})
	}()
	select {
	case r := <-assigned:
		t.Fatalf("the Assignment did not wait for the Approval: %d %v", r.status, r.body)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if r := <-done; r.status != 200 {
		t.Fatalf("approve the Exam: %d %v", r.status, r.body)
	}
	if r := <-assigned; r.status != 400 && r.status != 422 && r.status != 409 || !strings.Contains(fmt.Sprint(r.body), "open and close day") {
		t.Fatalf("an undated Assignment of an Exam: %d %v", r.status, r.body)
	}
}

// withFile is ZIP z with one file more.
func withFile(t *testing.T, z, name, body string) string {
	t.Helper()
	zr, err := zip.NewReader(strings.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{name: body}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	return zipOf(t, files)
}

// An Admin cannot approve a Candidate replaced by a newer Submit, the Approved version again, a retired or a missing one; and a broken ZIP is not submitted.
func TestApproveRefusesWhatIsNoFrozenCandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("old", map[string]string{"cmi5.zip": geologyZip(t)})
	replaced := a.submitFolder(admin, "old")
	a.writeCourse("old", map[string]string{"cmi5.zip": withFile(t, geologyZip(t), "more.html", "<p>more</p>")})
	a.submitFolder(admin, "old")
	a.writeCourse("geo", map[string]string{"cmi5.zip": geologyZip(t)})
	approved := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, approved); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.writeCourse("gone", map[string]string{"cmi5.zip": withFile(t, geologyZip(t), "gone.html", "<p>gone</p>")})
	retired := a.submitFolder(admin, "gone")
	if r := a.approveCourse(admin, retired); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if r := a.do("POST", fmt.Sprintf("/api/courses/%d/retire", retired), nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	status := map[int64]string{}
	_, cs := a.courses(admin)
	for _, c := range cs {
		status[int64(c["id"].(float64))] = c["status"].(string)
	}
	if status[replaced] != "replaced" || status[approved] != "approved" || status[retired] != "retired" {
		t.Fatalf("the fixtures: %v", status)
	}
	for what, c := range map[string]struct {
		id   int64
		want string
	}{"replaced": {replaced, "is replaced"}, "approved": {approved, ""}, "retired": {retired, ""}} {
		if r := a.approveCourse(admin, c.id); r.status/100 != 4 || !strings.Contains(fmt.Sprint(r.body["error"]), c.want) {
			t.Fatalf("%s: %d %v", what, r.status, r.body)
		}
	}
	if r := a.step(admin, 1000, "approve", map[string]any{"digest": "x"}); r.status != 404 {
		t.Fatalf("a missing release: %d %v", r.status, r.body)
	}
	a.writeCourse("bad", map[string]string{"cmi5.zip": "not a zip"})
	if r := a.submitCourse(admin, "bad"); r.status/100 != 4 {
		t.Fatalf("submit a broken ZIP: %d %v", r.status, r.body)
	}
}

// A Course made Public while an Exam's Approval writes waits for it, and is then refused: an
// Approved Exam is never Public. Made Public first, it blocks the Exam's Approval instead.
func TestVisibilityWaitsForAnExamsApproval(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("x", examCourse())
	exam := a.submitFolder(admin, "x")
	reached, release := a.holdQuery("ReplaceLiveCourse")
	done := make(chan resp)
	go func() { done <- a.approveCourse(admin, exam) }()
	<-reached
	public := make(chan resp)
	go func() { public <- a.setVisibility(admin, exam, true) }()
	select {
	case r := <-public:
		t.Fatalf("Visibility did not wait for the Approval: %d %v", r.status, r.body)
	case <-time.After(300 * time.Millisecond):
	}
	release()
	if r := <-done; r.status != 200 {
		t.Fatalf("approve the Exam: %d %v", r.status, r.body)
	}
	if r := <-public; r.status != 409 {
		t.Fatalf("make the Course Public after its Exam was approved: %d %v", r.status, r.body)
	}
	for _, c := range a.courseVersions(admin, "x") {
		if c["public"] != false {
			t.Fatalf("a version is Public: %v", c)
		}
	}

	// The other order: Public first, then the Exam's Approval is refused.
	a.writeCourse("y", examCourse())
	y := a.submitFolder(admin, "y")
	if r := a.setVisibility(admin, y, true); r.status != 204 {
		t.Fatalf("make y Public: %d %v", r.status, r.body)
	}
	if r := a.approveCourse(admin, y); r.status != 409 || !strings.Contains(r.body["error"].(string), "Private") {
		t.Fatalf("approve an Exam of a Public Course: %d %v", r.status, r.body)
	}
}
