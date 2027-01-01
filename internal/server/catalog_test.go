package server_test

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// blueprints opens the Blueprints page's data and returns them by slug.
func (a *app) blueprints(cookie string) (int, map[string]map[string]any) {
	a.t.Helper()
	return a.bySlug(cookie, "/api/blueprints")
}

// bySlug GETs a list of Blueprints and returns them by slug.
func (a *app) bySlug(cookie, path string) (int, map[string]map[string]any) {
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
	out := map[string]map[string]any{}
	for _, b := range list {
		out[b["slug"].(string)] = b
	}
	if len(out) != len(list) {
		a.t.Fatalf("two versions of one Range design: %v", list)
	}
	return res.StatusCode, out
}

func names(deps []any, kind string) []string {
	var out []string
	for _, d := range deps {
		d := d.(map[string]any)
		if d["kind"] == kind {
			out = append(out, d["name"].(string)+"@"+d["origin"].(string))
		}
	}
	return out
}

func TestAReleaseMakesACandidateAndTheSameContentAgainMakesNone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.must(200, a.upload(cookie, "blueprints/kali-desktop"))
	if _, bs := a.blueprints(cookie); len(bs) != 0 {
		t.Fatalf("Range designs before a release: %v", bs)
	}

	r := a.submit(cookie, "kali-desktop")
	if r.status != 200 || r.body["state"] != "review" || r.body["number"] != 1.0 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, bs := a.blueprints(cookie)
	kali := bs["kali-desktop"]
	if kali["projectId"] != float64(a.projectID("blueprints/kali-desktop")) {
		t.Fatalf("the project of a release: %v", kali["projectId"])
	}
	if len(bs) != 1 || kali["id"] != r.body["blueprintId"] || kali["status"] != "candidate" || kali["version"] != "1.0.1" ||
		kali["submittedBy"] != adminEmail || !strings.Contains(kali["rangeConfig"].(string), "guildhall_xrdp") {
		t.Fatalf("Range designs: %v", bs)
	}
	for _, d := range kali["dependencies"].([]any) {
		if d := d.(map[string]any); d["status"] != "candidate" || (d["kind"] == "role" && len(d["version"].(string)) != 12) {
			t.Fatalf("Dependency: %v", d)
		}
	}

	// The same content again makes no new version: it is the release in review.
	if r2 := a.submit(cookie, "kali-desktop"); r2.status != 200 || r2.body["id"] != r.body["id"] || r2.body["blueprintId"] != r.body["blueprintId"] {
		t.Fatalf("second submit: %d %v", r2.status, r2.body)
	}
	if vs := a.blueprintVersions(cookie, "kali-desktop"); len(vs) != 1 {
		t.Fatalf("versions: %v", vs)
	}
	if len(a.ludus.Installs()) != 0 {
		t.Fatalf("a Submit installed something: %+v", a.ludus.Installs())
	}
	l := a.auditOf("forge.submit")
	if len(l) != 1 || l[0]["actor"] != adminEmail || l[0]["release"] != r.body["id"] || l[0]["digest"] != r.body["digest"] {
		t.Fatalf("submit audit lines: %v", l)
	}
}

func TestSeedBlueprintsCarryConfigWorkstationAndDependencies(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)

	win := bs["ad-basic"]
	ws := win["workstation"].(map[string]any)
	if ws["default"] != "win11-22h2-x64-enterprise-template" || len(win["vms"].([]any)) != 4 ||
		win["ramGB"] != 13.0 || win["cpus"] != 10.0 || win["network"].(map[string]any)["interVlanDefault"] != "REJECT" ||
		len(win["network"].(map[string]any)["rules"].([]any)) != 2 {
		t.Fatalf("ad-basic: %v", win)
	}
	if got := names(win["dependencies"].([]any), "template"); !slices.Equal(got, []string{
		"debian-13-x64-server-template@ludus", "kali-x64-desktop-template@ludus",
		"win11-22h2-x64-enterprise-template@ludus", "win2022-server-x64-template@ludus",
	}) {
		t.Fatalf("ad-basic templates: %v", got)
	}
	workstations := 0
	for _, vm := range win["vms"].([]any) {
		if vm := vm.(map[string]any); vm["workstation"] == true {
			workstations++
			if vm["name"] != ws["vm"] {
				t.Fatalf("Workstation VM: %v", vm)
			}
		}
	}
	if workstations != 1 {
		t.Fatalf("ad-basic marks %d Workstation VMs", workstations)
	}

	linux := bs["kali-desktop"]
	ws = linux["workstation"].(map[string]any)
	if ws["default"] != "kali-x64-desktop-template" || len(ws["allowed"].([]any)) != 1 {
		t.Fatalf("kali-desktop Workstation: %v", ws)
	}
	if got := names(linux["dependencies"].([]any), "role"); !slices.Equal(got, []string{"guildhall_xrdp@folder"}) {
		t.Fatalf("kali-desktop roles: %v", got)
	}
	if got := names(linux["dependencies"].([]any), "template"); !slices.Equal(got, []string{"debian-13-x64-server-template@ludus", "kali-x64-desktop-template@ludus"}) {
		t.Fatalf("kali-desktop templates: %v", got)
	}
}

