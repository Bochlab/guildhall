package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// flagCourse is a Course whose one Range Unit has fixed and seeded flag Checks in both expectations, and a state Check.
func flagCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Flags
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    pass_mark: 0.6
    checks:
      - {key: fixed, kind: flag, description: The fixed answer, points: 10, answer: answer-abc, hint: Think of abc}
      - {key: not-decoy, kind: flag, description: Not the decoy, points: 10, answer: answer-decoy, expect: no_match}
      - {key: seeded, kind: seeded_flag, description: The flag in root, points: 10, required: true, vm: "{{ range_id }}-desktop", path: /root/flag.txt, hint: Use sudo}
      - {key: not-seeded, kind: seeded_flag, description: Anything but the tmp flag, points: 5, vm: "{{ range_id }}-desktop", path: /tmp/other.txt, expect: no_match}
      - {key: state, kind: state, description: A state, points: 5, vm: "{{ range_id }}-desktop", command: "true"}
`,
		"one.md": "Find the flags.\n",
	}
}

// publicCourse approves kali-desktop and files as the Public Course slug.
func (a *app) publicCourse(admin, slug string, files map[string]string) any {
	a.t.Helper()
	a.writeCourse(slug, files)
	id := a.submitCourse(admin, slug).body["courseId"]
	if r := a.approveCourse(admin, id); r.status != 200 {
		a.t.Fatalf("approve the Course: %d %v", r.status, r.body)
	}
	a.setVisibility(admin, id, true)
	return id
}

// It submits as the Range Unit's page does: a new launch of the unit's AU, started, then one action on it. A refusal
// of the Course read, the launch or the start is returned as the answer.
func (a *app) submitUnit(cookie, slug, key string, answers map[string]string) resp {
	a.t.Helper()
	c := a.learn(cookie, slug)
	if c.status != 200 {
		return c
	}
	idx := -1
	for _, u := range c.body["units"].([]any) {
		if u := u.(map[string]any); u["key"] == key && u["rangeAU"] != nil {
			idx = int(u["rangeAU"].(float64))
		}
	}
	if idx < 0 { // no Range Unit to launch, so nothing takes a Submit
		return resp{status: 404}
	}
	l := a.launchAU(cookie, slug, idx, map[string]any{})
	if l.status != 201 {
		return l
	}
	if s := a.auDo(cookie, l.body["id"], "start", nil); s.status != 200 {
		return s
	}
	boundUnits.Store(fmt.Sprintf("%p/%v", a, l.body["id"]), [3]any{key, c.body["id"], sittingOf(c.body)})
	return a.submitOn(cookie, l.body["id"], newAction(), answers)
}

// graded submits and waits for the Attempt's grading, returning it as the Course page shows it.
func (a *app) graded(cookie, slug string, answers map[string]string) map[string]any {
	a.t.Helper()
	r := a.submitUnit(cookie, slug, "one", answers)
	if r.status != 202 || r.body["gradedAt"] != nil {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	var at map[string]any
	// Graded, and its result delivered (or held) if it has one: a late pass delivered as a fact ends every open
	// session of the unit, which would refuse the next launch's Submit.
	eventually(a.t, "the Attempt graded", func() bool {
		for _, x := range a.unit(cookie, slug)["attempts"].([]any) {
			if x := x.(map[string]any); x["id"] == r.body["id"] && x["gradedAt"] != nil {
				at = x
			}
		}
		return at != nil
	})
	return at
}

// unit is the Range Unit "one" as the person sees it on its Course.
func (a *app) unit(cookie, slug string) map[string]any {
	a.t.Helper()
	c := a.learn(cookie, slug).body
	for _, u := range c["units"].([]any) {
		if u := u.(map[string]any); u["key"] == "one" {
			return u
		}
	}
	a.t.Fatalf("no unit one: %v", c)
	return nil
}

// results maps an Attempt's Check results by key.
func results(at map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, x := range at["results"].([]any) {
		out[x.(map[string]any)["key"].(string)] = x.(map[string]any)
	}
	return out
}

// seededFlags reads the grader's role_vars on the Kali VM from the range config sent to Ludus, by path.
func seededFlags(t *testing.T, config string) (roles []string, flags map[string]string) {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			VMName   string `yaml:"vm_name"`
			Roles    []string
			RoleVars struct {
				Flags []struct{ Path, Value string } `yaml:"guildhall_grader_flags"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil || len(cfg.Ludus) != 1 {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	flags = map[string]string{}
	for _, f := range cfg.Ludus[0].RoleVars.Flags {
		flags[f.Path] = f.Value
	}
	return cfg.Ludus[0].Roles, flags
}

