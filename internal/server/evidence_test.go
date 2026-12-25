package server_test

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// graderAccess reads, for each VM of a range config by name, its roles and the grader credential it is given.
func graderAccess(t *testing.T, config string) map[string]struct {
	Roles         []string
	Key, Password string
} {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			Name     string   `yaml:"vm_name"`
			Roles    []string `yaml:"roles"`
			RoleVars struct {
				Key      string `yaml:"guildhall_grader_key"`
				Password string `yaml:"guildhall_grader_password"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	out := map[string]struct {
		Roles         []string
		Key, Password string
	}{}
	for _, vm := range cfg.Ludus {
		out[vm.Name[strings.LastIndex(vm.Name, "}}-")+3:]] = struct {
			Roles         []string
			Key, Password string
		}{vm.Roles, vm.RoleVars.Key, vm.RoleVars.Password}
	}
	return out
}

// winPasswords is the grader's password on each Windows VM of a range config, as fakevm.VM takes them.
func winPasswords(t *testing.T, config string) map[string]string {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			VLAN     int `yaml:"vlan"`
			Octet    int `yaml:"ip_last_octet"`
			RoleVars struct {
				Password string `yaml:"guildhall_grader_password"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	out := map[string]string{}
	for _, vm := range cfg.Ludus {
		if vm.RoleVars.Password != "" {
			out[fmt.Sprintf("%d.%d", vm.VLAN, vm.Octet)] = vm.RoleVars.Password
		}
	}
	return out
}

// The grader account is made only where a Check logs in with it, with only the credential that VM's OS takes: a
// VM that holds only a seeded flag gets no account with sudo or Administrators.
func TestTheGraderGetsOnlyTheCredentialEachVMNeeds(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "mixed", map[string]string{
		"course.yml": `title: Mixed
units:
  - key: one
    title: One
    blueprint: ad-basic
    instructions: one.md
    checks:
      - {key: dc, kind: state, description: The DC answers, points: 5, vm: "{{ range_id }}-dc", command: hostname}
      - {key: kali, kind: state, description: Kali answers, points: 5, vm: "{{ range_id }}-attack", command: "true"}
      - {key: flag, kind: seeded_flag, description: The flag on the workstation, points: 5, vm: "{{ range_id }}-client", path: 'C:\flag.txt'}
  - key: two
    title: Two
    blueprint: ad-basic
    instructions: one.md
    checks:
      - {key: dc, kind: state, description: The DC answers, points: 5, vm: "{{ range_id }}-dc", command: hostname}
      - {key: ws, kind: state, description: The workstation answers, points: 5, vm: "{{ range_id }}-client", command: hostname}
`,
		"one.md": "Look around.\n",
	})
	id := a.launchUnit(trainee, "mixed", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	vms := graderAccess(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	dc, kali, ws := vms["dc"], vms["attack"], vms["client"]
	for name, vm := range vms {
		if !slices.Contains(vm.Roles, "guildhall_grader") {
			t.Fatalf("%s has no grader role: %v", name, vms)
		}
	}
	if len(dc.Password) < 20 || dc.Key != "" {
		t.Errorf("the Windows VM a state Check runs on: key %q, password %q", dc.Key, dc.Password)
	}
	if !strings.HasPrefix(kali.Key, "ssh-ed25519 ") || kali.Password != "" {
		t.Errorf("the Linux VM a state Check runs on: key %q, password %q", kali.Key, kali.Password)
	}
	if ws.Key != "" || ws.Password != "" {
		t.Errorf("the VM with only a seeded flag: key %q, password %q", ws.Key, ws.Password)
	}

	// Whoever administers the workstation can read what it keeps of the grader's password: it opens nothing else.
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.destroyed(trainee, id)
	a.waitState(trainee, a.launchUnit(trainee, "mixed", "two").body["id"].(float64), "deploying")
	two := graderAccess(t, rangeOf(t, a.ludus, "guildhallp2").Config)
	if two["dc"].Password == "" || two["client"].Password == "" || two["dc"].Password == two["client"].Password || two["dc"].Password == dc.Password {
		t.Errorf("the grader's passwords of two VMs, and of the DC in two Ranges: %q %q %q", two["dc"].Password, two["client"].Password, dc.Password)
	}
}

// A read of the traces of interrupted logging that is cut short, or whose commands failed, never passes a Check
// that must not match: past 64 KB the trace is still found, and a failed command says Guildhall could not tell.
func TestAnIncompleteReadOfLinuxTracesNeverPassesANoMatchCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "events", eventsCourse())
	old := time.Now().Add(-time.Hour)
	history := func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{
			"auditd":  {auditEvent(old, "kali", "ls")},
			"journal": {journalEntry(old, "sshd-session", "", "Server listening on 0.0.0.0 port 22.")},
		}
		vm.TraceFault = ""
	}
	a.vm.Set(history)
	a.deployedUnit(trainee, "guildhallp2", "events")
	now := time.Now()

	// The auditd unit says a lot, more than 64 KB, before it says auditd stopped.
	a.vm.Set(func(vm *fakevm.VM) {
		history(vm)
		for i := range 1000 {
			vm.Logs["journal"] = append(vm.Logs["journal"], unitEntry(now, "auditd.service", fmt.Sprintf("auditd.service: Reloading the audit daemon configuration, pass %04d of many.", i)))
		}
		vm.Logs["journal"] = append(vm.Logs["journal"], unitEntry(now, "auditd.service", "Stopping auditd.service - Security Auditing Service..."))
	})
	if res := results(a.graded(trainee, "events", nil)); res["no-wipe"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-wipe"]["reason"]), "logging was interrupted") {
		t.Fatalf("a trace past 64 KB: %v", res["no-wipe"])
	}

	// The audit log cannot be read, but the query as a whole still ends well.
	a.vm.Set(func(vm *fakevm.VM) { history(vm); vm.TraceFault = "ausearch" })
	if res := results(a.graded(trainee, "events", nil)); res["no-wipe"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-wipe"]["reason"]), "could not read whether the logging") {
		t.Fatalf("a failed audit read: %v", res["no-wipe"])
	}

	// Nothing in the window, read in full, still passes.
	a.vm.Set(history)
	if res := results(a.graded(trainee, "events", nil)); res["no-wipe"]["passed"] != true || res["no-wipe"]["reason"] != nil {
		t.Fatalf("nothing interrupted: %v", res["no-wipe"])
	}
}

