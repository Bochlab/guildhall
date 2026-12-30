package server_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"go.yaml.in/yaml/v3"
)

type exerciseRun struct {
	a                            *app
	admin, learner, action, path string
	equipment                    any
}

func (a *app) runActivity(admin, learner string, choice map[string]any) exerciseRun {
	a.t.Helper()
	choice["name"], choice["description"] = "Service test", "Restore service."
	sc := a.must(200, a.do("POST", "/api/forge/scenarios", choice, "Cookie", admin))
	sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"scenarioId": sc["id"], "name": "Trial", "people": []int{2}, "startsAt": time.Now()}, "Cookie", admin))
	x := exerciseRun{a: a, admin: admin, learner: learner, action: fmt.Sprintf("/api/teach/simulations/%v/", sim["id"]), path: fmt.Sprintf("/api/learn/simulations/%v", sim["id"])}
	a.must(200, a.do("POST", x.action+"launch", nil, "Cookie", admin))
	x.equipment = x.seat()["rangeId"]
	a.waitState(learner, x.equipment.(float64), "deploying")
	a.ludus.FinishDeploy(a.deployingRange(), "SUCCESS")
	a.waitState(learner, x.equipment.(float64), "deployed")
	return x
}

func (x exerciseRun) seat() map[string]any {
	_, list := x.a.list(x.learner, x.path)
	return list[0]["seats"].([]any)[0].(map[string]any)
}

func (x exerciseRun) submit(answers map[string]string, outcome string) any {
	x.a.t.Helper()
	id := x.a.must(202, x.a.do("POST", x.path+"/submit", map[string]any{"rangeId": x.equipment, "action": newAction(), "answers": answers}, "Cookie", x.learner))["id"]
	eventually(x.a.t, "Simulation graded", func() bool {
		latest := x.seat()["attempts"].([]any)[0].(map[string]any)
		if latest["id"] != id || latest["outcome"] == "grading" || latest["outcome"] == "waiting" {
			return false
		}
		if latest["outcome"] != outcome {
			x.a.t.Fatalf("got %v (%v points), want %s", latest["outcome"], latest["points"], outcome)
		}
		return true
	})
	return id
}

func TestSimulationSameChallenge(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("contestant@example.com", false, false)
	a.approvedKali(admin)
	id := a.publicCourse(admin, "capture", ctfCourse())
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	for _, choice := range choices {
		if choice["courseId"] != id {
			continue
		}
		a.deployUnit(learner, "guildhallp2", "capture")
		one := a.runActivity(admin, learner, choice)
		two := a.runActivity(admin, learner, choice)
		one.submit(map[string]string{}, "unsuccessful")
		pass := one.submit(map[string]string{"small": "abc", "big": "def"}, "passed")
		latest := one.submit(map[string]string{"small": "abc"}, "passed")
		if one.seat()["counted"] != pass || two.seat()["attempts"] != nil || len(sliceOf(a.unit(learner, "capture")["attempts"])) != 0 {
			t.Fatal("shared credit")
		}
		a.must(409, a.do("POST", one.path+"/submit", map[string]any{"rangeId": two.equipment, "action": newAction()}, "Cookie", learner))
		a.must(200, a.do("POST", one.action+"end", nil, "Cookie", admin))
		a.waitGone(admin, one.equipment.(float64))
		two.submit(map[string]string{"big": "def"}, "passed")
		a.graded(learner, "capture", map[string]string{"small": "abc"})
		if one.seat()["counted"] != pass || two.seat()["points"] != 20.0 || len(sliceOf(a.unit(learner, "capture")["attempts"])) != 1 {
			t.Fatal("ending one activity changed another")
		}
		_, results := a.list(learner, one.path)
		if results[0]["place"] != 1.0 {
			t.Fatal("missing personal place")
		}
		history := a.must(200, a.do("GET", "/api/learn/history/page?record=simulation-1", nil, "Cookie", learner))
		row := history["items"].([]any)[0].(map[string]any)
		if row["counted"] != pass || row["latest"] != latest || row["xp"] != nil {
			t.Fatalf("wrong counted or latest attempt %v", row)
		}
		if results[0]["task"] != nil || one.seat()["rangeId"] != nil {
			t.Fatal("access persisted")
		}
		if a.do("POST", one.action+"help", map[string]any{"action": "feedback", "personId": 2, "feedback": "Reviewed"}, "Cookie", admin).status != 200 || one.seat()["feedback"] != "Reviewed" {
			t.Fatal("feedback missing")
		}
		return
	}
	t.Fatal("challenge missing")
}