func TestARangeUnitLaunchAddsTheGraderRoleWithTheRangesSecrets(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())

	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	roles, flags := seededFlags(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	root, tmp := flags["/root/flag.txt"], flags["/tmp/other.txt"]
	if !slices.Equal(roles, []string{"guildhall_xrdp", "guildhall_grader"}) || len(flags) != 2 || !strings.HasPrefix(root, "guildhall-") || len(root) < 30 || root == tmp {
		t.Fatalf("the Kali VM sent to Ludus: roles %v, flags %v", roles, flags)
	}
	// Installed globally from Guildhall's own copy, once, and listed as an approved Dependency.
	var grader []string
	for _, in := range a.ludus.Installs() {
		if in.Name == "guildhall_grader" && in.Global && in.Force && strings.Contains(in.Files["tasks/main.yml"], "windows.yml") {
			grader = append(grader, in.Version)
		}
	}
	if len(grader) != 1 {
		t.Fatalf("grader installs: %v", a.ludus.Installs())
	}
	_, deps := a.list(admin, "/api/dependencies")
	if i := slices.IndexFunc(deps, func(d map[string]any) bool { return d["name"] == "guildhall_grader" }); i < 0 || deps[i]["status"] != "approved" {
		t.Fatalf("Dependencies: %v", deps)
	}

	// Another person's Range of the same unit gets flags of its own, and the role is not installed again.
	id2 := a.launchUnit(other, "flags", "one").body["id"].(float64)
	a.waitState(other, id2, "deploying")
	if _, f2 := seededFlags(t, rangeOf(t, a.ludus, "guildhallp3").Config); f2["/root/flag.txt"] == root || f2["/tmp/other.txt"] == tmp {
		t.Fatalf("two Ranges share a flag: %v %v", flags, f2)
	}
	if n := len(a.ludus.Installs()); n != 2 { // kali-desktop's guildhall_xrdp, and the grader once
		t.Fatalf("installs: %v", a.ludus.Installs())
	}

	// A Range by itself of the same Blueprint is sent as approved, without the grader.
	pg := a.launch(admin, map[string]any{"blueprintId": a.blueprintVersions(admin, "kali-desktop")[0]["id"]})["id"].(float64)
	a.waitState(admin, pg, "deploying")
	for _, r := range a.ludus.Ranges() { // the admin's test deploy, and this one
		if r.Owner == "guildhallp1" && strings.Contains(r.Config, "grader") {
			t.Fatalf("the config of a Range by itself: %s", r.Config)
		}
	}
}

