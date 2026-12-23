package server_test

import (
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

const wsSysmon = "      - {key: ws, kind: events, description: You ran whoami, points: 5, vm: \"{{ range_id }}-client\", source: sysmon, event_id: 1, pattern: 'whoami'}\n"

// examAfter makes files the private Exam "exam", assigned to the person with email, and gives it their Range of the
// ordinary Course from: a Range never launched under the Exam's checks, as one kept from an earlier Guildhall, where a
// Course could become an Exam, is.
func (a *app) examAfter(admin, email, from string, files map[string]string) {
	a.t.Helper()
	a.privateCourse(admin, "exam", files)
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{a.personID(admin, email)}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		a.t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.sql("UPDATE ranges SET course = 'exam' WHERE course = $1", from)
}

// holdsDesign makes the Exam "exam" hold Blueprint version id, which it was not approved with: no Approval allows one
// that cannot run its Checks, and the launch and the Submit check it all the same.
func (a *app) holdsDesign(id any) {
	a.t.Helper()
	a.sql("UPDATE course_designs SET blueprint_id = $1 WHERE course_id IN (SELECT id FROM courses WHERE slug = 'exam')", id)
}

// The Workstation's template is part of what a Range runs: a Blueprint revision that only changes the Workstation's
// default to Windows 10, where Sysmon does not run, cannot run the Exam's Sysmon Check. The held Range is kept and
// staff are asked, and a fresh launch, which would take that default, is refused before anything is made.
func TestTheWorkstationTemplateCountsWhenAnExamIsChecked(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.approvedAD(admin)
	a.ludus.AddTemplate("win10-21h2-x64-enterprise-template")
	a.privateCourse(admin, "exam", unitCourse("exam", "ad-basic", dcState+wsSysmon))
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{a.personID(admin, "trainee@example.com")}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	id := a.launchWin(trainee, "exam").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	rg := rangeOf(t, a.ludus, "guildhallp2")
	a.vm.Set(func(vm *fakevm.VM) {
		vm.WinPassword = graderAccess(t, rg.Config)["client"].Password
		vm.WinLogs = map[string][]fakevm.WinEvent{"Microsoft-Windows-Sysmon/Operational": {{Record: 1, ID: 1, Text: "whoami"}}}
	})
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")

	a.editContent(map[string]func(string) string{"blueprints/ad-basic/guildhall.yml": func(s string) string {
		s = strings.Replace(s, "default: win11-22h2-x64-enterprise-template", "default: win10-21h2-x64-enterprise-template", 1)
		return strings.Replace(s, "allowed: [win11-22h2-x64-enterprise-template]", "allowed: [win10-21h2-x64-enterprise-template, win11-22h2-x64-enterprise-template]", 1)
	}})
	v2 := a.bumpBlueprint(admin, "ad-basic", "2.0.0", "Windows 10 Workstations by default.")
	a.testDeploy(admin, v2)
	if r := a.approveBlueprint(admin, v2, "B"); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	a.holdsDesign(v2)
	r := a.submitUnit(trainee, "exam", "one", nil)
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "launch the Range Unit again") {
		t.Fatalf("the Submit: %d %v", r.status, r.body)
	}
	a.noSubmitUsed(trainee, "the held Range")
	a.destroyed(trainee, id)
	ranges := len(a.ludus.Ranges())
	r = a.launchUnit(trainee, "exam", "one")
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") {
		t.Fatalf("a fresh launch with the Windows 10 default: %d %v", r.status, r.body)
	}
	if n := len(a.ludus.Ranges()); n != ranges {
		t.Fatalf("a refused launch made a Range in Ludus: %d, was %d", n, ranges)
	}
}

// An account whose receipt is not stock would be refused a Windows Exam launch too, so the Submit never tells the
// person to destroy their Range: it keeps it and asks staff to check the account first.
func TestAnExamSubmitOnAnUnverifiedAccountAsksStaff(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	tid := a.personID(admin, "trainee@example.com")
	a.ludus.SetUserCollection("guildhallp2", "ansible.windows", "")
	a.approvedAD(admin)
	a.publicCourse(admin, "before", winStateCourse("course"))
	id := a.launchWin(trainee, "before").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	if rc := a.receipt(admin, tid); rc["state"] != "unknown" {
		t.Fatalf("the receipt: %v", rc)
	}
	a.examAfter(admin, "trainee@example.com", "before", winStateCourse("exam"))
	r := a.submitUnit(trainee, "exam", "one", nil)
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "ask staff") || strings.Contains(msg, "launch the Range Unit again") {
		t.Fatalf("the Submit: %d %v", r.status, r.body)
	}
	a.noSubmitUsed(trainee, "unverified")
}
