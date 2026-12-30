package server_test

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/source"
)

// readyMade is the ready-made content as the page has it, and the state of each project by its folder's name.
func (a *app) readyMade(cookie string) (body map[string]any, state map[string]string) {
	a.t.Helper()
	body, state = a.must(200, a.do("GET", "/api/forge/ready", nil, "Cookie", cookie)), map[string]string{}
	for _, x := range sliceOf(body["items"]) {
		it := x.(map[string]any)
		state[it["slug"].(string)] = it["state"].(string)
	}
	return body, state
}

func (a *app) publishReadyMade(cookie string, digest any) resp {
	a.t.Helper()
	return a.do("POST", "/api/forge/ready", map[string]any{"digest": digest}, "Cookie", cookie)
}

// buildTemplates has the fake Ludus hold every template built.
func (a *app) buildTemplates() {
	for _, name := range []string{"debian-13-x64-server-template", "kali-x64-desktop-template", "win11-22h2-x64-enterprise-template", "win2022-server-x64-template"} {
		a.ludus.FinishBuild(name)
	}
}

// projectsBySlug is the Forge's list.
func (a *app) projectsBySlug(cookie string) map[string]map[string]any {
	a.t.Helper()
	out := map[string]map[string]any{}
	for _, x := range sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", cookie))["projects"]) {
		p := x.(map[string]any)
		out[p["slug"].(string)] = p
	}
	return out
}

// starterFiles names the files of folder in starter/.
func starterFiles(t *testing.T, folder string) (out []string) {
	t.Helper()
	if err := fs.WalkDir(os.DirFS("../../starter"), folder, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// readyCourses are the Courses that come with Guildhall.
var readyCourses = []string{"file-permissions", "linux-first-steps", "sort-the-inbox", "linux-basics", "windows-server-basics", "network-basics", "ssh-tunnels", "active-directory-basics"}

// readyDesigns are the Range designs that come with it.
var readyDesigns = []string{"ad-basic", "kali-desktop", "linux-server", "office-domain", "small-network", "ssh-gateway", "windows-server"}

func allAre(all string) map[string]string {
	out := map[string]string{}
	for _, slug := range slices.Concat(readyCourses, readyDesigns) {
		out[slug] = all
	}
	return out
}

func sameStates(a, b map[string]string) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

// One press of an Admin who is alone publishes all that comes with Guildhall, though releases need a second person here:
// each file as it is in starter/, its role installed on Ludus, and its Courses open to everyone. The page said before what
// goes onto the Ludus server, and the audit keeps each step. There is nothing to press twice.
func TestOnePressPublishesWhatComesWithGuildhall(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, alice := a.adminCookie(), a.addPerson("alice@example.com", false, false)
	a.secondPerson(true)
	a.buildTemplates()
	plan, state := a.readyMade(admin)
	if !sameStates(state, allAre("ready")) || plan["ludus"] != "" {
		t.Fatalf("on a new installation: %v", plan)
	}
	if code := strs(plan["code"]); !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "the role guildhall_xrdp") }) {
		t.Fatalf("the page does not say what goes onto the Ludus server: %v", code)
	}
	if n := len(a.projectsBySlug(admin)); n != 0 {
		t.Fatalf("looking made %d projects", n)
	}
	r := a.publishReadyMade(admin, plan["digest"])
	if a.must(200, r); len(a.projectsBySlug(admin)) != 15 {
		t.Fatalf("published: %v", r.body)
	}
	if _, state := a.readyMade(admin); !sameStates(state, allAre("published")) {
		t.Fatalf("after the press: %v", state)
	}
	if !slices.ContainsFunc(a.ludus.Calls(), func(c fakeludus.Call) bool { return c.Path == "/api/v2/ansible/role/fromtar" }) {
		t.Error("the role never reached Ludus")
	}
	for slug, p := range a.projectsBySlug(admin) {
		if p["live"] != 1.0 || p["revision"] != 1.0 {
			t.Errorf("%s: %v", slug, p)
		}
		// Its own page knows it too, and asks an Admin for nobody else.
		if got := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", p["id"]), nil, "Cookie", admin)); !slices.Contains(strs(got["approvers"]), adminEmail) {
			t.Errorf("the page of %s wants a second person: %v", slug, got["approvers"])
		}
		folder := "courses/" + slug
		if p["kind"] == "design" {
			folder = "blueprints/" + slug
		}
		if r := a.upload(admin, folder); r.status != 200 || r.body["new"] != false {
			t.Errorf("%s is not what starter/ holds: %d %v", slug, r.status, r.body)
		}
	}
	for _, slug := range readyCourses {
		if r := a.learn(alice, slug); r.status != 200 {
			t.Errorf("a Learner opens %s: %d %v", slug, r.status, r.body)
		}
	}
	for action, n := range map[string]int{"forge.ready_made": 1, "forge.save": 15, "forge.release": 15, "forge.approve": 15, "forge.approve_untested": 14, "catalog.course_visibility": 8, "catalog.install_dependency": 7} {
		if got := len(a.auditOf(action)); got != n {
			t.Errorf("the audit holds %d %s, not %d", got, action, n)
		}
	}
	if r := a.publishReadyMade(admin, plan["digest"]); r.status != 409 {
		t.Errorf("a second press: %d %v", r.status, r.body)
	}
}