func TestOnlyAuthorsWorkInTheForgeAndTraineesSeeNoCandidates(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.submitted(cookie)
	forge := func(cookie string) int { status, _, _ := a.raw("GET", "/api/forge", cookie); return status }

	if r := a.submit("", "ad-basic"); r.status != 401 {
		t.Fatalf("no login submit: %d", r.status)
	}
	if status := forge(""); status != 401 {
		t.Fatalf("no login Forge: %d", status)
	}
	if status, _ := a.blueprints(""); status != 401 {
		t.Fatalf("no login Range designs: %d", status)
	}

	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true) // all-content
	for who, c := range map[string]string{"Trainee": trainee, "Instructor": instructor} {
		if r := a.submit(c, "ad-basic"); r.status != 403 {
			t.Fatalf("%s submit: %d", who, r.status)
		}
		if status := forge(c); status != 403 {
			t.Fatalf("%s Forge: %d", who, status)
		}
	}
	if status, bs := a.blueprints(trainee); status != 403 || len(bs) != 0 {
		t.Fatalf("Trainee Range designs: %d %v", status, bs)
	}
	if _, bs := a.bySlug(trainee, "/api/designs"); len(bs) != 0 {
		t.Fatalf("Trainee sees Candidates on the Ranges page: %v", bs)
	}

	author := a.author("author@example.com")
	if status := forge(author); status != 200 {
		t.Fatalf("Author Forge: %d", status)
	}
	a.editContent(map[string]func(string) string{"blueprints/ad-basic/blueprint.yml": func(s string) string { return strings.Replace(s, "version: 1.0.1", "version: 1.1.0", 1) }})
	if r := a.submit(author, "ad-basic"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("Author submit: %d %v", r.status, r.body)
	}
	if vs := a.blueprintVersions(cookie, "ad-basic"); len(vs) != 2 || vs[1]["submittedBy"] != "author@example.com" {
		t.Fatalf("versions: %v", vs)
	}
}

