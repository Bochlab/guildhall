package live_test

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestEventsAndExamsLive proves events Checks and Exams on a real Ludus. A Course of events Checks on a Debian VM (auditd) and a
// domain controller (Sysmon and the Security log) fails before the Trainee's work and passes after it; a Group
// Policy refresh on the domain controller does not count as interrupted logging; stopping auditd fails the Linux
// Check that must not match, with the reason, and staff see the Attempt marked. An Exam on a Debian VM is then
// assigned, taken to waiting for review, and signed off passed by the Admin, which writes the Course pass, XP, and
// the signed statement. It needs debian-13-x64-server-template and win2022-server-x64-template built, and about
// two hours:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 ./internal/live -v -timeout 180m -run TestEventsAndExamsLive
func TestEventsAndExamsLive(t *testing.T) {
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

	content := eventsFolder()
	t.Cleanup(func() { compose(t, "down", "-v") })
	composeEnv(t, nil, "up", "-d", "--wait", "--wait-timeout", "300")
	admin := login(t)

	// Publish everything first, so what Check refuses fails the run before any deploy.
	f := upload(t, admin, content)
	f.publish(t, admin, "design", "live-events", "E")
	examDesign := f.publish(t, admin, "design", "live-linux", "E")
	do(t, admin, "POST", fmt.Sprintf("/api/blueprints/%d/visibility", examDesign), map[string]bool{"public": false}, nil, 204) // an Exam's always is
	eventsCourse := f.publish(t, admin, "course", "live-events", "")
	f.publish(t, admin, "course", "live-exam", "")

	// The events Course: made Public and launched by a Trainee.
	do(t, admin, "POST", fmt.Sprintf("/api/courses/%d/visibility", eventsCourse), map[string]bool{"public": true}, nil, 204)
	trainee := invite(t, admin, "trainee@guildhall.test")
	unit := "/api/learn/courses/live-events/units/watched"
	var r struct{ ID int64 }
	launchUnit(t, trainee, unit, &r)
	wait(t, 50*time.Minute, "the events Range Unit deployed", func() bool { return state(t, trainee, r.ID) == "deployed" })
	deployed := time.Now()
	n := number(t, trainee, r.ID)
	lin, dc := fmt.Sprintf("10.%d.10.20", n), fmt.Sprintf("10.%d.10.11", n)

	// Nothing done yet: the Checks that need an event fail on the VM, the ones that must not match pass.
	at := submit(t, trainee, unit, nil)
	if at.Passed || !at.failedOnTheVM("linux-ran") || !at.failedOnTheVM("windows-ran") || !at.passed("linux-quiet") || !at.passed("windows-quiet") ||
		!at.passed("linux-grader") || !at.passed("windows-grader") {
		t.Fatalf("the Attempt before any work: %+v", at)
	}

	// The Trainee's work on both VMs, naming the grader, which hides nothing (only the grader's account does). Then a Group Policy refresh on the domain controller, after its own first
	// background refresh (every 5 minutes on a domain controller), which must not count as interrupted logging.
	probe(t, lin, "debian", "ls /tmp/guildhall-live-linux guildhallgrader || true")
	winRM(t, dc, "cmd.exe /c echo guildhall-live-windows guildhallgrader | Out-Null")
	wait(t, 10*time.Minute, "the domain controller's first background Group Policy refresh", func() bool { return time.Since(deployed) > 6*time.Minute })
	before4719 := winRM(t, dc, policyChanges)
	winRM(t, dc, "gpupdate /force | Out-Null")
	after4719 := winRM(t, dc, policyChanges)
	t.Logf("Security 4719 on the domain controller: %s before gpupdate /force, %s after", strings.TrimSpace(before4719), strings.TrimSpace(after4719))
	at = submit(t, trainee, unit, nil)
	if at.passed("linux-grader") && at.passed("windows-grader") && (!at.passed("linux-ran") || !at.passed("windows-ran")) {
		t.Fatalf("a Trainee hid an event by naming the grader: %+v", at)
	}
	if !at.Passed || at.Points != at.Total {
		t.Fatalf("the Attempt after the work and a Group Policy refresh: %+v", at)
	}
	t.Log("events Checks failed, then passed, on Linux (auditd) and on Windows (Sysmon); naming the grader hid nothing, the grader's own logins and processes did not count; a Group Policy refresh is not interrupted logging")

	// A Reset boots the VMs again, whose audit rules load before auditd logs: not interrupted logging.
	do(t, trainee, "POST", fmt.Sprintf("/api/ranges/%d/reset", r.ID), nil, nil, 202)
	wait(t, 10*time.Minute, "the Range reset", func() bool { return state(t, trainee, r.ID) == "deployed" })
	wait(t, 3*time.Minute, "SSH on the reset VM", func() bool { _, err := tryProbe(lin, "debian", "true"); return err == nil })
	at = submitWhenUp(t, trainee, unit)
	if !at.passed("linux-quiet") || at.passed("linux-ran") || !at.passed("linux-grader") {
		t.Fatalf("the Attempt after Reset: %+v", at)
	}
	t.Log("after a Reset the Linux Check that must not match passes: the boot's rule load is not a rule change in the window")
	probe(t, lin, "debian", "ls /tmp/guildhall-live-linux || true")
	wait(t, 10*time.Minute, "WinRM on the reset domain controller", func() bool { return submitWhenUp(t, trainee, unit).passed("windows-quiet") })

	// Stopping auditd: the Check that must not match fails with the reason; the one that matched still passes.
	probe(t, lin, "debian", `echo debian | sudo -S -p "" systemctl stop auditd`)
	at = submit(t, trainee, unit, nil)
	if at.Passed || !at.passed("linux-ran") || at.passed("linux-quiet") || !strings.Contains(reason(at, "linux-quiet"), "logging was interrupted") || !at.passed("windows-quiet") {
		t.Fatalf("the Attempt after auditd was stopped: %+v", at)
	}
	var staff struct {
		Units []struct {
			Attempts []struct {
				ID          int64
				Interrupted []string
			}
		}
	}
	do(t, admin, "GET", fmt.Sprintf("/api/courses/%d/trainees/%d", eventsCourse, personID(t, admin, "trainee@guildhall.test")), nil, &staff, 200)
	marked := false
	for _, a := range staff.Units[0].Attempts {
		marked = marked || a.ID == at.ID && len(a.Interrupted) > 0
	}
	if !marked {
		t.Fatalf("staff do not see the Attempt marked: %+v", staff)
	}
	t.Log("stopping auditd failed the Check that must not match, and staff see the Attempt marked")
	destroyRange(t, lc, trainee, launched{id: r.ID})

	// The Exam: assigned for today, taken to waiting for review, and signed off passed.
	today := time.Now().UTC().Format("2006-01-02") // the stack runs in UTC
	var asg struct{ ID int64 }
	do(t, admin, "POST", "/api/assignments", map[string]any{"kind": "course", "slug": "live-exam", "personIds": []int64{personID(t, admin, "trainee@guildhall.test")},
		"opensOn": today, "closesOn": today}, &asg, 201)
	eunit := "/api/learn/courses/live-exam/units/sweep"
	launchUnit(t, trainee, eunit, &r)
	wait(t, 30*time.Minute, "the Exam's Range Unit deployed", func() bool { return state(t, trainee, r.ID) == "deployed" })
	probe(t, fmt.Sprintf("10.%d.10.20", number(t, trainee, r.ID)), "debian", "ls /tmp/guildhall-live-exam || true")
	if _, refused := submitted(t, trainee, eunit, map[string]string{"codename": "trixie"}); refused != "" {
		t.Fatalf("the Exam's Submit: %s", refused)
	}
	var ex examView
	do(t, trainee, "GET", "/api/learn/courses/live-exam", nil, &ex, 200)
	if ex.Exam.State != "review" || len(ex.Units[0].Attempts) != 1 || len(ex.Units[0].Attempts[0].Results) != 0 {
		t.Fatalf("the Exam after its one Submit, as the Trainee sees it: %+v", ex)
	}
	var reviews []struct{ AssignmentID, PersonID int64 }
	wait(t, 3*time.Minute, "the Exam in Reviews, graded", func() bool {
		do(t, admin, "GET", "/api/reviews", nil, &reviews, 200)
		var rv struct {
			Units []struct{ Attempts []attempt }
		}
		if len(reviews) == 1 {
			do(t, admin, "GET", fmt.Sprintf("/api/reviews/%d/%d", reviews[0].AssignmentID, reviews[0].PersonID), nil, &rv, 200)
		}
		return len(rv.Units) == 1 && len(rv.Units[0].Attempts) == 1 && rv.Units[0].Attempts[0].Passed && rv.Units[0].Attempts[0].passed("swept")
	})
	do(t, admin, "POST", fmt.Sprintf("/api/reviews/%d/%d", reviews[0].AssignmentID, reviews[0].PersonID), map[string]string{"result": "passed", "note": "Clean sweep."}, nil, 204)
	do(t, trainee, "GET", "/api/learn/courses/live-exam", nil, &ex, 200)
	if ex.Exam.State != "passed" || ex.Exam.Note != "Clean sweep." || ex.PassedAt == nil {
		t.Fatalf("the Exam after sign-off, as the Trainee sees it: %+v", ex)
	}
	wait(t, 2*time.Minute, "the Exam's signed statement", func() bool {
		return slices.ContainsFunc(statements(t, admin, "trainee@guildhall.test"), func(s statement) bool {
			return strings.HasSuffix(s.Verb.ID, "/scored") && strings.HasSuffix(s.Object.ID, "/range-unit/live-exam/sweep")
		})
	})
	t.Log("the Exam was taken to waiting for review and signed off passed; the Trainee sees it, and Guildhall holds its statement")
	destroyRange(t, lc, trainee, launched{id: r.ID})
}