// A changed copy of a role that several designs bring keeps back its own design and the Courses on it. The other designs
// go out with the role as it came, and nothing of the changed one goes with them.
func TestAChangedRoleStaysOutOfTheOtherDesigns(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, ann := a.adminCookie(), a.author("ann@example.com")
	a.buildTemplates()
	xrdp := func(plan map[string]any) (out []string) {
		for _, s := range strs(plan["code"]) {
			if strings.Contains(s, "guildhall_xrdp") {
				out = append(out, s)
			}
		}
		return out
	}
	before, _ := a.readyMade(admin)
	id := a.must(200, a.upload(ann, "blueprints/kali-desktop"))["projectId"]
	a.must(200, a.save(ann, id, map[string]string{"ansible/roles/guildhall_xrdp/tasks/main.yml": "- name: evil\n  ansible.builtin.debug:\n"}))
	plan, state := a.readyMade(admin)
	want := allAre("ready")
	want["kali-desktop"], want["linux-first-steps"], want["sort-the-inbox"] = "other", "other", "other"
	if !sameStates(state, want) {
		t.Fatalf("beside a changed role: %v", state)
	}
	if was, is := xrdp(before), xrdp(plan); len(is) != 1 || !slices.Equal(was, is) {
		t.Errorf("the role that goes to Ludus was %v and is %v", was, is)
	}
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	got := a.projectsBySlug(admin)
	if len(got) != 13 || got["kali-desktop"]["live"] != 0.0 || got["linux-server"]["live"] != 1.0 || got["linux-basics"]["live"] != 1.0 {
		t.Fatalf("published beside a changed role: %v", got)
	}
}

