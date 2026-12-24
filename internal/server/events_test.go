package server_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// eventsCourse is a Course whose one Range Unit has events Checks on the Kali VM: auditd and the journal, one that
// must not match.
func eventsCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Events
units:
  - key: one
    title: One
    blueprint: kali-desktop
    instructions: one.md
    checks:
      - {key: scanned, kind: events, description: You scanned the network, points: 10, required: true, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=nmap ', hint: Try nmap}
      - {key: logged-in, kind: events, description: You logged in over SSH, points: 5, vm: "{{ range_id }}-desktop", source: journal, pattern: 'sshd.*Accepted'}
      - {key: no-wipe, kind: events, description: You never ran shred, points: 5, vm: "{{ range_id }}-desktop", source: auditd, pattern: 'a0=shred', expect: no_match}
`,
		"one.md": "Scan the network.\n",
	}
}

func TestCourseSubmitRefusesABrokenEventsCheckWithTheReason(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "kali-desktop", "ad-basic")

	a.writeCourse("events", eventsCourse())
	if r := a.submitCourse(admin, "events"); r.status != 200 {
		t.Fatalf("the good Course: %d %v", r.status, r.body)
	}
	with := func(old, new string) map[string]string {
		f := eventsCourse()
		if !strings.Contains(f["course.yml"], old) {
			t.Fatalf("eventsCourse has no %q", old)
		}
		f["course.yml"] = strings.Replace(f["course.yml"], old, new, 1)
		return f
	}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"unknown source":     {with("source: journal", "source: syslog"), `source "syslog" is not one of sysmon, security, powershell, auditd, or journal`},
		"no source":          {with("source: journal, ", ""), `source "" is not one of`},
		"Windows source":     {with("source: journal", "source: sysmon"), "sysmon reads a Windows VM, and {{ range_id }}-desktop is Linux"},
		"Linux source":       {with("blueprint: kali-desktop", "blueprint: ad-basic"), ""},
		"no pattern":         {with(", pattern: 'sshd.*Accepted'", ""), "an events check needs a pattern"},
		"bad pattern":        {with("pattern: 'sshd.*Accepted'", "pattern: 'sshd(['"), "pattern \"sshd([\" does not compile"},
		"VM not there":       {with("vm: \"{{ range_id }}-desktop\", source: journal", "vm: nope, source: journal"), `the VM "nope" is not in the Range design kali-desktop`},
		"command":            {with("source: journal,", "source: journal, command: id,"), "has fields a events check does not take"},
		"event ID on auditd": {with("source: journal,", "source: journal, event_id: 4688,"), "event_id is for the Windows sources"},
		"source on a state":  {map[string]string{"one.md": "x", "course.yml": "title: S\nunits:\n  - {key: one, title: One, blueprint: kali-desktop, instructions: one.md, checks: [{key: k, kind: state, description: d, points: 1, vm: \"{{ range_id }}-desktop\", command: id, source: auditd}]}\n"}, "has fields a state check does not take"},
	} {
		if c.want == "" { // a Linux source on a Windows VM
			c.files = with("blueprint: kali-desktop", "blueprint: ad-basic")
			c.files["course.yml"] = strings.ReplaceAll(c.files["course.yml"], "{{ range_id }}-desktop", "{{ range_id }}-dc")
			c.want = "auditd reads a Linux VM, and {{ range_id }}-dc is Windows"
		}
		a.writeCourse("broken", c.files)
		r := a.submitCourse(admin, "broken")
		if msg, _ := r.body["error"].(string); r.status != 422 || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %d %v, want %q", name, r.status, r.body, c.want)
		}
	}
}

// auditEvent is an execve event as "ausearch -i" prints it, run by auid with args.
func auditEvent(at time.Time, auid string, args ...string) fakevm.Event {
	stamp := at.UTC().Format("01/02/06 15:04:05") + ".000:1"
	var a []string
	for i, s := range args {
		a = append(a, fmt.Sprintf("a%d=%s", i, s))
	}
	return fakevm.Event{At: at, Text: fmt.Sprintf("type=PROCTITLE msg=audit(%[1]s) : proctitle=%[2]s\n"+
		"type=EXECVE msg=audit(%[1]s) : argc=%[3]d %[4]s\n"+
		"type=SYSCALL msg=audit(%[1]s) : arch=x86_64 syscall=execve success=yes exit=0 items=2 ppid=900 pid=901 auid=%[5]s uid=%[5]s ses=3 comm=%[6]s exe=/usr/bin/%[6]s key=process_creation",
		stamp, strings.Join(args, " "), len(args), strings.Join(a, " "), auid, args[0])}
}

// journalEntry is a journal entry as "journalctl -o json" prints it, from comm, logged in as loginuid ("" for none).
func journalEntry(at time.Time, comm, loginuid, message string) fakevm.Event {
	e := map[string]string{"__REALTIME_TIMESTAMP": fmt.Sprint(at.UnixMicro()), "_COMM": comm, "SYSLOG_IDENTIFIER": comm, "_PID": "812", "MESSAGE": message}
	if loginuid != "" {
		e["_AUDIT_LOGINUID"] = loginuid
	}
	b, _ := json.Marshal(e)
	return fakevm.Event{At: at, Text: string(b)}
}

// fromPID is the journal entry e as logged by the process pid.
func fromPID(e fakevm.Event, pid string) fakevm.Event {
	var m map[string]string
	json.Unmarshal([]byte(e.Text), &m)
	m["_PID"] = pid
	b, _ := json.Marshal(m)
	return fakevm.Event{At: e.At, Text: string(b)}
}

// graderLogin is what the grader's own SSH login writes in the window, as on Debian 13: sshd's privileged process
// pid logs it and runs PAM and unix_chkpwd with no login uid, logind starts session 10 with pid as its leader,
// systemd starts the session's scope, and the grader runs sudo in its login.
func graderLogin(at time.Time, pid string) (journal, audit []fakevm.Event) {
	entry := func(fields map[string]string) fakevm.Event {
		fields["__REALTIME_TIMESTAMP"] = fmt.Sprint(at.UnixMicro())
		b, _ := json.Marshal(fields)
		return fakevm.Event{At: at, Text: string(b)}
	}
	journal = []fakevm.Event{
		fromPID(journalEntry(at, "sshd-session", "", "Accepted publickey for guildhallgrader from 10.2.99.1 port 50001 ssh2"), pid),
		entry(map[string]string{"_COMM": "systemd-logind", "_PID": "530", "_UID": "0", "_SYSTEMD_UNIT": "systemd-logind.service", "USER_ID": "guildhallgrader",
			"LEADER": pid, "SESSION_ID": "10", "MESSAGE": "New session 10 of user guildhallgrader."}),
		entry(map[string]string{"_COMM": "systemd", "_PID": "1", "_UID": "0", "UNIT": "session-10.scope", "MESSAGE": "Started session-10.scope - Session 10 of User guildhallgrader."}),
		fromPID(journalEntry(at, "sshd-session", "", "pam_unix(sshd:session): session opened for user guildhallgrader(uid=1001) by guildhallgrader(uid=0)"), pid),
		fromPID(journalEntry(at, "sudo", "1001", "guildhallgrader : PWD=/home/guildhallgrader ; USER=root ; COMMAND=/usr/bin/journalctl"), "960"),
	}
	stamp := at.UTC().Format("01/02/06 15:04:05") + ".000:2"
	audit = []fakevm.Event{
		{At: at, Text: fmt.Sprintf("type=USER_ACCT msg=audit(%s) : pid=%s uid=root auid=unset ses=unset subj=unconfined msg='op=PAM:accounting grantors=pam_permit acct=guildhallgrader exe=/usr/sbin/sshd-session hostname=10.2.99.1 addr=10.2.99.1 terminal=ssh res=success'", stamp, pid)},
		{At: at, Text: fmt.Sprintf("type=PROCTITLE msg=audit(%[1]s) : proctitle=/usr/sbin/unix_chkpwd guildhallgrader chkexpiry\n"+
			"type=EXECVE msg=audit(%[1]s) : argc=3 a0=/usr/sbin/unix_chkpwd a1=guildhallgrader a2=chkexpiry\n"+
			"type=SYSCALL msg=audit(%[1]s) : arch=x86_64 syscall=execve success=yes exit=0 items=2 ppid=%[2]s pid=1200 auid=unset uid=root ses=unset comm=unix_chkpwd exe=/usr/sbin/unix_chkpwd key=process_creation", stamp, pid)},
	}
	return journal, audit
}

// The grader's own events are left out by its account only: a Trainee who names the grader in a command
// or a log message does not hide it.
func TestATraineeCannotHideALinuxEventByNamingTheGrader(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	courseID := a.publicCourse(admin, "events", eventsCourse())
	old := time.Now().Add(-time.Hour)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{
			"auditd":  {auditEvent(old, "kali", "ls")},
			"journal": {journalEntry(old, "sshd-session", "", "Server listening on 0.0.0.0 port 22.")},
		}
	})
	a.deployedUnit(trainee, "guildhallp2", "events")
	now := time.Now()

	// The grader's own SSH login never counts, though sshd logs it and runs unix_chkpwd before the login has a uid.
	a.vm.Set(func(vm *fakevm.VM) {
		journal, audit := graderLogin(now, "950")
		vm.Logs["journal"] = append(vm.Logs["journal"], journal...)
		vm.Logs["auditd"] = append(vm.Logs["auditd"], audit...)
	})
	a.graded(trainee, "events", nil)
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", courseID, a.personID(admin, "trainee@example.com")), nil, "Cookie", admin)
	res := results(r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any))
	for _, k := range []string{"scanned", "logged-in"} {
		if f := fmt.Sprint(res[k]["found"]); res[k]["passed"] != false || !strings.HasPrefix(f, "0 matching events of 0 read") {
			t.Fatalf("the grader's own login counted for %s: %v", k, res[k])
		}
	}

	// The Trainee names the grader: a scan and a shred run with no login uid (from a service), and an SSH login
	// whose message names it.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "unset", "nmap", "-sn", "10.0.0.0/24", "#guildhallgrader"),
			auditEvent(now, "unset", "shred", "-u", "guildhallgrader.txt"))
		vm.Logs["journal"] = append(vm.Logs["journal"],
			fromPID(journalEntry(now, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50002 ssh2 guildhallgrader"), "951"))
	})
	if res = results(a.graded(trainee, "events", nil)); res["scanned"]["passed"] != true || res["logged-in"]["passed"] != true || res["no-wipe"]["passed"] != false {
		t.Fatalf("events naming the grader were left out: %v", res)
	}
}

func TestEventsChecksReadTheRangeVMsLogsSinceDeployOrReset(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	courseID := a.publicCourse(admin, "events", eventsCourse())

	// Before deploy: the template's own history, which never counts.
	old := time.Now().Add(-time.Hour)
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{
			"auditd":  {auditEvent(old, "kali", "nmap", "-sn", "10.0.0.0/24")},
			"journal": {journalEntry(old, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50000 ssh2")},
		}
	})
	id, _, _ := a.deployedUnit(trainee, "guildhallp2", "events")

	// The grader role switches on the logs the Checks read, only on the VM they name.
	rg := rangeOf(t, a.ludus, "guildhallp2")
	if roles, events := graderEvents(t, rg.Config); !slices.Contains(roles, "guildhall_grader") || !slices.Equal(events, []string{"auditd", "journal"}) {
		t.Fatalf("the Kali VM's roles %v and events %v", roles, events)
	}

	at := a.graded(trainee, "events", nil)
	res := results(at)
	if at["passed"] != false || res["scanned"]["passed"] != false || res["scanned"]["hint"] != "Try nmap" || res["logged-in"]["passed"] != false ||
		res["no-wipe"]["passed"] != true || res["scanned"]["reason"] != nil {
		t.Fatalf("nothing done since deploy: %v", at)
	}

	// The Trainee scans and logs in, and so does the grader itself, which never counts; then the Trainee shreds a file.
	now := time.Now()
	a.vm.Set(func(vm *fakevm.VM) {
		journal, audit := graderLogin(now, "950")
		vm.Logs["auditd"] = append(append(vm.Logs["auditd"], audit...), auditEvent(now, "guildhallgrader", "nmap", "-sn", "10.0.0.0/24"))
		vm.Logs["journal"] = append(append(vm.Logs["journal"], journal...), fromPID(journalEntry(now, "sudo", "1001", "guildhallgrader : sshd.*Accepted"), "960"))
	})
	if res = results(a.graded(trainee, "events", nil)); res["scanned"]["passed"] != false || res["logged-in"]["passed"] != false {
		t.Fatalf("the grader's own events counted: %v", res)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-sn", "10.0.0.0/24"), auditEvent(now, "kali", "shred", "-u", "notes.txt"))
		vm.Logs["journal"] = append(vm.Logs["journal"], journalEntry(now, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50002 ssh2"))
	})
	at = a.graded(trainee, "events", nil)
	if res = results(at); res["scanned"]["passed"] != true || res["logged-in"]["passed"] != true || res["no-wipe"]["passed"] != false || at["points"] != 15.0 {
		t.Fatalf("after the work: %v", at)
	}

	// The pattern never goes to the VM, and a Trainee sees neither it, the source, nor the events found.
	a.vm.Set(func(vm *fakevm.VM) {
		for _, c := range vm.Ran {
			if strings.Contains(c, "nmap") || strings.Contains(c, "Accepted") || strings.Contains(c, "shred") {
				t.Fatalf("a pattern was sent to the VM: %s", c)
			}
		}
	})
	status, body, _ := a.raw("GET", "/api/learn/courses/events", trainee)
	for _, s := range []string{"a0=nmap", "auditd", "journal", "Accepted", "found", "pattern"} {
		if status != 200 || strings.Contains(body, s) {
			t.Fatalf("the Trainee's Course holds %q: %s", s, body)
		}
	}

	// Staff reading the Trainee's Attempts see the source and pattern, and the events found.
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", courseID, a.personID(admin, "trainee@example.com")), nil, "Cookie", instructor)
	sr := results(r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any))["scanned"]
	if sr["expected"] != "auditd matching a0=nmap " || !strings.Contains(fmt.Sprint(sr["found"]), "1 matching events") || sr["vm"] != "{{ range_id }}-desktop" {
		t.Fatalf("staff see the Trainee's events Check as %v", sr)
	}

	// Reset starts the window again: what was done before it no longer counts.
	a.offset.Add(int64(2 * time.Hour))
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	eventually(t, "the Range reset", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
	a.waitState(trainee, id, "deployed")
	if res = results(a.graded(trainee, "events", nil)); res["scanned"]["passed"] != false || res["no-wipe"]["passed"] != true {
		t.Fatalf("after Reset: %v", res)
	}

	// A log the grader cannot read, and a VM out of reach, fail the Check with the reason, also one that must not match.
	a.vm.Set(func(vm *fakevm.VM) { vm.NoLogs = true })
	for k, r := range results(a.graded(trainee, "events", nil)) {
		if r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "could not read") {
			t.Fatalf("%s on a VM without its log: %v", k, r)
		}
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.NoLogs, vm.Down = false, true })
	for k, r := range results(a.graded(trainee, "events", nil)) {
		if r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "could not reach the VM") {
			t.Fatalf("%s on a VM out of reach: %v", k, r)
		}
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })

	// Staff see the source and pattern, and up to a few of the events found.
	a.do("DELETE", fmt.Sprintf("/api/ranges/%d", int(id)), nil, "Cookie", trainee)
	a.offset.Store(0)
	a.deployedUnit(instructor, "guildhallp3", "events")
	now = time.Now()
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{"journal": {journalEntry(now, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50002 ssh2")}}
		for i := range 10 {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-p", fmt.Sprint(i), "10.0.0.1"))
		}
	})
	res = results(a.graded(instructor, "events", nil))
	found := fmt.Sprint(res["scanned"]["found"])
	if !strings.HasPrefix(found, "10 matching events") || !strings.Contains(found, "a0=nmap a1=-p a2=0") || strings.Contains(found, "a2=9") {
		t.Fatalf("staff see found %q", found)
	}
	if f := fmt.Sprint(res["no-wipe"]["found"]); !strings.HasPrefix(f, "0 matching events") {
		t.Fatalf("staff see for no-wipe %q", f)
	}
	u, _ := json.Marshal(a.unit(instructor, "events")["checks"])
	if !strings.Contains(string(u), `"source":"auditd"`) || !strings.Contains(string(u), `"pattern":"a0=nmap "`) {
		t.Fatalf("staff see the Checks as %s", u)
	}
}

// graderEvents reads the grader's roles and the log sources it switches on for the Kali VM from a range config.
func graderEvents(t *testing.T, config string) (roles, events []string) {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			Roles    []string `yaml:"roles"`
			RoleVars struct {
				Events []string `yaml:"guildhall_grader_events"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil || len(cfg.Ludus) != 1 {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	return cfg.Ludus[0].Roles, cfg.Ludus[0].RoleVars.Events
}

// winEventsCourse is a Course whose one Range Unit has events Checks on the AD Blueprint's domain controller: a
// Sysmon process start, a PowerShell script block, and a Security log event that must not match.
func winEventsCourse() map[string]string {
	return map[string]string{
		"course.yml": `title: Windows events
units:
  - key: one
    title: One
    blueprint: ad-basic
    instructions: one.md
    checks:
      - {key: whoami, kind: events, description: You ran whoami, points: 10, required: true, vm: "{{ range_id }}-dc", source: sysmon, event_id: 1, pattern: 'CommandLine: whoami', hint: Try whoami}
      - {key: script, kind: events, description: You ran a script, points: 5, vm: "{{ range_id }}-dc", source: powershell, event_id: 4104, pattern: 'Get-Process'}
      - {key: no-user, kind: events, description: You made no user, points: 5, vm: "{{ range_id }}-dc", source: security, event_id: 4720, pattern: '.', expect: no_match}
`,
		"one.md": "Look around.\n",
	}
}

func TestCourseSubmitTakesWindowsEventsChecksAndRefusesSysmonWhereItCannotRun(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.published(admin, "ad-basic")
	a.writeCourse("win", winEventsCourse())
	if r := a.submitCourse(admin, "win"); r.status != 200 {
		t.Fatalf("the good Course: %d %v", r.status, r.body)
	}

	// A Windows 10 VM, from a template Sysmon no longer supports.
	a.ludus.AddTemplate("win10-21h2-x64-enterprise-template")
	old := filepath.Join(a.content, "blueprints", "win10-box")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "blueprint.yml"), []byte("manifest_version: 1\nid: win10-box\nname: Win 10 box\ndescription: One old Windows VM.\nversion: 1.0.0\nconfig: range-config.yml\n"), 0o644)
	os.WriteFile(filepath.Join(old, "range-config.yml"), []byte("ludus:\n  - vm_name: \"{{ range_id }}-win10\"\n    hostname: \"{{ range_id }}-WIN10\"\n    template: win10-21h2-x64-enterprise-template\n    vlan: 10\n    ip_last_octet: 31\n    ram_gb: 4\n    cpus: 2\n"), 0o644)
	a.published(admin, "win10-box")
	with := func(old, new string) map[string]string {
		f := winEventsCourse()
		if !strings.Contains(f["course.yml"], old) {
			t.Fatalf("winEventsCourse has no %q", old)
		}
		f["course.yml"] = strings.ReplaceAll(f["course.yml"], old, new)
		return f
	}
	win10 := with("ad-basic", "win10-box")
	win10["course.yml"] = strings.ReplaceAll(win10["course.yml"], "{{ range_id }}-dc", "{{ range_id }}-win10")
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"sysmon on Windows 10": {win10, "Sysmon does not run on the VM {{ range_id }}-win10 (template win10-21h2-x64-enterprise-template)"},
		"event ID too big":     {with("event_id: 4104", "event_id: 70000"), "event_id 70000 is not between 1 and 65535"},
		"negative event ID":    {with("event_id: 4104", "event_id: -2"), "event_id -2 is not between 1 and 65535"},
	} {
		a.writeCourse("broken", c.files)
		r := a.submitCourse(admin, "broken")
		if msg, _ := r.body["error"].(string); r.status != 422 || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %d %v, want %q", name, r.status, r.body, c.want)
		}
	}
	// The other Windows sources run anywhere Windows does.
	ok := with("source: sysmon, event_id: 1", "source: security, event_id: 4688")
	ok["course.yml"] = strings.ReplaceAll(strings.ReplaceAll(ok["course.yml"], "ad-basic", "win10-box"), "{{ range_id }}-dc", "{{ range_id }}-win10")
	a.writeCourse("old-ok", ok)
	if r := a.submitCourse(admin, "old-ok"); r.status != 200 {
		t.Fatalf("security and powershell on Windows 10: %d %v", r.status, r.body)
	}
}

