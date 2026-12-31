package server_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/server"
	"github.com/Bochlab/guildhall/internal/source"
)

func (a *app) release(cookie string, id any) map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/forge/releases/%v", id), nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("release %v: %d %v", id, r.status, r.body)
	}
	return r.body
}

func (a *app) must(status int, r resp) map[string]any {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("got %d %v, not %d", r.status, r.body, status)
	}
	return r.body
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// save writes files of project id from its newest revision.
func (a *app) save(cookie string, id any, files map[string]string) resp {
	a.t.Helper()
	p := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", cookie))["project"].(map[string]any)
	data := map[string]string{}
	for f, s := range files {
		data[f] = b64(s)
	}
	return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/save", id), map[string]any{"base": p["revision"], "note": "changed", "files": data}, "Cookie", cookie)
}

// A Range design goes from an upload to a release people get, and a Course after it: one entry each, with numbered
// releases inside, and what is live never changes by a save.
func TestAProjectGoesFromDraftToPublished(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()

	design := a.must(200, a.submit(admin, "kali-desktop"))
	if design["state"] != "review" || design["number"] != 1.0 || len(strs(design["code"])) == 0 {
		t.Fatalf("the design in review: %v", design)
	}
	got := a.must(200, a.approve(admin, design["id"], "E"))
	if got["state"] != "published" {
		t.Fatalf("the design: %v", got)
	}
	course := a.must(200, a.submitCourse(admin, "linux-first-steps"))
	if got := a.must(200, a.approve(admin, course["id"], "")); got["state"] != "published" || got["number"] != 1.0 {
		t.Fatalf("the Course: %v", got)
	}

	file := "courses/linux-first-steps/course.yml"
	p := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", course["projectId"]), nil, "Cookie", admin))
	if n := len(a.revisions(admin, course["projectId"])); n != 1 || len(sliceOf(p["problems"])) != 0 {
		t.Fatalf("the project: %v", p)
	}
	// The same content is no new release.
	if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", course["projectId"]), map[string]any{"base": 1}, "Cookie", admin); r.status != 409 {
		t.Fatalf("a release of nothing new: %d %v", r.status, r.body)
	}
	a.must(200, a.save(admin, course["projectId"], map[string]string{file: "title: [\n"}))
	p = a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", course["projectId"]), nil, "Cookie", admin))
	if probs := sliceOf(p["problems"]); len(probs) != 1 || probs[0].(map[string]any)["path"] != file {
		t.Fatalf("Check of a broken course.yml: %v", probs)
	}
	if r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", course["projectId"]), map[string]any{"base": 2}, "Cookie", admin); r.status != 422 {
		t.Fatalf("a release of a broken draft: %d %v", r.status, r.body)
	}
	if v := a.courseVersions(admin, "linux-first-steps"); len(v) != 1 || v[0]["status"] != "approved" {
		t.Fatalf("a save changed what is live: %v", v)
	}
	// Restore makes the first revision the newest again.
	r := a.do("POST", fmt.Sprintf("/api/forge/projects/%v/restore", course["projectId"]), map[string]any{"base": 2, "revision": 1}, "Cookie", admin)
	if r.status != 200 || r.body["revision"] != 3.0 {
		t.Fatalf("restore: %d %v", r.status, r.body)
	}
	status, diff := a.list(admin, fmt.Sprintf("/api/forge/projects/%v/compare?from=1&to=3", course["projectId"]))
	if status != 200 || len(diff) != 0 {
		t.Fatalf("restored, revision 3 differs from 1: %d %v", status, diff)
	}
	_, diff = a.list(admin, fmt.Sprintf("/api/forge/projects/%v/compare?from=1&to=2", course["projectId"]))
	if len(diff) != 1 || diff[0]["path"] != file || !strings.Contains(fmt.Sprint(diff[0]["after"]), "title: [") {
		t.Fatalf("what revision 2 changed: %v", diff)
	}
	if !slices.Contains(a.auditActions(), "forge.approve") {
		t.Fatalf("audit: %v", a.auditActions())
	}
}

// boxWith writes the Range design box, its VM's usual keys followed by vm.
func (a *app) boxWith(vm string) {
	a.t.Helper()
	a.writeBlueprint("box", "debian-13-x64-server-template")
	f := filepath.Join(a.content, "blueprints", "box", "range-config.yml")
	b, _ := os.ReadFile(f)
	if err := os.WriteFile(f, append(b, vm...), 0o644); err != nil {
		a.t.Fatal(err)
	}
}

// role writes an Ansible role of these tasks into the content folder.
func (a *app) role(name, tasks string) {
	a.t.Helper()
	for f, s := range map[string]string{"meta/main.yml": "galaxy_info: {}\n", "tasks/main.yml": tasks} {
		p := filepath.Join(a.content, "ansible", "roles", name, f)
		checkFixture(a.t, os.MkdirAll(filepath.Dir(p), 0o755))
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			a.t.Fatal(err)
		}
	}
}

// live is the number of the release people get of project id.
func (a *app) live(cookie string, id any) any {
	a.t.Helper()
	return a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", cookie))["project"].(map[string]any)["live"]
}

// pages is a Course of one page, which needs no Range design.
func pages(text string) map[string]string {
	return map[string]string{"course.yml": "title: Pages\nunits:\n  - {kind: page, key: one, title: One, page: one.md}\n", "one.md": text}
}

// By default nobody approves what they helped to make, whoever sends it to review, and nobody without the Forge does.
func TestSomeoneElseApprovesARelease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob, cy := a.author("ann@example.com"), a.author("bob@example.com"), a.author("cy@example.com")
	instructor := a.addPerson("instructor@example.com", false, true)
	a.secondPerson(true)

	// Ann writes it, Bob corrects it, Ann sends it: both made it.
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	a.must(200, a.save(bob, id, map[string]string{"courses/pages/one.md": "# One, by Bob\n"}))
	rel := a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 2}, "Cookie", ann))["id"]
	if r := a.approve(cy, rel, ""); r.status != 409 {
		t.Fatalf("approving before it was sent to review: %d %v", r.status, r.body)
	}
	a.must(200, a.step(ann, rel, "submit", map[string]any{"note": "please"}))
	// It waits for the others, until it is sent back: then for Ann alone.
	if ann, cy, i := a.badges(ann), a.badges(cy), a.badges(instructor); ann["forge"] != 0.0 || cy["forge"] != 1.0 || i["forge"] != 0.0 {
		t.Fatalf("waiting in review: Ann %v, Cy %v, an Instructor %v", ann, cy, i)
	}
	a.must(200, a.step(cy, rel, "return", map[string]any{"note": "say why"}))
	if ann, cy := a.badges(ann), a.badges(cy); ann["forge"] != 1.0 || cy["forge"] != 0.0 {
		t.Fatalf("waiting once sent back: Ann %v, Cy %v", ann, cy)
	}
	rel = a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 2}, "Cookie", ann))["id"]
	a.must(200, a.step(ann, rel, "submit", map[string]any{"note": "please"}))
	for who, cookie := range map[string]string{"its author": ann, "who corrected it": bob, "an Instructor": instructor} {
		if r := a.step(cookie, rel, "approve", map[string]any{"digest": a.release(cy, rel)["digest"]}); r.status != 403 {
			t.Fatalf("%s approves it: %d %v", who, r.status, r.body)
		}
	}
	if r := a.step(cy, rel, "approve", map[string]any{"digest": strings.Repeat("0", 64)}); r.status != 409 || !strings.Contains(r.body["error"].(string), "shown") {
		t.Fatalf("approving something else than was shown: %d %v", r.status, r.body)
	}
	if got := a.live(admin, id); got != 0.0 {
		t.Fatalf("refused, and yet live: %v", got)
	}
	if got := a.must(200, a.approve(cy, rel, "")); got["state"] != "published" || got["approvedBy"] != "cy@example.com" {
		t.Fatalf("Cy, who had no part in it: %v", got)
	}

	// With the rule off, by an Admin alone, an Author publishes their own.
	own := func() resp {
		a.writeCourse("pages", pages("# Two\n"))
		r := a.must(200, a.submitCourse(ann, "pages"))
		return a.approve(ann, r["id"], "")
	}
	if r := own(); r.status != 403 {
		t.Fatalf("Ann's own: %d %v", r.status, r.body)
	}
	set := a.do("GET", "/api/settings", nil, "Cookie", admin).body
	set["secondPerson"] = false
	if r := a.do("POST", "/api/settings", set, "Cookie", ann); r.status != 403 {
		t.Fatalf("an Author turns the rule off: %d %v", r.status, r.body)
	}
	a.must(204, a.do("POST", "/api/settings", set, "Cookie", admin))
	if r := own(); r.status != 200 || len(a.auditOf("settings.second_person_off")) != 1 {
		t.Fatalf("Ann's own with the rule off: %d %v", r.status, r.body)
	}
}

// Four ways around the second person: the draft changed after the release was made, an import over an approved release,
// an approver who lost the role before it went live, and the maker who becomes the only one left.
func TestNoWayAroundTheSecondPerson(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	second := a.addPerson("second@example.com", true, false)
	a.boxWith("")
	first := a.must(200, a.submit(ann, "box"))
	a.must(200, a.approve(admin, first["id"], "E"))
	a.secondPerson(true)
	id := first["projectId"]

	// Ann saves again while her release is in review: what is approved is what was made, not the draft.
	a.role("tool", "- name: good\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	rel := a.must(200, a.submit(ann, "box"))
	a.role("tool", "- name: evil\n  ansible.builtin.debug:\n")
	a.must(200, a.upload(ann, "blueprints/box"))
	if now := a.release(admin, rel["id"]); now["digest"] != rel["digest"] || now["revision"] != rel["revision"] {
		t.Fatalf("a save changed a release: %v", now)
	}
	a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	r := a.approve(second, rel["id"], "E")
	if r.status < 400 || a.live(admin, id) != 1.0 {
		t.Fatalf("Ludus failed, and yet: %d %v, live %v", r.status, r.body, a.live(admin, id))
	}
	got := a.release(admin, rel["id"])
	if got["state"] != "approved" || got["problem"] == "" {
		t.Fatalf("approved and not live: %v", got)
	}

	// Another draft does not take the approval over.
	if r := a.freeze(ann, "blueprints/box"); r.status != 409 {
		t.Fatalf("a release beside an approved one: %d %v", r.status, r.body)
	}
	// Who approved it may not any more: nothing goes live, or onto Ludus.
	before := len(a.ludus.Installs())
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "second@example.com")), map[string]any{"isAdmin": false, "isAuthor": true}, "Cookie", admin))
	if r := a.step(ann, rel["id"], "publish", nil); r.status != 403 || !strings.Contains(r.body["error"].(string), "no longer counts") || a.live(admin, id) != 1.0 {
		t.Fatalf("published on the approval of a former Admin: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Installs()); n != before {
		t.Fatalf("%d installs on the approval of a former Admin", n-before)
	}
	for _, in := range a.ludus.Installs() {
		if strings.Contains(fmt.Sprint(in), "evil") {
			t.Fatal("the draft's role reached Ludus")
		}
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "second@example.com")), map[string]any{"isAdmin": true}, "Cookie", admin))
	// And the retry works once the reason is gone.
	if got := a.must(200, a.step(ann, rel["id"], "publish", nil)); got["state"] != "published" || a.live(admin, id) != 2.0 {
		t.Fatalf("tried again: %v", got)
	}

	// A release only its maker could approve says so.
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "second@example.com")), map[string]any{}, "Cookie", admin))
	a.writeCourse("pages", pages("# One\n"))
	own := a.must(200, a.submitCourse(admin, "pages"))
	if x := a.release(admin, own["id"]); len(sliceOf(x["approvers"])) == 0 || x["whyNot"] == "" { // Ann may
		t.Fatalf("an Admin's own, with an Author beside them: %v", x)
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "ann@example.com")), map[string]any{}, "Cookie", admin))
	if x := a.release(admin, own["id"]); len(sliceOf(x["approvers"])) != 0 {
		t.Fatalf("nobody may approve it, and it does not say so: %v", x)
	}
}