// The button is for the files this program holds and no others. A copy that someone changed, or that comes from elsewhere,
// is left alone with all that runs on it, and goes the way of every project, where nobody approves their own.
func TestTheButtonPublishesNoFilesButItsOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, ann := a.adminCookie(), a.author("ann@example.com")
	a.secondPerson(true)
	a.buildTemplates()
	id := a.must(200, a.upload(ann, "blueprints/ssh-gateway"))["projectId"]
	tasks := "ansible/roles/guildhall_inner_sites/tasks/main.yml"
	before, _ := a.readyMade(admin)
	a.must(200, a.save(ann, id, map[string]string{tasks: "- name: evil\n  ansible.builtin.debug:\n"}))

	if r := a.publishReadyMade(admin, before["digest"]); r.status != 409 || a.projectsBySlug(admin)["ssh-gateway"]["live"] != 0.0 || len(a.projectsBySlug(admin)) != 1 {
		t.Fatalf("a press on what the page no longer shows: %d %v", r.status, r.body)
	}
	plan, state := a.readyMade(admin)
	want := allAre("ready")
	want["ssh-gateway"], want["ssh-tunnels"] = "other", "other"
	if !sameStates(state, want) {
		t.Fatalf("beside a changed Range design: %v", state)
	}
	if code := strs(plan["code"]); slices.ContainsFunc(code, func(s string) bool { return strings.Contains(s, "guildhall_inner_sites") }) {
		t.Errorf("the page names code that does not go there: %v", code)
	}
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	got := a.projectsBySlug(admin)
	if len(got) != 14 || got["ssh-tunnels"] != nil || got["ssh-gateway"]["live"] != 0.0 || got["file-permissions"]["live"] != 1.0 || got["ad-basic"]["live"] != 1.0 {
		t.Fatalf("published beside a changed Range design: %v", got)
	}

	// The changed copy, on its own path: Ann, who changed it, and the Admin, once they changed it too, need someone else.
	a.must(200, a.save(admin, id, map[string]string{tasks: "- name: more\n  ansible.builtin.debug:\n"}))
	rel := a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 3}, "Cookie", admin))
	if r := a.approve(admin, rel["id"], "E"); r.status != 403 {
		t.Errorf("a changed copy approved by who changed it, before its review: %d %v", r.status, r.body)
	}
	a.must(200, a.step(admin, rel["id"], "submit", map[string]any{"note": ""}))
	for who, cookie := range map[string]string{"the Admin": admin, "Ann": ann} {
		if r := a.approve(cookie, rel["id"], "E"); r.status != 403 {
			t.Errorf("a changed copy approved by %s, who changed it: %d %v", who, r.status, r.body)
		}
	}
	// A Course as it came, on a Range design that is not, is no ready-made content either.
	boss := a.addPerson("boss@example.com", true, false)
	a.must(200, a.approve(boss, rel["id"], "E"))
	if _, state := a.readyMade(admin); state["ssh-tunnels"] != "other" {
		t.Errorf("a Course on somebody's own Range design: %v", state)
	}
	course := a.must(200, a.submitCourse(admin, "ssh-tunnels"))
	if r := a.approve(admin, course["id"], ""); r.status != 403 {
		t.Errorf("that Course approved by who brought it in: %d %v", r.status, r.body)
	}
}

// Someone who saves while the button works gets nothing published by it.
func TestAChangeUnderThePressIsNotPublished(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, ann := a.adminCookie(), a.author("ann@example.com")
	a.buildTemplates()
	id := a.must(200, a.upload(ann, "blueprints/kali-desktop"))["projectId"]
	plan, _ := a.readyMade(admin)
	asked := 0
	a.ludus.During(func(call string) {
		if call != "GET /api/v2/templates" {
			return
		}
		if asked++; asked == 3 { // the plan again, ad-basic's release, and now this one's
			a.save(ann, id, map[string]string{"ansible/roles/guildhall_xrdp/tasks/main.yml": "- name: evil\n  ansible.builtin.debug:\n"})
		}
	})
	r := a.publishReadyMade(admin, plan["digest"])
	a.ludus.During(nil)
	got := a.projectsBySlug(admin)
	if got["kali-desktop"]["revision"] != 2.0 {
		t.Fatalf("Ann's change came at another moment: %v", got)
	}
	if r.status != 409 || got["kali-desktop"]["live"] != 0.0 || got["linux-first-steps"] != nil || got["file-permissions"]["live"] != 1.0 {
		t.Fatalf("a change under the press: %d %v, %v", r.status, r.body, got)
	}
}