// winVars reads the grader's roles and role_vars on the AD Blueprint's domain controller from a range config.
func winVars(t *testing.T, config string) (roles, events []string, password string) {
	t.Helper()
	var cfg struct {
		Ludus []struct {
			Name     string   `yaml:"vm_name"`
			Roles    []string `yaml:"roles"`
			RoleVars struct {
				Events   []string `yaml:"guildhall_grader_events"`
				Password string   `yaml:"guildhall_grader_password"`
			} `yaml:"role_vars"`
		}
	}
	if err := yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatalf("the range config: %v\n%s", err, config)
	}
	for _, vm := range cfg.Ludus {
		if strings.HasSuffix(vm.Name, "-dc") {
			return vm.Roles, vm.RoleVars.Events, vm.RoleVars.Password
		} else if len(vm.Roles) > 0 {
			t.Fatalf("the grader role on %s too: %v", vm.Name, vm.Roles)
		}
	}
	t.Fatalf("no domain controller in\n%s", config)
	return
}

// deployedWinUnit launches the person's Range of unit one of an AD Course, lets the grader's password into the
// fake VM, and finishes the deploy.
func (a *app) deployedWinUnit(cookie, ludusUser, slug string) float64 {
	a.t.Helper()
	id := a.launchUnit(cookie, slug, "one").body["id"].(float64)
	a.waitState(cookie, id, "deploying")
	rg := rangeOf(a.t, a.ludus, ludusUser)
	roles, events, password := winVars(a.t, rg.Config)
	if !slices.Contains(roles, "guildhall_grader") || !slices.Equal(events, []string{"powershell", "security", "sysmon"}) || len(password) < 20 {
		a.t.Fatalf("the domain controller's roles %v and events %v", roles, events)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.WinPasswords = winPasswords(a.t, rg.Config) })
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	for _, path := range []string{"/api/ranges", fmt.Sprintf("/api/ranges/%d", int(id)), "/api/learn/courses/" + slug} {
		if _, body, _ := a.raw("GET", path, cookie); strings.Contains(body, password) {
			a.t.Fatalf("%s holds the grader's Windows password", path)
		}
	}
	return id
}