func TestSubmitRefusesAFolderItCannotReadOrTrustWithTheReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	outside := filepath.Join(t.TempDir(), "secret.yml")
	checkFixture(t, os.WriteFile(outside, []byte("ludus: []\n"), 0o644))
	bp := func(name string) string { return filepath.Join(a.content, "blueprints", name) }
	// copy makes a new Blueprint folder from kali-desktop with its id, and returns its path.
	copyKali := func(name string) string {
		dir := bp(name)
		checkFixture(t, os.MkdirAll(dir, 0o755))
		for _, f := range []string{"blueprint.yml", "range-config.yml", "guildhall.yml"} {
			b, err := os.ReadFile(filepath.Join(bp("kali-desktop"), f))
			checkFixture(t, err)
			if f == "blueprint.yml" {
				b = []byte(strings.Replace(string(b), "id: kali-desktop", "id: "+name, 1))
			}
			checkFixture(t, os.WriteFile(filepath.Join(dir, f), b, 0o644))
		}
		return dir
	}
	write := func(path, s string) { checkFixture(t, os.WriteFile(path, []byte(s), 0o644)) }
	edit := func(path, old, new string) {
		b, err := os.ReadFile(path)
		checkFixture(t, err)
		write(path, strings.Replace(string(b), old, new, 1))
	}

	d := copyKali("bad-yaml")
	write(filepath.Join(d, "range-config.yml"), "ludus: [\n")
	d = copyKali("no-workstation-vm")
	edit(filepath.Join(d, "guildhall.yml"), "vm: \"{{ range_id }}-desktop\"", "vm: nowhere")
	d = copyKali("unknown-template")
	edit(filepath.Join(d, "range-config.yml"), "template: kali-x64-desktop-template", "template: made-up-template")
	d = copyKali("unpinned")
	edit(filepath.Join(d, "range-config.yml"), "- guildhall_xrdp", "- guildhall_xrdp\n      - geerlingguy.docker")
	write(filepath.Join(d, "requirements.yml"), "roles:\n  - name: geerlingguy.docker\n")
	d = copyKali("other-collection")
	edit(filepath.Join(d, "range-config.yml"), "- guildhall_xrdp", "- guildhall_xrdp\n      - acme.windows.users")
	write(filepath.Join(d, "requirements.yml"), "collections:\n  - name: acme.linux\n    version: 1.0.0\n")
	d = copyKali("escapes")
	edit(filepath.Join(d, "blueprint.yml"), "config: range-config.yml", "config: ../../../../"+outside)
	d = copyKali("wrong-id")
	edit(filepath.Join(d, "blueprint.yml"), "id: wrong-id", "id: other")
	d = copyKali("role-without-meta")
	edit(filepath.Join(d, "range-config.yml"), "- guildhall_xrdp", "- guildhall_xrdp\n      - nometa")
	checkFixture(t, os.MkdirAll(filepath.Join(a.content, "ansible/roles/nometa/tasks"), 0o755))
	write(filepath.Join(a.content, "ansible/roles/nometa/tasks/main.yml"), "- ansible.builtin.debug: {}\n")
	// Guildhall installs its grader role from its own copy; a Blueprint must not bring one.
	d = copyKali("grader-role")
	edit(filepath.Join(d, "range-config.yml"), "- guildhall_xrdp", "- guildhall_xrdp\n      - guildhall_grader")
	d = copyKali("too-big")
	write(filepath.Join(d, "big.iso"), strings.Repeat("x", 33<<20))
	// Ludus installs this role as acme.web, so a deploy naming its folder fails (seen live on 2.3.11).
	d = copyKali("role-by-folder")
	edit(filepath.Join(d, "range-config.yml"), "- guildhall_xrdp", "- guildhall_xrdp\n      - webrole")
	checkFixture(t, os.MkdirAll(filepath.Join(a.content, "ansible/roles/webrole/meta"), 0o755))
	write(filepath.Join(a.content, "ansible/roles/webrole/meta/main.yml"), "galaxy_info:\n  author: acme\n  role_name: web\n")

	want := map[string]string{
		"bad-yaml":          "range-config.yml",
		"no-workstation-vm": `the Workstation VM "nowhere"`,
		"grader-role":       "uses the role guildhall_grader, which is Guildhall's own",
		"unknown-template":  "made-up-template. The server has: debian-13-x64-server-template, kali-x64-desktop-template, win11-22h2-x64-enterprise-template, win2022-server-x64-template.",
		"unpinned":          `the role "geerlingguy.docker" needs a pinned version`,
		"other-collection":  `uses the role "acme.windows.users", which is neither in ansible/roles nor in requirements.yml`,
		"escapes":           "is outside the Range design's folder",
		"wrong-id":          `the id "other" must be the folder's name`,
		"too-big":           "over 32 MB",
		"role-without-meta": "ansible/roles/nometa has no meta/main.yml",
		"role-by-folder":    `uses the role "webrole", which Ludus installs as "acme.web"`,
	}
	for name, reason := range want {
		r := a.submit(cookie, name)
		if r.status != 422 || !strings.Contains(r.body["error"].(string), reason) {
			t.Errorf("submit %s: %d %v, want %q", name, r.status, r.body, reason)
		}
		// Check on the draft says the same, before a release is asked for.
		if r.status == 422 && name != "too-big" {
			if msg := a.problemOf(cookie, "blueprints/"+name); !strings.Contains(msg, reason) {
				t.Errorf("Check of %s: %q", name, msg)
			}
		}
	}
	if r := a.submit(cookie, "nope"); r.status != 422 {
		t.Fatalf("a missing folder: %d %v", r.status, r.body)
	}
	if _, bs := a.blueprints(cookie); len(bs) != 0 {
		t.Fatalf("recorded a refused Range design: %v", bs)
	}
	if l := a.auditOf("forge.release"); len(l) != 0 {
		t.Fatalf("a refused release wrote an audit line: %v", l)
	}
}

// A role of a collection comes with it, so a Range design that pins the collection may name it on a VM and needs no more.
func TestARangeDesignUsesARoleOfItsCollection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.editContent(map[string]func(string) string{
		"blueprints/kali-desktop/range-config.yml": func(s string) string {
			return strings.Replace(s, "- guildhall_xrdp", "- guildhall_xrdp\n      - acme.windows.users\n      - name: acme.windows.shares", 1)
		},
	})
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints/kali-desktop/requirements.yml"), []byte("collections:\n  - name: acme.windows\n    version: 1.0.0\n"), 0o644))
	got := []string{}
	for _, d := range a.submitted(cookie)["kali-desktop"]["dependencies"].([]any) {
		d := d.(map[string]any)
		got = append(got, fmt.Sprint(d["kind"], " ", d["name"]))
	}
	slices.Sort(got)
	if want := []string{"collection acme.windows", "role guildhall_xrdp", "template debian-13-x64-server-template", "template kali-x64-desktop-template"}; !slices.Equal(got, want) {
		t.Fatalf("it needs %q, want %q", got, want)
	}
}