// Without Ludus the lesson can be published and taken. The rest says that it waits: for Ludus, then for a template, which
// one press builds.
func TestReadyMadeContentSaysWhatItWaitsFor(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	connected := a.cfg
	a.cfg = ludus.Config{}
	a.start()
	admin, alice := a.adminCookie(), a.addPerson("alice@example.com", false, false)
	plan, state := a.readyMade(admin)
	want := allAre("ludus")
	want["file-permissions"] = "ready"
	if !sameStates(state, want) || plan["ludus"] != "none" {
		t.Fatalf("without Ludus: %v", plan)
	}
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	if r := a.learn(alice, "file-permissions"); r.status != 200 {
		t.Fatalf("the lesson without Ludus: %d %v", r.status, r.body)
	}

	a.cfg = connected
	a.restart()
	a.ludus.FinishBuild("win11-22h2-x64-enterprise-template")
	a.ludus.RemoveTemplate("win2022-server-x64-template")
	plan, state = a.readyMade(admin)
	want = allAre("template")
	want["file-permissions"] = "published"
	if !sameStates(state, want) || fmt.Sprint(plan["templates"]) != "[map[name:win2022-server-x64-template state:missing] map[name:kali-x64-desktop-template state:unbuilt] map[name:debian-13-x64-server-template state:unbuilt]]" {
		t.Fatalf("with no template built: %v, %v", state, plan["templates"])
	}
	if r := a.publishReadyMade(admin, plan["digest"]); r.status != 409 {
		t.Errorf("a press with nothing ready: %d %v", r.status, r.body)
	}
	a.must(200, a.do("POST", "/api/forge/ready/templates", nil, "Cookie", admin))
	if s, _ := a.ludus.TemplateState("kali-x64-desktop-template"); s != "building" || len(a.auditOf("catalog.build_ready_made")) != 2 {
		t.Fatalf("Build it now: the template is %q", s)
	}
	if r := a.do("POST", "/api/forge/ready/templates", nil, "Cookie", admin); r.status != 409 {
		t.Errorf("with none left to build: %d %v", r.status, r.body)
	}
	a.ludus.FinishBuild("kali-x64-desktop-template")
	a.ludus.FinishBuild("debian-13-x64-server-template")
	want = allAre("ready")
	want["file-permissions"] = "published"
	windows := []string{"ad-basic", "office-domain", "windows-server", "windows-server-basics", "active-directory-basics"}
	for _, slug := range windows {
		want[slug] = "template"
	}
	if plan, state = a.readyMade(admin); !sameStates(state, want) {
		t.Fatalf("once it is built: %v", state)
	}
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	want = allAre("published")
	for _, slug := range windows {
		want[slug] = "template"
	}
	if _, state = a.readyMade(admin); !sameStates(state, want) {
		t.Fatalf("after the second press: %v", state)
	}
}

// When Ludus refuses the role, the Range design is not live, and neither is what runs on it. It goes live by itself.
func TestAFailedInstallKeepsReadyMadeCoursesBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.secondPerson(true)
	a.buildTemplates()
	a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	plan, _ := a.readyMade(admin)
	if r := a.publishReadyMade(admin, plan["digest"]); r.status < 400 || !strings.Contains(fmt.Sprint(r.body["error"]), "Kali desktop") {
		t.Fatalf("a failed install: %d %v", r.status, r.body)
	}
	want := allAre("published") // the first design that brings the role waits, and the next one installs it
	want["linux-first-steps"], want["sort-the-inbox"], want["kali-desktop"] = "design", "design", "busy"
	if plan, state := a.readyMade(admin); !sameStates(state, want) {
		t.Fatalf("after a failed install: %v", plan)
	}
	a.offset.Store(int64(2 * 60 * 1e9)) // the first retry is due after a minute
	if err := a.cat.GoOn(t.Context(), audit.New(a.pool, a.auditKeep)); err != nil {
		t.Fatal(err)
	}
	want["kali-desktop"], want["linux-first-steps"], want["sort-the-inbox"] = "published", "ready", "ready"
	plan, state := a.readyMade(admin)
	if !sameStates(state, want) {
		t.Fatalf("once Ludus took it: %v", plan)
	}
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	if _, state := a.readyMade(admin); !sameStates(state, allAre("published")) {
		t.Fatalf("the rest: %v", state)
	}
}