func TestSimulationOutage(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("operator@example.com", false, false)
	a.buildTemplates()
	plan, _ := a.readyMade(admin)
	a.must(200, a.publishReadyMade(admin, plan["digest"]))
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	for _, choice := range choices {
		if choice["unit"] != "three-faults" {
			continue
		}
		if choice["minutes"] != 45.0 || choice["pilot"] != true {
			t.Fatal("missing pilot")
		}
		run := a.runActivity(admin, learner, choice)
		data, err := guildhall.Starter.ReadFile("starter/courses/network-basics/course.yml")
		if err != nil {
			t.Fatal(err)
		}
		var co struct{ Units []api.CourseUnit }
		if err = yaml.Unmarshal(data, &co); err != nil {
			t.Fatal(err)
		}
		var checks []api.Check
		for _, u := range co.Units {
			if u.Key == "three-faults" {
				checks = u.Checks
			}
		}
		if len(checks) != 7 {
			t.Fatal("wrong rubric")
		}
		var config struct {
			Ludus []struct {
				Vars struct {
					Flags []struct{ Value string } `yaml:"guildhall_grader_flags"`
				} `yaml:"role_vars"`
			}
		}
		for _, r := range a.ludus.Ranges() {
			key := graderAccess(t, r.Config)["desktop"].Key
			a.vm.Set(func(vm *fakevm.VM) { vm.Key = key })
			if err = yaml.Unmarshal([]byte(r.Config), &config); err != nil {
				t.Fatal(err)
			}
		}
		answers := map[string]string{}
		for _, vm := range config.Ludus {
			for _, flag := range vm.Vars.Flags {
				answers["old-port"] = flag.Value
			}
		}
		if answers["old-port"] == "" {
			t.Fatal("missing seeded evidence")
		}
		set := func(mode string) {
			a.vm.Set(func(vm *fakevm.VM) {
				vm.Answers = map[string]fakevm.Answer{}
				for _, k := range checks {
					if k.Kind != "state" {
						continue
					}
					if mode == "partial" && k.Key != "gateway" || mode == "required" && k.Key == "file-site" {
						vm.Answers[k.Command] = fakevm.Answer{Exit: 1}
					} else {
						vm.Answers[k.Command] = fakevm.Answer{}
					}
				}
			})
		}
		set("partial")
		run.submit(nil, "required")
		set("required")
		run.submit(answers, "required")
		if run.seat()["points"] != 85.0 {
			t.Fatal("wrong partial score", run.seat()["points"])
		}
		set("all")
		pass := run.submit(answers, "passed")
		if run.seat()["points"] != 100.0 || run.seat()["counted"] != pass {
			t.Fatal("wrong score")
		}
		// End with one more attempt in flight. A late result or a returned
		// submission must never displace the earlier full score.
		set("partial")
		hold := make(chan struct{})
		a.vm.Set(func(vm *fakevm.VM) { vm.Hold = hold })
		var last any
		func() {
			defer close(hold)
			last = a.must(202, a.do("POST", run.path+"/submit", map[string]any{"rangeId": run.equipment, "action": newAction()}, "Cookie", learner))["id"]
			if run.seat()["attempts"].([]any)[0].(map[string]any)["outcome"] != "grading" {
				t.Fatal("expected pending work")
			}
			a.must(409, a.do("POST", run.path+"/submit", map[string]any{"rangeId": run.equipment, "action": newAction()}, "Cookie", learner))
			a.must(200, a.do("POST", run.action+"end", nil, "Cookie", admin))
		}()
		eventually(t, "retained work settles", func() bool {
			tries := run.seat()["attempts"].([]any)
			latest := tries[0].(map[string]any)
			return len(tries) == 4 && latest["id"] == last && latest["outcome"] != "grading" && latest["outcome"] != "waiting"
		})
		a.waitGone(admin, run.equipment.(float64))
		_, list := a.list(admin, run.action[:len(run.action)-1])
		if list[0]["seats"].([]any)[0].(map[string]any)["counted"] != pass || run.seat()["counted"] != pass {
			t.Fatal("different result after cleanup")
		}
		return
	}
	t.Fatal("missing approved activity")
}