func TestAFolderEditAfterSubmitChangesNothingSubmittedAndApprovalInstallsTheStoredCopy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	kali := a.submitted(cookie)["kali-desktop"]
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: Not reviewed\n  ansible.builtin.debug: {}\n" },
		"blueprints/kali-desktop/range-config.yml":    func(s string) string { return strings.Replace(s, "ram_gb: 4", "ram_gb: 6", 1) },
	})
	_, bs := a.blueprints(cookie)
	if bs["kali-desktop"]["rangeConfig"] != kali["rangeConfig"] || bs["kali-desktop"]["ramGB"] != kali["ramGB"] {
		t.Fatalf("the Candidate changed with the folder: %v", bs["kali-desktop"])
	}
	a.testDeploy(cookie, kali["id"])
	if r := a.approveBlueprint(cookie, kali["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.installAll(cookie)
	if got := a.ludus.Installs(); len(got) != 1 || !maps.Equal(got[0].Files, xrdpFiles(t)) {
		t.Fatalf("installed: %+v", got)
	}
}

// A link anywhere in an archive refuses all of it, and a file that is part of no project is left out.
func TestALinkInAnArchiveRefusesItAndLooseFilesAreNoProject(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	pack := func(links ...*tar.Header) []byte {
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		checkFixture(t, w.AddFS(os.DirFS(a.content)))
		for _, h := range links {
			checkFixture(t, w.WriteHeader(h))
		}
		checkFixture(t, w.Close())
		return buf.Bytes()
	}
	for at, to := range map[string]string{"blueprints/kali-desktop/more.yml": "/etc/passwd", "ansible/roles/more": "../../elsewhere", "blueprints/linked": "kali-desktop"} {
		for _, kind := range []byte{tar.TypeSymlink, tar.TypeLink} {
			status, body := a.post(cookie, "/api/forge/archives", pack(&tar.Header{Name: at, Linkname: to, Typeflag: kind}))
			if status != 422 || !strings.Contains(string(body), "link; only plain files") {
				t.Fatalf("%s: %d %s", at, status, body)
			}
		}
	}
	if status, body, _ := a.raw("GET", "/api/forge", cookie); status != 200 || strings.Contains(body, "kali-desktop") {
		t.Fatalf("a refused archive saved something: %d %s", status, body)
	}
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "blueprints", "README.md"), []byte("notes\n"), 0o644))
	status, body := a.post(cookie, "/api/forge/archives", pack())
	var got []map[string]any
	json.Unmarshal(body, &got)
	slugs := []string{}
	for _, p := range got {
		slugs = append(slugs, fmt.Sprint(p["slug"]))
	}
	slices.Sort(slugs)
	if status != 200 || !slices.Equal(slugs, slices.Sorted(slices.Values(slices.Concat(readyCourses, readyDesigns)))) {
		t.Fatalf("the projects: %d %s", status, body)
	}
}

// dependencyFiles opens the files of the roles and templates a Blueprint version brings, as an Admin does before letting
// them onto the Ludus server, by name.
func (a *app) dependencyFiles(cookie string, id any) map[string]map[string]any {
	a.t.Helper()
	out := map[string]map[string]any{}
	for _, d := range a.blueprintByID(cookie, id)["dependencies"].([]any) {
		if d := d.(map[string]any); d["origin"] == "folder" {
			out[d["name"].(string)] = a.must(200, a.do("GET", fmt.Sprintf("/api/dependencies/%v/files", d["id"]), nil, "Cookie", cookie))
		}
	}
	return out
}

// filesOf turns a list of role files into their text by path.
func filesOf(v any) map[string]string {
	out := map[string]string{}
	for _, f := range v.([]any) {
		f := f.(map[string]any)
		out[f["path"].(string)] = f["text"].(string)
	}
	return out
}