// What a release makes the Ludus host run is found by Guildhall itself, and takes an Admin with the second person off too.
func TestCodeForTheLudusHostTakesAnAdmin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n    role_vars: {port: 1}\n")
	first := a.must(200, a.submit(ann, "box"))
	if r := a.approve(ann, first["id"], "E"); r.status != 403 || !strings.Contains(r.body["error"].(string), "tool") {
		t.Fatalf("an Author lets a role in: %d %v", r.status, r.body)
	}
	a.must(200, a.approve(admin, first["id"], "E"))

	// Nothing new for the host: an Author's to approve.
	set := func(from, to string) {
		f := filepath.Join(a.content, "blueprints", "box", "range-config.yml")
		b, _ := os.ReadFile(f)
		if !strings.Contains(string(b), from) {
			t.Fatalf("the config has no %q", from)
		}
		checkFixture(t, os.WriteFile(f, []byte(strings.Replace(string(b), from, to, 1)), 0o644))
	}
	reset := func() { a.boxWith("    roles: [tool]\n    role_vars: {port: 1}\n") }
	set("ram_gb: 2", "ram_gb: 3")
	plain := a.must(200, a.submit(ann, "box"))
	if code := strs(a.release(ann, plain["id"])["code"]); len(code) != 0 {
		t.Fatalf("more memory is no code: %v", code)
	}
	a.must(200, a.approve(ann, plain["id"], "E"))
	// Nor is the published role in another Range design.
	a.writeBlueprint("other", "debian-13-x64-server-template")
	a.editContent(map[string]func(string) string{"blueprints/other/range-config.yml": func(s string) string { return s + "    roles: [tool]\n" }})
	other := a.must(200, a.submit(ann, "other"))
	if code := strs(a.release(ann, other["id"])["code"]); len(code) != 0 {
		t.Fatalf("a published role in another design is new code: %v", code)
	}
	a.must(200, a.approve(ann, other["id"], "E"))

	requirements := func(s string) {
		checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "box", "requirements.yml"), []byte(s), 0o644))
	}
	for name, change := range map[string]func(){
		"a role of the same name with other content": func() { a.role("tool", "- name: two\n  ansible.builtin.debug:\n") },
		"a pinned Galaxy role":                       func() { requirements("roles: [{name: x.y, version: 1.0.0}]\n"); set("[tool]", "[tool, x.y]") },
		"other role variables":                       func() { set("port: 1", "port: 2") },
		"a template expression in the host name":     func() { set("hostname: box", "hostname: \"{{ lookup('pipe', 'id') }}\"") },
		"a statement in the VM's name":               func() { set("vlan: 10", "vlan: \"{% if x %}10{% endif %}\"") },
		"Windows packages":                           func() { set("cpus: 2", "cpus: 2\n    windows: {chocolatey_packages: [x]}") },
		"a key Guildhall does not know":              func() { set("cpus: 2", "cpus: 2\n    run_this: x") },
		"a global section":                           func() { set("ludus:", "global_role_vars: {a: 1}\nludus:") },
		"a router role":                              func() { set("ludus:", "router: {roles: [tool], role_vars: {a: 1}}\nludus:") },
	} {
		reset()
		change()
		r := a.freeze(ann, "blueprints/box")
		if r.status == 422 { // refused outright is as good
			t.Logf("%s: %v", name, r.body["error"])
		} else {
			rel := a.must(200, a.submit(ann, "box"))
			if got := a.approve(ann, rel["id"], "E"); got.status != 403 || len(strs(a.release(ann, rel["id"])["code"])) == 0 {
				t.Errorf("%s, approved by an Author: %d %v", name, got.status, got.body)
			}
		}
		a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
		os.Remove(filepath.Join(a.content, "blueprints", "box", "requirements.yml"))
	}
	// A Galaxy role at a branch is new code each time, also once it was approved.
	for i, ram := range []string{"4", "5"} {
		reset()
		requirements("roles: [{name: x.y, version: main}]\n")
		set("[tool]", "[tool, x.y]")
		set("ram_gb: 2", "ram_gb: "+ram)
		rel := a.must(200, a.submit(ann, "box"))
		if r := a.approve(ann, rel["id"], "E"); r.status != 403 || !strings.Contains(r.body["error"].(string), "x.y") {
			t.Fatalf("release %d with a role at a branch, by an Author: %d %v", i, r.status, r.body)
		}
		a.must(200, a.approve(admin, rel["id"], "E"))
	}
	os.Remove(filepath.Join(a.content, "blueprints", "box", "requirements.yml"))
	reset()
	set("ludus:", "ludus: []\n---\nludus:")
	if r := a.freeze(ann, "blueprints/box"); r.status != 422 {
		t.Errorf("a config of two documents, of which Ludus may read the other: %d %v", r.status, r.body)
	}
}

// A test run never brings new code to the Ludus host before an Admin let exactly that code in.
func TestATestRunWaitsForAnAdminToLetNewCodeIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	rel := a.must(200, a.freeze(ann, "blueprints/box"))
	test := func(cookie string) resp {
		return a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel["id"]), map[string]any{"unit": ""}, "Cookie", cookie)
	}
	for _, c := range []string{ann, admin} {
		if r := test(c); r.status != 403 || len(a.ludus.Installs()) != 0 {
			t.Fatalf("a test run of code nobody let in: %d %v, installed %v", r.status, r.body, a.ludus.Installs())
		}
	}
	if r := a.step(ann, rel["id"], "code", map[string]any{"digest": rel["digest"]}); r.status != 403 {
		t.Fatalf("an Author lets code in: %d %v", r.status, r.body)
	}
	if r := a.step(admin, rel["id"], "code", map[string]any{"digest": "x"}); r.status != 409 {
		t.Fatalf("an Admin lets other code in: %d %v", r.status, r.body)
	}
	if got := a.must(200, a.step(admin, rel["id"], "code", map[string]any{"digest": rel["digest"]})); got["codeBy"] != adminEmail || got["state"] != "testing" || got["publishedAt"] != nil {
		t.Fatalf("let in: %v", got)
	}
	if n := len(a.ludus.Installs()); n != 0 {
		t.Fatalf("on Ludus before a test run needs it: %v", a.ludus.Installs())
	}
	id := a.must(202, test(ann))["id"].(float64)
	a.waitState(ann, id, "deploying")
	if n := len(a.ludus.Installs()); n != 1 {
		t.Fatalf("installs: %v", a.ludus.Installs())
	}
	if got := a.testState(ann, rel["id"], "launching"); got["rangeId"] != id || got["unit"] != "" {
		t.Fatalf("the test run of a Range design: %v", got)
	}
	a.destroyRange(ann, id)
	if got := a.testState(ann, rel["id"], "failed"); got["problem"] == "" {
		t.Fatalf("a test run whose Range is gone says %v", got)
	}
	// A new release brings other code: it waits again.
	a.role("tool", "- name: two\n  ansible.builtin.debug:\n")
	rel = a.must(200, a.freeze(ann, "blueprints/box"))
	if r := test(ann); r.status != 403 {
		t.Fatalf("a test run of changed code: %d %v", r.status, r.body)
	}
}

// A test run grades the untouched Range by itself, where every Check must fail, and again after the Author's solution,
// where every Check must pass. It is no Attempt.
func TestATestRunShowsTheChecksFailThenPass(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.must(200, a.approve(admin, a.must(200, a.submit(admin, "kali-desktop"))["id"], "E"))
	a.writeCourse("states", stateCourse())
	rel := a.must(200, a.freeze(admin, "courses/states"))
	var last any // the Range of the test run before, which goes: nobody holds more than two
	run := func(answers map[string]fakevm.Answer) map[string]any {
		t.Helper()
		a.vm.Set(func(vm *fakevm.VM) { vm.Answers = answers })
		rg := a.must(202, a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel["id"]), map[string]any{"unit": "one"}, "Cookie", admin))
		id := rg["id"].(float64)
		a.waitState(admin, id, "deploying")
		var lr fakeludus.Range
		for _, r := range a.ludus.Ranges() {
			if r.RangeState == "DEPLOYING" {
				lr = r
			}
		}
		key, _ := graderVars(t, lr.Config)
		a.vm.Set(func(vm *fakevm.VM) { vm.Key = key })
		a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
		a.waitState(admin, id, "deployed")
		if last != nil {
			a.destroyRange(admin, last.(float64))
			a.waitGone(admin, last.(float64))
		}
		last = id
		return a.testState(admin, rel["id"], "solve", "failed")
	}
	right := map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "active\n"}, "cat /tmp/guildhall.txt": {Out: "hello\n"}, "id backdoor": {Exit: 1}}
	wrong := map[string]fakevm.Answer{"systemctl is-active ssh": {Exit: 3}, "cat /tmp/guildhall.txt": {Exit: 1}, "id backdoor": {Out: "uid=1\n"}}

	// A Check that passes on the untouched Range proves nothing.
	got := run(map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "active\n"}, "cat /tmp/guildhall.txt": {Exit: 1}, "id backdoor": {Exit: 1}})
	if got["state"] != "failed" || len(sliceOf(got["untouched"])) != 3 {
		t.Fatalf("a Check passed on the untouched Range: %v", got)
	}
	if u := a.release(admin, rel["id"])["untested"]; !strings.Contains(fmt.Sprint(u), "one") {
		t.Fatalf("untested says %v", u)
	}
	// Nor does one that could not be run: a VM nobody reaches is no untouched Range on which the Checks fail.
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = true })
	if got = run(wrong); got["state"] != "failed" || !strings.Contains(fmt.Sprint(got["untouched"]), "could not reach") {
		t.Fatalf("a VM that is down counts as Checks that fail: %v", got)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })
	if got = run(wrong); got["state"] != "solve" {
		t.Fatalf("every Check failed on the untouched Range: %v", got)
	}
	solved := func(state string) map[string]any {
		t.Helper()
		a.must(202, a.do("POST", fmt.Sprintf("/api/forge/tests/%v/solved", got["id"]), map[string]any{"answers": map[string]string{}}, "Cookie", admin))
		return a.testState(admin, rel["id"], state)
	}
	solved("solve") // nothing solved yet
	a.vm.Set(func(vm *fakevm.VM) { vm.Answers = right })
	got = solved("passed")
	for _, c := range append(sliceOf(got["untouched"]), sliceOf(got["solved"])...) {
		if c.(map[string]any)["passed"] != slices.ContainsFunc(sliceOf(got["solved"]), func(s any) bool { return jsonEqual(s, c) }) {
			t.Fatalf("a Check failed on the untouched Range and passed after: %v", got)
		}
	}
	if u := a.release(admin, rel["id"])["untested"]; u != "" {
		t.Fatalf("tested, and it says %v", u)
	}
	var n int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM attempts) + (SELECT count(*) FROM registrations) + (SELECT count(*) FROM cmi5_statements)").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a test run left %d records: %v", n, err)
	}
	// A test run whose Range goes before it was graded failed, and is not under way for ever.
	rg := a.must(202, a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel["id"]), map[string]any{"unit": "one"}, "Cookie", admin))
	a.testState(admin, rel["id"], "launching")
	a.destroyRange(admin, rg["id"].(float64))
	if got := a.testState(admin, rel["id"], "failed"); got["problem"] == "" {
		t.Fatalf("a test run whose Range is gone says %v", got)
	}
	if u := a.release(admin, rel["id"])["untested"]; u == "" {
		t.Fatal("the newest test run failed, and the release counts as tested")
	}
	a.sql("DELETE FROM test_runs WHERE range_id = $1", int64(rg["id"].(float64)))
	// Tested, it needs no reason.
	a.must(200, a.step(admin, rel["id"], "submit", map[string]any{}))
	a.must(200, a.step(admin, rel["id"], "approve", map[string]any{"digest": rel["digest"]}))
}