func TestAnIncompleteReadOfWindowsTracesNeverPassesANoMatchCheck(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "win", winEventsCourse())
	const sysmon, ps, sec, sys = "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational", "Security", "System"
	history := func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{
			sysmon: {{Record: 1, ID: 16, Text: "Sysmon config state changed"}},
			ps:     {{Record: 7, ID: 4104, Text: "Creating Scriptblock text (1 of 1): Get-Process"}},
			sec:    {{Record: 40, ID: 4624, Text: "An account was logged on."}},
			sys:    {{Record: 500, ID: 7036, Text: "The Sysmon64 service entered the running state."}},
		}
		vm.TraceFault = ""
	}
	a.vm.Set(history)
	a.deployedWinUnit(trainee, "guildhallp2", "win")

	// Sysmon starts and starts again, more than 64 KB of it, and then it stopped.
	a.vm.Set(func(vm *fakevm.VM) {
		history(vm)
		for i := range 1000 {
			vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: int64(501 + i), ID: 7036, Text: fmt.Sprintf("The Sysmon64 service entered the running state, %04d times over.", i)})
		}
		vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: 1501, ID: 7036, Text: "The Sysmon64 service entered the stopped state."})
	})
	if res := results(a.graded(trainee, "win", nil)); res["no-user"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-user"]["reason"]), "logging was interrupted") {
		t.Fatalf("a trace past 64 KB: %v", res["no-user"])
	}

	// The answer stops after its first log.
	a.vm.Set(func(vm *fakevm.VM) { history(vm); vm.TraceFault = "cut" })
	if res := results(a.graded(trainee, "win", nil)); res["no-user"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-user"]["reason"]), "could not read whether the logging") {
		t.Fatalf("an answer cut short: %v", res["no-user"])
	}

	a.vm.Set(history)
	if res := results(a.graded(trainee, "win", nil)); res["no-user"]["passed"] != true || res["no-user"]["reason"] != nil {
		t.Fatalf("nothing interrupted: %v", res["no-user"])
	}
}

// adCourse is a Course on the AD Blueprint whose events Checks read the Security log on the workstation and on the
// domain controller, the workstation's first by key.
func adCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Two Windows VMs
units:
  - key: one
    title: One
    blueprint: ad-basic
    instructions: one.md
    checks:
      - {key: a-ws, kind: events, description: A user made on the workstation, points: 5, vm: "{{ range_id }}-client", source: security, event_id: 4720, pattern: 'backdoor'}
      - {key: b-dc, kind: events, description: A user made on the DC, points: 5, vm: "{{ range_id }}-dc", source: security, event_id: 4720, pattern: 'backdoor'}