// A review shows every file of a role as it was fixed with the release, and what changed since the live one.
func TestTheReviewShowsEveryFileOfARoleAndWhatChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	kali := a.submitted(cookie)["kali-desktop"]
	first := a.release(cookie, a.releaseOf("blueprint_id", kali["id"]))
	roles := a.dependencyFiles(cookie, kali["id"])
	xrdp := roles["guildhall_xrdp"]
	if len(roles) != 1 || !maps.Equal(filesOf(xrdp["files"]), xrdpFiles(t)) {
		t.Fatalf("role files: %v", roles)
	}
	compare := func(cookie string, from any) (int, map[string]map[string]any) {
		status, diff := a.list(cookie, fmt.Sprintf("/api/forge/projects/%v/compare?from=%v&to=2", first["projectId"], from))
		out := map[string]map[string]any{}
		for _, f := range diff {
			out[f["path"].(string)] = f
		}
		return status, out
	}
	role := a.dependencyRows(cookie, "role", "guildhall_xrdp")[0]["id"]
	for who, c := range map[string]string{"a Trainee": a.addPerson("trainee@example.com", false, false), "an Instructor": a.addPerson("instructor@example.com", false, true)} {
		if r := a.do("GET", fmt.Sprintf("/api/dependencies/%v/files", role), nil, "Cookie", c); r.status != 403 {
			t.Fatalf("%s reads the role: %d", who, r.status)
		}
		if status, _ := compare(c, 1); status != 403 {
			t.Fatalf("%s compares: %d", who, status)
		}
	}
	if r := a.do("GET", "/api/dependencies/999999/files", nil, "Cookie", cookie); r.status != 404 {
		t.Fatalf("a missing Dependency: %d", r.status)
	}

	// Live, then more work changes one role file and adds a binary one.
	a.must(200, a.approve(cookie, first["id"], "E"))
	a.editContent(map[string]func(string) string{
		"ansible/roles/guildhall_xrdp/tasks/main.yml": func(s string) string { return s + "\n- name: One more step\n  ansible.builtin.debug: {}\n" },
	})
	checkFixture(t, os.MkdirAll(filepath.Join(a.content, "ansible/roles/guildhall_xrdp/files"), 0o755))
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "ansible/roles/guildhall_xrdp/files/logo.bin"), []byte{0xff, 0xfe, 0}, 0o644))
	next := a.must(200, a.submit(cookie, "kali-desktop"))
	if next["since"] != 1.0 || next["revision"] != 2.0 {
		t.Fatalf("what the review compares with: %v", next)
	}
	now := a.dependencyFiles(cookie, next["blueprintId"])["guildhall_xrdp"]
	if !strings.Contains(filesOf(now["files"])["tasks/main.yml"], "One more step") || now["version"] == xrdp["version"] {
		t.Fatalf("the new version's role files: %v", now)
	}
	if was := a.dependencyFiles(cookie, kali["id"])["guildhall_xrdp"]; !maps.Equal(filesOf(was["files"]), xrdpFiles(t)) {
		t.Fatalf("the live version's role files changed: %v", was)
	}
	var bin map[string]any
	for _, f := range now["files"].([]any) {
		if f := f.(map[string]any); f["path"] == "files/logo.bin" {
			bin = f
		}
	}
	if bin == nil || bin["binary"] != true || bin["text"] != "" || bin["size"] != 3.0 {
		t.Fatalf("a binary file: %v", bin)
	}
	const tasks, logo = "ansible/roles/guildhall_xrdp/tasks/main.yml", "ansible/roles/guildhall_xrdp/files/logo.bin"
	status, diff := compare(cookie, 1)
	if status != 200 || len(diff) != 2 || diff[tasks]["before"].(map[string]any)["text"] != xrdpFiles(t)["tasks/main.yml"] ||
		!strings.Contains(fmt.Sprint(diff[tasks]["after"]), "One more step") {
		t.Fatalf("what changed since the live release: %d %v", status, diff)
	}
	if l := diff[logo]; l["before"] != nil || l["after"].(map[string]any)["hidden"] != "not text" || l["after"].(map[string]any)["text"] != "" {
		t.Fatalf("the binary file in the review: %v", l)
	}
}

// writeTemplate writes a Packer template folder into the content folder; files holds any besides the packer file.
func (a *app) writeTemplate(dir, name string, files map[string]string) {
	a.t.Helper()
	p := filepath.Join(a.content, "templates", dir)
	checkFixture(a.t, os.MkdirAll(p, 0o755))
	hcl := "variable \"vm_name\" {\n  type    = string\n  default = \"" + name + "\"\n}\n\nsource \"proxmox-iso\" \"vm\" {\n  vm_name = var.vm_name\n  http_directory = \"http\"\n}\n\nbuild {\n  sources = [\"source.proxmox-iso.vm\"]\n}\n"
	checkFixture(a.t, os.WriteFile(filepath.Join(p, dir+".pkr.hcl"), []byte(hcl), 0o644))
	for f, s := range files {
		checkFixture(a.t, os.MkdirAll(filepath.Dir(filepath.Join(p, f)), 0o755))
		checkFixture(a.t, os.WriteFile(filepath.Join(p, f), []byte(s), 0o644))
	}
}