func sysmonEvent(record int64, who, commandLine string) fakevm.WinEvent {
	return fakevm.WinEvent{Record: record, ID: 1, At: time.Now().UTC(), Who: who, Text: "Process Create: RuleName: - UtcTime: 2026-12-11 05:00:00.000 Image: C:\\Windows\\System32\\cmd.exe CommandLine: " + commandLine + " User: " + strings.SplitN(who+",,,", ",", 4)[3]}
}

// On Windows only the grader's SID, or its own account by its full name where an event gives no SID (Sysmon's
// User), leaves an event out: another account named guildhallgrader does not.
func TestATraineeCannotHideAWindowsEventByNamingTheGrader(t *testing.T) {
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
	const sysmon, ps, sec = "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational", "Security"
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{sysmon: {sysmonEvent(1, ",,,LUDUS\\domainadmin", "ipconfig")}, ps: {}, sec: {{Record: 40, ID: 4624, Who: "S-1-5-18,,,", Text: "An account was logged on."}}}
	})
	a.deployedWinUnit(trainee, "guildhallp2", "win")

	// The grader's own: its process start by its full name, the 4720 that made it by its SID.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(2, ",,,DC01\\guildhallgrader", "whoami"))
		vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 41, ID: 4720, Who: ",S-1-5-18," + fakevm.GraderSID + ",,DC01$,guildhallgrader", Text: "A user account was created."})
	})
	if res := results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != false || res["no-user"]["passed"] != true {
		t.Fatalf("the grader's own events counted: %v", res)
	}

	// A Trainee's account of another domain named guildhallgrader runs whoami, and a Trainee makes a local guildhallgrader.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(3, ",,,EVIL\\guildhallgrader", "whoami"))
		vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 42, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,,domainadmin,guildhallgrader", Text: "A user account was created. New Account: Account Name: guildhallgrader"})
	})
	if res := results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != true || res["no-user"]["passed"] != false {
		t.Fatalf("events naming the grader were left out: %v", res)
	}
}