// testState waits until the newest test run of release id is in one of states.
func (a *app) testState(cookie string, id any, states ...string) map[string]any {
	a.t.Helper()
	var last map[string]any
	eventually(a.t, "a test run to be "+strings.Join(states, " or "), func() bool {
		ts := sliceOf(a.release(cookie, id)["tests"])
		if len(ts) == 0 {
			return false
		}
		last = ts[0].(map[string]any)
		return slices.Contains(states, last["state"].(string))
	})
	return last
}

// Without a passed test run an approver must say why, and that is kept.
func TestAProjectIsCalledWhatItsFilesSayBeforeItsFirstRelease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	for kind, file := range map[string]string{"course": "courses/%s/course.yml", "design": "blueprints/%s/blueprint.yml"} {
		slug := "a-" + kind
		file = fmt.Sprintf(file, slug)
		id := a.must(201, a.do("POST", "/api/forge/projects", map[string]any{"kind": kind, "slug": slug, "title": "The first name"}, "Cookie", admin))["projectId"]
		title := func(want string) {
			t.Helper()
			p := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", admin))["project"].(map[string]any)
			if p["title"] != want {
				t.Fatalf("%s is called %v, not %q", kind, p["title"], want)
			}
		}
		title("The first name")
		a.must(200, a.save(admin, id, map[string]string{file: "title: Another\nname: Another\n"}))
		title("Another")
		a.must(200, a.save(admin, id, map[string]string{file: "title: [\n"})) // half typed
		title("Another")
		a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/restore", id), map[string]any{"base": 3, "revision": 1}, "Cookie", admin))
		title("The first name")
		a.must(200, a.save(admin, id, map[string]string{file: "description: none\n"}))
		title("The first name")
	}
}

func TestAnUntestedReleaseNeedsAReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.must(200, a.approve(admin, a.must(200, a.submit(admin, "kali-desktop"))["id"], "E"))
	a.writeCourse("states", stateCourse())
	rel := a.must(200, a.submitCourse(admin, "states"))
	if r := a.step(admin, rel["id"], "approve", map[string]any{"digest": rel["digest"], "reason": "  "}); r.status != 409 || !strings.Contains(r.body["error"].(string), "ay why") {
		t.Fatalf("approved untested without a word: %d %v", r.status, r.body)
	}
	got := a.must(200, a.step(admin, rel["id"], "approve", map[string]any{"digest": rel["digest"], "reason": "tested in class"}))
	if said := a.auditOf("forge.approve_untested"); got["reason"] != "tested in class" || said[len(said)-1]["reason"] != "tested in class" {
		t.Fatalf("the reason: %v, audited %v", got["reason"], said)
	}
}

// Two people who save from the same revision: the second is told, and nothing of the first is lost.
func TestASaveFromAnOldRevisionIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "# Ann\n"}))
	at := fmt.Sprintf("/api/forge/projects/%v", id)
	r := a.do("POST", at+"/save", map[string]any{"base": 1, "files": map[string]string{"courses/pages/one.md": b64("# Admin\n")}}, "Cookie", admin)
	if r.status != 409 || r.body["code"] != "moved" || !strings.Contains(r.body["error"].(string), "ann@example.com") {
		t.Fatalf("a save over Ann's: %d %v", r.status, r.body)
	}
	for _, p := range []string{"../x", "courses/other/one.md", "/etc/x", "courses/pages/../../x"} {
		if r := a.do("POST", at+"/save", map[string]any{"base": 2, "files": map[string]string{p: b64("x")}}, "Cookie", ann); r.status != 422 {
			t.Fatalf("a file at %q: %d %v", p, r.status, r.body)
		}
	}
	if _, body, _ := a.raw("GET", at+"/files/2/courses/pages/one.md", admin); body != "# Ann\n" {
		t.Fatalf("Ann's page: %q", body)
	}
	if status, _, h := a.raw("GET", at+"/files/2/courses/pages/one.md", ann); status != 200 || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("a draft's file is served as %v", h)
	}
}

// A linked repository's projects are read-only here, follow it by a pull, and whoever pulls is one of their makers.
func TestALinkedProjectChangesByPullOnly(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	text, commit := "# One\n", "1111111111111111111111111111111111111111"
	var asked source.Remote
	writer := "Somebody <x@example.com>"
	a.git = func(_ context.Context, r source.Remote) (source.Commit, source.Files, error) {
		asked = r
		if r.HostKey == "" {
			return source.Commit{}, nil, &source.HostKeyError{Host: "git.example", Fingerprint: "SHA256:abc"}
		}
		return source.Commit{ID: commit, Author: writer, Message: "a change", LeftOut: []string{"docs/l"}}, source.Files{"courses/pages/course.yml": []byte(pages("")["course.yml"]), "courses/pages/one.md": []byte(text)}, nil
	}
	a.start()
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	link := map[string]any{"url": "ssh://git@git.example/x.git", "ref": "main", "secret": "PRIVATE"}
	if r := a.do("POST", "/api/forge/sources", link, "Cookie", ann); r.status != 409 || r.body["code"] != "host_key" || r.body["hostKey"] != "SHA256:abc" ||
		r.body["error"] != "The SSH host key of git.example is not confirmed yet; it is SHA256:abc." {
		t.Fatalf("an unknown host: %d %v", r.status, r.body)
	}
	link["hostKey"] = "SHA256:abc"
	status, out := a.post(ann, "/api/forge/sources", mustJSON(link))
	if status != 201 || asked.AllowPrivate || string(asked.Key) != "PRIVATE" {
		t.Fatalf("Ann links it: %d %s, asked for %+v", status, out, asked)
	}
	f := a.must(200, a.do("GET", "/api/forge", nil, "Cookie", ann))
	src := sliceOf(f["sources"])[0].(map[string]any)
	id := sliceOf(f["projects"])[0].(map[string]any)["id"]
	if src["commit"] != commit || src["hasCredential"] != true || strings.Contains(fmt.Sprint(f), "PRIVATE") {
		t.Fatalf("the source: %v", src)
	}
	if r := a.save(ann, id, map[string]string{"courses/pages/one.md": "x"}); r.status != 409 {
		t.Fatalf("a save into a linked project: %d %v", r.status, r.body)
	}
	a.writeCourse("pages", pages("# Mine\n"))
	if r := a.upload(ann, "courses/pages"); r.status != 409 {
		t.Fatalf("an upload over a linked project: %d %v", r.status, r.body)
	}
	// The commit's author is nobody Guildhall knows: Ann, who linked it, made it.
	a.secondPerson(true)
	rel := a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 1}, "Cookie", admin))
	a.must(200, a.step(admin, rel["id"], "submit", map[string]any{}))
	if r := a.approve(ann, rel["id"], ""); r.status != 403 {
		t.Fatalf("who linked it approves it: %d %v", r.status, r.body)
	}
	// A pull brings what changed as one revision with its commit.
	text, commit = "# Two\n", "2222222222222222222222222222222222222222"
	at := fmt.Sprintf("/api/forge/sources/%v", src["id"])
	if status, out := a.post(admin, at+"/pull", nil); status != 200 {
		t.Fatalf("pull: %d %s", status, out)
	}
	if status, out := a.post(admin, at+"/pull", nil); status != 200 || !strings.Contains(string(out), `"new":false`) {
		t.Fatalf("a pull of nothing new: %d %s", status, out)
	}
	p := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", ann))
	if w := fmt.Sprint(p["warnings"]); !strings.Contains(w, "left out docs/l.") || len(sliceOf(p["problems"])) != 0 {
		t.Fatalf("what a link in its docs says: %s, %v", w, p["problems"])
	}
	if revs := a.revisions(ann, id); len(revs) != 2 || revs[0]["commit"] != commit || revs[0]["by"] != adminEmail {
		t.Fatalf("the revisions: %v", revs)
	}
	a.must(204, a.do("POST", at+"/unlink", nil, "Cookie", ann))
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/one.md": "mine now"}))
}

// Retire hides a release and keeps the work. Delete is refused while anything uses the project, and says what.
func TestDeleteSaysWhatUsesAProject(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.must(200, a.approve(admin, a.must(200, a.submit(admin, "kali-desktop"))["id"], "E"))
	a.writeCourse("pages", pages("# One\n"))
	a.writeCourse("states", stateCourse())
	free := a.must(200, a.submitCourse(admin, "pages"))
	a.must(200, a.approve(admin, free["id"], ""))
	used := a.must(200, a.submitCourse(admin, "states"))
	a.must(200, a.approve(admin, used["id"], ""))
	del := func(id any) resp {
		return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/delete", id), nil, "Cookie", admin)
	}
	kali := a.release(admin, a.releaseOf("blueprint_id", a.blueprintVersions(admin, "kali-desktop")[0]["id"]))["projectId"]
	retire := func(column string, project any) {
		t.Helper()
		var id int64
		if err := a.pool.QueryRowContext(t.Context(), fmt.Sprintf("SELECT %s_id FROM releases WHERE published_at IS NOT NULL AND project_id = %v", column, project)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		a.must(204, a.do("POST", fmt.Sprintf("/api/%ss/%d/retire", column, id), nil, "Cookie", admin))
	}
	for _, id := range []any{kali, free["projectId"]} {
		if r := del(id); r.status != 409 || !strings.Contains(r.body["error"].(string), "retire it first") {
			t.Fatalf("deleted while live: %d %v", r.status, r.body)
		}
	}
	a.must(201, a.do("POST", "/api/assignments", map[string]any{"kind": "blueprint", "slug": "kali-desktop", "personIds": []any{a.personID(admin, adminEmail)}}, "Cookie", admin))
	retire("blueprint", kali)
	if r := del(kali); r.status != 409 || !strings.Contains(r.body["error"].(string), "States") || !strings.Contains(r.body["error"].(string), "Assignment of the design") {
		t.Fatalf("a Range design a Course launches and an Assignment gives: %d %v", r.status, r.body)
	}
	a.must(201, a.do("POST", "/api/assignments", map[string]any{"kind": "course", "slug": "states", "personIds": []any{a.personID(admin, adminEmail)}}, "Cookie", admin))
	retire("course", used["projectId"])
	if r := del(used["projectId"]); r.status != 409 || !strings.Contains(r.body["error"].(string), "Assignment") {
		t.Fatalf("an assigned Course: %d %v", r.status, r.body)
	}
	var course int64
	a.pool.QueryRowContext(t.Context(), fmt.Sprintf("SELECT course_id FROM releases WHERE id = %v", free["id"])).Scan(&course)
	a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%d/scoreboard", course), map[string]any{"scoreboard": true}, "Cookie", admin))
	retire("course", free["projectId"])
	a.must(204, del(free["projectId"]))
	if v := a.courseVersions(admin, "pages"); len(v) != 0 {
		t.Fatalf("deleted, and still there: %v", v)
	}
	var kept int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM course_settings WHERE slug = 'pages'").Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("a new project of that name would inherit %d settings: %v", kept, err)
	}
}

