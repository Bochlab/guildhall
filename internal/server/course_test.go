package server_test

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"os"
	"strings"
	"testing"
)

// problem saves a Course of the content folder as a draft and returns what Check finds wrong in it, empty for nothing.
func (a *app) problem(cookie, folder string) string {
	a.t.Helper()
	return a.problemOf(cookie, "courses/"+folder)
}

// problemOf is problem for any project, "courses/x" or "blueprints/x".
func (a *app) problemOf(cookie, project string) string {
	a.t.Helper()
	up := a.must(200, a.upload(cookie, project))
	var out []string
	for _, x := range sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", up["projectId"]), nil, "Cookie", cookie))["problems"]) {
		p := x.(map[string]any)
		out = append(out, strings.TrimPrefix(fmt.Sprintf("%v: %v", p["path"], p["message"]), ": "))
	}
	return strings.Join(out, "; ")
}

// projectID is the project "courses/x" or "blueprints/x", which must be there.
func (a *app) projectID(project string) int64 {
	a.t.Helper()
	top, slug, _ := strings.Cut(project, "/")
	kind := map[string]string{"courses": "course", "blueprints": "design"}[top]
	var id int64
	if err := a.pool.QueryRowContext(a.t.Context(), "SELECT id FROM projects WHERE kind = $1 AND slug = $2", kind, slug).Scan(&id); err != nil {
		a.t.Fatalf("the project %s: %v", project, err)
	}
	return id
}

// courses lists every submitted Course version.
func (a *app) courses(cookie string) (int, []map[string]any) {
	a.t.Helper()
	return a.list(cookie, "/api/courses")
}

func (a *app) list(cookie, path string) (int, []map[string]any) {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+path, nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var list []map[string]any
	json.NewDecoder(res.Body).Decode(&list)
	return res.StatusCode, list
}

func TestTheStarterCourseIsReleasedAsACandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()

	// Its Range design is not published yet, so it cannot be released, and Check says why.
	if msg := a.problem(admin, "linux-first-steps"); !strings.Contains(msg, "kali-desktop") {
		t.Fatalf("Check before its Range design: %q", msg)
	}
	a.submit(admin, "kali-desktop") // in review is not published
	if r := a.submitCourse(admin, "linux-first-steps"); r.status != 422 || !strings.Contains(r.body["error"].(string), "kali-desktop") {
		t.Fatalf("a release before its Range design: %d %v", r.status, r.body)
	}
	a.approvedKali(admin)
	if msg := a.problem(admin, "linux-first-steps"); msg != "" {
		t.Fatalf("Check: %s", msg)
	}
	r := a.submitCourse(admin, "linux-first-steps")
	if r.status != 200 || r.body["number"] != 1.0 {
		t.Fatalf("a release: %d %v", r.status, r.body)
	}
	_, cs := a.courses(admin)
	if len(cs) != 1 {
		t.Fatalf("Courses: %v", cs)
	}
	c := cs[0]
	if c["id"] != r.body["courseId"] || c["slug"] != "linux-first-steps" || c["version"] != 1.0 || c["status"] != "candidate" ||
		c["submittedBy"] != adminEmail || c["style"] != "course" || c["title"] != "Linux first steps" {
		t.Fatalf("Course: %v", c)
	}
	units := c["units"].([]any)
	page, unit := units[0].(map[string]any), units[1].(map[string]any)
	if len(units) != 2 || page["page"] != "intro.md" || unit["key"] != "find-your-way" || unit["blueprint"] != "kali-desktop" || unit["pass_mark"] != 1.0 ||
		page["kind"] != "page" || page["key"] != "page:intro.md" || page["move_on"] != "NotApplicable" || unit["kind"] != "range" || unit["move_on"] != "Passed" {
		t.Fatalf("units: %v", units)
	}
	checks := unit["checks"].([]any)
	flag, seeded, state := checks[0].(map[string]any), checks[1].(map[string]any), checks[2].(map[string]any)
	if flag["kind"] != "flag" || flag["answer"] != "kali-rolling" || flag["expect"] != "match" || flag["points"] != 10.0 || flag["required"] != false ||
		seeded["kind"] != "seeded_flag" || seeded["path"] != "/root/flag.txt" || seeded["vm"] != "{{ range_id }}-desktop" ||
		state["kind"] != "state" || state["vm"] != "{{ range_id }}-desktop" || state["output"] != "hello" || state["required"] != true {
		t.Fatalf("checks: %v", checks)
	}

	// The same content again makes no new version.
	if r2 := a.submitCourse(admin, "linux-first-steps"); r2.status != 200 || r2.body["id"] != r.body["id"] || r2.body["courseId"] != r.body["courseId"] {
		t.Fatalf("a second release: %d %v", r2.status, r2.body)
	}
	n := 0
	for _, l := range a.logLines("audit") {
		if l["action"] == "forge.release" && l["release"] == r.body["id"] {
			if l["actor"] != adminEmail || l["project"] != r.body["projectId"] || l["number"] != 1.0 || l["digest"] != r.body["digest"] {
				t.Fatalf("audit line: %v", l)
			}
			n++
		}
	}
	if n != 2 {
		t.Fatalf("forge.release audit lines: %d", n)
	}
}