// writeBlueprint writes a Blueprint with one VM on the template into the content folder.
func (a *app) writeBlueprint(id, template string) {
	a.t.Helper()
	p := filepath.Join(a.content, "blueprints", id)
	checkFixture(a.t, os.MkdirAll(p, 0o755))
	checkFixture(a.t, os.WriteFile(filepath.Join(p, "blueprint.yml"), []byte("id: "+id+"\nname: "+id+"\nversion: 1.0.0\nconfig: range-config.yml\ndescription: A test.\n"), 0o644))
	checkFixture(a.t, os.WriteFile(filepath.Join(p, "range-config.yml"), []byte("ludus:\n  - vm_name: \"{{ range_id }}-box\"\n    hostname: box\n    template: "+template+"\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 2\n    cpus: 2\n"), 0o644))
}

func TestAFolderTemplateIsStoredAtSubmitAndApprovalInstallsAndBuildsTheStoredCopy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.writeTemplate("box", "box-x64-template", map[string]string{"http/preseed.cfg": "d-i debian-installer/locale string en_US\n"})
	a.writeBlueprint("boxed", "box-x64-template")
	if r := a.submit(cookie, "boxed"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	_, bs := a.blueprints(cookie)
	var tpl map[string]any
	for _, d := range bs["boxed"]["dependencies"].([]any) {
		if d := d.(map[string]any); d["name"] == "box-x64-template" {
			tpl = d
		}
	}
	if tpl == nil || tpl["kind"] != "template" || tpl["origin"] != "folder" || len(tpl["version"].(string)) != 12 || tpl["status"] != "candidate" {
		t.Fatalf("the folder template: %v", bs["boxed"]["dependencies"])
	}
	files := a.dependencyFiles(cookie, bs["boxed"]["id"])
	if f := filesOf(files["box-x64-template"]["files"]); files["box-x64-template"]["kind"] != "template" || f["http/preseed.cfg"] == "" || !strings.Contains(f["box.pkr.hcl"], "box-x64-template") || len(f) != 2 {
		t.Fatalf("the template's files: %v", files)
	}

	// The folder changes after Submit; installing it installs the stored copy, then builds it. Approving installs nothing.
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(s string) string { return s + "not reviewed\n" }})
	if r := a.approveDependency(cookie, tpl["id"]); r.status != 204 {
		t.Fatalf("approve the template: %d %v", r.status, r.body)
	}
	before := len(a.ludus.Calls())
	if r := a.install(cookie, tpl["id"]); r.status != 204 {
		t.Fatalf("install the template: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"PUT /templates", "POST /templates"}) {
		t.Fatalf("Ludus calls: %v", got)
	}
	in := a.ludus.Installs()
	if len(in) != 1 || in[0].Kind != "template" || in[0].Name != "box-x64-template" || in[0].Force || strings.Contains(in[0].Files["http/preseed.cfg"], "not reviewed") || in[0].Files["box.pkr.hcl"] == "" {
		t.Fatalf("installed: %+v", in)
	}
	if st, _ := a.ludus.TemplateState("box-x64-template"); st != "building" || len(a.ludus.Sources()) != 0 {
		t.Fatalf("build: %q, sources left: %v", st, a.ludus.Sources())
	}
	a.ludus.FinishBuild("box-x64-template")
	test := a.testDeploy(cookie, bs["boxed"]["id"])
	if r := a.approveBlueprint(cookie, bs["boxed"]["id"], "E"); r.status != 200 {
		t.Fatalf("approve the Range design: %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(test)), nil, "Cookie", cookie)
	eventually(t, "the test deploy's Range to go", func() bool { return len(a.ludus.Ranges()) == 0 })

	// A changed template is a new version; approving it removes the built one first, as Ludus never rebuilds a template it has.
	if r := a.submit(cookie, "boxed"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("submit again: %d %v", r.status, r.body)
	}
	next := a.blueprintVersions(cookie, "boxed")[1]
	var newTpl map[string]any
	for _, d := range next["dependencies"].([]any) {
		if d := d.(map[string]any); d["name"] == "box-x64-template" {
			newTpl = d
		}
	}
	if newTpl["id"] == tpl["id"] || newTpl["status"] != "candidate" || !slices.Equal(toStrings(newTpl["affects"]), []string{"boxed v1.0.0"}) {
		t.Fatalf("the new template version: %v", newTpl)
	}
	if w := strings.Join(toStrings(next["warnings"]), " "); !strings.Contains(w, "Installing its template box-x64-template on Ludus updates the copy these Approved Range designs also use: boxed v1.0.0") {
		t.Fatalf("warnings: %s", w)
	}
	if f := filesOf(a.dependencyFiles(cookie, next["id"])["box-x64-template"]["files"]); !strings.Contains(f["http/preseed.cfg"], "not reviewed") {
		t.Fatalf("the new template version's files: %v", f)
	}
	if f := filesOf(a.dependencyFiles(cookie, bs["boxed"]["id"])["box-x64-template"]["files"]); strings.Contains(f["http/preseed.cfg"], "not reviewed") {
		t.Fatalf("the approved template version's files changed: %v", f)
	}
	// A Range made from the template holds it: Ranges are linked clones.
	a.ludus.AddRange("clone", 9, "someone")
	a.ludus.SetConfig("clone", "ludus:\n  - template: box-x64-template\n")
	if r := a.approveDependency(cookie, newTpl["id"]); r.status != 204 {
		t.Fatalf("approve the new template: %d %v", r.status, r.body)
	}
	if r := a.install(cookie, newTpl["id"]); r.status != 409 || !strings.Contains(r.body["error"].(string), "while a Range made from it exists") {
		t.Fatalf("install while a Range uses the template: %d %v", r.status, r.body)
	}
	if st, _ := a.ludus.TemplateState("box-x64-template"); st != "built" || len(a.ludus.Installs()) != 1 {
		t.Fatalf("a refused replace changed the template: %q %+v", st, a.ludus.Installs())
	}
	a.ludus.RemoveRange("clone")
	before = len(a.ludus.Calls())
	if r := a.install(cookie, newTpl["id"]); r.status != 204 {
		t.Fatalf("install the new template: %d %v", r.status, r.body)
	}
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"DELETE /template/box-x64-template", "PUT /templates", "POST /templates"}) {
		t.Fatalf("Ludus calls for the new version: %v", got)
	}
	if in := a.ludus.Installs(); len(in) != 2 || !strings.Contains(in[1].Files["http/preseed.cfg"], "not reviewed") {
		t.Fatalf("installed: %+v", in)
	}
	if st, _ := a.ludus.TemplateState("box-x64-template"); st != "building" {
		t.Fatalf("rebuild: %q", st)
	}
	// The old version is replaced, not uninstalled: boxed v1.0.0 still launches, on the new copy, and the next
	// version's install names it.
	if old := a.dependencyRows(cookie, "template", "box-x64-template")[0]; old["status"] != "replaced" || old["installed"] != false {
		t.Fatalf("the old template version: %v", old)
	}
	a.ludus.FinishBuild("box-x64-template")
	trainee := a.addPerson("trainee@example.com", false, false)
	a.waitState(trainee, a.launch(trainee, map[string]any{"blueprintId": bs["boxed"]["id"]})["id"].(float64), "deploying")
	a.editContent(map[string]func(string) string{"templates/box/http/preseed.cfg": func(s string) string { return s + "third\n" }})
	a.submit(cookie, "boxed")
	rows := a.dependencyRows(cookie, "template", "box-x64-template")
	if got := toStrings(rows[len(rows)-1]["affects"]); !slices.Equal(got, []string{"boxed v1.0.0"}) {
		t.Fatalf("the third version affects: %v", got)
	}
}