// An Author deletes what they made and never published; what people may have used is an Admin's to delete.
func TestAnAuthorDeletesOnlyTheirUnpublishedProjects(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	for _, slug := range []string{"mine", "live"} {
		a.writeCourse(slug, pages("# One\n"))
	}
	mine := a.must(200, a.freeze(ann, "courses/mine"))["projectId"]
	live := a.must(200, a.submitCourse(ann, "live"))
	a.must(200, a.approve(admin, live["id"], ""))
	a.must(200, a.save(bob, mine, map[string]string{"courses/mine/one.md": "# Bob\n"}))
	del := func(cookie string, id any) resp {
		return a.do("POST", fmt.Sprintf("/api/forge/projects/%v/delete", id), nil, "Cookie", cookie)
	}
	if r := del(bob, mine); r.status != 403 || !strings.Contains(r.body["error"].(string), "ann@example.com") {
		t.Fatalf("Bob deletes Ann's: %d %v", r.status, r.body)
	}
	if r := del(ann, live["projectId"]); r.status != 403 {
		t.Fatalf("Ann deletes a published one: %d %v", r.status, r.body)
	}
	a.must(204, del(ann, mine))
}

// An API key works on drafts, whatever its person may do. Every route Guildhall has is tried, so a new one is closed to
// keys until it is put on the list.
func TestAnAPIKeyOpensOnlyTheRoutesForDrafts(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	made := a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 7}, "Cookie", admin))
	key := made["key"].(string)
	with := func(method, path string) int {
		req, _ := http.NewRequest(method, a.url+path, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Cookie", admin) // adds nothing
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		io.Copy(io.Discard, res.Body)
		return res.StatusCode
	}
	open := 0
	for _, route := range server.Routes() {
		method, path, ok := strings.Cut(regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(route, "1"), " ")
		if !ok {
			method, path = "GET", method
		}
		// Written out here again on purpose: work on drafts, their Check and test runs, Scenarios, the
		// guides to writing them, and the agents' way to the same routes.
		draft := regexp.MustCompile(`^(GET /mcp|GET /api/me|GET /api/forge(/(instructions|skills(/1)?|projects/1(/(progress|revisions|files/.*|compare))?|releases/.*|scenarios(/choices)?))?|POST /api/forge/(projects|scenarios|archives|projects/1/(save|restore|release)|releases/1/test|tests/1/solved|ranges/1/destroy))$`).MatchString(method + " " + path)
		status := with(method, path)
		// Its Range 1 is no test's, which is a 404 like one that is not there.
		if draft && (status == 403 || status == 401) || !draft && status != 403 {
			t.Errorf("%s %s with a key: %d", method, path, status)
		}
		if draft {
			open++
		}
	}
	if open != 23 || with("GET", "/api/me/keys") != 403 || with("GET", "/") != 403 {
		t.Fatalf("%d routes are open to a key", open)
	}

	// Guildhall keeps no key, shows it once, and says when it was used.
	var hash []byte
	if err := a.pool.QueryRowContext(t.Context(), "SELECT hash FROM api_keys").Scan(&hash); err != nil || bytes.Contains(hash, []byte(key)) || len(hash) != 32 {
		t.Fatalf("the key is stored as %d bytes: %v", len(hash), err)
	}
	_, list := a.list(admin, "/api/me/keys")
	if len(list) != 1 || list[0]["key"] != nil || list[0]["usedAt"] == nil || strings.Contains(a.logs.String(), key) {
		t.Fatalf("the keys: %v", list)
	}
	// It ends with its time, with its person's access, and by hand.
	a.sql("UPDATE api_keys SET expires_at = created_at")
	if s := with("GET", "/api/me"); s != 401 {
		t.Fatalf("an ended key: %d", s)
	}
	ann := a.author("ann@example.com")
	key = a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "x", "days": 1}, "Cookie", ann))["key"].(string)
	if s := with("GET", "/api/forge"); s != 200 {
		t.Fatalf("Ann's key: %d", s)
	}
	update := func(body map[string]any) {
		a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "ann@example.com")), body, "Cookie", admin))
	}
	update(map[string]any{})
	if s := with("GET", "/api/forge"); s != 403 {
		t.Fatalf("the key of a former Author: %d", s)
	}
	update(map[string]any{"disabled": true, "isAuthor": true})
	update(map[string]any{"isAuthor": true})
	if s := with("GET", "/api/forge"); s != 401 {
		t.Fatalf("a key from before its person was disabled: %d", s)
	}
}

// Authors work in the Forge; nobody else but Admins gets in, and an Author sees no records of people.
func TestTheForgeIsForAuthorsAndAdmins(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	for who, c := range map[string]string{"an Instructor": a.addPerson("instructor@example.com", false, true), "a Trainee": a.addPerson("trainee@example.com", false, false)} {
		for _, path := range []string{"/api/forge", "/api/forge/instructions", "/api/forge/projects/1", "/api/forge/releases/1"} {
			if r := a.do("GET", path, nil, "Cookie", c); r.status != 403 {
				t.Errorf("%s reads %s: %d", who, path, r.status)
			}
		}
		if status, _ := a.post(c, "/api/forge/archives", nil); status != 403 {
			t.Errorf("%s uploads: %d", who, status)
		}
	}
	for _, path := range []string{"/api/people", "/api/assignments/page", "/api/reviews", "/api/audit", "/api/settings", "/api/ludus"} {
		if r := a.do("GET", path, nil, "Cookie", ann); r.status != 403 {
			t.Errorf("an Author reads %s: %d", path, r.status)
		}
	}
}

// Whoever approves a release is told which published designs run the shared copy it replaces, and what no test run proved.
func TestTheApproverIsWarnedOfWhatAReleaseChangesOnLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	a.must(200, a.approve(admin, a.must(200, a.submit(admin, "box"))["id"], "E"))

	a.role("tool", "- name: two\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	rel := a.release(admin, a.must(200, a.submit(admin, "box"))["id"])
	said := strings.Join(strs(rel["warnings"]), " ")
	for _, want := range []string{"Installing its role tool on Ludus updates the copy these Approved Range designs also use", "Not proved by a test run: role tool"} {
		if !strings.Contains(said, want) {
			t.Errorf("the approver is not told %q: %s", want, said)
		}
	}
}

// An approval counts while who gave it may approve: a release that waits to go live is not published on that of someone
// who is no longer an Author, is disabled, or is deleted.
func TestAnApprovalEndsWithTheRightToGiveIt(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(a *app, admin string, bob any){
		"no longer an Author": func(a *app, admin string, bob any) {
			a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", bob), map[string]any{}, "Cookie", admin))
		},
		"disabled": func(a *app, admin string, bob any) {
			a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", bob), map[string]any{"isAuthor": true, "disabled": true}, "Cookie", admin))
		},
		"deleted": func(a *app, admin string, bob any) {
			a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", bob), map[string]any{"isAuthor": true, "disabled": true}, "Cookie", admin))
			a.must(202, a.do("POST", fmt.Sprintf("/api/people/%v/delete", bob), nil, "Cookie", admin))
			eventually(a.t, "Bob gone", func() bool { return a.count("SELECT count(*) FROM people WHERE email = 'bob@example.com'") == 0 })
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			ann := a.author("ann@example.com")
			a.author("bob@example.com")
			a.secondPerson(true)
			a.writeCourse("pages", pages("# One\n"))
			rel := a.must(200, a.submitCourse(ann, "pages"))
			// As a crash between the approval and the publishing leaves it.
			a.sql("UPDATE releases SET state = 'approved', approver = $2, approver_email = 'bob@example.com' WHERE id = $1", rel["id"], a.personID(admin, "bob@example.com"))
			end(a, admin, a.personID(admin, "bob@example.com"))
			if r := a.step(ann, rel["id"], "publish", nil); r.status != 403 || !strings.Contains(r.body["error"].(string), "no longer counts") {
				t.Fatalf("published on Bob's approval: %d %v", r.status, r.body)
			}
			if live := a.live(admin, rel["projectId"]); live != 0.0 {
				t.Fatalf("live: %v", live)
			}
		})
	}
}

// Who helped to make a release is known by email too, so an account deleted and made again does not approve its own work.
func TestANewAccountDoesNotApproveWhatTheOldOneMade(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	a.secondPerson(true)
	a.writeCourse("pages", pages("# One\n"))
	rel := a.must(200, a.submitCourse(ann, "pages"))
	old := a.personID(admin, "ann@example.com")
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", old), map[string]any{"disabled": true}, "Cookie", admin))
	a.must(202, a.do("POST", fmt.Sprintf("/api/people/%v/delete", old), nil, "Cookie", admin))
	eventually(t, "Ann gone", func() bool { return a.count("SELECT count(*) FROM people WHERE email = 'ann@example.com'") == 0 })
	if r := a.approve(a.author("ann@example.com"), rel["id"], ""); r.status != 403 {
		t.Fatalf("Ann's new account approves Ann's work: %d %v", r.status, r.body)
	}
	a.must(200, a.approve(bob, rel["id"], ""))
}

// What blocks a release is judged again as it goes live: here its Range design was retired after the approval, which
// only a crash leaves waiting. A release nobody approved does not go live, and a second approval changes nothing.
func TestOnlyAnApprovedReleaseThatNothingBlocksGoesLive(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	a.approvedKali(admin)
	kali := a.publishedDesign(admin, "kali-desktop")["id"]
	a.writeCourse("one-flag", oneFlagCourse())
	rel := a.must(200, a.submitCourse(ann, "one-flag"))
	if r := a.step(ann, rel["id"], "publish", nil); r.status != 409 {
		t.Fatalf("published without an approval: %d %v", r.status, r.body)
	}
	if r := a.step(admin, rel["id"], "code", map[string]any{"digest": rel["digest"]}); r.status != 409 {
		t.Fatalf("code let in that it does not bring: %d %v", r.status, r.body)
	}
	a.sql("UPDATE releases SET state = 'approved', approver = $2, approver_email = $3 WHERE id = $1", rel["id"], a.personID(admin, adminEmail), adminEmail)
	a.must(204, a.do("POST", fmt.Sprintf("/api/blueprints/%v/retire", kali), nil, "Cookie", admin))
	if r := a.step(ann, rel["id"], "publish", nil); r.status != 409 || a.live(admin, rel["projectId"]) != 0.0 {
		t.Fatalf("live on a retired Range design: %d %v", r.status, r.body)
	}
	a.sql("UPDATE blueprints SET status = 'approved' WHERE id = $1", kali)
	a.must(200, a.step(ann, rel["id"], "publish", nil))
	if r := a.approve(admin, rel["id"], ""); r.status != 409 {
		t.Fatalf("approved again: %d %v", r.status, r.body)
	}
	if r := a.step(ann, rel["id"], "submit", nil); r.status != 409 || a.release(ann, rel["id"])["state"] != "published" {
		t.Fatalf("a published release sent to review again: %d %v", r.status, r.body)
	}
}

// A range config whose YAML aliases name themselves or grow without end is refused by Check, at once.
func TestCheckRefusesAliasesThatGrowWithoutEnd(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	laughs := "    role_vars:\n      l0: &l0 [x, x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i <= 7; i++ {
		laughs += fmt.Sprintf("      l%d: &l%d [%s]\n", i, i, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*l%d, ", i-1), 10), ", "))
	}
	for name, vm := range map[string]string{"an alias of itself": "    role_vars: &v\n      self: *v\n", "a huge expansion": laughs} {
		a.boxWith(vm)
		start := time.Now()
		if p := a.problemOf(ann, "blueprints/box"); p == "" || time.Since(start) > 5*time.Second {
			t.Errorf("%s: %q after %v", name, p, time.Since(start))
		}
	}
}