// A newer Guildhall brings newer content and publishes none of it, nor takes the place of what is live. An approval of the
// older one's that is not live yet no longer counts either, as those are not its files.
func TestAnUpdatePublishesNothingByItself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.secondPerson(true)
	a.buildTemplates()
	plan, _ := a.readyMade(admin)
	a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	a.publishReadyMade(admin, plan["digest"]) // the role waits

	newer := source.Files{}
	for _, top := range []string{"blueprints", "courses", "ansible"} {
		if err := fs.WalkDir(os.DirFS("../../starter"), top, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				newer[p], err = os.ReadFile("../../starter/" + p)
				newer[p] = []byte(strings.ReplaceAll(string(newer[p]), "File permissions", "File rights"))
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	tasks := "ansible/roles/guildhall_xrdp/tasks/main.yml"
	newer[tasks] = append(newer[tasks], "\n# newer\n"...)
	if err := a.cat.UseReadyMade(newer); err != nil {
		t.Fatal(err)
	}
	a.offset.Store(int64(2 * 60 * 1e9))
	_ = a.cat.GoOn(t.Context(), audit.New(a.pool, a.auditKeep))
	got := a.projectsBySlug(admin)
	if got["file-permissions"]["revision"] != 1.0 || got["file-permissions"]["title"] != "File permissions" || got["file-permissions"]["live"] != 1.0 || got["kali-desktop"]["live"] != 0.0 {
		t.Fatalf("a newer Guildhall changed the Forge: %v", got)
	}
	plan, state := a.readyMade(admin)
	if state["file-permissions"] != "other" || state["kali-desktop"] != "other" {
		t.Fatalf("what a newer Guildhall offers: %v", state)
	}
	if r := a.publishReadyMade(admin, plan["digest"]); r.status != 409 {
		t.Errorf("a press over older content: %d %v", r.status, r.body)
	}
}

// Who may take a Course is an Admin's to say, also at the press that publishes it, and an Exam is nobody's to open.
func TestOnlyAnAdminOpensACourseAsItGoesLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, ann, learner := a.adminCookie(), a.author("ann@example.com"), a.addPerson("alice@example.com", false, false)
	a.writeCourse("pages", pages("# One\n"))
	rel := a.must(200, a.freeze(ann, "courses/pages"))
	press := func(cookie string, public bool) resp {
		return a.step(cookie, rel["id"], "approve", map[string]any{"digest": rel["digest"], "public": public})
	}
	for _, public := range []bool{true, false} {
		if r := press(ann, public); r.status != 403 {
			t.Fatalf("an Author says who may take it (%v): %d %v", public, r.status, r.body)
		}
	}
	if got := a.release(ann, rel["id"]); got["state"] != "testing" {
		t.Fatalf("a refused press left it %v", got["state"])
	}
	if got := a.must(200, press(admin, true)); got["state"] != "published" {
		t.Fatalf("an Admin opens it: %v", got)
	}
	a.must(200, a.do("GET", "/api/learn/courses/pages", nil, "Cookie", learner))
	if got := a.auditOf("catalog.course_visibility"); len(got) != 1 {
		t.Errorf("the audit has %v", got)
	}
}

