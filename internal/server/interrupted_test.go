package server_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// auditRecord is one audit record as "ausearch --raw" prints it, of typ at, with fields.
func auditRecord(at time.Time, typ, fields string) fakevm.Event {
	return fakevm.Event{At: at, Text: fmt.Sprintf("type=%s msg=audit(%d.000:77): %s", typ, at.Unix(), fields)}
}

// unitEntry is a journal entry systemd writes about a unit.
func unitEntry(at time.Time, unit, message string) fakevm.Event {
	b, _ := json.Marshal(map[string]string{"__REALTIME_TIMESTAMP": fmt.Sprint(at.UnixMicro()), "_COMM": "systemd", "UNIT": unit, "MESSAGE": message})
	return fakevm.Event{At: at, Text: string(b)}
}

// interrupted is what staff see was interrupted in the person's newest Attempt at unit one of the Course.
func (a *app) interrupted(admin, staff string, courseID any, person string) (attempt map[string]any, interrupted string) {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%v/trainees/%v", courseID, a.personID(admin, person)), nil, "Cookie", staff)
	at := r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any)
	if at["interrupted"] == nil {
		return at, ""
	}
	var s []string
	for _, x := range at["interrupted"].([]any) {
		s = append(s, fmt.Sprint(x))
	}
	return at, strings.Join(s, "\n")
}

func TestInterruptedLoggingOnLinuxFailsNoMatchChecksAndIsShownToStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	courseID := a.publicCourse(admin, "events", eventsCourse())

	old := time.Now().Add(-time.Hour)
	history := func(vm *fakevm.VM) {
		vm.Logs = map[string][]fakevm.Event{
			"auditd":  {auditEvent(old, "kali", "ls"), auditRecord(old, "CONFIG_CHANGE", "auid=4294967295 ses=4294967295 op=add_rule key=\"guildhall_exec\" list=4 res=1")},
			"journal": {journalEntry(old, "sshd-session", "", "Server listening on 0.0.0.0 port 22.")},
		}
	}
	a.vm.Set(history)
	a.deployedUnit(trainee, "guildhallp2", "events")
	time.Sleep(1100 * time.Millisecond) // the tools read whole seconds: the Trainee's work starts after the window's first
	now := time.Now()

	// The Trainee scans, and logging is left alone: nothing is marked. auditd starting (a boot after Reset loads the
	// rules before auditd logs, so no rule change is in the window) is not an interruption; neither is another unit
	// stopping.
	a.vm.Set(func(vm *fakevm.VM) {
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-sn", "10.0.0.0/24"),
			auditRecord(now, "DAEMON_START", "op=start ver=4.0.2 format=enriched kernel=6.12.0 auid=4294967295 pid=400 uid=0 ses=4294967295 res=success"),
			auditRecord(now, "CONFIG_CHANGE", "op=set audit_enabled=1 old=1 auid=4294967295 ses=4294967295 res=1"))
		vm.Logs["journal"] = append(vm.Logs["journal"], unitEntry(now, "auditd.service", "Started auditd.service - Security Auditing Service."),
			unitEntry(now, "cron.service", "Stopping cron.service - Regular background program processing daemon..."))
	})
	at := a.graded(trainee, "events", nil)
	if res := results(at); res["scanned"]["passed"] != true || res["no-wipe"]["passed"] != true || res["no-wipe"]["reason"] != nil {
		t.Fatalf("logging left alone: %v", at)
	}
	if _, got := a.interrupted(admin, instructor, courseID, "trainee@example.com"); got != "" {
		t.Fatalf("an Attempt with logging left alone is marked: %q", got)
	}

	// Each trace marks the Attempt and fails the Check that must not match; the one that must
	// match still passes on what it found.
	for _, c := range []struct {
		name  string
		trace func(vm *fakevm.VM)
		want  string
	}{
		{"auditd stopped", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(now, "DAEMON_END", "op=terminate auid=0 uid=0 ses=4294967295 pid=1 subj=unconfined res=success"))
		}, "auditd was stopped"},
		{"rules removed", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(now, "CONFIG_CHANGE", "auid=1000 ses=3 op=remove_rule key=\"guildhall_exec\" list=4 res=1"))
		}, "audit rules were removed"},
		{"a rule added, such as one that silences execve", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(now, "CONFIG_CHANGE", "auid=1000 ses=3 subj=unconfined op=add_rule key=(null) list=4 res=1"))
		}, "audit rules were added"},
		{"a rule added from a service, with no login uid", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(now, "CONFIG_CHANGE", "auid=4294967295 ses=4294967295 subj=unconfined op=add_rule key=(null) list=4 res=1"))
		}, "audit rules were added"},
		{"auditing off", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditRecord(now, "CONFIG_CHANGE", "op=set audit_enabled=0 old=1 auid=1000 ses=3 res=1"))
		}, "auditing was switched off"},
		{"auditd stopped through systemd", func(vm *fakevm.VM) {
			vm.Logs["journal"] = append(vm.Logs["journal"], unitEntry(now, "auditd.service", "Stopping auditd.service - Security Auditing Service..."))
		}, "auditd was stopped"},
		{"auditd killed", func(vm *fakevm.VM) {
			vm.Logs["journal"] = append(vm.Logs["journal"], unitEntry(now, "auditd.service", "auditd.service: Main process exited, code=killed, status=9/KILL"))
		}, "auditd was killed"},
		{"journal vacuumed", func(vm *fakevm.VM) {
			vm.Logs["journal"] = vm.Logs["journal"][1:]
		}, "the journal no longer reaches back to the start of the window"},
		{"audit log truncated", func(vm *fakevm.VM) {
			vm.Logs["auditd"] = vm.Logs["auditd"][2:]
		}, "the audit log no longer reaches back to the start of the window"},
	} {
		a.vm.Set(func(vm *fakevm.VM) {
			history(vm)
			vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-sn", "10.0.0.0/24"))
			vm.Logs["journal"] = append(vm.Logs["journal"], journalEntry(now, "sshd-session", "", "Accepted password for kali from 10.2.99.1 port 50002 ssh2"))
			c.trace(vm)
		})
		at := a.graded(trainee, "events", nil)
		res := results(at)
		if res["scanned"]["passed"] != true || res["scanned"]["reason"] != nil || res["no-wipe"]["passed"] != false ||
			!strings.Contains(fmt.Sprint(res["no-wipe"]["reason"]), "logging was interrupted") {
			t.Errorf("%s: %v", c.name, res)
			continue
		}
		// A Trainee sees the failed Check and its reason, never what was interrupted.
		_, body, _ := a.raw("GET", "/api/learn/courses/events", trainee)
		if strings.Contains(body, c.want) || strings.Contains(body, "interrupted\":") {
			t.Errorf("%s: the Trainee sees what was interrupted: %s", c.name, body)
		}
		sa, got := a.interrupted(admin, instructor, courseID, "trainee@example.com")
		if !strings.Contains(got, c.want) || !strings.Contains(got, "-desktop: "+c.want) {
			t.Errorf("%s: staff see interrupted %q, want %q: %v", c.name, got, c.want, sa)
		}
	}
}