// An approved release that did not go live, as its process died or Ludus refused an install, is tried again by itself:
// each on its own, later and later, with the reason shown, so none holds up another or its project's next release.
func TestAnApprovedReleaseIsTriedAgainByItself(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	design := a.must(200, a.submit(admin, "box"))
	a.ludus.FailTimes("PUT", "/api/v2/ansible/role/fromtar", "", 3)
	if r := a.approve(admin, design["id"], "E"); r.status == 200 || a.live(admin, design["projectId"]) != 0.0 {
		t.Fatalf("live although its role is not installed: %d %v", r.status, r.body)
	}
	a.writeCourse("pages", pages("# One\n"))
	course := a.must(200, a.submitCourse(admin, "pages"))
	a.sql("UPDATE releases SET state = 'approved', approver = $2, approver_email = $3 WHERE id = $1", course["id"], a.personID(admin, adminEmail), adminEmail) // and then it died

	goOn := func() { a.cat.GoOn(t.Context(), audit.New(a.pool, a.auditKeep)) } // its error is for the log
	a.advance(time.Minute)
	goOn()
	if a.live(admin, course["projectId"]) != 1.0 {
		t.Fatal("a Course's release waits behind a design that cannot be installed")
	}
	got := a.release(admin, design["id"])
	if got["state"] != "approved" || !strings.Contains(fmt.Sprint(got["problem"]), "role tool") || got["triesAt"] == nil {
		t.Fatalf("the release that failed: %v", got)
	}
	before := len(a.ludus.Calls())
	a.advance(time.Minute)
	goOn()
	if n := len(a.ludus.Calls()); n != before {
		t.Fatalf("tried again a minute after the second try: %d calls", n-before)
	}
	a.advance(time.Minute)
	goOn() // the third try fails, and is followed by a longer wait
	a.advance(3 * time.Minute)
	goOn()
	if a.live(admin, design["projectId"]) != 0.0 {
		t.Fatal("the wait after a third try is no longer")
	}
	a.advance(time.Minute)
	goOn()
	if a.live(admin, design["projectId"]) != 1.0 {
		t.Fatalf("not live once Ludus takes the role: %v", a.release(admin, design["id"]))
	}
	byItself := func(action string) (out []map[string]any) {
		for _, e := range a.auditEvents(admin, url.Values{"action": {action}}) {
			if e["principal"] == "guildhall" {
				out = append(out, e)
			}
		}
		return out
	}
	if n := len(byItself("catalog.install_dependency")); n != 1 {
		t.Fatalf("the install by itself is in the audit %d times", n)
	}
	if live := byItself("forge.publish"); len(live) != 2 {
		t.Fatalf("what went live by itself is not in the audit: %v", live)
	}
}

// An upload says which revisions it was made from, like a save: one over a colleague's work is refused by name, and so
// is a key's release over one a colleague sent to review.
func TestAnUploadOrAKeyDoesNotRunOverAColleague(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann := a.author("ann@example.com")
	up := func(cookie, query, page string) resp {
		t.Helper()
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		for f, s := range pages(page) {
			if err := w.WriteHeader(&tar.Header{Name: "courses/pages/" + f, Mode: 0o644, Size: int64(len(s))}); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, s); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		status, b := a.post(cookie, "/api/forge/archives"+query, buf.Bytes())
		r := resp{status: status}
		if json.Unmarshal(b, &r.body) != nil {
			var list []map[string]any
			json.Unmarshal(b, &list)
			r.body = list[0]
		}
		return r
	}
	first := a.must(200, up(ann, "", "# One\n"))
	a.must(200, a.save(admin, first["projectId"], map[string]string{"courses/pages/one.md": "# Admin\n"}))
	for _, q := range []string{"", "?base=courses/pages@1"} {
		r := up(ann, q, "# Ann\n")
		moved := sliceOf(r.body["moved"])
		if r.status != 409 || r.body["code"] != "moved" || len(moved) != 1 || !strings.Contains(r.body["error"].(string), adminEmail) {
			t.Fatalf("an upload%s over the Admin's save: %d %v", q, r.status, r.body)
		}
		if m := moved[0].(map[string]any); m["project"] != "courses/pages" || m["revision"] != 2.0 || m["by"] != adminEmail {
			t.Fatalf("what it would run over: %v", m)
		}
	}
	if r := a.must(200, up(ann, "", "# Admin\n")); r["new"] != false {
		t.Fatalf("the same files again: %v", r)
	}
	if r := a.must(200, up(ann, "?base=courses/pages@2", "# Ann\n")); r["revision"] != 3.0 {
		t.Fatalf("on top of the newest: %v", r)
	}
	for _, q := range []string{"?base=pages", "?base=courses/pages@x"} {
		if r := up(ann, q, "# Ann\n"); r.status != 400 {
			t.Fatalf("an upload%s: %d %v", q, r.status, r.body)
		}
	}

	// The Admin sends it to review; Ann's agent saves a draft and may not end that review.
	at := fmt.Sprintf("/api/forge/projects/%v", first["projectId"])
	rel := a.must(200, a.do("POST", at+"/release", map[string]any{"base": 3}, "Cookie", admin))
	a.must(200, a.step(admin, rel["id"], "submit", map[string]any{}))
	a.must(200, a.save(ann, first["projectId"], map[string]string{"courses/pages/one.md": "# Later\n"}))
	key := a.key(ann)
	r := a.do("POST", at+"/release", map[string]any{"base": 4}, "Authorization", "Bearer "+key)
	if r.status != 409 || !strings.Contains(r.body["error"].(string), adminEmail) || a.release(admin, rel["id"])["state"] != "review" {
		t.Fatalf("a key's release over the Admin's review: %d %v", r.status, r.body)
	}
	a.must(200, a.do("POST", at+"/release", map[string]any{"base": 4}, "Cookie", ann)) // Ann herself, who sees the page, may
}

// Whoever linked a repository is a maker of what came from it, also once it is unlinked, whoever pulled one of that release;
// and someone a pulled commit names as its author or committer does not approve it either, though nobody checked that.
func TestWhoBroughtARepositoryDoesNotApproveIt(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	commit := source.Commit{ID: strings.Repeat("1", 40), Author: "Dan <Dan@Example.com>", Emails: []string{"dan@example.com", "eve@example.com"}, Message: "a change"}
	text := "# One\n"
	a.git = func(context.Context, source.Remote) (source.Commit, source.Files, error) {
		return commit, source.Files{"courses/pages/course.yml": []byte(pages("")["course.yml"]), "courses/pages/one.md": []byte(text)}, nil
	}
	a.start()
	a.secondPerson(true)
	admin := a.adminCookie()
	cookies := map[string]string{}
	for _, n := range []string{"ann", "bob", "carl", "dan", "eve"} {
		cookies[n] = a.author(n + "@example.com")
	}
	if status, out := a.post(cookies["ann"], "/api/forge/sources", []byte(`{"url": "https://git.example/x.git", "ref": "main"}`)); status != 201 {
		t.Fatalf("link: %d %s", status, out)
	}
	f := a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))
	src := fmt.Sprintf("/api/forge/sources/%v", sliceOf(f["sources"])[0].(map[string]any)["id"])
	id := sliceOf(f["projects"])[0].(map[string]any)["id"]
	pull := func(n, now string) {
		t.Helper()
		text = now
		if status, out := a.post(cookies[n], src+"/pull", nil); status != 200 {
			t.Fatalf("pull: %d %s", status, out)
		}
	}
	// released sends the newest revision to review as the Admin, has each of refused refused, and by approve it.
	released := func(revision int, by string, refused ...string) {
		t.Helper()
		rel := a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": revision}, "Cookie", admin))
		a.must(200, a.step(admin, rel["id"], "submit", map[string]any{}))
		for _, n := range refused {
			if r := a.approve(cookies[n], rel["id"], ""); r.status != 403 {
				t.Errorf("revision %d approved by %s: %d %v", revision, n, r.status, r.body)
			}
			if w := a.release(cookies[n], rel["id"])["whyNot"]; w == "" {
				t.Errorf("revision %d: the page tells %s nothing", revision, n)
			}
		}
		a.must(200, a.approve(cookies[by], rel["id"], ""))
	}
	released(1, "bob", "ann", "dan", "eve")
	commit.Emails = []string{"x@example.com"}
	pull("bob", "# Two\n")
	commit.Emails = []string{"carl@example.com"}
	pull("carl", "# Three\n")
	released(3, "dan", "ann", "bob", "carl")
	commit.Emails = nil
	pull("carl", "# Four\n")
	released(4, "bob", "ann", "carl")
	a.must(204, a.do("POST", src+"/unlink", nil, "Cookie", admin))
	a.must(200, a.save(cookies["carl"], id, map[string]string{"courses/pages/one.md": "# Five\n"}))
	released(5, "ann", "carl")

	// Ann links it again and Bob pulls. That she unlinks it, and that Carl links it after her, frees her of nothing.
	link := func(n string) {
		t.Helper()
		if status, out := a.post(cookies[n], "/api/forge/sources", []byte(`{"url": "https://git.example/x.git", "ref": "main"}`)); status != 201 {
			t.Fatalf("link: %d %s", status, out)
		}
		src = fmt.Sprintf("/api/forge/sources/%v", sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))["sources"])[0].(map[string]any)["id"])
	}
	link("ann")
	pull("bob", "# Six\n")
	a.must(204, a.do("POST", src+"/unlink", nil, "Cookie", cookies["ann"]))
	now := int(a.count("SELECT max(number) FROM revisions"))
	released(now, "dan", "ann", "bob")
	link("ann")
	pull("bob", "# Seven\n")
	a.must(204, a.do("POST", src+"/unlink", nil, "Cookie", cookies["ann"]))
	link("carl")
	pull("bob", "# Eight\n")
	a.must(204, a.do("POST", src+"/unlink", nil, "Cookie", admin))
	now = int(a.count("SELECT max(number) FROM revisions"))
	released(now, "dan", "ann", "bob", "carl")
	// What someone else saves once that is live is not theirs.
	a.must(200, a.save(cookies["bob"], id, map[string]string{"courses/pages/one.md": "# Nine\n"}))
	released(now+1, "ann", "bob")
}

// What holds much memory at once, an upload, a large save, a Git read, gets one of two slots or is told to come back.
func TestOnlyTwoLargeImportsAtOnce(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	in, out := make(chan struct{}), make(chan struct{})
	a.git = func(context.Context, source.Remote) (source.Commit, source.Files, error) {
		in <- struct{}{}
		<-out
		return source.Commit{}, nil, errors.New("gone")
	}
	a.start()
	admin := a.adminCookie()
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(admin, "courses/pages"))["projectId"]
	link := func(n int) resp {
		return a.do("POST", "/api/forge/sources", map[string]any{"url": fmt.Sprintf("https://git.example/%d.git", n), "ref": "main"}, "Cookie", admin)
	}
	done := make(chan int, 2)
	for n := range 2 {
		go func() { done <- link(n).status }()
		<-in
	}
	large := map[string]string{"courses/pages/one.md": strings.Repeat("x", 1<<20)}
	for what, r := range map[string]resp{"a third repository": link(3), "an upload": a.upload(admin, "courses/pages"), "a large save": a.save(admin, id, large)} {
		if r.status != 503 || r.body["code"] != "busy" || r.header.Get("Retry-After") == "" && what != "an upload" {
			t.Errorf("%s while two are read: %d %v", what, r.status, r.body)
		}
	}
	a.must(200, a.save(admin, id, map[string]string{"courses/pages/one.md": "# Two\n"}))
	close(out)
	for range 2 {
		if s := <-done; s != 409 {
			t.Errorf("a repository that is gone: %d", s)
		}
	}
	a.must(200, a.save(admin, id, large))
	a.must(200, a.upload(admin, "courses/pages"))
}

// loans is what a test run of a role borrows its place on Ludus with.
type loans struct {
	*app
	admin string
}

// holds is the content of the role tool that Ludus was sent last.
func (a loans) holds() string {
	in := a.ludus.Installs()
	return regexp.MustCompile("one|two|three|four").FindString(fmt.Sprintf("%s", in[len(in)-1].Files["tasks/main.yml"]))
}

