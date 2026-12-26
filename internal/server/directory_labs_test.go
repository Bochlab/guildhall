package server_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"go.yaml.in/yaml/v3"
)

// Use the actual author projects. Replay only the guest exit codes through fake
// WinRM. The real Windows commands need a separate guest rehearsal.
func TestDirectoryPracticalSubmissions(t *testing.T) {
	for _, tc := range []struct{ design, course, key, host string }{
		{"minilab", "minilab-practical", "verify-kiosk", "10.11"},
		{"goad-forest", "forest-practical", "verify-trust", "10.10"},
		{"goad-ws01", "ws01-practical", "policy-cycle", "10.31"},
		{"goad-lx01", "lx01-practical", "enrollment", "10.10"},
		{"goad-wazuh", "wazuh-practical", "receipts", "10.10"},
	} {
		t.Run(tc.course, func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			learner := a.addPerson("learner@example.org", false, false)
			for _, tpl := range []string{"win2019-server-x64-template", "win10-22h2-x64-enterprise-template", "win2022-server-x64-template", "ubuntu-22.04-x64-server-template"} {
				a.ludus.FinishBuild(tpl)
			}
			if role := map[string]string{"goad-lx01": "guildhall_lx01", "goad-wazuh": "guildhall_wazuh"}[tc.design]; role != "" {
				if err := os.CopyFS(filepath.Join(a.content, "ansible/roles", role), os.DirFS(filepath.Join("../../ansible/roles", role))); err != nil {
					t.Fatal(err)
				}
			}
			for _, dir := range []string{"blueprints/" + tc.design, "courses/" + tc.course} {
				if err := os.CopyFS(filepath.Join(a.content, dir), os.DirFS(filepath.Join("..", "..", dir))); err != nil {
					t.Fatal(err)
				}
			}
			if r := a.submit(admin, tc.design); r.status != 200 {
				t.Fatalf("submit design: %d", r.status)
			}
			_, designs := a.blueprints(admin)
			bp := designs[tc.design]["id"]
			a.testDeploy(admin, bp)
			if r := a.approveBlueprint(admin, bp, "E"); r.status != 200 {
				t.Fatalf("approve design: %d", r.status)
			}
			course := a.submitCourse(admin, tc.course).body["courseId"]
			if r := a.approveCourse(admin, course); r.status != 200 {
				t.Fatalf("approve Course: %d", r.status)
			}
			a.setVisibility(admin, course, true)
			data, err := os.ReadFile(filepath.Join(a.content, "courses", tc.course, "course.yml"))
			if err != nil {
				t.Fatal(err)
			}
			var manifest struct{ Units []api.CourseUnit }
			if err := yaml.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
			var checks []api.Check
			for _, u := range manifest.Units {
				if u.Key == tc.key {
					checks = u.Checks
				}
			}
			if len(checks) != 2 {
				t.Fatal("expected two Checks")
			}
			unit := func() map[string]any {
				for _, v := range a.learn(learner, tc.course).body["units"].([]any) {
					if u := v.(map[string]any); u["key"] == tc.key {
						return u
					}
				}
				t.Fatal("missing practical")
				return nil
			}
			launch := a.launchUnit(learner, tc.course, tc.key)
			if launch.status != 201 && launch.status != 202 {
				t.Fatalf("launch: %d", launch.status)
			}
			id := launch.body["id"].(float64)
			a.waitState(learner, id, "deploying")
			rg := rangeOf(t, a.ludus, "guildhallp2")
			passwords := winPasswords(t, rg.Config)
			if len(passwords) != 1 || passwords[tc.host] == "" {
				t.Fatal("grader did not target only the expected Workstation")
			}
			a.vm.Set(func(vm *fakevm.VM) { vm.WinPasswords = passwords })
			a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
			a.waitState(learner, id, "deployed")
			hint := func(shown int) resp {
				return a.do("POST", "/api/learn/courses/"+tc.course+"/units/"+tc.key+"/hint", map[string]any{"version": course, "check": checks[1].Key, "shown": shown}, "Cookie", learner)
			}
			if hint(0).status != 409 {
				t.Fatal("premature hint")
			}
			// A restored Workstation can take WinRM connections but have no usable domain channel.
			// Until it confirms the expected domain, no student work should be scored or Hint unlocked.
			domain := map[string]string{"minilab": "mini.lab", "goad-ws01": "sevenkingdoms.local"}[tc.design]
			var probe string
			refuse := func() {
				t.Helper()
				r := a.submitUnit(learner, tc.course, tc.key, nil)
				if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "domain connection") || strings.Contains(fmt.Sprint(r.body), "unrelated.example") {
					t.Fatalf("expected a domain readiness refusal, got %d", r.status)
				}
			}
			if domain != "" {
				a.vm.Set(func(vm *fakevm.VM) { vm.Ran = nil })
				refuse()
				a.vm.Set(func(vm *fakevm.VM) {
					if len(vm.Ran) == 1 {
						probe = vm.Ran[0]
					}
				})
				if !strings.Contains(probe, "Test-ComputerSecureChannel") || strings.Contains(probe, "-Repair") {
					t.Fatal("expected one read-only Windows domain probe")
				}
				for _, reply := range []fakevm.Answer{{Out: "unrelated.example"}, {Out: domain, Exit: 1}, {Out: ""}, {Out: domain + "\x00stderr\x00fault"}} {
					a.vm.Set(func(vm *fakevm.VM) { vm.Answers = map[string]fakevm.Answer{probe: reply} })
					refuse()
				}
				if attempts, _ := unit()["attempts"].([]any); len(attempts) != 0 || hint(0).status != 409 {
					t.Fatal("a readiness refusal recorded work or unlocked a Hint")
				}
			}
			for _, step := range []struct {
				first, second uint32
				score         float64
			}{{1, 1, 0}, {0, 1, 40}, {1, 0, 60}, {0, 0, 100}} {
				a.vm.Set(func(vm *fakevm.VM) {
					vm.Answers = map[string]fakevm.Answer{checks[0].Command: {Exit: step.first}, checks[1].Command: {Exit: step.second}}
					if domain != "" {
						vm.Answers[probe] = fakevm.Answer{Out: domain + "\r\n"}
					}
				})
				r := a.submitUnit(learner, tc.course, tc.key, nil)
				if r.status != 202 {
					t.Fatalf("submit: %d", r.status)
				}
				var at map[string]any
				eventually(t, "a graded Attempt", func() bool {
					for _, x := range unit()["attempts"].([]any) {
						if v := x.(map[string]any); v["id"] == r.body["id"] && v["gradedAt"] != nil {
							at = v
							return true
						}
					}
					return false
				})
				if at["points"] != step.score || at["total"] != 100.0 || at["passed"] != (step.score == 100) {
					t.Fatalf("got %v points, pass %v, want %v", at["points"], at["passed"], step.score)
				}
				for _, k := range checks {
					if results(at)[k.Key]["reason"] != nil {
						t.Fatal("technical grading failure", k.Key)
					}
				}
				if (unit()["debrief"] != nil) != (step.score == 100) {
					t.Fatal("wrong Debrief visibility")
				}
				if step.score == 0 {
					if hint(1).status != 409 || hint(0).status != 200 || hint(1).status != 200 {
						t.Fatal("incorrect hint sequence")
					}
				}
			}
			passed := unit()["passedAt"]
			if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", learner); r.status != 202 {
				t.Fatalf("reset: %d", r.status)
			}
			eventually(t, "the Range reset", func() bool { return slices.Contains(snapshotCalls(a.ludus), "poweron") })
			if r := a.waitState(learner, id, "deployed"); r["error"] != "" {
				t.Fatal("reset error")
			}
			if domain != "" {
				a.vm.Set(func(vm *fakevm.VM) { vm.Answers[probe] = fakevm.Answer{Exit: 1} })
				refuse()
			}
			if u := unit(); passed == nil || u["passedAt"] != passed || u["debrief"] == nil || len(u["attempts"].([]any)) != 4 {
				t.Fatal("reset lost an Attempt, the pass or the Debrief")
			}
			if domain != "" {
				a.vm.Set(func(vm *fakevm.VM) { vm.Answers[probe] = fakevm.Answer{Out: strings.ToUpper(domain)} })
				if r := a.submitUnit(learner, tc.course, tc.key, nil); r.status != 202 {
					t.Fatalf("healthy retry refused: %d", r.status)
				}
				eventually(t, "a healthy retry after Reset", func() bool {
					u := unit()
					attempts, _ := u["attempts"].([]any)
					return len(attempts) == 5 && u["passedAt"] == passed && attempts[0].(map[string]any)["gradedAt"] != nil && attempts[0].(map[string]any)["points"] == 100.0
				})
			}

		})
	}
}