func TestSubmitRefusesAFolderTemplateItCannotInstallWithTheReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.writeTemplate("outside", "outside-template", map[string]string{"build.pkr.hcl.inc": ""})
	a.editContent(map[string]func(string) string{"templates/outside/outside.pkr.hcl": func(s string) string {
		return strings.Replace(s, "http_directory = \"http\"", "http_directory = \"${path.root}/../../http\"", 1)
	}})
	a.writeBlueprint("uses-outside", "outside-template")
	noise := make([]byte, 51<<20) // the limit is on what the template packs to
	rand.Read(noise)
	a.writeTemplate("big", "big-template", map[string]string{"disk.img": string(noise)})
	a.writeBlueprint("uses-big", "big-template")
	a.writeTemplate("two", "two-template", map[string]string{"other.pkr.hcl": "variable \"x\" {}\n"})
	a.writeBlueprint("uses-two", "two-template")
	a.writeTemplate("unnamed", "${local.name}", nil)
	a.writeBlueprint("uses-unnamed", "unnamed-template")
	a.writeTemplate("absolute", "absolute-template", nil)
	a.editContent(map[string]func(string) string{"templates/absolute/absolute.pkr.hcl": func(s string) string {
		return strings.Replace(s, "http_directory = \"http\"", "http_directory = \"/opt/ludus/packer/debian13/http\"", 1)
	}})
	a.writeBlueprint("uses-absolute", "absolute-template")
	a.writeTemplate("slashed", "a/b-template", nil)
	a.writeBlueprint("uses-slashed", "a/b-template")

	want := map[string]string{
		"uses-outside":  "templates/outside/outside.pkr.hcl names a file outside the template's folder",
		"uses-big":      "over 50 MB",
		"uses-two":      "templates/two has more than one packer file",
		"uses-unnamed":  "templates/unnamed: Guildhall cannot read the template's name",
		"uses-absolute": "templates/absolute/absolute.pkr.hcl names a file outside the template's folder",
		"uses-slashed":  "templates/slashed: the template's name \"a/b-template\" may hold only",
	}
	for name, reason := range want {
		if r := a.submit(cookie, name); r.status != 422 || !strings.Contains(r.body["error"].(string), reason) {
			t.Errorf("submit %s: %d %v, want %q", name, r.status, r.body, reason)
		}
	}

	// A folder template named like one the server has from elsewhere takes that name for every
	// Blueprint in the folder, and each is refused until it is renamed.
	a.writeTemplate("clash", "debian-13-x64-server-template", nil)
	for _, name := range []string{"kali-desktop", "uses-big"} {
		if r := a.submit(cookie, name); r.status != 422 || !strings.Contains(r.body["error"].(string), "the template debian-13-x64-server-template is already on the Ludus server, and Guildhall did not install it") {
			t.Errorf("submit %s with a clashing template: %d %v", name, r.status, r.body)
		}
	}
}