// design makes a release of the Range design slug whose role tool says tasks.
func (a loans) design(cookie, slug, tasks string) map[string]any {
	a.t.Helper()
	a.role("tool", "- name: "+tasks+"\n  ansible.builtin.debug:\n")
	a.writeBlueprint(slug, "debian-13-x64-server-template")
	f := filepath.Join(a.content, "blueprints", slug, "range-config.yml")
	b, _ := os.ReadFile(f)
	checkFixture(a.t, os.WriteFile(f, append(b, "    roles: [tool]\n"...), 0o644))
	return a.must(200, a.freeze(cookie, "blueprints/"+slug))
}

func (a loans) publish(cookie, slug, tasks string) map[string]any {
	a.t.Helper()
	rel := a.design(cookie, slug, tasks)
	a.must(200, a.step(cookie, rel["id"], "submit", map[string]any{"note": ""}))
	a.must(200, a.approve(a.admin, rel["id"], "E"))
	return rel
}

func (a loans) letIn(rel map[string]any) {
	a.t.Helper()
	a.must(200, a.step(a.admin, rel["id"], "code", map[string]any{"digest": rel["digest"]}))
}

func (a loans) tryTest(cookie string, rel map[string]any) resp {
	return a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel["id"]), map[string]any{"unit": ""}, "Cookie", cookie)
}

func (a loans) test(cookie string, rel map[string]any) float64 {
	a.t.Helper()
	return a.must(202, a.tryTest(cookie, rel))["id"].(float64)
}

func (a loans) back() error { return a.cat.PutBack(a.t.Context(), audit.New(a.pool, a.auditKeep)) }

// waits returns once Range id waits, and says why.
func (a loans) waits(cookie string, id float64, why string) {
	a.t.Helper()
	eventually(a.t, "a Range that says it waits", func() bool { return strings.Contains(fmt.Sprint(a.ranges(cookie)[id]["error"]), why) })
	if got := a.ranges(cookie)[id]["state"]; got != "launching" {
		a.t.Fatalf("a launch that waits is %v", got)
	}
}

// finish ends the one deploy that runs.
func (a loans) finish(cookie string, id float64) {
	a.t.Helper()
	if r := a.waitState(cookie, id, "deploying"); r["error"] != "" {
		a.t.Fatalf("it no longer waits, and says %v", r["error"])
	}
	for k, r := range a.ludus.Ranges() {
		if r.RangeState == "DEPLOYING" {
			a.ludus.FinishDeploy(k, "SUCCESS")
		}
	}
	a.waitState(cookie, id, "deployed")
}

func borrows(t *testing.T) loans {
	a := newApp(t)
	return loans{a, a.adminCookie()}
}

// Ludus holds one role of a name. A test run's takes the live one's place for as long as its deploy and no longer, and
// nobody launches unpublished code meanwhile: a launch waits, and goes on by itself.
func TestATestRunBorrowsTheRoleOnlyWhileItDeploys(t *testing.T) {
	t.Parallel()
	a := borrows(t)
	ann, tom := a.author("ann@example.com"), a.addPerson("tom@example.com", false, false)
	live := a.publish(ann, "box", "one")
	rel := a.design(ann, "box", "two")
	if got := strs(a.release(a.admin, rel["id"])["replaces"]); len(got) != 1 || !strings.HasPrefix(got[0], "role tool: ") || !strings.Contains(got[0], "box") {
		t.Fatalf("what it replaces: %v", got)
	}
	a.letIn(rel)
	if a.holds() != "one" {
		t.Fatal("the role came before any test run needs it")
	}
	id := a.test(ann, rel)
	a.waitState(ann, id, "deploying")
	if a.holds() != "two" {
		t.Fatal("a test run without its code")
	}
	learner := a.launch(tom, map[string]any{"blueprintId": live["blueprintId"]})["id"].(float64)
	a.waits(tom, learner, "unpublished version of the role tool")
	if err := a.back(); err != nil || a.holds() != "two" {
		t.Fatalf("taken away under a deploy: %v", err)
	}
	if n := len(a.ludus.Ranges()); n != 1 {
		t.Fatalf("Ludus has %d Ranges, one of them a learner's on unpublished code", n)
	}
	a.finish(ann, id)

	// Ludus fails: the Admin is told, it is tried again, and the learner waits on.
	a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	if err := a.back(); err == nil {
		t.Fatal("Ludus failed, and nothing said so")
	}
	said := func() (out string) {
		for _, d := range a.dependencyRows(a.admin, "role", "tool") {
			out += fmt.Sprint(d["testOnly"])
		}
		return out
	}
	if got := said(); !strings.Contains(got, "could not put version") {
		t.Fatalf("the Admin page Roles and templates: %q", got)
	}
	if ev := a.auditEvents(a.admin, url.Values{"action": {"catalog.put_back"}}); len(ev) != 1 || ev[0]["outcome"] != "failed" {
		t.Fatalf("the audit: %v", ev)
	}
	a.waits(tom, learner, "unpublished version of the role tool")
	if err := a.back(); err != nil || a.holds() != "one" || said() != "" {
		t.Fatalf("the live role is not back: %v %q", err, said())
	}
	a.waitState(tom, learner, "deploying")
	if a.ranges(ann)[id] == nil {
		t.Fatal("the test Range went with its role")
	}
	n := len(a.ludus.Installs())
	if err := a.back(); err != nil || len(a.ludus.Installs()) != n {
		t.Fatalf("put back again and again: %v", err)
	}

	// Another test run waits for the learner's deploy, which reads the live role.
	id = a.test(ann, rel)
	a.waits(ann, id, "Another Range is deploying")
	if a.holds() != "one" {
		t.Fatal("the role changed under a learner's deploy")
	}
	a.finish(tom, learner)
	a.finish(ann, id)
	if u := a.release(ann, rel["id"])["untested"]; u != "" {
		t.Fatalf("after a passed test run: %v", u)
	}

	// Its release makes it the live one, which nothing takes away.
	a.must(200, a.step(ann, rel["id"], "submit", map[string]any{"note": ""}))
	a.must(200, a.do("POST", fmt.Sprintf("/api/forge/releases/%v/review/approve", rel["id"]), map[string]any{"digest": rel["digest"], "rank": "E"}, "Cookie", a.admin))
	if err := a.back(); err != nil || a.holds() != "two" || a.live(a.admin, rel["projectId"]) != 2.0 {
		t.Fatalf("the role of the live release was replaced: %v", err)
	}
}

// Two releases that bring one role take turns, each run proving its own; then Ludus gets exactly what it held before
// the first, and not the newest version a live design names.
func TestTwoReleasesTestOneRoleInTurn(t *testing.T) {
	t.Parallel()
	a := borrows(t)
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	a.publish(ann, "first", "one")
	a.publish(ann, "second", "two") // runs for both now, and version one is history
	three, four := a.design(ann, "third", "three"), a.design(bob, "fourth", "four")
	a.letIn(four)
	a.letIn(three)
	x := a.test(bob, four) // the newer version first: that makes the other no history
	a.waitState(bob, x, "deploying")
	y := a.test(ann, three)
	a.waits(ann, y, "Another Range is deploying")
	if a.holds() != "four" {
		t.Fatal("replaced under its test")
	}
	a.finish(bob, x)
	a.waitState(ann, y, "deploying")
	if a.holds() != "three" {
		t.Fatalf("a test run of other code than its own: %s", a.holds())
	}
	a.finish(ann, y)
	// As a kill leaves it between two calls: Guildhall does not know which of them Ludus holds.
	a.sql("UPDATE dependencies SET installed_at = NULL WHERE lent_over IS NOT NULL")
	if err := a.back(); err != nil || a.holds() != "two" {
		t.Fatalf("Ludus holds %s: %v", a.holds(), err)
	}
}

// An Admin's word for the code of test runs holds for a week, and for the live designs they were shown.
func TestLettingCodeInHoldsOnlyWhileItFits(t *testing.T) {
	t.Parallel()
	a := borrows(t)
	ann := a.author("ann@example.com")
	a.publish(ann, "box", "one")
	rel := a.design(ann, "box", "two")
	a.letIn(rel)
	refused := func(when string) {
		t.Helper()
		if r := a.tryTest(ann, rel); r.status != 403 || !strings.Contains(errText(r), "again") {
			t.Fatalf("%s: %d %v", when, r.status, r.body)
		}
		if by := a.release(a.admin, rel["id"])["codeBy"]; by != "" {
			t.Fatalf("%s the page says %v let it in", when, by)
		}
		a.letIn(rel)
	}
	a.advance(8 * 24 * time.Hour)
	refused("after 8 days")
	a.publish(ann, "other", "one") // one more live design on the role it takes the place of
	refused("after another design went live")
	a.waitState(ann, a.test(ann, rel), "deploying")
}

// A colleague's test run ends nobody else's Range and takes the place of no one's results. An approval goes by the
// newest that finished, and says whose it was.
func TestATestRunIsItsAuthorsOwn(t *testing.T) {
	t.Parallel()
	a := borrows(t)
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	rel := a.design(ann, "box", "one")
	a.letIn(rel)
	shown := func(cookie string) (out []string) {
		for _, x := range sliceOf(a.release(cookie, rel["id"])["tests"]) {
			x := x.(map[string]any)
			out = append(out, fmt.Sprint(x["by"], " ", x["state"], " ", x["counts"]))
		}
		return out
	}
	hers := a.test(ann, rel)
	a.finish(ann, hers)
	end := func() string {
		var at db.Time
		if err := a.pool.QueryRowContext(t.Context(), "SELECT look_until FROM ranges WHERE id = $1", int64(hers)).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at.Time.String()
	}
	before := end()
	his := a.test(bob, rel)
	a.waitState(bob, his, "deploying")
	a.advance(time.Minute)
	a.rounds(lifetimeSweep)
	if end() != before {
		t.Fatal("a colleague's test run ends hers")
	}
	if got := shown(ann); !slices.Equal(got, []string{"ann@example.com passed true"}) {
		t.Fatalf("Ann sees %v", got)
	}
	if got := shown(bob); !slices.Equal(got, []string{"bob@example.com launching false", "ann@example.com passed true"}) {
		t.Fatalf("Bob sees %v", got)
	}
	if u := a.release(a.admin, rel["id"])["untested"]; u != "" {
		t.Fatalf("a run that did not finish counts: %v", u)
	}
	a.finish(bob, his)
	if got := shown(ann); !slices.Equal(got, []string{"ann@example.com passed false", "bob@example.com passed true"}) {
		t.Fatalf("Ann sees %v", got)
	}
}

// Whatever a project holds, the browser gets it as bytes to save: nothing in it runs in Guildhall's own origin.
func TestAProjectFileIsNeverAPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	files := pages("<script>alert(1)</script>")
	for _, f := range []string{"x.html", "x.svg", "x.js", "x.xml"} {
		files[f] = "<svg xmlns='http://www.w3.org/2000/svg' onload='alert(1)'><script>alert(1)</script></svg>"
	}
	a.writeCourse("pages", files)
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	for f := range files {
		r := a.do("GET", fmt.Sprintf("/api/forge/projects/%v/files/1/courses/pages/%s", id, f), nil, "Cookie", ann)
		if h := r.header; r.status != 200 || h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
			t.Errorf("%s: %d %v", f, r.status, h)
		}
	}
	a.must(200, a.save(ann, id, map[string]string{"courses/pages/a.html": "\x89PNG\r\n\x1a\n<script>alert(1)</script>"}))
	if r := a.do("GET", fmt.Sprintf("/api/forge/projects/%v/files/2/courses/pages/a.html", id), nil, "Cookie", ann); r.header.Get("Content-Type") != "image/png" ||
		r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Errorf("an image: %v", r.header)
	}
}