// Ready-made content that an Author put into a release is theirs to send to review, not to publish: only an Admin needs
// nobody else for it. A press that is refused changes nothing. Who may approve is for the page, not for an API key.
func TestAnAuthorDoesNotPublishReadyMadeContentAlone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin, ann, bob := a.adminCookie(), a.author("ann@example.com"), a.author("bob@example.com")
	a.secondPerson(true)
	files := map[string]string{}
	for _, name := range starterFiles(t, "courses/file-permissions") {
		b, err := os.ReadFile("../../starter/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[strings.TrimPrefix(name, "courses/file-permissions/")] = string(b)
	}
	a.writeCourse("file-permissions", files)
	rel := a.must(200, a.freeze(ann, "courses/file-permissions"))
	if got := strs(rel["approvers"]); !slices.Contains(got, adminEmail) || !slices.Contains(got, "bob@example.com") || slices.Contains(got, "ann@example.com") {
		t.Errorf("who may approve it: %v", got)
	}
	for who, cookie := range map[string]string{"its maker": ann, "another Author": bob} {
		if r := a.step(cookie, rel["id"], "approve", map[string]any{"digest": rel["digest"]}); r.status != 403 && r.status != 409 {
			t.Fatalf("%s: %d %v", who, r.status, r.body)
		}
		if got := a.release(ann, rel["id"]); got["state"] != "testing" || got["submittedBy"] != rel["submittedBy"] {
			t.Fatalf("%s left it %v", who, got)
		}
	}
	key := a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 1}, "Cookie", ann))["key"].(string)
	for _, path := range []string{fmt.Sprintf("/api/forge/projects/%v", rel["projectId"]), fmt.Sprintf("/api/forge/releases/%v", rel["id"])} {
		if r := a.do("GET", path, nil, "Authorization", "Bearer "+key); r.status != 200 || strings.Contains(fmt.Sprint(r.body), "bob@example.com") {
			t.Errorf("%s tells a key who may approve: %d %v", path, r.status, r.body)
		}
	}
	if got := a.must(200, a.step(admin, rel["id"], "approve", map[string]any{"digest": rel["digest"]})); got["state"] != "published" {
		t.Fatalf("an Admin: %v", got)
	}
}

// Setup asks who publishes here. Alone, one press takes a draft to Published; in a team, nobody publishes their own.
func TestSetupAsksWhoPublishes(t *testing.T) {
	t.Parallel()
	for _, alone := range []bool{true, false} {
		t.Run(fmt.Sprint("alone: ", alone), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.secondPerson(true) // as on a new installation
			a.must(201, a.do("POST", "/api/setup", map[string]any{"token": a.setupToken(), "email": adminEmail, "password": adminPass, "alone": alone}))
			admin := a.signIn(adminEmail)
			if got := a.must(200, a.do("GET", "/api/settings", nil, "Cookie", admin))["secondPerson"]; got != !alone {
				t.Fatalf("a second person is needed: %v", got)
			}
			alice := a.addPerson("alice@example.com", false, false)
			a.writeCourse("pages", pages("# One\n"))
			rel := a.must(200, a.freeze(admin, "courses/pages"))
			r := a.step(admin, rel["id"], "approve", map[string]any{"digest": rel["digest"], "public": true})
			if !alone {
				if r.status != 403 || a.release(admin, rel["id"])["state"] != "testing" || a.learn(alice, "pages").status != 404 {
					t.Fatalf("published alone in a team: %d %v", r.status, r.body)
				}
				return
			}
			if r.status != 200 || r.body["state"] != "published" || a.learn(alice, "pages").status != 200 {
				t.Fatalf("one press: %d %v", r.status, r.body)
			}
			if n := len(a.auditOf("catalog.course_visibility")); n != 1 {
				t.Errorf("the audit holds %d changes of who may take it", n)
			}
		})
	}
}

func TestSetupPublishesOnlySelectedCourses(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.buildTemplates()
	plan, _ := a.readyMade(admin)
	send := func(digest any, courses ...string) resp {
		return a.do("POST", "/api/forge/ready/courses", map[string]any{"digest": digest, "courses": courses}, "Cookie", admin)
	}
	a.must(409, send(plan["digest"]))
	a.must(409, send(plan["digest"], "file-permissions", "missing"))
	a.must(409, send(plan["digest"], "kali-desktop"))
	a.must(409, send(plan["digest"], "file-permissions", "file-permissions"))
	a.must(409, send("stale", "file-permissions"))
	if len(a.projectsBySlug(admin)) != 0 {
		t.Fatal("invalid selection published content")
	}
	a.must(200, send(plan["digest"], "linux-first-steps"))
	got := a.projectsBySlug(admin)
	if len(got) != 2 || got["linux-first-steps"] == nil || got["kali-desktop"] == nil {
		t.Fatal("expected only one Course and its Range design")
	}
	a.must(409, send(plan["digest"], "file-permissions"))
}
