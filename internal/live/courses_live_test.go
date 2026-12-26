package live_test

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// TestCoursesLive proves a Course from launch to grade on a real Ludus. The starter Course is published, assigned to a Class,
// and launched by a Trainee, whose launch waits in the Launch Queue behind an Admin's test deploy on a small
// Server Budget and starts by itself once that is destroyed. The seeded flag is read on the VM; the required
// state Check fails, then passes once the Trainee leaves the file; the events Check sees the flag read through sudo
// in the audit log; Reset rolls the file away, starts the events Check's window again, and keeps the pass;
// and the Attempts are statements in the stack's own store. A Course of its own then grades a state Check on
// Windows over WinRM, failing and then passing. It needs kali-x64-desktop-template and win2022-server-x64-template
// built, and about an hour:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 ./internal/live -v -timeout 150m -run TestCoursesLive
func TestCoursesLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	lc := client(t)
	before := snapshot(t, lc)
	for _, u := range before.users {
		if strings.HasPrefix(u, "guildhallp") {
			t.Fatalf("the Ludus user %s exists: the live stack's people would take over another Guildhall's Ludus users. Use a Ludus no other Guildhall uses.", u)
		}
	}
	for _, r := range before.deploying {
		t.Fatalf("the Range %s is deploying; the live suite starts its deploys one after another", r)
	}
	t.Cleanup(func() { leaveNothing(t, lc, before) })

	content := courseFolder()
	t.Cleanup(func() { compose(t, "down", "-v") })
	composeEnv(t, nil, "up", "-d", "--wait", "--wait-timeout", "300")
	admin := login(t)

	// Publish everything first, so what Check refuses fails the run before any deploy.
	f := upload(t, admin, content)
	kali := f.publish(t, admin, "design", "kali-desktop", "E")
	f.publish(t, admin, "design", "live-windows", "E")
	f.publish(t, admin, "course", "linux-first-steps", "")
	winCourse := f.publish(t, admin, "course", "live-windows", "")

	// The Admin's Range of the starter Kali desktop leaves too little of a 10 GB Server Budget for another.
	test := launch(t, lc, admin, kali, "guildhallp1")
	serverBudget(t, admin, true)

	// The starter Course is Private; a Trainee reaches it through an Assignment to their Class.
	trainee := invite(t, admin, "trainee@guildhall.test")
	var class struct{ ID int64 }
	do(t, admin, "POST", "/api/classes", map[string]string{"name": "Live"}, &class, 201)
	do(t, admin, "POST", fmt.Sprintf("/api/classes/%d/learners", class.ID), map[string]any{"personId": personID(t, admin, "trainee@guildhall.test"), "learns": true}, nil, 204)
	do(t, admin, "POST", "/api/assignments", map[string]any{"kind": "course", "slug": "linux-first-steps", "classIds": []int64{class.ID}}, nil, 201)

	// Over the Server Budget, the Trainee's launch waits and Ludus deploys nothing for it.
	unit := "/api/learn/courses/linux-first-steps/units/find-your-way"
	var r struct {
		ID       int64
		State    string
		Position int
	}
	launchUnit(t, trainee, unit, &r)
	if r.State != "queued" || r.Position != 1 {
		t.Fatalf("the Trainee's launch with the Server Budget full: %+v", r)
	}
	time.Sleep(30 * time.Second)
	if got := state(t, trainee, r.ID); got != "queued" {
		t.Fatalf("the waiting launch is %s", got)
	}
	if rs, _ := lc.AllRanges(t.Context()); slices.ContainsFunc(rs, func(x ludus.Range) bool {
		return x.RangeID != "guildhallp2" && strings.HasPrefix(x.RangeID, "guildhallp2")
	}) {
		t.Fatalf("Ludus holds a Range of the Trainee's while it waits: %+v", rs)
	}
	t.Logf("the Trainee's Range %d waits first in the Launch Queue", r.ID)
	destroyRange(t, lc, admin, test)
	wait(t, 3*time.Minute, "the waiting launch to start", func() bool { return state(t, trainee, r.ID) != "queued" })
	t.Log("the waiting launch started once the Admin's Range was gone")
	wait(t, 40*time.Minute, "the Trainee's Range Unit deployed", func() bool { return state(t, trainee, r.ID) == "deployed" })
	serverBudget(t, admin, false)
	vm := fmt.Sprintf("10.%d.20.15", number(t, trainee, r.ID))

	// The seeded flag is on the VM, where only root reads it; the required state Check fails without the file.
	lines := strings.Fields(probe(t, vm, "kali", "echo kali | sudo -S -p \"\" cat /root/flag.txt"))
	if len(lines) == 0 || len(lines[len(lines)-1]) < 16 {
		t.Fatalf("the seeded flag on the VM: %q", lines)
	}
	flag := lines[len(lines)-1] // after anything ssh or sudo printed
	answers := map[string]string{"codename": "kali-rolling", "root-flag": flag}
	at := submit(t, trainee, unit, answers)
	if at.Passed || !at.passed("codename") || !at.passed("root-flag") || !at.passed("read-the-flag") || !at.failedOnTheVM("hello-file") {
		t.Fatalf("the first Attempt: %+v", at)
	}
	probe(t, vm, "kali", "echo hello > /tmp/guildhall.txt")
	if at := submit(t, trainee, unit, answers); !at.Passed || at.Points != at.Total {
		t.Fatalf("the Attempt after the file: %+v", at)
	}
	var course struct{ PassedAt *time.Time }
	do(t, trainee, "GET", "/api/learn/courses/linux-first-steps", nil, &course, 200)
	if course.PassedAt == nil {
		t.Fatal("the Course is not passed")
	}
	t.Log("the state Check failed on Linux, then passed; the Course is passed")

	// Both Attempts are statements in Guildhall's own store.
	wait(t, 2*time.Minute, "both Attempts as statements", func() bool {
		verbs := map[string]int{}
		for _, s := range statements(t, admin, "trainee@guildhall.test") {
			verbs[s.Verb.ID[strings.LastIndex(s.Verb.ID, "/")+1:]]++
		}
		return verbs["failed"] >= 1 && verbs["passed"] >= 1
	})
	t.Log("Guildhall holds a failed and a passed statement for the Trainee")

	// Reset rolls the Range back to right after deploy: the file is gone, the unit stays passed.
	do(t, trainee, "POST", fmt.Sprintf("/api/ranges/%d/reset", r.ID), nil, nil, 202)
	wait(t, 10*time.Minute, "the Range reset", func() bool { return state(t, trainee, r.ID) == "deployed" })
	wait(t, 3*time.Minute, "SSH on the reset VM", func() bool { _, err := tryProbe(vm, "kali", "true"); return err == nil })
	if out := probe(t, vm, "kali", "test -f /tmp/guildhall.txt && echo THERE || echo GONE"); !strings.Contains(out, "GONE") {
		t.Fatalf("the file outlived Reset: %q", out)
	}
	if at := submit(t, trainee, unit, answers); at.Passed || at.passed("hello-file") || !at.failedOnTheVM("read-the-flag") {
		t.Fatalf("the Attempt after Reset: %+v", at)
	}
	do(t, trainee, "GET", "/api/learn/courses/linux-first-steps", nil, &course, 200)
	if course.PassedAt == nil {
		t.Fatal("the Course is no longer passed after Reset")
	}
	t.Log("Reset rolled the file away and the flag read out of the events Check's window, and the Course stayed passed")
	destroyRange(t, lc, trainee, launched{id: r.ID})

	// Windows: a state Check over WinRM, failing and then passing.
	do(t, admin, "POST", fmt.Sprintf("/api/courses/%d/visibility", winCourse), map[string]bool{"public": true}, nil, 204)
	wunit := "/api/learn/courses/live-windows/units/file"
	launchUnit(t, trainee, wunit, &r)
	wait(t, 40*time.Minute, "the Windows Range Unit deployed", func() bool { return state(t, trainee, r.ID) == "deployed" })
	winVM := fmt.Sprintf("10.%d.10.22", number(t, trainee, r.ID))
	if at := submit(t, trainee, wunit, nil); at.Passed || !at.failedOnTheVM("file") {
		t.Fatalf("the Windows Attempt without the file: %+v", at)
	}
	winRM(t, winVM, "New-Item -Path C:\\guildhall.txt -ItemType File -Force | Out-Null")
	if at := submit(t, trainee, wunit, nil); !at.Passed {
		t.Fatalf("the Windows Attempt with the file: %+v", at)
	}
	t.Log("the state Check failed on Windows, then passed")
	destroyRange(t, lc, trainee, launched{id: r.ID})
}