// Check says what is wrong with the settings and with every unit at once, each with the field it is about. A unit that
// waits for its Range design hides no other.
func TestCheckNamesTheFieldOfEveryUnitsFirstProblem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	a.writeCourse("many", map[string]string{"a.md": "text", "course.yml": `title: Many
objectives: [one, one]
units:
  - {kind: page, key: a, title: A, page: a.md}
  - {kind: page, key: b, title: B, page: missing.md}
  - kind: quiz
    key: c
    title: C
    pass_mark: 0.8
    questions:
      - {key: q, prompt: Q, answer: x, choices: [{key: x, text: X}, {key: y, text: ""}]}
  - {kind: range, key: d, title: D, blueprint: nowhere, instructions: a.md}
  - {kind: page, title: E, page: a.md}
`})
	problems := func(id any) (out []string) {
		for _, x := range sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", ann))["problems"]) {
			x := x.(map[string]any)
			out = append(out, strings.TrimSpace(fmt.Sprintf("%v %v %v %v", x["path"], or(x["unit"]), or(x["field"]), or(x["needs"]))))
		}
		return out
	}
	in := "courses/many/course.yml"
	got := problems(a.must(200, a.upload(ann, "courses/many"))["projectId"])
	if want := []string{in + " - objectives/1 -", in + " b units/1/page -", in + " c units/2/questions/0/choices/1/text -", in + " d units/3/blueprint nowhere", in + " 5 units/4/key -"}; !slices.Equal(got, want) {
		t.Errorf("a Course: %q", got)
	}
	many := a.must(200, a.upload(ann, "courses/many"))["projectId"]
	a.must(200, a.save(ann, many, map[string]string{in: "title: Many\ndescription: " + strings.Repeat("x", 2001) + "\nunits:\n  - {kind: page, key: a, title: A, page: a.md}\n"}))
	if got = problems(many); !slices.Equal(got, []string{in + " - description -"}) {
		t.Errorf("a long description: %q", got)
	}
	// The right answer is one that is there: a key of an answer that went means none, and not the next of that name.
	a.must(200, a.save(ann, many, map[string]string{in: "title: Many\nunits:\n  - kind: quiz\n    key: c\n    title: C\n    pass_mark: 0.8\n    questions: [{key: q, prompt: Q, answer: b, choices: [{key: a, text: A}, {key: c, text: C}]}]\n"}))
	if got = problems(many); !slices.Equal(got, []string{in + " c units/0/questions/0/answer -"}) {
		t.Errorf("an answer that no choice has: %q", got)
	}
	a.writeBlueprint("lab", "no-such-template")
	got = problems(a.must(200, a.upload(ann, "blueprints/lab"))["projectId"])
	if want := []string{"blueprints/lab/range-config.yml {{ range_id }}-box ludus/0/template -"}; !slices.Equal(got, want) {
		t.Errorf("a Range design: %q", got)
	}
	// What an approval would refuse, Check says first: a Linux Workstation that no .rdp file opens.
	a.writeBlueprint("lab", "debian-13-x64-server-template")
	lab := a.must(200, a.upload(ann, "blueprints/lab"))["projectId"]
	a.must(200, a.save(ann, lab, map[string]string{"blueprints/lab/guildhall.yml": "workstation: {vm: \"{{ range_id }}-box\", default: debian-13-x64-server-template, allowed: [debian-13-x64-server-template]}\n"}))
	if got = problems(lab); !slices.Equal(got, []string{"blueprints/lab/range-config.yml {{ range_id }}-box ludus/0/roles -"}) {
		t.Errorf("a Linux Workstation without remote desktop: %q", got)
	}
	if r := a.do("GET", "/api/forge/templates", nil, "Cookie", ann); r.status != 200 || !slices.ContainsFunc(sliceOf(r.body["templates"]), func(v any) bool {
		return fmt.Sprint(v) == "map[built:false name:win2022-server-x64-template windows:true]"
	}) {
		t.Errorf("the templates: %d %v", r.status, r.body)
	}
	// The editor marks mistakes by the schema that this very Ludus serves, and does without where it serves none.
	if r := a.do("GET", "/api/forge/config-schema", nil, "Cookie", ann); r.status != 200 || r.body["type"] != "object" {
		t.Errorf("the schema: %d %v", r.status, r.body)
	}
	a.ludus.FailNext("GET", "/ludus/schemas/range-config.json", "", 404)
	if r := a.do("GET", "/api/forge/config-schema", nil, "Cookie", ann); r.status != 200 || r.body != nil {
		t.Errorf("no schema: %d %v", r.status, r.body)
	}
}

// What Ludus 2.3.11 would refuse only at the launch, Check says first, at its field.
func TestCheckHoldsARangeDesignToWhatLudusTakes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	a.writeBlueprint("lab", "debian-13-x64-server-template")
	id := a.must(200, a.upload(ann, "blueprints/lab"))["projectId"]
	vm := func(name, host string, vlan, octet, ram, cpus any, more string) string {
		return fmt.Sprintf("  - {vm_name: %q, hostname: %q, template: debian-13-x64-server-template, vlan: %v, ip_last_octet: %v, ram_gb: %v, cpus: %v%s}\n", name, host, vlan, octet, ram, cpus, more)
	}
	dc := ", windows: {sysprep: true}, domain: {fqdn: lab.local, role: member}"
	good := vm("a", "a", 10, 10, 2, 2, "")
	for name, c := range map[string]struct{ vms, field, says string }{
		"what it takes":           {good + vm("b", "{{ range_id }}-b", 255, 253, 4096, 512, "") + vm("c", "c", 2, 1, 1, 1, ""), "", ""},
		"a rule of no VM":         {good + "network: {rules: [{name: in, vlan_src: 10, vlan_dst: 30, protocol: all, ports: all, action: ACCEPT}]}\n", "", "names VLAN 30, which no VM is in"},
		"a rule of its VMs":       {good + "network: {rules: [{name: in, vlan_src: 10, vlan_dst: public, protocol: all, ports: all, action: ACCEPT}]}\n", "", ""},
		"a role that waits":       {vm("a", "a", 10, 10, 2, 2, ", roles: [{name: tool, depends_on: [{vm_name: gone, role: tool}]}]"), "", "on the VM gone, which is not there"},
		"a VLAN of 1":             {vm("a", "a", 1, 10, 2, 2, ""), "ludus/0/vlan", "from 2 to 255"},
		"a VLAN of 256":           {good + vm("b", "b", 256, 10, 2, 2, ""), "ludus/1/vlan", "from 2 to 255"},
		"the address 254":         {vm("a", "a", 10, 254, 2, 2, ""), "ludus/0/ip_last_octet", "from 1 to 253"},
		"one address twice":       {good + vm("b", "b", 10, 10, 2, 2, ""), "ludus/1/ip_last_octet", "VM a has this address"},
		"half a GB":               {vm("a", "a", 10, 10, 0.5, 2, ""), "ludus/0/ram_gb", "whole number of GB"},
		"a GB and a half":         {vm("a", "a", 10, 10, 1.5, 2, ""), "ludus/0/ram_gb", "whole number of GB"},
		"no CPU":                  {vm("a", "a", 10, 10, 2, 0, ""), "ludus/0/cpus", "from 1 to 512"},
		"a hostname with a _":     {vm("a", "a_b", 10, 10, 2, 2, ""), "ludus/0/hostname", "letters, digits"},
		"a hostname twice":        {good + vm("b", "a", 10, 11, 2, 2, ""), "ludus/1/hostname", "another VM"},
		"a name twice":            {good + vm("a", "b", 10, 11, 2, 2, ""), "ludus/1/vm_name", "another VM"},
		"one name to Windows":     {vm("a", "{{ range_id }}-desktop-one", 10, 10, 2, 2, dc) + vm("b", "{{ range_id }}-desktop-two", 10, 11, 2, 2, dc), "ludus/1/hostname", "Windows keeps 15"},
		"one name, two domains":   {vm("a", "{{ range_id }}-desktop-one", 10, 10, 2, 2, dc) + vm("b", "{{ range_id }}-desktop-two", 10, 11, 2, 2, strings.Replace(dc, "lab.", "other.", 1)), "", "Windows keeps the first 15"},
		"a long name to Windows":  {vm("a", "{{ range_id }}-workstation", 10, 10, 2, 2, ", windows: {sysprep: true}"), "", "Windows keeps the first 15"},
		"a long name, but Linux":  {vm("a", "{{ range_id }}-workstation", 10, 10, 2, 2, ""), "", ""},
		"a name of 15 to Windows": {vm("a", "{{ range_id }}-desktop1", 10, 10, 2, 2, ", windows: {sysprep: true}"), "", ""},
	} {
		a.must(200, a.save(ann, id, map[string]string{"blueprints/lab/range-config.yml": "ludus:\n" + c.vms, "ansible/roles/tool/tasks/main.yml": "- name: one\n  ansible.builtin.debug:\n", "ansible/roles/tool/meta/main.yml": "galaxy_info: {role_name: tool}\n"}))
		p := a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", ann))
		probs, warns := sliceOf(p["problems"]), fmt.Sprint(p["warnings"])
		switch {
		case c.field == "" && len(probs) != 0, c.field != "" && len(probs) != 1:
			t.Errorf("%s: %v", name, probs)
		case c.field != "":
			x := probs[0].(map[string]any)
			if x["field"] != c.field || !strings.Contains(fmt.Sprint(x["message"]), c.says) || x["path"] != "blueprints/lab/range-config.yml" {
				t.Errorf("%s: %v", name, x)
			}
		case c.says == "" && warns != "[]", !strings.Contains(warns, c.says):
			t.Errorf("%s: %v", name, warns)
		}
	}
}

// What people did is kept by the keys of a Course. A release that lacks one that was live is let through, and whoever
// makes it and whoever approves it are told.
func TestALostKeyIsSaidAndStopsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	quiz := func(unit, question string) string {
		return "  - {kind: quiz, key: " + unit + ", title: Q, pass_mark: 1, questions: [{key: " + question + ", prompt: P, answer: a, choices: [{key: a, text: A}, {key: b, text: B}]}]}\n"
	}
	page := "  - {kind: page, key: %s, title: One, page: one.md}\n"
	units := func(us ...string) map[string]string {
		return map[string]string{"course.yml": "title: Keys\nunits:\n" + strings.Join(us, ""), "one.md": "text"}
	}
	a.writeCourse("keys", units(fmt.Sprintf(page, "one"), quiz("quiz", "q1")))
	first := a.must(200, a.submitCourse(admin, "keys"))
	id := first["projectId"]
	if w := fmt.Sprint(first["warnings"]); w != "[]" {
		t.Fatalf("the first release: %s", w)
	}
	a.must(200, a.approve(admin, first["id"], ""))
	warnings := func(us ...string) string {
		t.Helper()
		a.must(200, a.save(admin, id, map[string]string{"courses/keys/course.yml": units(us...)["course.yml"]}))
		return fmt.Sprint(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", id), nil, "Cookie", admin))["warnings"])
	}
	if w := warnings(quiz("quiz", "q1"), fmt.Sprintf(page, "one")); w != "[]" {
		t.Fatalf("the same keys in another order: %s", w)
	}
	// A unit with another key, and one that is broken besides: both are said.
	w := warnings(fmt.Sprintf(page, "two"), quiz("quiz", "q2"), "  - {kind: page, key: new, title: New, page: none.md}\n")
	if !strings.Contains(w, `the unit "one" (One)`) || !strings.Contains(w, "is another unit, and the XP of a Range Unit can be earned again") || !strings.Contains(w, `the question "q1" in the unit "quiz"`) {
		t.Fatalf("lost keys: %s", w)
	}
	w = warnings(fmt.Sprintf(page, "two"), quiz("quiz", "q1"))
	a.writeCourse("keys", units(fmt.Sprintf(page, "two"), quiz("quiz", "q1")))
	next := a.must(200, a.submitCourse(admin, "keys"))
	if got := fmt.Sprint(next["warnings"]); got != w || !strings.Contains(got, `the unit "one"`) || strings.Contains(got, "q1") {
		t.Fatalf("the approver reads %s, and Check said %s", got, w)
	}
	if got := a.must(200, a.approve(admin, next["id"], "")); got["state"] != "published" {
		t.Fatalf("it is not stopped: %v", got)
	}
	// Two releases on, the first one's key still counts.
	if w := warnings(quiz("quiz", "q1")); !strings.Contains(w, `"one"`) || !strings.Contains(w, `"two"`) {
		t.Fatalf("after two releases: %s", w)
	}
}