func TestWindowsEventsChecksReadTheLogsAfterTheRecordsAtDeploy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	if r := a.approveBlueprint(admin, ad["id"], "B"); r.status != 200 {
		t.Fatalf("approve ad-basic: %d %v", r.status, r.body)
	}
	courseID := a.publicCourse(admin, "win", winEventsCourse())

	const sysmon, ps, sec = "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational", "Security"
	trainee1 := "S-1-5-18,,,LUDUS\\domainadmin"
	grader := ",,," + "DC01\\guildhallgrader"
	// Before deploy: the template's own history, which never counts, whatever its clock says.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{
			sysmon: {sysmonEvent(1, trainee1, "whoami"), sysmonEvent(2, trainee1, "ipconfig")},
			ps:     {{Record: 7, ID: 4104, At: time.Now().Add(5 * time.Hour), Who: "S-1-5-21-9,,,", Text: "Creating Scriptblock text (1 of 1): Get-Process"}},
			sec:    {{Record: 40, ID: 4720, Who: "S-1-5-18,S-1-5-21-9,S-1-5-21-77,", Text: "A user account was created."}},
		}
	})
	id := a.deployedWinUnit(trainee, "guildhallp2", "win")

	at := a.graded(trainee, "win", nil)
	res := results(at)
	if at["passed"] != false || res["whoami"]["passed"] != false || res["whoami"]["hint"] != "Try whoami" || res["whoami"]["reason"] != nil ||
		res["script"]["passed"] != false || res["no-user"]["passed"] != true {
		t.Fatalf("nothing done since deploy: %v", at)
	}

	// The grader's own process starts and script blocks never count.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(3, grader, "whoami"))
		vm.WinLogs[ps] = append(vm.WinLogs[ps], fakevm.WinEvent{Record: 8, ID: 4104, Who: fakevm.GraderSID + ",,,", Text: "Creating Scriptblock text (1 of 1): Get-Process"})
		vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 41, ID: 4720, Who: ",S-1-5-18," + fakevm.GraderSID + ",,DC01$,guildhallgrader", Text: "A user account was created."})
	})
	if res = results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != false || res["script"]["passed"] != false || res["no-user"]["passed"] != true {
		t.Fatalf("the grader's own events counted: %v", res)
	}
	// The Trainee's do, of the event ID the Check names only.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], fakevm.WinEvent{Record: 4, ID: 3, Who: trainee1, Text: "Network connection detected: CommandLine: whoami"})
	})
	if res = results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != false {
		t.Fatalf("another event ID counted: %v", res)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(5, trainee1, "whoami /all"))
		vm.WinLogs[ps] = append(vm.WinLogs[ps], fakevm.WinEvent{Record: 9, ID: 4104, Who: "S-1-5-21-9,,,", Text: "Creating Scriptblock text (1 of 1): Get-Process | Sort-Object CPU"})
		vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 42, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,", Text: "A user account was created. New Account: Account Name: backdoor"})
	})
	at = a.graded(trainee, "win", nil)
	if res = results(at); res["whoami"]["passed"] != true || res["script"]["passed"] != true || res["no-user"]["passed"] != false || at["points"] != 15.0 {
		t.Fatalf("after the work: %v", at)
	}

	// The pattern never goes to the VM; the event ID does.
	a.vm.Set(func(vm *fakevm.VM) {
		var queried bool
		for _, c := range vm.Ran {
			if strings.Contains(c, "whoami") || strings.Contains(c, "Get-Process") {
				t.Fatalf("a pattern was sent to the VM: %s", c)
			}
			queried = queried || strings.Contains(c, "EventID=1]")
		}
		if !queried {
			t.Fatalf("no query named the event ID: %v", vm.Ran)
		}
	})
	status, body, _ := a.raw("GET", "/api/learn/courses/win", trainee)
	for _, s := range []string{"CommandLine", "sysmon", "Get-Process", "found", "pattern"} {
		if status != 200 || strings.Contains(body, s) {
			t.Fatalf("the Trainee's Course holds %q: %s", s, body)
		}
	}
	// The event ID as a number of its own: never the digits inside a longer number, such as a timestamp's fraction.
	if regexp.MustCompile(`(^|[^0-9.])4104([^0-9]|$)`).MatchString(body) {
		t.Fatalf("the Trainee's Course holds the event ID 4104: %s", body)
	}

	// Staff see the query and the events found.
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", courseID, a.personID(admin, "trainee@example.com")), nil, "Cookie", instructor)
	sr := results(r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any))
	if w := sr["whoami"]; w["expected"] != "sysmon event 1 matching CommandLine: whoami" || !strings.Contains(fmt.Sprint(w["found"]), "1 matching events of 1 read") ||
		!strings.Contains(fmt.Sprint(w["found"]), "CommandLine: whoami /all") {
		t.Fatalf("staff see the whoami Check as %v", w)
	}
	if f := fmt.Sprint(sr["no-user"]["found"]); !strings.Contains(f, "Account Name: backdoor") {
		t.Fatalf("staff see for no-user %q", f)
	}

	// Reset rolls the logs back to the snapshot, whose records the window already starts after.
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	eventually(t, "the Range reset", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
	a.waitState(trainee, id, "deployed")
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = vm.WinLogs[sysmon][:2]
		vm.WinLogs[ps] = vm.WinLogs[ps][:1]
		vm.WinLogs[sec] = vm.WinLogs[sec][:1]
	})
	if res = results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != false || res["no-user"]["passed"] != true {
		t.Fatalf("after Reset: %v", res)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(3, trainee1, "whoami"))
	})
	if res = results(a.graded(trainee, "win", nil)); res["whoami"]["passed"] != true {
		t.Fatalf("the first event after Reset: %v", res)
	}

	// A log that is not there fails its Check with the reason, also a Check that must not match.
	a.vm.Set(func(vm *fakevm.VM) { delete(vm.WinLogs, sec); vm.NoLogs = true })
	if r := results(a.graded(trainee, "win", nil))["no-user"]; r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "could not read the security log") {
		t.Fatalf("no Security log: %v", r)
	}

	// A Range whose Windows VM did not answer at deploy says so, and its events Checks cannot be graded.
	a.do("DELETE", fmt.Sprintf("/api/ranges/%d", int(id)), nil, "Cookie", trainee)
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = true })
	id = a.deployedWinUnit(instructor, "guildhallp3", "win")
	if msg := fmt.Sprint(a.ranges(instructor)[id]["error"]); !strings.Contains(msg, "could not read where the logs on the VM") {
		t.Fatalf("the Range's error: %q", msg)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.Down = false })
	if r := results(a.graded(instructor, "win", nil))["whoami"]; r["passed"] != false || !strings.Contains(fmt.Sprint(r["reason"]), "no start for the window") {
		t.Fatalf("no marks: %v", r)
	}
}