// TestTheTestRunLive proves the Forge's test run on a real Ludus: for a Linux and a Windows Range Unit every Check fails
// on the untouched Range and passes after the solution, and then the releases need no reason to be approved. It needs
// what TestCoursesLive needs:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 ./internal/live -v -timeout 150m -run TestTheTestRunLive
func TestTheTestRunLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	lc := client(t)
	before := snapshot(t, lc)
	for _, u := range before.users {
		if strings.HasPrefix(u, "guildhallp") {
			t.Fatalf("the Ludus user %s exists: the live stack's people would take over another Guildhall's Ludus users. Use a Ludus no other Guildhall uses.", u)
		}
	}
	for _, r := range before.deploying {
		t.Fatalf("the Range %s is deploying; the live suite starts its deploys one after another", r)
	}
	t.Cleanup(func() { leaveNothing(t, lc, before) })
	t.Cleanup(func() { compose(t, "down", "-v") })
	composeEnv(t, nil, "up", "-d", "--wait", "--wait-timeout", "300")
	admin := login(t)

	f := upload(t, admin, courseFolder())
	f.publish(t, admin, "design", "kali-desktop", "E")
	f.publish(t, admin, "design", "live-windows", "E")
	for _, c := range []struct {
		slug, unit, vm string
		solve          func(host string) (answers map[string]string)
	}{
		{"linux-first-steps", "find-your-way", "20.15", func(host string) map[string]string {
			lines := strings.Fields(probe(t, host, "kali", "echo kali | sudo -S -p \"\" cat /root/flag.txt; echo hello > /tmp/guildhall.txt"))
			if len(lines) == 0 {
				t.Fatal("no seeded flag on the VM")
			}
			return map[string]string{"codename": "kali-rolling", "root-flag": lines[len(lines)-1]}
		}},
		{"live-windows", "file", "10.22", func(host string) map[string]string {
			winRM(t, host, "New-Item -Path C:\\guildhall.txt -ItemType File -Force | Out-Null")
			return map[string]string{}
		}},
	} {
		rel := f.release(t, admin, "course", c.slug)
		path := fmt.Sprintf("/api/forge/releases/%d", rel.ID)
		var r launched
		var made struct{ ID int64 }
		do(t, admin, "POST", path+"/test", map[string]string{"unit": c.unit, "workstation": ""}, &made, 202)
		r.id = made.ID
		wait(t, 40*time.Minute, "the test run's Range deployed", func() bool { return state(t, admin, r.id) == "deployed" })
		graded := func(states ...string) (run api.TestRun) {
			t.Helper()
			wait(t, 10*time.Minute, "the test run graded", func() bool {
				var rel api.Release
				do(t, admin, "GET", path, nil, &rel, 200)
				run = rel.Tests[0]
				return slices.Contains(states, run.State)
			})
			return run
		}
		run := graded("solve", "failed")
		t.Logf("%s, the untouched Range: %+v", c.slug, run.Untouched)
		if run.State != "solve" {
			t.Fatal("a Check did not fail on the untouched Range")
		}
		answers := c.solve(fmt.Sprintf("10.%d.%s", number(t, admin, r.id), c.vm))
		do(t, admin, "POST", fmt.Sprintf("/api/forge/tests/%d/solved", run.ID), map[string]any{"answers": answers}, nil, 202)
		run = graded("passed", "solve")
		t.Logf("%s, after the solution: %d Checks, %s", c.slug, len(run.Solved), run.State)
		if run.State != "passed" {
			for _, k := range run.Solved {
				t.Logf("%s passed: %v, %s", k.Key, k.Passed, k.Reason)
			}
			t.Fatal("a Check did not pass after the solution")
		}
		do(t, admin, "POST", path+"/review/submit", map[string]any{"note": "tested"}, nil, 200)
		do(t, admin, "POST", path+"/review/approve", map[string]any{"digest": rel.Digest}, &rel, 200)
		if rel.State != "published" {
			t.Fatalf("%s is %s: %s", c.slug, rel.State, rel.Problem)
		}
		destroyRange(t, lc, admin, r)
	}
}