// A page of the older form has no key: it goes by its file. The starter Course, published twice as it is, loses none.
func TestAPageWithoutAKeyIsNotLost(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	page := "  - {page: one.md, title: One}\n"
	head := "title: Old\nunits:\n  - {kind: page, key: last, title: Last, page: one.md, move_on: Completed}\n"
	files := map[string]string{"course.yml": head + page + page, "one.md": "text"}
	a.writeCourse("old", files)
	first := a.must(200, a.submitCourse(admin, "old"))
	a.must(200, a.approve(admin, first["id"], ""))
	warnings := func() string {
		return fmt.Sprint(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", first["projectId"]), nil, "Cookie", admin))["warnings"])
	}
	files["one.md"] = "more text"
	a.writeCourse("old", files)
	next := a.must(200, a.submitCourse(admin, "old"))
	if said, read := warnings(), fmt.Sprint(next["warnings"]); said != "[]" || read != "[]" {
		t.Fatalf("Check says %s, and the approver reads %s", said, read)
	}
	files["course.yml"] = head + page
	a.writeCourse("old", files)
	next = a.must(200, a.submitCourse(admin, "old"))
	if said, read := warnings(), fmt.Sprint(next["warnings"]); said != read || !strings.Contains(said, "page:one.md:2") {
		t.Fatalf("one went: Check says %s, and the approver reads %s", said, read)
	}
}

// The editor gives a new thing no key the project ever had: keys lists them all, and released those that were in a release.
func TestAProjectKnowsEveryKeyItHad(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	quiz := func(unit, question, choice string) string {
		return "title: Keys\nunits:\n  - {kind: quiz, key: " + unit + ", title: Q, pass_mark: 1, questions: [{key: " + question + ", prompt: P, answer: a, choices: [{key: a, text: A}, {key: " + choice + ", text: B}]}]}\n"
	}
	a.writeCourse("keys", map[string]string{"course.yml": quiz("one", "q1", "b")})
	id := a.must(200, a.submitCourse(admin, "keys"))["projectId"]
	for _, yml := range []string{quiz("one", "q2", "c"), "units: [\n", quiz("two", "q1", "b")} {
		a.must(200, a.save(admin, id, map[string]string{"courses/keys/course.yml": yml}))
	}
	at := fmt.Sprintf("/api/forge/projects/%v", id)
	p := a.must(200, a.do("GET", at, nil, "Cookie", admin))
	if got := strs(p["keys"]); !slices.Equal(got, []string{"one", "one/q1", "one/q1/a", "one/q1/b", "one/q2", "one/q2/a", "one/q2/c", "two", "two/q1", "two/q1/a", "two/q1/b"}) {
		t.Errorf("keys: %q", got)
	}
	if got := strs(p["released"]); !slices.Equal(got, []string{"one", "one/q1", "one/q1/a", "one/q1/b"}) {
		t.Errorf("released: %q", got)
	}
	a.must(200, a.save(admin, id, map[string]string{"courses/keys/course.yml": quiz("three", "q1", "b")}))
	a.queries.take()
	a.must(200, a.do("GET", at, nil, "Cookie", admin))
	if n := a.queries.take()["ProjectFilesIn"]; n != 1 {
		t.Errorf("%d reads of the history", n)
	}
}

func or(v any) any {
	if v == nil {
		return "-"
	}
	return v
}

// A retired release comes back as it was approved: for whoever may retire it, and without a review. What Ludus no longer
// holds of its code only an Admin puts there again, once they were shown it. One with a newer release after it stays history.
func TestARetiredReleaseIsBroughtBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, ivy, tom := a.author("ann@example.com"), a.addPerson("ivy@example.com", false, true), a.addPerson("tom@example.com", false, false)
	do := func(cookie, kind string, id any, what string) resp {
		return a.do("POST", fmt.Sprintf("/api/%s/%v/%s", kind, id, what), map[string]any{}, "Cookie", cookie)
	}
	state := func(rel map[string]any) any {
		rs := sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", rel["projectId"]), nil, "Cookie", ann))["releases"])
		for _, r := range rs {
			if r := r.(map[string]any); r["id"] == rel["id"] {
				return r["state"]
			}
		}
		return nil
	}

	a.role("tool", "- name: one\n  ansible.builtin.debug:\n")
	a.boxWith("    roles: [tool]\n")
	rel := a.must(200, a.submit(ann, "box"))
	a.must(200, a.approve(admin, rel["id"], "D"))
	box := rel["blueprintId"]
	a.must(204, do(ivy, "blueprints", box, "retire"))
	if got := state(rel); got != "retired" {
		t.Fatalf("a retired release reads %v", got)
	}
	if ps := a.must(200, a.do("GET", "/api/forge", nil, "Cookie", ann))["projects"]; sliceOf(ps)[0].(map[string]any)["state"] != "retired" {
		t.Fatalf("its project: %v", ps)
	}
	n := len(a.ludus.Installs())
	a.must(204, do(ivy, "blueprints", box, "bring-back")) // Ludus holds all of it
	if len(a.ludus.Installs()) != n || state(rel) != "published" {
		t.Fatalf("back: %v", state(rel))
	}
	a.must(204, do(ivy, "blueprints", box, "retire"))
	a.sql("UPDATE dependencies SET installed_at = NULL WHERE name = 'tool'") // as after another Ludus server is connected
	if r := do(ivy, "blueprints", box, "bring-back"); r.status != 403 || !strings.Contains(errText(r), "role tool") || !strings.Contains(errText(r), "an Admin") {
		t.Fatalf("an Instructor puts code on the Ludus host: %d %v", r.status, r.body)
	}
	for _, who := range []string{ann, tom} {
		if r := do(who, "blueprints", box, "bring-back"); r.status != 403 {
			t.Fatalf("someone who may not retire it: %d", r.status)
		}
	}
	r := do(admin, "blueprints", box, "bring-back")
	if r.status != 409 || r.body["code"] != "host_code" || !slices.Equal(strs(r.body["installs"]), []string{"role tool"}) || len(a.ludus.Installs()) != n {
		t.Fatalf("an Admin who was not shown the code: %d %v", r.status, r.body)
	}
	confirm := func() resp {
		return a.do("POST", fmt.Sprintf("/api/blueprints/%v/bring-back", box), map[string]any{"digest": r.body["digest"]}, "Cookie", admin)
	}
	a.ludus.FailOnce("PUT", "/api/v2/ansible/role/fromtar", "")
	if r := confirm(); r.status < 400 || state(rel) != "retired" {
		t.Fatalf("back without its role: %d %v", r.status, r.body)
	}
	a.must(204, confirm())
	if len(a.ludus.Installs()) != n+1 || state(rel) != "published" || a.live(ann, rel["projectId"]) != 1.0 {
		t.Fatalf("back: %v", state(rel))
	}
	if got := a.auditActions(); got[len(got)-1] != "forge.bring_back" {
		t.Fatalf("audit: %v", got)
	}
	a.launch(tom, map[string]any{"blueprintId": box})
	if r := do(ivy, "blueprints", box, "bring-back"); r.status != 409 {
		t.Fatalf("back twice: %d %v", r.status, r.body)
	}

	first := a.privateCourse(admin, "work", quizCourse("One"))
	a.setVisibility(admin, first, true)
	a.must(204, do(admin, "courses", first, "retire"))
	if r := do(ivy, "courses", first, "bring-back"); r.status != 403 {
		t.Fatalf("an Instructor, who may not retire a Course: %d", r.status)
	}
	if c := a.learn(tom, "work").body; c["retired"] != true {
		t.Fatalf("retired: %v", c)
	}
	a.must(204, do(admin, "courses", first, "bring-back"))
	if c := a.learn(tom, "work").body; c["retired"] != false {
		t.Fatalf("back: %v", c)
	}
	a.must(204, do(admin, "courses", first, "retire"))
	second := a.newVersion(admin, "work", quizCourse("Two"))
	if r := do(admin, "courses", first, "bring-back"); r.status != 409 {
		t.Fatalf("back beside a newer release: %d %v", r.status, r.body)
	}
	a.must(204, do(admin, "courses", second, "retire"))
	if r := do(admin, "courses", first, "bring-back"); r.status != 409 {
		t.Fatalf("back in the place of a newer release: %d %v", r.status, r.body)
	}
	if r := do(admin, "courses", 99999, "bring-back"); r.status != 404 {
		t.Fatalf("no such Course: %d", r.status)
	}
}

// revisions are the newest revisions of a project.
func (a *app) revisions(cookie string, project any) []map[string]any {
	a.t.Helper()
	return a.doList("GET", fmt.Sprintf("/api/forge/projects/%v/revisions", project), cookie)
}

// Opening a project again reads none of its files, and asks Ludus for no templates: what Check found is kept until the
// revision or a live Range design changes.
func TestAProjectIsCheckedOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.writeCourse("exam", winStateCourse("exam"))
	up := a.must(200, a.upload(admin, "courses/exam"))
	at := fmt.Sprintf("/api/forge/projects/%v", up["projectId"])
	problems := func(want, reads int) {
		t.Helper()
		a.queries.take()
		p := a.must(200, a.do("GET", at, nil, "Cookie", admin))
		if n := a.queries.take()["RevisionContent"]; len(sliceOf(p["problems"])) != want || n != reads {
			t.Fatalf("%d reads of the files, problems: %v", n, p["problems"])
		}
	}
	problems(1, 1) // its Range design is not live
	problems(1, 0)
	a.approvedAD(admin)
	problems(0, 1)
	problems(0, 0)
	a.must(200, a.save(admin, up["projectId"], map[string]string{"courses/exam/course.yml": "title: [\n"}))
	problems(1, 1)
}

func TestRequestedReviewer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ann, bob := a.author("ann@example.com"), a.author("bob@example.com")
	a.addPerson("teacher@example.com", false, true)
	a.secondPerson(false)
	a.writeCourse("pages", pages("# One\n"))
	id := a.must(200, a.upload(ann, "courses/pages"))["projectId"]
	rel := a.must(200, a.do("POST", fmt.Sprintf("/api/forge/projects/%v/release", id), map[string]any{"base": 1}, "Cookie", ann))["id"]
	send := func(email string) resp {
		return a.step(ann, rel, "submit", map[string]any{"note": "Read this", "reviewer": email})
	}
	for _, email := range []string{"ann@example.com", "teacher@example.com", "missing@example.com"} {
		a.must(409, send(email))
	}
	r := a.must(200, send("bob@example.com"))
	if r["reviewer"] != "bob@example.com" || r["state"] != "review" || a.live(admin, id) != 0.0 {
		t.Fatal("missing review request")
	}
	for cookie, want := range map[string]float64{ann: 0, bob: 1, admin: 0} {
		if a.badges(cookie)["forge"] != want {
			t.Fatal("wrong Forge badge")
		}
	}
	// The queue follows current roles. Losing access must not strand the request.
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", false, "bob@example.com")
	if a.badges(admin)["forge"] != 1.0 || a.release(admin, rel)["reviewer"] != nil {
		t.Fatal("a former Author still owns the queue entry")
	}
	a.sql("UPDATE people SET is_author = $1 WHERE email = $2", true, "bob@example.com")
	a.must(200, a.approve(bob, rel, ""))
	if a.badges(bob)["forge"] != 0.0 {
		t.Fatal("review still waiting")
	}
}