func TestStaffAndAuthorsListCoursesAndOnlyAuthorsMakeThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	author := a.author("author@example.com")
	for who, cookie := range map[string]string{"a Trainee": trainee, "an Instructor": instructor, "an Author": author} {
		list, forge := 403, 403
		if cookie == instructor {
			list = 200
		} else if cookie == author { // who made it and what it holds, for the next one
			list, forge = 200, 200
		}
		if status, _ := a.list(cookie, "/api/courses"); status != list {
			t.Fatalf("%s lists the Courses: %d", who, status)
		}
		if r := a.do("GET", "/api/forge", nil, "Cookie", cookie); r.status != forge {
			t.Fatalf("%s opens the Forge: %d", who, r.status)
		}
		if r := a.submitCourse(cookie, "linux-first-steps"); r.status != forge {
			t.Fatalf("%s makes a release: %d %v", who, r.status, r.body)
		}
	}
	if _, cs := a.courses(admin); len(cs) != 1 || cs[0]["submittedBy"] != "author@example.com" {
		t.Fatalf("Courses: %v", cs)
	}
}

// goodCourse is a Course on the starter's kali-desktop with every kind of Check.
// testPNG is a real PNG: a Course package carries only images whose bytes are what their names say.
var testPNG = func() string {
	b, err := os.ReadFile("../../starter/courses/linux-first-steps/banner.png")
	if err != nil {
		panic(err)
	}
	return string(b)
}()

func goodCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Good
style: ctf
units:
  - page: pages/intro.md
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    pass_mark: 0.5
    checks:
      - {key: fixed, kind: flag, description: A fixed flag, points: 5, answer: abc, expect: no_match}
      - {key: seeded, kind: seeded_flag, description: A seeded flag, points: 5, vm: "{{ range_id }}-desktop", path: /root/flag.txt}
      - {key: state, kind: state, description: A state, points: 5, vm: "{{ range_id }}-desktop", command: "true"}