// VMs that share their roles through an anchor, an alias or a merge key share no grader: the account, with its key, and
// the flags reach the VM a Check names and no other.
func TestTheGraderGoesOnlyToTheVMACheckNamesHoweverRolesAreShared(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.writeBlueprint("shared", "")
	if err := os.WriteFile(filepath.Join(a.content, "blueprints", "shared", "range-config.yml"), []byte(`ludus:
  - &first
    vm_name: "{{ range_id }}-one"
    hostname: one
    template: debian-13-x64-server-template
    vlan: 10
    ip_last_octet: 10
    ram_gb: 2
    cpus: 2
    linux: true
    roles: &roles [guildhall_xrdp]
    role_vars: &vars {greeting: hello}
  - vm_name: "{{ range_id }}-two"
    hostname: two
    template: debian-13-x64-server-template
    vlan: 10
    ip_last_octet: 11
    ram_gb: 2
    cpus: 2
    linux: true
    roles: *roles
    role_vars: *vars
  - <<: *first
    vm_name: "{{ range_id }}-three"
    hostname: three
    ip_last_octet: 12
`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.published(admin, "shared")
	for _, vm := range []string{"one", "two", "three"} { // the anchor, its alias, the merge
		a.publicCourse(admin, "on-"+vm, unitCourse("course", "shared", "      - {key: f, kind: seeded_flag, description: d, points: 1, vm: \"{{ range_id }}-"+vm+"\", path: /root/flag.txt}\n"+
			"      - {key: s, kind: state, description: d, points: 1, vm: \"{{ range_id }}-"+vm+"\", command: \"true\"}\n"))
		id := a.launchUnit(trainee, "on-"+vm, "one").body["id"].(float64)
		a.waitState(trainee, id, "deploying")
		var cfg struct {
			Ludus []struct {
				Name  string `yaml:"vm_name"`
				Roles []string
				Vars  map[string]any `yaml:"role_vars"`
			}
		}
		config := rangeOf(t, a.ludus, "guildhallp2").Config
		if err := yaml.Unmarshal([]byte(config), &cfg); err != nil || len(cfg.Ludus) != 3 {
			t.Fatalf("the range config: %v\n%s", err, config)
		}
		for _, v := range cfg.Ludus {
			checked := v.Name == "{{ range_id }}-"+vm
			if want := map[bool]int{true: 2, false: 1}[checked]; len(v.Roles) != want || slices.Contains(v.Roles, "guildhall_grader") != checked ||
				(v.Vars["guildhall_grader_key"] != nil) != checked || (v.Vars["guildhall_grader_flags"] != nil) != checked || v.Vars["greeting"] != "hello" {
				t.Errorf("a Check on %s, the VM %s: %v %v", vm, v.Name, v.Roles, v.Vars)
			}
		}
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")
		a.destroyed(trainee, id)
	}
}

func TestSubmitGradesFlagChecksAndAUnitStaysPassed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())

	// Submit grades the person's own Range, deployed.
	if r := a.submitUnit(trainee, "flags", "one", nil); r.status != 409 || !strings.Contains(r.body["error"].(string), "launch it") {
		t.Fatalf("submit with no Range: %d %v", r.status, r.body)
	}
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	if r := a.submitUnit(trainee, "flags", "one", nil); r.status != 409 {
		t.Fatalf("submit while deploying: %d %v", r.status, r.body)
	}
	_, flags := seededFlags(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	root, tmp := flags["/root/flag.txt"], flags["/tmp/other.txt"]
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")

	// The unit shows each Check's description, points, and required mark, and nothing that grades it.
	u := a.unit(trainee, "flags")
	if cs := u["checks"].([]any); len(cs) != 5 || fmt.Sprint(cs[2]) != "map[description:The flag in root key:seeded kind:seeded_flag points:10 required:true]" {
		t.Fatalf("the unit's Checks: %v", u["checks"])
	}
	if a.xp(trainee) != 0 || u["xp"] != 10.0 {
		t.Fatalf("XP before a pass: %v, the unit %v", a.xp(trainee), u["xp"])
	}
	if r := a.submitUnit(trainee, "flags", "one", map[string]string{"fixed": strings.Repeat("x", 1025)}); r.status != 400 {
		t.Fatalf("a long answer: %d %v", r.status, r.body)
	}

	// Every Check wrong, in both expectations: no points, a hint after each fail, and a state Check that cannot run yet.
	at := a.graded(trainee, "flags", map[string]string{"fixed": "nope", "not-decoy": " answer-decoy ", "seeded": "guildhall-guess", "not-seeded": tmp})
	res := results(at)
	if at["passed"] != false || at["points"] != 0.0 || at["total"] != 40.0 || len(res) != 5 ||
		res["fixed"]["passed"] != false || res["fixed"]["hint"] != "Think of abc" || res["not-decoy"]["passed"] != false ||
		res["seeded"]["passed"] != false || res["seeded"]["hint"] != "Use sudo" || res["not-seeded"]["passed"] != false ||
		res["state"]["passed"] != false {
		t.Fatalf("all wrong: %v", at)
	}
	// Enough points, but the required Check failed.
	at = a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": "wrong", "not-seeded": "other"})
	if at["passed"] != false || at["points"] != 25.0 || results(at)["fixed"]["hint"] != nil {
		t.Fatalf("required Check failed: %v", at)
	}
	// The required Check, but under the pass mark of 24; a blank answer never passes, also a must-not-match one.
	at = a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "seeded": root})
	if res := results(at); at["passed"] != false || at["points"] != 20.0 || res["not-decoy"]["reason"] != "No answer was given." {
		t.Fatalf("under the pass mark: %v", at)
	}
	if u := a.unit(trainee, "flags"); u["passedAt"] != nil {
		t.Fatalf("passed too soon: %v", u)
	}
	// The pass mark and every required Check: passed, and so is the Course, its only unit passed.
	at = a.graded(trainee, "flags", map[string]string{"fixed": " answer-abc", "not-decoy": "other", "seeded": root + "\n", "not-seeded": "other"})
	if at["passed"] != true || at["points"] != 35.0 || at["xp"] != 10.0 {
		t.Fatalf("passing: %v", at)
	}
	// XP once, by the Rank of the Blueprint version launched (E): passing again earns nothing.
	if at = a.graded(trainee, "flags", map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}); at["passed"] != true || at["xp"] != nil || a.xp(trainee) != 10 {
		t.Fatalf("passing again: %v, XP %v", at, a.xp(trainee))
	}
	if _, ps := a.list(admin, "/api/people"); ps[1]["email"] != "trainee@example.com" || ps[1]["xp"] != 10.0 || ps[0]["xp"] != 0.0 {
		t.Fatalf("staff see everyone's XP: %v", ps)
	}
	c := a.learn(trainee, "flags").body
	passedAt := unitOf(c, 0)["passedAt"]
	if passedAt == nil || c["passedAt"] != passedAt {
		t.Fatalf("passed: %v", c)
	}
	// Submits are unlimited, and a failed one later keeps the pass.
	at = a.graded(trainee, "flags", map[string]string{})
	u = a.unit(trainee, "flags")
	if at["passed"] != false || u["passedAt"] != passedAt || len(u["attempts"].([]any)) != 6 || u["xp"] != 10.0 || u["attempts"].([]any)[0].(map[string]any)["id"] != at["id"] {
		t.Fatalf("after a failed Submit: %v", u)
	}
	if _, cs := a.list(trainee, "/api/learn/courses"); cs[0]["passedAt"] != passedAt || unitOf(cs[0], 0)["passedAt"] != passedAt {
		t.Fatalf("the Courses list: %v", cs)
	}

	var submits, graded int
	for _, l := range a.logLines("audit") {
		if l["action"] == "unit.submit" && l["actor"] == "trainee@example.com" && l["course"] == "flags" && l["unit"] == "one" {
			submits++
		}
		if l["action"] == "attempt.graded" && l["course"] == "flags" {
			graded++
		}
	}
	if submits != 6 || graded != 6 {
		t.Fatalf("audit lines: %d submits, %d graded", submits, graded)
	}

	// A new Course version with another unit, given to everyone, leaves who passed on theirs, with their pass and XP.
	files := flagCourse()
	files["course.yml"] += `  - key: two
    title: Two
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: fixed, kind: flag, description: Fixed, points: 10, answer: abc}
`
	a.moved(admin, a.newVersion(admin, "flags", files), 0, true)
	c = a.learn(trainee, "flags").body
	if p := c["progress"].(map[string]any); c["version"] != 1.0 || unitOf(c, 0)["passedAt"] != passedAt || c["passedAt"] != passedAt ||
		p["status"] != "passed" || p["unitsPassed"] != 1.0 || p["units"] != 1.0 {
		t.Fatalf("with v2: %v", c)
	}
	if a.xp(trainee) != 10 {
		t.Fatalf("XP with v2: %v", a.xp(trainee))
	}
}

// xp is the person's XP as /api/me gives it.
func (a *app) xp(cookie string) float64 {
	a.t.Helper()
	r := a.do("GET", "/api/me", nil, "Cookie", cookie)
	xp, ok := r.body["xp"].(float64)
	if r.status != 200 || !ok {
		a.t.Fatalf("/api/me: %d %v", r.status, r.body)
	}
	return xp
}