func TestARoleFolderLudusWouldRenameRefusesTheFolder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	checkFixture(t, os.MkdirAll(filepath.Join(a.content, "ansible/roles/my role/meta"), 0o755))
	checkFixture(t, os.WriteFile(filepath.Join(a.content, "ansible/roles/my role/meta/main.yml"), []byte("galaxy_info: {}\n"), 0o644))
	if r := a.submit(cookie, "kali-desktop"); r.status != 422 || !strings.Contains(r.body["error"].(string), "ansible/roles/my role: a role folder's name may hold only") {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
}

// pngOf is a w by h PNG of one colour.
func pngOf(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestABlueprintFolderMayBringItsOwnBannerFrozenAtSubmit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeBlueprint("bannered", "debian-13-x64-server-template")
	a.writeBlueprint("plain", "debian-13-x64-server-template")
	banner := filepath.Join(a.content, "blueprints", "bannered", "banner.png")
	first := pngOf(t, 384, 128, color.RGBA{0x4d, 0xa3, 0xff, 0xff})
	checkFixture(t, os.WriteFile(banner, first, 0o644))
	if r := a.submit(cookie, "bannered"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	a.submit(cookie, "plain")
	_, bs := a.blueprints(cookie)
	b := bs["bannered"]
	if b["banner"] != true || bs["plain"]["banner"] != false {
		t.Fatalf("banner: %v, and with no banner.png: %v", b["banner"], bs["plain"]["banner"])
	}
	path := fmt.Sprintf("/api/blueprints/%d/banner", int64(b["id"].(float64)))
	if status, body, h := a.raw("GET", path, cookie); status != 200 || h.Get("Content-Type") != "image/png" || body != string(first) {
		t.Fatalf("banner: %d %q, %d bytes", status, h.Get("Content-Type"), len(body))
	}
	// A Candidate is only for approvers to see, its banner too.
	if status, _, _ := a.raw("GET", path, trainee); status != 404 {
		t.Fatalf("a Trainee asks for a Candidate's banner: want 404, got %d", status)
	}

	// A new banner in the folder changes nothing submitted, until it is submitted as a new version.
	second := pngOf(t, 384, 128, color.RGBA{0xff, 0x9a, 0x2e, 0xff})
	checkFixture(t, os.WriteFile(banner, second, 0o644))
	if _, body, _ := a.raw("GET", path, cookie); body != string(first) {
		t.Fatal("the stored banner changed with the folder")
	}
	if r := a.submit(cookie, "bannered"); r.status != 200 || r.body["state"] != "review" {
		t.Fatalf("a changed banner must be a new version: %d %v", r.status, r.body)
	}

	// What is not a PNG, or too big to be a banner, is refused with the reason.
	checkFixture(t, os.WriteFile(banner, []byte("not a picture"), 0o644))
	if r := a.submit(cookie, "bannered"); r.status != 422 || !strings.Contains(fmt.Sprint(r.body["error"]), "banner.png") {
		t.Fatalf("not a PNG: %d %v", r.status, r.body)
	}
	checkFixture(t, os.WriteFile(banner, pngOf(t, 4000, 4000, color.Black), 0o644))
	if r := a.submit(cookie, "bannered"); r.status != 422 || !strings.Contains(fmt.Sprint(r.body["error"]), "banner.png") {
		t.Fatalf("too big: %d %v", r.status, r.body)
	}
}