// TestARoleGoesBackLive proves that a test run only borrows a role's place on Ludus: a launch of the live design waits
// for the published role and deploys with it, and a kill -9 while Ludus is sent the test's role, or the published one
// again, changes nothing of that. It takes four deploys of one Debian VM. Guildhall runs beside the test, not in its
// container, whose data goes with a kill.
func TestARoleGoesBackLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	lc := client(t)
	before := snapshot(t, lc)
	if slices.ContainsFunc(before.users, func(u string) bool { return strings.HasPrefix(u, "guildhallp") }) || len(before.deploying) > 0 {
		t.Fatalf("use a Ludus no other Guildhall uses, with no deploy running: %+v", before)
	}
	t.Cleanup(func() { leaveNothing(t, lc, before) })
	dir := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", dir+"/guildhall", "../../cmd/guildhall").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	program := func(args ...string) *exec.Cmd {
		cmd := exec.Command(dir+"/guildhall", args...)
		cmd.Env = slices.Concat(os.Environ(), stackEnv(), []string{"DATABASE_URL=", "GUILDHALL_DATA_DIR=" + dir, "GUILDHALL_LISTEN=127.0.0.1:8080"})
		return cmd
	}
	var server *exec.Cmd
	stop := func() {
		server.Process.Kill() // -9
		server.Wait()
	}
	run := func() {
		t.Helper()
		log, err := os.OpenFile(dir+"/log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer log.Close()
		server = program()
		server.Stdout, server.Stderr = log, log
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		for range 100 {
			if res, err := http.Get(base + "/api/ready"); err == nil {
				res.Body.Close()
				if res.StatusCode == 200 {
					return
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		out, _ := os.ReadFile(dir + "/log")
		t.Fatalf("Guildhall does not come up: %s", out)
	}
	run()
	t.Cleanup(func() { stop() })
	token, err := program("setup-token").Output()
	if err != nil {
		t.Fatal(err)
	}
	admin := signUp(t, strings.TrimSpace(string(token)))
	live := upload(t, admin, contentFolder("published")).publish(t, admin, "design", "live-folder", "C")
	rel := upload(t, admin, contentFolder("unpublished"), "blueprints/live-folder@1").release(t, admin, "design", "live-folder")
	path := fmt.Sprintf("/api/forge/releases/%d", rel.ID)
	do(t, admin, "POST", path+"/review/code", map[string]any{"digest": rel.Digest}, nil, 200)

	start := func(path string, body map[string]any) launched {
		t.Helper()
		var made struct{ ID int64 }
		do(t, admin, "POST", path, body, &made, 202)
		return launched{id: made.ID}
	}
	// loan says that Ludus holds the test's role, and moving that Guildhall is sending it that one or the published one.
	loan := func() (lent, moving bool) {
		var deps []api.Dependency
		do(t, admin, "GET", "/api/dependencies", nil, &deps, 200)
		for _, d := range deps {
			lent = lent || d.TestOnly != ""
			moving = moving || d.TestOnly != "" && !d.Installed
		}
		return lent, moving
	}
	marker := func(l launched, want string) {
		t.Helper()
		wait(t, 20*time.Minute, "the Range deployed", func() bool { return state(t, admin, l.id) == "deployed" })
		if got := probe(t, fmt.Sprintf("10.%d.10.21", number(t, admin, l.id)), "debian", "cat /etc/guildhall-live-marker"); strings.TrimSpace(got) != want {
			t.Fatalf("Range %d ran the %s role, not the %s one", l.id, got, want)
		}
		t.Logf("Range %d ran the %s role", l.id, want)
	}
	back := func() {
		t.Helper()
		wait(t, 3*time.Minute, "the published role back on Ludus", func() bool { lent, _ := loan(); return !lent })
		t.Log("the published role is back")
	}

	test := start(path+"/test", map[string]any{"unit": ""})
	wait(t, 3*time.Minute, "the test run deploying", func() bool { return state(t, admin, test.id) == "deploying" })
	theirs := start("/api/ranges", map[string]any{"blueprintId": live})
	marker(test, "unpublished")
	back()
	marker(theirs, "published")
	destroyRange(t, lc, admin, test)
	destroyRange(t, lc, admin, theirs)

	kill := func(when string, limit time.Duration) {
		t.Helper()
		for deadline := time.Now().Add(limit); ; time.Sleep(50 * time.Millisecond) {
			if _, moving := loan(); moving {
				break
			} else if time.Now().After(deadline) {
				t.Fatalf("never seen %s", when)
			}
		}
		stop()
		t.Logf("killed %s", when)
		run()
	}
	test = start(path+"/test", map[string]any{"unit": ""})
	kill("while the test's role was sent", time.Minute)
	wait(t, 3*time.Minute, "the test run deploying", func() bool { return state(t, admin, test.id) == "deploying" })
	kill("while the published role was sent", 20*time.Minute) // right after the deploy
	marker(test, "unpublished")
	back()
	theirs = start("/api/ranges", map[string]any{"blueprintId": live})
	marker(theirs, "published")
	destroyRange(t, lc, admin, test)
	destroyRange(t, lc, admin, theirs)
}

// courseFolder is what is uploaded beside the starter content: a Windows Server Blueprint and a Course with a state Check on it.
func courseFolder() map[string]string {
	files := map[string]string{
		"blueprints/live-windows/blueprint.yml": `manifest_version: 1
id: live-windows
name: Live Windows
description: One Windows Server, for Guildhall's live suite.
version: 1.0.0
tags: [windows, live]
config: range-config.yml
min_ludus_version: 2.3.11
`,
		"blueprints/live-windows/range-config.yml": `ludus:
  - vm_name: "{{ range_id }}-win"
    hostname: LIVEWIN
    template: win2022-server-x64-template
    vlan: 10
    ip_last_octet: 22
    ram_gb: 4
    cpus: 2
    windows:
      sysprep: false
`,
		"courses/live-windows/course.yml": `title: Live Windows
description: A state Check on Windows, for Guildhall's live suite.
units:
  - key: file
    title: Leave a file
    blueprint: live-windows
    instructions: file.md
    checks:
      - key: file
        kind: state
        description: C:\guildhall.txt exists.
        points: 10
        vm: "{{ range_id }}-win"
        command: 'if (-not (Test-Path C:\guildhall.txt)) { exit 1 }'
`,
		"courses/live-windows/file.md": "Leave C:\\guildhall.txt on the server.\n",
	}
	return files
}

// serverBudget turns a 10 GB Server Budget on or off, every other limit off.
func serverBudget(t *testing.T, admin string, on bool) {
	t.Helper()
	do(t, admin, "POST", "/api/settings", map[string]any{"rangeLimit": 2, "serverBudgetGB": 10, "maxDeploys": 3, "rangeLifetimeHours": 24, "rangeExtension": true,
		"rangeLimitOn": false, "serverBudgetOn": on, "maxDeploysOn": false, "rangeLifetimeOn": false}, nil, 204)
}

func personID(t *testing.T, admin, email string) int64 {
	t.Helper()
	var people []struct {
		ID    int64
		Email string
	}
	do(t, admin, "GET", "/api/people", nil, &people, 200)
	for _, p := range people {
		if p.Email == email {
			return p.ID
		}
	}
	t.Fatalf("no person %s", email)
	return 0
}

// number is the Ludus Range number of the person's Range id.
func number(t *testing.T, cookie string, id int64) int {
	t.Helper()
	var list []struct {
		ID     int64
		Number int
	}
	do(t, cookie, "GET", "/api/ranges", nil, &list, 200)
	for _, r := range list {
		if r.ID == id && r.Number > 0 {
			return r.Number
		}
	}
	t.Fatalf("Range %d has no number", id)
	return 0
}

type attempt struct {
	ID            int64
	GradedAt      *time.Time
	Points, Total int
	Passed        bool
	Results       []checkResult
}

type checkResult struct {
	Key    string
	Passed bool
	Reason string // set when the Check could not be compared, such as a command that could not run
}

func (a attempt) passed(key string) bool {
	return slices.ContainsFunc(a.Results, func(r checkResult) bool { return r.Key == key && r.Passed })
}

// failedOnTheVM is true when the Check ran on its VM and did not match: failed with no reason.
func (a attempt) failedOnTheVM(key string) bool {
	return slices.ContainsFunc(a.Results, func(r checkResult) bool { return r.Key == key && !r.Passed && r.Reason == "" })
}

// shownUnit is what the page of the Range Unit at path (/api/learn/courses/<slug>/units/<key>) sends with an action, so
// that a Course changed meanwhile is refused.
type shownUnit struct {
	course                       string // its address
	key                          string
	version, blueprint, assigned int64
	au                           int
}

func shown(t *testing.T, cookie, path string) (u shownUnit) {
	t.Helper()
	u.course, u.key, _ = strings.Cut(path, "/units/")
	var c api.LearnCourse
	do(t, cookie, "GET", u.course, nil, &c, 200)
	i := slices.IndexFunc(c.Units, func(x api.LearnUnit) bool { return x.Key == u.key })
	if i < 0 || c.Units[i].Blueprint == nil || c.Units[i].RangeAU == nil {
		t.Fatalf("no Range Unit to launch at %s: %+v", path, c.Units)
	}
	u.version, u.blueprint, u.au = c.ID, c.Units[i].Blueprint.ID, int(*c.Units[i].RangeAU)
	if c.Exam != nil {
		u.assigned = c.Exam.AssignmentID
	}
	return u
}

// launchUnit launches the Range of the Range Unit at path.
func launchUnit(t *testing.T, cookie, path string, out any) {
	t.Helper()
	u := shown(t, cookie, path)
	do(t, cookie, "POST", path+"/launch", map[string]int64{"version": u.version, "blueprint": u.blueprint}, out, 202)
}

// newAction is a fresh ID, which makes a retry the same Submit.
func newAction() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// submitted presses Submit in the Range Unit at path as its page does: on a launch of the unit's activity.
func submitted(t *testing.T, cookie, path string, answers map[string]string) (sent attempt, refused string) {
	t.Helper()
	u := shown(t, cookie, path)
	var l api.Launch
	do(t, cookie, "POST", fmt.Sprintf("%s/aus/%d/launch", u.course, u.au), map[string]any{"version": u.version, "unit": u.key}, &l, 201)
	do(t, cookie, "POST", fmt.Sprintf("/api/learn/launches/%d/start", l.ID), map[string]any{}, nil, 200)
	status, raw := ask(t, cookie, "POST", fmt.Sprintf("/api/learn/launches/%d/submit", l.ID), map[string]any{"action": newAction(), "unit": u.key,
		"version": u.version, "assignmentId": u.assigned, "answers": answers})
	switch status {
	case http.StatusAccepted:
		if err := json.Unmarshal(raw, &sent); err != nil {
			t.Fatal(err)
		}
	case http.StatusConflict:
		refused = string(raw)
	default:
		t.Fatalf("submit %s: %d %s", path, status, raw)
	}
	return sent, refused
}

// submit submits the Range Unit at path and waits for its grading.
func submit(t *testing.T, cookie, path string, answers map[string]string) attempt {
	t.Helper()
	sent, refused := submitted(t, cookie, path, answers)
	if refused != "" {
		t.Fatalf("submit %s: %s", path, refused)
	}
	return graded(t, cookie, path, sent)
}

// graded waits for the grading of sent, an Attempt at the Range Unit path.
func graded(t *testing.T, cookie, path string, sent attempt) attempt {
	t.Helper()
	slug, key, _ := strings.Cut(strings.TrimPrefix(path, "/api/learn/courses/"), "/units/")
	var got attempt
	wait(t, 3*time.Minute, "the Attempt graded", func() bool {
		var c struct {
			Units []struct {
				Key      string
				Attempts []attempt
			}
		}
		do(t, cookie, "GET", "/api/learn/courses/"+slug, nil, &c, 200)
		for _, u := range c.Units {
			for _, a := range u.Attempts {
				if u.Key == key && a.ID == sent.ID && a.GradedAt != nil {
					got = a
				}
			}
		}
		return got.GradedAt != nil
	})
	t.Logf("Attempt %d at %s: %d of %d, passed %v, %+v", got.ID, key, got.Points, got.Total, got.Passed, got.Results)
	return got
}

type statement struct {
	Verb, Object struct{ ID string }
}

// statements exports every cmi5 statement of email's registrations, as an Admin does.
func statements(t *testing.T, admin, email string) (out []statement) {
	t.Helper()
	var actors api.ActorMap
	do(t, admin, "GET", "/api/records/actors", nil, &actors, 200)
	i := slices.IndexFunc(actors.People, func(p api.ActorEntry) bool { return p.Email == email })
	if i < 0 {
		t.Fatalf("no actor for %s", email)
	}
	var x api.RecordExport
	do(t, admin, "POST", "/api/records/exports", map[string]any{"kind": "statements", "filters": map[string]any{"person": actors.People[i].Person}}, &x, 201)
	for after := 0; ; {
		var page struct {
			Items    []api.ExportedStatement
			Next     int
			Complete bool
		}
		do(t, admin, "GET", fmt.Sprintf("/api/records/exports/%d?limit=500&after=%d", x.ID, after), nil, &page, 200)
		for _, item := range page.Items {
			var s statement
			if err := json.Unmarshal([]byte(item.Statement), &s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if after = page.Next; page.Complete {
			return out
		}
	}
}