`,
		"pages/intro.md": "# Intro\n\n![map](../img/map.png)\n",
		"img/map.png":    testPNG,
		"one.md":         "Do it. `![shown as code](nowhere.png)`\n\n```\n![also code](nowhere.png)\n```\n",
	}
}

func TestCourseSubmitRefusesWhatItCannotReadOrTrustWithTheReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)

	a.writeCourse("good", goodCourse())
	if r := a.submitCourse(admin, "good"); r.status != 200 {
		t.Fatalf("the good Course: %d %v", r.status, r.body)
	}

	with := func(old, new string) map[string]string {
		f := goodCourse()
		if !strings.Contains(f["course.yml"], old) {
			t.Fatalf("goodCourse has no %q", old)
		}
		f["course.yml"] = strings.Replace(f["course.yml"], old, new, 1)
		return f
	}
	file := func(p, body string) map[string]string {
		f := goodCourse()
		if body == "" {
			delete(f, p)
		} else {
			f[p] = body
		}
		return f
	}
	again := "  - {key: one, title: Again, blueprint: kali-desktop, instructions: one.md, checks: [{key: k, kind: flag, description: d, points: 1, answer: a}]}\n"

	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no course file":       {map[string]string{"one.md": "x"}, "has no course.yml"},
		"bad YAML":             {with("units:", "units: [\n"), "course.yml"},
		"unknown field":        {with("pass_mark:", "passmark:"), "passmark"},
		"missing page":         {file("pages/intro.md", ""), "pages/intro.md"},
		"missing image":        {file("img/map.png", ""), "img/map.png"},
		"remote image":         {file("one.md", "![x](https://example.com/x.png)"), "https://example.com/x.png"},
		"page outside":         {with("pages/intro.md", "../outside.md"), "outside"},
		"unknown Range design": {with("blueprint: kali-desktop", "blueprint: nope"), "nope"},
		"VM not in it":         {with("-desktop\", command", "-dc01\", command"), "{{ range_id }}-dc01"},
		"duplicate check":      {with("key: seeded", "key: fixed"), "fixed"},
		"duplicate unit":       {func() map[string]string { f := goodCourse(); f["course.yml"] += again; return f }(), "\"one\""},
		"bad kind":             {with("kind: state", "kind: telemetry"), "telemetry"},
		"no answer":            {with("answer: abc", "answer: ''"), "answer"},
		"answer too long":      {with("answer: abc", "answer: "+strings.Repeat("x", 1025)), "the answer is 1025 bytes, and Submit takes at most 1024"},
		"bad expectation":      {with("expect: no_match", "expect: maybe"), "maybe"},
		"relative path":        {with("path: /root/flag.txt", "path: flag.txt"), "not a whole path"},
		"templated path":       {with("path: /root/flag.txt", "path: \"/root/{{ lookup('pipe', 'id') }}\""), "may not hold braces"},
		"bad pass mark":        {with("pass_mark: 0.5", "pass_mark: 2"), "pass_mark"},
		"bad style":            {with("style: ctf", "style: quiz"), "course, ctf, or exam"},
		"NaN pass mark":        {with("pass_mark: 0.5", "pass_mark: .nan"), "pass_mark"},
		"unassessed CTF":       {map[string]string{"course.yml": "title: Pages\nstyle: ctf\nunits:\n  - page: a.md\n", "a.md": "A"}, "add a Range Unit"},
		"reference image":      {file("one.md", "![x][ref]\n\n[ref]: https://example.com/x.png\n"), "![x]"},
		"file over the cap":    {file("img/map.png", strings.Repeat("x", 5<<20)), "img/map.png"},
		"long summary":         {with("pass_mark: 0.5", "pass_mark: 0.5\n    summary: "+strings.Repeat("x", 201)), "summary"},
		"bad minutes":          {with("pass_mark: 0.5", "pass_mark: 0.5\n    minutes: -5"), "minutes"},
		"empty objective":      {with("style: ctf", "style: ctf\nobjectives: [\"\"]"), "objective 1"},
		"objective twice":      {with("style: ctf", "style: ctf\nobjectives: [a, a]"), "repeats"},
		"two-line summary":     {with("pass_mark: 0.5", "pass_mark: 0.5\n    summary: \"a\\nb\""), "more than one line"},
		"empty hint":           {with("answer: abc", "answer: abc, hints: [Look, ' ']"), "hint 2 is empty"},
		"hint twice":           {with("answer: abc", "answer: abc, hints: [Look, Look]"), "hint 2 says what an earlier one does"},
		"long hint":            {with("answer: abc", "answer: abc, hints: ["+strings.Repeat("x", 501)+"]"), "longer than 500"},
		"too many hints":       {with("answer: abc", "answer: abc, hints: [a, b, c, d, e, f]"), "6 hints, more than 5"},
		"long debrief":         {with("pass_mark: 0.5", "pass_mark: 0.5\n    debrief: "+strings.Repeat("x", 8001)), "longer than 8000"},
		"image in a debrief":   {with("pass_mark: 0.5", "pass_mark: 0.5\n    debrief: \"![x](img/map.png)\""), "text only"},
		"debrief on a page":    {with("  - page: pages/intro.md", "  - page: pages/intro.md\n    debrief: no"), "a page has only page and title"},
		"many objectives":      {with("style: ctf", "style: ctf\nobjectives: ["+strings.Repeat("a, ", 12)+"a]"), "at most 12"},
		"summary on a page":    {with("  - page: pages/intro.md", "  - page: pages/intro.md\n    summary: no"), "a page has only page and title"},
	} {
		a.writeCourse("bad", c.files)
		r := a.submitCourse(admin, "bad")
		msg, _ := r.body["error"].(string)
		if r.status != 422 || !strings.Contains(msg, c.want) {
			t.Errorf("%s: want 422 naming %q, got %d %v", name, c.want, r.status, r.body)
		}
		if got := a.problem(admin, "bad"); got != msg {
			t.Errorf("%s: Check says %q, the release %q", name, got, msg)
		}
	}

	// A link anywhere in an upload refuses it (internal/source holds the rest of what an archive may not); a project
	// that is not there is 404.
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	if err := w.WriteHeader(&tar.Header{Name: "courses/bad/course.yml", Mode: 0o644}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteHeader(&tar.Header{Name: "courses/bad/one.md", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if status, body := a.post(admin, "/api/forge/archives", buf.Bytes()); status != 422 || !strings.Contains(string(body), "link") {
		t.Fatalf("a link: %d %s", status, body)
	}
	if r := a.do("POST", "/api/forge/projects/999/release", map[string]any{"base": 1}, "Cookie", admin); r.status != 404 {
		t.Fatalf("no such project: %d %v", r.status, r.body)
	}
	if _, cs := a.courses(admin); len(cs) != 1 {
		t.Fatalf("a refused release recorded something: %v", cs)
	}
}

func TestAnEditAfterAReleaseChangesNothingAndTheNextReleaseIsTheNextVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	better := goodCourse()
	better["course.yml"] = strings.Replace(better["course.yml"], "title: Good", "title: Better", 1)
	for i, files := range []map[string]string{goodCourse(), better, goodCourse()} { // back to the first content is a new version
		a.writeCourse("good", files)
		a.must(200, a.upload(admin, "courses/good"))
		if _, cs := a.courses(admin); len(cs) != i || i > 0 && a.courseVersions(admin, "good")[i-1]["title"] != []string{"Good", "Better"}[i-1] {
			t.Fatalf("after edit %d: %v", i+1, cs)
		}
		r := a.submitCourse(admin, "good")
		if r.status != 200 || r.body["number"] != float64(i+1) {
			t.Fatalf("release %d: %d %v", i+1, r.status, r.body)
		}
		if r := a.approve(admin, r.body["id"], ""); r.status != 200 {
			t.Fatalf("publish %d: %d %v", i+1, r.status, r.body)
		}
	}
}

func TestTheInstructionsExplainCoursesAndListTheApprovedBlueprintsWithTheirVMs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	a.testDeploy(admin, bs["kali-desktop"]["id"])
	if r := a.approveBlueprint(admin, bs["kali-desktop"]["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	agents := a.instructions(admin)
	for _, want := range []string{"courses/<id>/course.yml", "pass_mark", "seeded_flag", "no_match", "required", "hints", "debrief", "kind: knowledge_check", "kind: quiz", "move_on", "captions:", "transcript:", "weight:", "- kali-desktop (Kali desktop), VMs: `{{ range_id }}-desktop`\n",
		"A Check needs the Range", "No other VM's login is ever shown"} {
		if !strings.Contains(agents, want) {
			t.Fatalf("the instructions lack %q:\n%s", want, agents)
		}
	}
	if strings.Contains(agents, "ad-basic") { // a Candidate is not listed
		t.Fatalf("the instructions list a Candidate Range design:\n%s", agents)
	}
}

// courseVersions returns every version of one Course, oldest first.
func (a *app) courseVersions(cookie, slug string) []map[string]any {
	a.t.Helper()
	_, cs := a.courses(cookie)
	var out []map[string]any
	for _, c := range cs {
		if c["slug"] == slug {
			out = append(out, c)
		}
	}
	return out
}

// approvedKali approves the starter's kali-desktop, which goodCourse launches.
func (a *app) approvedKali(cookie string) {
	a.t.Helper()
	bs := a.submitted(cookie)
	a.testDeploy(cookie, bs["kali-desktop"]["id"])
	if r := a.approveBlueprint(cookie, bs["kali-desktop"]["id"], "E"); r.status != 200 {
		a.t.Fatalf("approve kali-desktop: %d %v", r.status, r.body)
	}
	a.installAll(cookie)
}

// A Course can only be released once the Range designs it launches are published, and only an Author or an Admin approves
// it, once.
func TestACourseIsApprovedOnlyOnceEachRangeUnitsDesignIsPublished(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	author, other := a.author("author@example.com"), a.author("other@example.com")
	kali := a.submitted(admin)["kali-desktop"]
	a.writeCourse("good", goodCourse())
	if r := a.submitCourse(author, "good"); r.status != 422 || !strings.Contains(fmt.Sprint(r.body["error"]), "kali-desktop") {
		t.Fatalf("a release before its Range design is published: %d %v", r.status, r.body)
	}
	if cs := a.courseVersions(admin, "good"); len(cs) != 0 {
		t.Fatalf("the refused release left %v", cs)
	}
	if r := a.approveBlueprint(admin, kali["id"], "E"); r.status != 200 {
		t.Fatalf("publish the design: %d %v", r.status, r.body)
	}
	id := a.submitCourse(author, "good").body["courseId"]
	if c := a.courseVersions(admin, "good")[0]; len(c["blocks"].([]any)) != 0 {
		t.Fatalf("blocks after the design is published: %v", c["blocks"])
	}
	for who, cookie := range map[string]string{"a Trainee": trainee, "an Instructor": instructor} {
		if r := a.approveCourse(cookie, id); r.status != 403 {
			t.Fatalf("%s approves: %d %v", who, r.status, r.body)
		}
	}
	a.secondPerson(true)
	if r := a.approveCourse(author, id); r.status != 403 {
		t.Fatalf("its maker approves: %d %v", r.status, r.body)
	}
	if r := a.approveCourse(other, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	if c := a.courseVersions(admin, "good")[0]; c["status"] != "approved" {
		t.Fatalf("after approval: %v", c)
	}
	if r := a.approveCourse(admin, id); r.status != 409 {
		t.Fatalf("approve twice: %d %v", r.status, r.body)
	}
	if r := a.step(admin, 999999, "approve", map[string]any{"digest": "x"}); r.status != 404 {
		t.Fatalf("approve a missing release: %d %v", r.status, r.body)
	}
	rel, n := float64(a.releaseOf("course_id", id)), 0
	for _, l := range a.auditOf("forge.approve") {
		if l["release"] == rel {
			if l["actor"] != "other@example.com" || l["number"] != 1.0 || l["digest"] != a.release(admin, rel)["digest"] {
				t.Fatalf("audit line: %v", l)
			}
			n++
		}
	}
	if n != 1 {
		t.Fatalf("forge.approve audit lines: %d", n)
	}
}

func TestANewApprovedCourseVersionReplacesTheLastAndKeepsItUnchanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	v1 := a.submitCourse(admin, "good").body["courseId"]
	if r := a.approveCourse(admin, v1); r.status != 200 {
		t.Fatalf("approve v1: %d %v", r.status, r.body)
	}
	f := goodCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "answer: abc", "answer: xyz", 1)
	f["pages/intro.md"] = "# Intro, again\n\n![map](../img/map.png)\n"
	a.writeCourse("good", f)
	v2 := a.submitCourse(admin, "good").body["courseId"]

	// Staff read every file of each version, and the live one keeps its own.
	read := func(id any) map[string]string {
		return filesOf(a.must(200, a.do("GET", fmt.Sprintf("/api/courses/%v/files", id), nil, "Cookie", admin))["files"])
	}
	now, before := read(v2), read(v1)
	if !strings.Contains(now["course.yml"], "answer: xyz") || !strings.Contains(before["course.yml"], "answer: abc") ||
		!strings.HasPrefix(now["pages/intro.md"], "# Intro, again") || before["pages/intro.md"] == now["pages/intro.md"] || now["one.md"] == "" {
		t.Fatalf("files: %v / %v", now, before)
	}
	// An image is served as stored, to staff only.
	trainee := a.addPerson("trainee@example.com", false, false)
	if status, body, h := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/img/map.png", v2), admin); status != 200 || body != testPNG ||
		h.Get("Content-Type") != "image/png" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("image: %d %q %v", status, body, h)
	}
	for path, cookie := range map[string]string{"img/map.png": trainee, "img/none.png": admin, "../course.yml": admin} {
		if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files/%s", v2, path), cookie); status == 200 {
			t.Fatalf("%s: %d", path, status)
		}
	}
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/files", v2), trainee); status != 403 {
		t.Fatalf("a Trainee reads the files: %d", status)
	}

	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	vs := a.courseVersions(admin, "good")
	if vs[0]["status"] != "replaced" || vs[1]["status"] != "approved" {
		t.Fatalf("after v2: %v %v", vs[0]["status"], vs[1]["status"])
	}
	if !strings.Contains(fmt.Sprint(vs[0]["units"]), "abc") {
		t.Fatalf("v1 changed: %v", vs[0])
	}
	if r := a.do("GET", fmt.Sprintf("/api/courses/%v/files", v1), nil, "Cookie", admin); !strings.Contains(filesOf(r.body["files"])["course.yml"], "answer: abc") {
		t.Fatalf("v1 files: %v", r.body)
	}
	if l := a.auditOf("forge.approve"); l[len(l)-1]["release"] != float64(a.releaseOf("course_id", v2)) || l[len(l)-1]["number"] != 2.0 {
		t.Fatalf("audit: %v", l)
	}
}

func TestRetiringACourseKeepsItsVersions(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	id := a.submitCourse(admin, "good").body["courseId"]
	path := fmt.Sprintf("/api/courses/%v/retire", id)
	if r := a.do("POST", path, nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("retire a Candidate: %d %v", r.status, r.body)
	}
	a.approveCourse(admin, id)
	if r := a.do("POST", path, nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee retires: %d", r.status)
	}
	if r := a.do("POST", path, nil, "Cookie", admin); r.status != 204 {
		t.Fatalf("retire: %d %v", r.status, r.body)
	}
	if vs := a.courseVersions(admin, "good"); len(vs) != 1 || vs[0]["status"] != "retired" || vs[0]["title"] != "Good" {
		t.Fatalf("after retire: %v", vs)
	}
	if r := a.do("POST", path, nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("retire twice: %d", r.status)
	}
	if r := a.do("POST", "/api/courses/999999/retire", nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("retire a missing Course: %d", r.status)
	}
	if l := a.logLines("audit"); l[len(l)-1]["action"] != "catalog.retire_course" || l[len(l)-1]["slug"] != "good" || l[len(l)-1]["version"] != 1.0 {
		t.Fatalf("audit: %v", l[len(l)-1])
	}
}

func TestAnOlderCourseCandidateIsReplacedAndCannotBeApproved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.writeCourse("good", goodCourse())
	v1 := a.submitCourse(admin, "good").body["courseId"]
	f := goodCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: Good", "title: Better", 1)
	a.writeCourse("good", f)
	v2 := a.submitCourse(admin, "good").body["courseId"]
	if r := a.approveCourse(admin, v1); r.status != 409 || !strings.Contains(r.body["error"].(string), "is replaced") {
		t.Fatalf("approve the older Candidate: %d %v", r.status, r.body)
	}
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve the latest: %d %v", r.status, r.body)
	}
}

// A Course holds the exact Range design it was released with, so a design's new version without the VM its Checks name
// changes nothing of it: its people still launch the old one. The Course's own next release is refused, saying why.
func TestADesignThatDropsAVMNeverBreaksAPublishedCourse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	old := a.publishedDesign(admin, "kali-desktop")["id"]
	a.publicCourse(admin, "good", goodCourse())

	rename := func(s string) string { return strings.ReplaceAll(s, "}}-desktop\"", "}}-kali\"") }
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/range-config.yml": rename, "blueprints/kali-desktop/guildhall.yml": rename})
	if r := a.approve(admin, a.submit(admin, "kali-desktop").body["id"], "E"); r.status != 200 {
		t.Fatalf("publish the new design: %d %v", r.status, r.body)
	}
	if now := a.publishedDesign(admin, "kali-desktop")["id"]; now == old {
		t.Fatal("the design did not change")
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	if u := unitByKey(a.learn(trainee, "good").body, "one"); u["blueprint"].(map[string]any)["id"] != old {
		t.Fatalf("the Course launches another design: %v", u)
	}
	if r := a.launchUnit(trainee, "good", "one"); r.status != 202 && r.status != 201 {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	if msg := a.problem(admin, "good"); !strings.Contains(msg, "{{ range_id }}-desktop") {
		t.Fatalf("Check of the Course now: %q", msg)
	}
}

// publishedDesign is the live version of a Range design.
func (a *app) publishedDesign(cookie, slug string) map[string]any {
	a.t.Helper()
	for _, b := range a.blueprintVersions(cookie, slug) {
		if b["status"] == "approved" {
			return b
		}
	}
	a.t.Fatalf("%s has no live version", slug)
	return nil
}

func TestACourseFolderMayBringItsOwnBanner(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	banner := pngOf(t, 384, 128, color.RGBA{0x8f, 0x6d, 0xff, 0xff})
	f := goodCourse()
	f["banner.png"] = string(banner)
	a.writeCourse("bannered", f)
	a.writeCourse("plain", goodCourse())
	ids := map[string]any{}
	for _, slug := range []string{"bannered", "plain"} {
		ids[slug] = a.submitCourse(admin, slug).body["courseId"]
		if r := a.approveCourse(admin, ids[slug]); r.status != 200 {
			t.Fatalf("approve %s: %d %v", slug, r.status, r.body)
		}
	}
	_, cs := a.list(admin, "/api/learn/courses")
	got := map[string]any{}
	for _, c := range cs {
		got[c["slug"].(string)] = c["banner"]
	}
	if got["bannered"] != true || got["plain"] != false {
		t.Fatalf("banner flags: %v", got)
	}
	path := fmt.Sprintf("/api/courses/%v/files/banner.png", ids["bannered"])
	if status, body, h := a.raw("GET", path, admin); status != 200 || h.Get("Content-Type") != "image/png" || body != string(banner) {
		t.Fatalf("banner: %d %q, %d bytes", status, h.Get("Content-Type"), len(body))
	}

	// What is not a PNG, or too big to be a banner, is refused with the reason, as for a Blueprint.
	for name, b := range map[string][]byte{"not a PNG": []byte("not a picture"), "too big": pngOf(t, 4000, 4000, color.Black)} {
		f["banner.png"] = string(b)
		a.writeCourse("bannered", f)
		if r := a.submitCourse(admin, "bannered"); r.status != 422 || !strings.Contains(fmt.Sprint(r.body["error"]), "banner.png") {
			t.Errorf("%s: %d %v", name, r.status, r.body)
		}
	}
}

func TestACoursesPageShowsItsObjectivesAndEachRangeUnitsSummaryTimeAndPassMark(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	f := goodCourse()
	f["course.yml"] = strings.Replace(f["course.yml"], "style: ctf", "style: ctf\nobjectives:\n  - \" Read a flag \"\n  - Check a state", 1)
	f["course.yml"] = strings.Replace(f["course.yml"], "pass_mark: 0.5", "pass_mark: 0.5\n    summary: Find two flags.\n    minutes: 25", 1)
	a.writeCourse("good", f)
	id := a.submitCourse(admin, "good").body["courseId"]
	if r := a.approveCourse(admin, id); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	r := a.do("GET", "/api/learn/courses/good", nil, "Cookie", admin)
	if r.status != 200 {
		t.Fatalf("learn: %d %v", r.status, r.body)
	}
	if got := fmt.Sprint(r.body["objectives"]); got != "[Read a flag Check a state]" || r.body["minutes"] != 25.0 {
		t.Fatalf("objectives %v, minutes %v", r.body["objectives"], r.body["minutes"])
	}
	u := r.body["units"].([]any)[1].(map[string]any)
	if u["summary"] != "Find two flags." || u["minutes"] != 25.0 || u["passMark"] != 0.5 {
		t.Fatalf("unit: summary %v, minutes %v, passMark %v", u["summary"], u["minutes"], u["passMark"])
	}
	// Staff see the objectives in review too.
	if c := a.courseVersions(admin, "good")[0]; fmt.Sprint(c["objectives"]) != "[Read a flag Check a state]" {
		t.Fatalf("review objectives: %v", c["objectives"])
	}
}