func TestInterruptedLoggingOnWindowsFailsNoMatchChecksAndIsShownToStaff(t *testing.T) {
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

	const sysmon, ps, sec, sys = "Microsoft-Windows-Sysmon/Operational", "Microsoft-Windows-PowerShell/Operational", "Security", "System"
	trainee1 := "S-1-5-18,,,LUDUS\\domainadmin"
	history := func(vm *fakevm.VM) {
		vm.WinLogs = map[string][]fakevm.WinEvent{
			sysmon: {{Record: 1, ID: 16, Text: "Sysmon config state changed: Configuration: C:\\ProgramData\\guildhall\\sysmonconfig.xml"}, sysmonEvent(2, trainee1, "ipconfig")},
			ps:     {{Record: 7, ID: 4104, Who: "S-1-5-21-9,,,", Text: "Creating Scriptblock text (1 of 1): Get-Process"}},
			sec:    {{Record: 39, ID: 4719, Text: "System audit policy was changed."}, {Record: 40, ID: 1102, Text: "The audit log was cleared."}},
			sys:    {{Record: 500, ID: 104, Text: "The Application log file was cleared."}, {Record: 501, ID: 7036, Text: "The Sysmon64 service entered the stopped state."}},
		}
	}
	a.vm.Set(history)
	a.deployedWinUnit(trainee, "guildhallp2", "win")

	// The Trainee works, and logging is left alone: another service stopping or another log cleared is no trace.
	work := func(vm *fakevm.VM) {
		vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], sysmonEvent(3, trainee1, "whoami"))
		vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: 502, ID: 7036, Text: "The Windows Update service entered the stopped state."},
			fakevm.WinEvent{Record: 503, ID: 104, Text: "The Application log file was cleared."}, fakevm.WinEvent{Record: 504, ID: 7036, Text: "The Sysmon64 service entered the running state."})
	}
	a.vm.Set(work)
	at := a.graded(trainee, "win", nil)
	if res := results(at); res["whoami"]["passed"] != true || res["no-user"]["passed"] != true || res["no-user"]["reason"] != nil {
		t.Fatalf("logging left alone: %v", at)
	}
	if _, got := a.interrupted(admin, instructor, courseID, "trainee@example.com"); got != "" {
		t.Fatalf("an Attempt with logging left alone is marked: %q", got)
	}

	for _, c := range []struct {
		name  string
		trace func(vm *fakevm.VM)
		want  string
	}{
		{"Security cleared", func(vm *fakevm.VM) {
			vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 41, ID: 1102, Text: "The audit log was cleared. Subject: Account Name: domainadmin"})
		}, "the Security log was cleared"},
		{"Security cleared, its numbers started again", func(vm *fakevm.VM) {
			vm.WinLogs[sec] = []fakevm.WinEvent{{Record: 1, ID: 1102, Text: "The audit log was cleared."}}
		}, "the Security log was cleared"},
		{"Security wrapped", func(vm *fakevm.VM) {
			vm.WinLogs[sec] = []fakevm.WinEvent{{Record: 45, ID: 4624, Text: "An account was successfully logged on."}}
		}, "the Security log no longer reaches back to the start of the window"},
		{"audit policy changed", func(vm *fakevm.VM) {
			vm.WinLogs[sec] = append(vm.WinLogs[sec], fakevm.WinEvent{Record: 41, ID: 4719, Text: "System audit policy was changed. Subcategory: Process Creation Changes: Success removed"})
		}, "the audit policy was changed"},
		{"Sysmon log cleared", func(vm *fakevm.VM) {
			vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: 505, ID: 104, Text: "The Microsoft-Windows-Sysmon/Operational log file was cleared."})
		}, "the Sysmon log was cleared"},
		{"PowerShell log cleared", func(vm *fakevm.VM) {
			vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: 505, ID: 104, Text: "The Microsoft-Windows-PowerShell/Operational log file was cleared."})
		}, "the PowerShell log was cleared"},
		{"Sysmon stopped", func(vm *fakevm.VM) {
			vm.WinLogs[sys] = append(vm.WinLogs[sys], fakevm.WinEvent{Record: 505, ID: 7036, Text: "The Sysmon64 service entered the stopped state."})
		}, "Sysmon was stopped"},
		{"Sysmon reconfigured", func(vm *fakevm.VM) {
			vm.WinLogs[sysmon] = append(vm.WinLogs[sysmon], fakevm.WinEvent{Record: 4, ID: 16, Text: "Sysmon config state changed: Configuration: Defaults"})
		}, "Sysmon's configuration was changed"},
		{"Sysmon uninstalled", func(vm *fakevm.VM) {
			delete(vm.WinLogs, sysmon)
		}, "the Sysmon log is gone: Sysmon was uninstalled"},
	} {
		a.vm.Set(func(vm *fakevm.VM) {
			history(vm)
			work(vm)
			c.trace(vm)
		})
		at := a.graded(trainee, "win", nil)
		res := results(at)
		if res["no-user"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-user"]["reason"]), "logging was interrupted") {
			t.Errorf("%s: %v", c.name, res)
			continue
		}
		if c.name != "Sysmon uninstalled" && (res["whoami"]["passed"] != true || res["whoami"]["reason"] != nil) {
			t.Errorf("%s: the Check that must match did not pass on what it found: %v", c.name, res["whoami"])
		}
		_, body, _ := a.raw("GET", "/api/learn/courses/win", trainee)
		if strings.Contains(body, c.want) || strings.Contains(body, "interrupted\":") {
			t.Errorf("%s: the Trainee sees what was interrupted: %s", c.name, body)
		}
		if _, got := a.interrupted(admin, instructor, courseID, "trainee@example.com"); !strings.Contains(got, "-dc: "+c.want) {
			t.Errorf("%s: staff see interrupted %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAReviewShowsWhatLoggingWasInterrupted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	instructor := a.addPerson("instructor@example.com", false, true)
	tid := a.personID(admin, "trainee@example.com")
	a.approvedKali(admin)
	files := eventsCourse()
	files["course.yml"] = strings.Replace(files["course.yml"], "title: Events\n", "title: Events Exam\nstyle: exam\n", 1)
	a.privateCourse(admin, "events", files)
	asg := a.assign(admin, map[string]any{"kind": "course", "slug": "events", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}).body["id"]

	a.deployedUnit(trainee, "guildhallp2", "events")
	a.vm.Set(func(vm *fakevm.VM) {
		now := time.Now()
		vm.Logs["auditd"] = append(vm.Logs["auditd"], auditEvent(now, "kali", "nmap", "-sn", "10.0.0.0/24"),
			auditRecord(now, "DAEMON_END", "op=terminate auid=0 uid=0 ses=4294967295 pid=1 res=success"))
	})
	if r := a.submitUnit(trainee, "events", "one", nil); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	var at map[string]any
	eventually(t, "the Exam ready for review, its Attempt graded", func() bool {
		r := a.review(instructor, asg, tid)
		if r.status != 200 {
			return false
		}
		at = r.body["units"].([]any)[0].(map[string]any)["attempts"].([]any)[0].(map[string]any)
		return at["gradedAt"] != nil
	})
	if got := fmt.Sprint(at["interrupted"]); !strings.Contains(got, "-desktop: auditd was stopped") {
		t.Fatalf("the review shows interrupted %q: %v", got, at)
	}
	res := results(at)
	if res["no-wipe"]["passed"] != false || !strings.Contains(fmt.Sprint(res["no-wipe"]["reason"]), "logging was interrupted") || res["scanned"]["passed"] != true {
		t.Fatalf("the review's results: %v", res)
	}
	if _, body, _ := a.raw("GET", "/api/learn/courses/events", trainee); strings.Contains(body, "auditd was stopped") || strings.Contains(body, "interrupted") {
		t.Fatalf("the Trainee sees the interruption during the Exam: %s", body)
	}
}