// policyChanges counts the Security log's 4719 events (system audit policy changed).
const policyChanges = `@(Get-WinEvent -FilterHashtable @{LogName='Security'; Id=4719} -ErrorAction SilentlyContinue).Count`

type examView struct {
	PassedAt *time.Time
	Exam     struct{ State, Note string }
	Units    []struct{ Attempts []attempt }
}

func reason(a attempt, key string) string {
	for _, r := range a.Results {
		if r.Key == key {
			return r.Reason
		}
	}
	return ""
}

// eventsFolder is what is uploaded: a Blueprint of a Debian VM and a domain controller with a Course of
// events Checks on it, and a Blueprint of one Debian VM with an Exam on it.
func eventsFolder() map[string]string {
	files := map[string]string{
		"blueprints/live-events/blueprint.yml": `manifest_version: 1
id: live-events
name: Live events
description: A Debian VM and a domain controller, for Guildhall's live suite.
version: 1.0.0
tags: [linux, windows, live]
config: range-config.yml
min_ludus_version: 2.3.11
`,
		"blueprints/live-events/range-config.yml": `ludus:
  - vm_name: "{{ range_id }}-lin"
    hostname: "{{ range_id }}-lin"
    template: debian-13-x64-server-template
    vlan: 10
    ip_last_octet: 20
    ram_gb: 2
    cpus: 2
    linux: true
  - vm_name: "{{ range_id }}-dc"
    hostname: LIVEDC
    template: win2022-server-x64-template
    vlan: 10
    ip_last_octet: 11
    ram_gb: 4
    cpus: 2
    windows:
      sysprep: false
    domain:
      fqdn: live.guildhall
      role: primary-dc
`,
		"courses/live-events/course.yml": `title: Live events
description: Events Checks on Linux and Windows, for Guildhall's live suite.
units:
  - key: watched
    title: Leave a trace
    blueprint: live-events
    instructions: watched.md
    checks:
      - {key: linux-ran, kind: events, description: You listed the file on Linux, points: 10, vm: "{{ range_id }}-lin", source: auditd, pattern: 'a0=ls a1=/tmp/guildhall-live-linux'}
      - {key: linux-quiet, kind: events, description: Nothing ran the never command on Linux, points: 10, vm: "{{ range_id }}-lin", source: auditd, pattern: 'guildhall-live-never', expect: no_match}
      - {key: windows-ran, kind: events, description: You echoed the word on Windows, points: 10, vm: "{{ range_id }}-dc", source: sysmon, event_id: 1, pattern: 'CommandLine: .*echo guildhall-live-windows'}
      - {key: windows-quiet, kind: events, description: Nobody made a user account on Windows, points: 10, vm: "{{ range_id }}-dc", source: security, event_id: 4720, pattern: '.', expect: no_match}
      - {key: linux-grader, kind: events, description: The grader's own SSH logins never count, points: 10, vm: "{{ range_id }}-lin", source: journal, pattern: 'Accepted publickey for guildhallgrader|New session .* of user guildhallgrader', expect: no_match}
      - {key: windows-grader, kind: events, description: The grader's own processes never count, points: 10, vm: "{{ range_id }}-dc", source: sysmon, event_id: 1, pattern: 'User: \S+\\guildhallgrader', expect: no_match}
`,
		"courses/live-events/watched.md": "List /tmp/guildhall-live-linux on Linux and echo guildhall-live-windows on Windows.\n",
		"blueprints/live-linux/blueprint.yml": `manifest_version: 1
id: live-linux
name: Live Linux
description: One Debian VM, for Guildhall's live suite.
version: 1.0.0
tags: [linux, live]
config: range-config.yml
min_ludus_version: 2.3.11
`,
		"blueprints/live-linux/range-config.yml": `ludus:
  - vm_name: "{{ range_id }}-lin"
    hostname: "{{ range_id }}-lin"
    template: debian-13-x64-server-template
    vlan: 10
    ip_last_octet: 20
    ram_gb: 2
    cpus: 2
    linux: true
`,
		"courses/live-exam/course.yml": `title: Live exam
description: An Exam, for Guildhall's live suite.
style: exam
units:
  - key: sweep
    title: Sweep
    blueprint: live-linux
    instructions: sweep.md
    checks:
      - {key: codename, kind: flag, description: Debian's codename, points: 10, answer: trixie}
      - {key: swept, kind: events, description: You listed the file, points: 10, vm: "{{ range_id }}-lin", source: auditd, pattern: 'a0=ls a1=/tmp/guildhall-live-exam'}
`,
		"courses/live-exam/sweep.md": "List /tmp/guildhall-live-exam and give Debian's codename.\n",
	}
	return files
}

// submitWhenUp submits the Range Unit path once every Windows VM its events Checks read answers: until then
// Submit is refused, as a domain controller does not answer WinRM for minutes after a Reset.
func submitWhenUp(t *testing.T, cookie, path string) attempt {
	t.Helper()
	var sent attempt
	wait(t, 10*time.Minute, "a Submit accepted with every Windows VM answering", func() bool {
		var refused string
		if sent, refused = submitted(t, cookie, path, nil); refused == "" {
			return true
		} else if !strings.Contains(refused, "is not answering yet") {
			t.Fatalf("submit %s: %s", path, refused)
		}
		t.Logf("Submit refused: %s", refused)
		return false
	})
	return graded(t, cookie, path, sent)
}