// A VM with the same name and operating system can belong to a different domain.
// Reject the retained Range before asking the old guest about its channel.
func TestDirectoryRetainedDomain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.org", false, false)
	a.approvedAD(admin)
	const member = "{{ range_id }}-client"
	const event = "      - {key: log, kind: events, description: The log records a sign-in, points: 5, vm: \"{{ range_id }}-client\", source: security, event_id: 4624, pattern: Logon}\n"
	files := adUnitCourse("course", strings.Replace(dcState, "{{ range_id }}-dc", member, 1)+event)
	files["course.yml"] = strings.Replace(files["course.yml"], "    checks:", "    require_domain: \""+member+"\"\n    checks:", 1)
	course := a.publicCourse(admin, "member", files)
	id := a.launchWin(learner, "member").body["id"].(float64)
	a.waitState(learner, id, "deploying")
	rg := rangeOf(t, a.ludus, "guildhallp2")
	a.vm.Set(func(vm *fakevm.VM) { vm.WinPasswords = winPasswords(t, rg.Config) })
	a.ludus.FinishDeploy(rg.RangeID, "SUCCESS")
	a.waitState(learner, id, "deployed")

	// Windows log positions are guest reads too. A slow ownership check
	// must refuse before reading either the domain or the event log.
	a.vm.Set(func(vm *fakevm.VM) { vm.Ran = nil })
	resume := make(chan struct{})
	a.ludus.During(func(string) { <-resume })
	slow := a.submitUnit(learner, "member", "one", nil)
	close(resume)
	a.ludus.During(nil)
	if slow.status != 409 || !strings.Contains(fmt.Sprint(slow.body["error"]), "which Range") {
		t.Fatalf("expected unconfirmed ownership, got %d", slow.status)
	}
	noWork := func() {
		t.Helper()
		var calls int
		a.vm.Set(func(vm *fakevm.VM) { calls = len(vm.Ran) })
		if calls != 0 {
			t.Fatal("contacted the old member")
		}
		unit := a.learn(learner, "member").body["units"].([]any)[0].(map[string]any)
		if attempts, _ := unit["attempts"].([]any); len(attempts) != 0 {
			t.Fatal("recorded an Attempt on a refused Submit")
		}
	}
	noWork()

	a.editContent(map[string]func(string) string{"blueprints/ad-basic/range-config.yml": func(s string) string {
		return strings.ReplaceAll(s, "guild.test", "other.test")
	}})
	v2 := a.bumpBlueprint(admin, "ad-basic", "2.0.0", "New domain")
	a.testDeploy(admin, v2)
	if r := a.approveBlueprint(admin, v2, "B"); r.status != 200 {
		t.Fatalf("approve v2: %d", r.status)
	}
	a.sql("UPDATE course_designs SET blueprint_id = $1 WHERE course_id = $2", v2, course)
	a.vm.Set(func(vm *fakevm.VM) { vm.Ran = nil })
	r := a.submitUnit(learner, "member", "one", nil)
	if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "another version") {
		t.Fatalf("expected a Range mismatch, got %d %v", r.status, r.body["error"])
	}
	noWork()
}