`,
		"one.md": "Make users.\n",
	}
}

// One Windows VM that does not answer at deploy loses only its own log marks: the others' Checks are graded, and
// the Range's error names each VM that did not answer.
func TestOneWindowsVMNotAnsweringAtDeployLosesOnlyItsOwnLogMarks(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "two", adCourse())
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{"Security": {{Record: 40, ID: 4624, Text: "An account was logged on."}}}
		vm.DownHosts = []string{"30.40"} // the workstation
	})
	deploy := func(trainee, ludusUser string) float64 {
		id := a.launchUnit(trainee, "two", "one").body["id"].(float64)
		a.waitState(trainee, id, "deploying")
		rg := rangeOf(t, a.ludus, ludusUser)
		a.vm.Set(func(vm *fakevm.VM) { vm.WinPasswords = winPasswords(t, rg.Config) })
		a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
		a.waitState(trainee, id, "deployed")
		return id
	}
	id := deploy(trainee, "guildhallp2")
	msg := fmt.Sprint(a.ranges(trainee)[id]["error"])
	if !strings.Contains(msg, "-client stood") || strings.Contains(msg, "-dc") {
		t.Fatalf("the Range's error: %q", msg)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.DownHosts = nil
		vm.WinLogs["Security"] = append(vm.WinLogs["Security"], fakevm.WinEvent{Record: 41, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,", Text: "A user account was created. New Account: Account Name: backdoor"})
	})
	res := results(a.graded(trainee, "two", nil))
	if res["b-dc"]["passed"] != true || res["a-ws"]["passed"] != false || !strings.Contains(fmt.Sprint(res["a-ws"]["reason"]), "could not read where the logs on the VM") {
		t.Fatalf("graded: %v", res)
	}

	// Two VMs down: each is named.
	other := a.addPerson("other@example.com", false, false)
	a.vm.Set(func(vm *fakevm.VM) { vm.DownHosts = []string{"30.40", "30.5"} })
	id = deploy(other, "guildhallp3")
	if msg := fmt.Sprint(a.ranges(other)[id]["error"]); !strings.Contains(msg, "-client stood") || !strings.Contains(msg, "-dc stood") {
		t.Fatalf("the Range's error with both down: %q", msg)
	}
}

// Checks that read the same log on the same VM, with the same event ID, read it once and match each pattern
// against what was read.
func TestEventsChecksOfOneLogReadItOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	files := eventsCourse()
	files["course.yml"] += `      - {key: pinged, kind: events, description: You pinged, points: 5, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=ping '}
      - {key: curled, kind: events, description: You fetched a page, points: 5, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=curl '}
      - {key: no-rm, kind: events, description: You removed nothing, points: 5, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=rm ', expect: no_match}
`
	a.publicCourse(admin, "events", files)
	old := time.Now().Add(-time.Hour)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{"auditd": {auditEvent(old, "kali", "ls")}, "journal": {journalEntry(old, "sshd-session", "", "Server listening on 0.0.0.0 port 22.")}}
	})
	a.deployedUnit(trainee, "guildhallp2", "events")
	now := time.Now()
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-sn", "10.0.0.0/24"), auditEvent(now, "kali", "ping", "10.0.0.1"))
		vm.Logs["journal"] = append(vm.Logs["journal"], journalEntry(now, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50002 ssh2"))
		vm.Ran = nil
	})
	res := results(a.graded(trainee, "events", nil))
	want := map[string]bool{"scanned": true, "logged-in": true, "no-wipe": true, "pinged": true, "curled": false, "no-rm": true}
	for k, w := range want {
		if res[k]["passed"] != w || res[k]["reason"] != nil {
			t.Errorf("%s: %v, want passed %v", k, res[k], w)
		}
	}
	a.vm.Set(func(vm *fakevm.VM) {
		count := map[string]int{}
		for _, c := range vm.Ran {
			switch {
			case strings.HasPrefix(c, "m='#guildhall-"):
				count["traces"]++
			case strings.Contains(c, "ausearch --input-logs -i"):
				count["auditd"]++
			case strings.Contains(c, "journalctl"):
				count["journal"]++
			}
		}
		if count["auditd"] != 1 || count["journal"] != 1 || count["traces"] != 1 {
			t.Errorf("the VM was asked %v: %q", count, vm.Ran)
		}
	})
}

func TestWindowsEventsChecksOfOneLogReadItOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	files := winEventsCourse()
	files["course.yml"] += `      - {key: ipconfig, kind: events, description: You ran ipconfig, points: 5, vm: "{{ range_id }}-dc", source: sysmon, event_id: 1, pattern: 'CommandLine: ipconfig'}
      - {key: no-net, kind: events, description: You ran no net, points: 5, vm: "{{ range_id }}-dc", source: sysmon, event_id: 1, pattern: 'CommandLine: net ', expect: no_match}
      - {key: any-sysmon, kind: events, description: Anything at all, points: 5, vm: "{{ range_id }}-dc", source: sysmon, pattern: 'CommandLine'}
`
	a.publicCourse(admin, "win", files)
	const sysmon = "Microsoft-Windows-Sysmon/Operational"
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{sysmon: {}, "Microsoft-Windows-PowerShell/Operational": {}, "Security": {}, "System": {}}
	})
	a.deployedWinUnit(trainee, "guildhallp2", "win")
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(1, "S-1-5-18,,,LUDUS\\domainadmin", "whoami"), sysmonEvent(2, "S-1-5-18,,,LUDUS\\domainadmin", "ipconfig /all"))
		vm.Ran = nil
	})
	res := results(a.graded(trainee, "win", nil))
	want := map[string]bool{"whoami": true, "script": false, "no-user": true, "ipconfig": true, "no-net": true, "any-sysmon": true}
	for k, w := range want {
		if res[k]["passed"] != w || res[k]["reason"] != nil {
			t.Errorf("%s: %v, want passed %v", k, res[k], w)
		}
	}
	a.vm.Set(func(vm *fakevm.VM) {
		count := map[string]int{}
		for _, c := range vm.Ran {
			if m := regexp.MustCompile(`-LogName '([^']+)' -FilterXPath '\*\[System\[EventRecordID>\d+(?: and EventRecordID<=\d+)?( and EventID=\d+)?`).FindStringSubmatch(c); m != nil {
				count[m[1]+m[2]]++
			}
		}
		if len(count) != 4 || count[sysmon+" and EventID=1"] != 1 || count[sysmon] != 1 {
			t.Errorf("the VM was asked %v", count)
		}
	})
}

// submitHeld submits unit one while the grader is held, so grading has not read the VM yet, and returns a
// function that lets it go and waits for the Attempt's grading.
func (a *app) submitHeld(cookie, slug string) func() map[string]any {
	a.t.Helper()
	hold := make(chan struct{})
	a.vm.Set(func(vm *fakevm.VM) { vm.Hold = hold })
	r := a.submitUnit(cookie, slug, "one", nil)
	if r.status != 202 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	return func() map[string]any {
		a.vm.Set(func(vm *fakevm.VM) { vm.Hold = nil })
		close(hold)
		var at map[string]any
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
}

// The window an Attempt's events Checks read ends at its Submit, however late grading runs: what the Trainee does
// while the grading waits in the queue never counts, and Reset is refused until the grading has read the VM.
func TestAnAttemptsWindowEndsAtItsSubmitAndResetWaitsForItsGrading(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "events", eventsCourse())
	old := time.Now().Add(-time.Hour)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{
			"auditd":  {auditEvent(old, "kali", "ls")},
			"journal": {journalEntry(old, "sshd-session", "", "Server listening on 0.0.0.0 port 22.")},
		}
	})
	id, _, _ := a.deployedUnit(trainee, "guildhallp2", "events")

	release := a.submitHeld(trainee, "events")
	// After the Submit, while the grading waits: the Trainee scans, shreds, stops auditd, and presses Reset.
	later := time.Now().Add(time.Minute)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(later, "kali", "nmap", "-sn", "10.0.0.0/24"), auditEvent(later, "kali", "shred", "-u", "notes.txt"),
			auditRecord(later, "DAEMON_END", "op=terminate auid=0 uid=0 ses=4294967295 pid=1 res=success"))
	})
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 409 {
		t.Fatalf("reset while the Attempt's grading has not read the VM: %d %v", r.status, r.body)
	}
	res := results(release())
	if res["scanned"]["passed"] != false || res["no-wipe"]["passed"] != true || res["no-wipe"]["reason"] != nil {
		t.Fatalf("what was done after the Submit counted: %v", res)
	}
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset after the grading: %d %v", r.status, r.body)
	}
	eventually(t, "the Range reset", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
}

func TestAWindowsAttemptsWindowEndsAtTheRecordsAtItsSubmit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	a.publicCourse(admin, "win", winEventsCourse())
	const sysmon, sec = "Microsoft-Windows-Sysmon/Operational", "Security"
	trainee1 := "S-1-5-18,,,LUDUS\\domainadmin"
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{sysmon: {sysmonEvent(1, trainee1, "ipconfig")}, "Microsoft-Windows-PowerShell/Operational": {},
			sec: {{Record: 40, ID: 4624, Text: "An account was logged on."}}, "System": {{Record: 500, ID: 7036, Text: "The Sysmon64 service entered the running state."}}}
	})
	a.deployedWinUnit(trainee, "guildhallp2", "win")

	release := a.submitHeld(trainee, "win")
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(2, trainee1, "whoami"))
		vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 41, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,", Text: "A user account was created."},
			fakevm.WinEvent{Record: 42, ID: 1102, Text: "The audit log was cleared."})
	})
	res := results(release())
	if res["whoami"]["passed"] != false || res["no-user"]["passed"] != true || res["no-user"]["reason"] != nil {
		t.Fatalf("what was done after the Submit counted: %v", res)
	}
}

// adDeployed approves ad-basic, files the AD Course as slug (an Exam assigned to the person when exam), and launches
// and deploys the person's Range of unit one with both Windows VMs answering.
func (a *app) adDeployed(admin, trainee, email, ludusUser, slug string, exam bool) {
	a.t.Helper()
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		a.t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	files := adCourse()
	if exam {
		files["course.yml"] = strings.Replace(files["course.yml"], "units:", "style: exam\nunits:", 1)
		a.privateCourse(admin, slug, files)
		r := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{a.personID(admin, email)}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)})
		if r.status != 201 {
			a.t.Fatalf("assign the Exam: %d %v", r.status, r.body)
		}
	} else {
		a.publicCourse(admin, slug, files)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{"Security": {{Record: 40, ID: 4624, Text: "An account was logged on."}}}
	})
	id := a.launchUnit(trainee, slug, "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	rg := rangeOf(a.t, a.ludus, ludusUser)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinPasswords = winPasswords(a.t, rg.Config)
	})
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
}

// notAnswering is a refused Submit's reply when the domain controller does not answer.
func notAnswering(t *testing.T, r resp) {
	t.Helper()
	msg, _ := r.body["error"].(string)
	if r.status != 409 || !strings.Contains(msg, "-dc is not answering yet") || !strings.Contains(msg, "Submit again") ||
		strings.Contains(msg, "win11") {
		t.Fatalf("submit while the DC does not answer: %d %v", r.status, r.body)
	}
}

// A Windows VM that does not answer at Submit, as a domain controller does for minutes after a Reset, has the
// Submit refused with its name: no Attempt is made, and once it answers the Submit goes through.
func TestASubmitWaitsForEveryWindowsVMToAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.adDeployed(admin, trainee, "trainee@example.com", "guildhallp2", "two", false)

	a.vm.Set(func(vm *fakevm.VM) { vm.DownHosts = []string{"30.5"} }) // the domain controller
	notAnswering(t, a.submitUnit(trainee, "two", "one", nil))
	if at := a.unit(trainee, "two")["attempts"]; at != nil {
		t.Fatalf("Attempts after a refused Submit: %v", at)
	}

	a.vm.Set(func(vm *fakevm.VM) {
		vm.DownHosts = nil
		vm.WinLogs["Security"] = append(vm.WinLogs["Security"], fakevm.WinEvent{Record: 41, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,", Text: "A user account was created. New Account: Account Name: backdoor"})
	})
	if res := results(a.graded(trainee, "two", nil)); res["b-dc"]["passed"] != true {
		t.Fatalf("graded once the DC answers: %v", res)
	}
}

// In an Exam the refused Submit uses none of the unit's Submits.
func TestAnExamSubmitRefusedForAVMNotAnsweringUsesNoSubmit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.adDeployed(admin, trainee, "trainee@example.com", "guildhallp2", "exam", true)

	a.vm.Set(func(vm *fakevm.VM) { vm.DownHosts = []string{"30.5"} })
	notAnswering(t, a.submitUnit(trainee, "exam", "one", nil))
	if u := a.examUnit(trainee, "one"); u["submitsUsed"] != nil || u["attempts"] != nil {
		t.Fatalf("the unit after a refused Submit: %v", u)
	}

	a.vm.Set(func(vm *fakevm.VM) { vm.DownHosts = nil })
	if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
		t.Fatalf("submit once the DC answers: %d %v", r.status, r.body)
	}
	if u := a.examUnit(trainee, "one"); u["submitsUsed"] != 1.0 {
		t.Fatalf("the unit after its Submit: %v", u)
	}
}
