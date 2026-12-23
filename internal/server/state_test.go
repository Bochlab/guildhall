package server_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// stateCourse is a Course whose one Range Unit has state Checks: on the exit code, on the output, and one that must not match.
func stateCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: States
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: runs, kind: state, description: SSH runs, points: 10, vm: "{{ range_id }}-desktop", command: systemctl is-active ssh}
      - {key: hello, kind: state, description: The file says hello, points: 10, required: true, vm: "{{ range_id }}-desktop", command: cat /tmp/guildhall.txt, output: hello, hint: Echo it}
      - {key: no-backdoor, kind: state, description: No backdoor user, points: 5, vm: "{{ range_id }}-desktop", command: id backdoor, expect: no_match}
`,
		"one.md": "Fix the VM.\n",
	}
}

// graderVars reads the grader's role_vars on the Kali VM from the range config sent to Ludus.
func graderVars(t *testing.T, config string) (key, password string) {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			RoleVars struct {
				Key      string `yaml:"guildhall_grader_key"`
				Password string `yaml:"guildhall_grader_password"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil || len(cfg.Ludus) != 1 {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	return cfg.Ludus[0].RoleVars.Key, cfg.Ludus[0].RoleVars.Password
}

// deployedUnit launches the person's Range of unit one, lets the grader's key into the fake VM, and finishes the deploy.
func (a *app) deployedUnit(cookie, ludusUser, slug string) (id float64, number int, key string) {
	a.t.Helper()
	id = a.launchUnit(cookie, slug, "one").body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	rg := rangeOf(a.t, a.ludus, ludusUser)
	key, password := graderVars(a.t, rg.Config)
	if !strings.HasPrefix(key, "ssh-ed25519 ") || password != "" { // a Linux VM takes the key only
		a.t.Fatalf("the grader's role_vars: %q %q", key, password)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Key = key })
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	return id, int(a.waitState(cookie, id, "deployed")["number"].(float64)), key
}

func TestStateChecksRunTheirCommandOnTheRangeVM(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	a.publicCourse(admin, "states", stateCourse())
	id, n, key := a.deployedUnit(trainee, "guildhallp2", "states")

	// Wrong in every way: a non-zero exit, the wrong output, and a command that matches when it must not.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Answers = map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "inactive\n", Exit: 3}, "cat /tmp/guildhall.txt": {Out: "nope\n", Exit: 0}, "id backdoor": {Out: "uid=1001(backdoor)\n", Exit: 0}}
	})
	at := a.graded(trainee, "states", nil)
	res := results(at)
	if at["passed"] != false || at["points"] != 0.0 || at["total"] != 25.0 || res["runs"]["passed"] != false || res["runs"]["reason"] != nil ||
		res["hello"]["passed"] != false || res["hello"]["hint"] != "Echo it" || res["no-backdoor"]["passed"] != false {
		t.Fatalf("all wrong: %v", at)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		if want := fmt.Sprintf("10.%d.20.15:22", n); len(vm.Dialed) != 3 || vm.Dialed[0] != want {
			t.Fatalf("the grader reached %v, not %s", vm.Dialed, want)
		}
		vm.Answers = map[string]fakevm.Answer{"systemctl is-active ssh": {Out: "active\n", Exit: 0}, "cat /tmp/guildhall.txt": {Out: "  hello \n", Exit: 0}, "id backdoor": {Out: "id: 'backdoor': no such user\n", Exit: 1}}
	})
	if at = a.graded(trainee, "states", nil); at["passed"] != true || at["points"] != 25.0 {
		t.Fatalf("all right: %v", at)
	}

	// A Trainee sees neither the command nor what was found, nor the grader's credential.
	status, body, _ := a.raw("GET", "/api/learn/courses/states", trainee)
	for _, s := range []string{"systemctl", "hello \\n", "found", "command", key} {
		if status != 200 || strings.Contains(body, s) {
			t.Fatalf("the Trainee's Course holds %q: %s", s, body)
		}
	}

	// Ludus can say a VM is off just after a snapshot or a power change while it runs: the VM that answers is graded.
	a.ludus.ReportPoweredOff(rangeOf(t, a.ludus, "guildhallp2").RangeID)
	if at = a.graded(trainee, "states", nil); at["passed"] != true {
		t.Fatalf("a VM Ludus calls off that answers: %v", at)
	}

	// A powered-off VM and an unreachable one fail every Check with the reason, also a Check that must not match.
	a.do("POST", fmt.Sprintf("/api/ranges/%d/power", int(id)), map[string]bool{"on": false}, "Cookie", trainee)
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = true })
	at = a.graded(trainee, "states", nil)
	for k, r := range results(at) {
		if r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "powered off") {
			t.Fatalf("%s on a VM that is off: %v", k, r)
		}
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/power", int(id)), map[string]bool{"on": true}, "Cookie", trainee)
	for k, r := range results(a.graded(trainee, "states", nil)) {
		if r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "could not reach the VM") || strings.Contains(fmt.Sprint(r["reason"]), "no route") {
			t.Fatalf("%s on a VM out of reach: %v", k, r)
		}
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })

	// Staff taking the unit see each state Check's command and what was found.
	a.do("DELETE", fmt.Sprintf("/api/ranges/%d", int(id)), nil, "Cookie", trainee)
	a.deployedUnit(instructor, "guildhallp3", "states")
	at = a.graded(instructor, "states", nil)
	if f := results(at)["hello"]["found"]; f != "exit 0\n  hello" {
		t.Fatalf("staff see found %q", f)
	}
	u, _ := json.Marshal(a.unit(instructor, "states")["checks"])
	if !strings.Contains(string(u), `"command":"cat /tmp/guildhall.txt"`) || !strings.Contains(string(u), `"output":"hello"`) {
		t.Fatalf("staff see the Checks as %s", u)
	}
}