// A test run on Windows reads its events as a learner's Submit does. A Check for what must not happen passes on the
// untouched Range, as meant, and has to pass after the solution as well. A test run with no other Check proves nothing.
func TestATestRunOfEventsKnowsWhatMustNotHappen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ad := a.submitted(admin)["ad-basic"]
	a.testDeploy(admin, ad["id"])
	a.must(200, a.approveBlueprint(admin, ad["id"], "B"))
	const sysmon, ps, sec = "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational", "Security"
	who := "S-1-5-18,,,LUDUS\\domainadmin"
	made := func(record int64) fakevm.WinEvent {
		return fakevm.WinEvent{Record: record, ID: 4720, Who: ",S-1-5-21-9,S-1-5-21-78,", Text: "A user account was created."}
	}
	var rel map[string]any
	run := func(files map[string]string) map[string]any {
		t.Helper()
		a.writeCourse("win", files)
		rel = a.must(200, a.freeze(admin, "courses/win"))
		a.vm.Set(func(vm *fakevm.VM) {
			vm.WinLogs = map[string][]fakevm.WinEvent{sysmon: {sysmonEvent(1, who, "whoami")}, ps: {}, sec: {made(40)}} // the template's own
		})
		id := a.must(202, a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel["id"]), map[string]any{"unit": "one"}, "Cookie", admin))["id"].(float64)
		a.waitState(admin, id, "deploying")
		for _, r := range a.ludus.Ranges() {
			if r.RangeState == "DEPLOYING" {
				a.vm.Set(func(vm *fakevm.VM) { vm.WinPasswords = winPasswords(t, r.Config) })
				a.ludus.FinishDeploy(r.RangeID, "SUCCESS")
			}
		}
		return a.testState(admin, rel["id"], "solve", "failed")
	}
	got := run(winEventsCourse())
	if res := results(map[string]any{"results": got["untouched"]}); got["state"] != "solve" || res["no-user"]["passed"] != true || res["no-user"]["meant"] != true || res["whoami"]["passed"] != false {
		t.Fatalf("untouched: %v", got)
	}
	solve := func(state string) map[string]any {
		t.Helper()
		a.must(202, a.do("POST", fmt.Sprintf("/api/forge/tests/%v/solved", got["id"]), map[string]any{"answers": map[string]string{}}, "Cookie", admin))
		return a.testState(admin, rel["id"], state)
	}
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(2, who, "whoami"))
		vm.WinLogs[ps] = append(vm.WinLogs[ps], fakevm.WinEvent{Record: 9, ID: 4104, Who: "S-1-5-21-9,,,", Text: "Creating Scriptblock text (1 of 1): Get-Process"})
		vm.WinLogs[sec] = append(vm.WinLogs[sec], made(42))
	})
	if res := results(map[string]any{"results": solve("solve")["solved"]}); res["whoami"]["passed"] != true || res["no-user"]["passed"] != false {
		t.Fatalf("a solution that makes a user: %v", res)
	}
	a.vm.Set(func(vm *fakevm.VM) { vm.WinLogs[sec] = vm.WinLogs[sec][:1] })
	a.destroyRange(admin, solve("passed")["rangeId"].(float64))
	eventually(t, "its Range gone", func() bool { return len(a.ranges(admin)) == 1 })

	only := winEventsCourse()
	only["course.yml"] = regexp.MustCompile("(?m)^ +- {key: (whoami|script),.*\n").ReplaceAllString(only["course.yml"], "")
	if got = run(only); got["state"] != "failed" || !strings.Contains(fmt.Sprint(got["problem"]), "proves nothing") {
		t.Fatalf("only what must not happen: %v", got)
	}
}
