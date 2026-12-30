package server_test

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/jobs"
)

func TestSimulationSeatsStayPrivateUntilLaunch(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	teacher := a.addPerson("coach@example.com", false, true)
	learner := a.addPerson("learner@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	_, bs := a.list(admin, "/api/blueprints")
	var design any
	for _, b := range bs {
		if b["slug"] == "kali-desktop" && b["status"] == "approved" {
			design = b["id"]
		}
	}
	if design == nil {
		t.Fatal("no design")
	}
	scenario := a.must(200, a.do("POST", "/api/forge/scenarios", map[string]any{"name": "Practice", "description": "Practice in the desktop", "blueprintId": design}, "Cookie", admin))
	sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"name": "Onboarding", "scenarioId": scenario["id"], "startsAt": time.Now().UTC(), "people": []any{person, person}}, "Cookie", teacher))
	action := fmt.Sprintf("/api/teach/simulations/%v/", sim["id"])
	if r := a.do("POST", action+"launch", nil, "Cookie", learner); r.status != 403 {
		t.Fatal("learner launched", r.status)
	}
	if _, rows := a.list(other, "/api/learn/simulations"); len(rows) != 0 {
		t.Fatal("uninvited")
	}
	a.must(200, a.do("POST", action+"deploy", nil, "Cookie", teacher))
	a.must(200, a.do("POST", action+"deploy", nil, "Cookie", teacher))
	_, list := a.list(teacher, "/api/teach/simulations")
	seats := list[0]["seats"].([]any)
	if len(seats) != 1 {
		t.Fatal("duplicate seat")
	}
	id := seats[0].(map[string]any)["rangeId"]
	if id == nil {
		t.Fatal(seats)
	}
	path := fmt.Sprintf("/api/ranges/%v", id)
	if r := a.do("GET", path, nil, "Cookie", learner); r.status != 404 {
		t.Fatal("early access", r.status)
	}
	if _, rows := a.list(learner, "/api/ranges"); len(rows) != 0 {
		t.Fatal("range visible")
	}
	view := fmt.Sprintf("%sranges/%v", action, id)
	second := a.addPerson("second@example.com", false, true)
	class := a.must(201, a.newClass(second, "Another class"))["id"]
	if res := a.joinClass(second, person, class); res.status >= 300 {
		t.Fatal(res.status)
	}
	for _, cookie := range []string{learner, second} {
		if res := a.do("GET", view, nil, "Cookie", cookie); res.status == 200 {
			t.Fatal("unauthorized seat inspection")
		}
	}
	for i := 0; i < 100; i++ {
		_, list = a.list(teacher, "/api/teach/simulations")
		row := list[0]["seats"].([]any)[0].(map[string]any)
		if row["state"] == "deploying" {
			if row["progress"] == nil {
				t.Fatal("missing live launch progress")
			}
			break
		}
		if i == 99 {
			t.Fatal("deploying seat not found")
		}
		time.Sleep(30 * time.Millisecond)
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp3").RangeID, "SUCCESS")
	var machines map[string]any
	for i := 0; i < 100; i++ {
		res := a.do("GET", view, nil, "Cookie", teacher)
		if res.status == 200 {
			machines = a.must(200, res)
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	for _, cookie := range []string{learner, second} {
		if res := a.do("GET", view, nil, "Cookie", cookie); res.status != 403 && res.status != 404 {
			t.Fatal("another person read a ready seat", res.status)
		}
	}
	_, current := a.list(teacher, fmt.Sprintf("/api/teach/simulations/%v", sim["id"]))
	if current[0]["seats"].([]any)[0].(map[string]any)["stateSince"] == nil {
		t.Fatal("missing time of readiness change")
	}
	if machines["vms"] == nil || len(machines["vms"].([]any)) < 2 || machines["login"] != nil {
		t.Fatal("expected workstation and router without credentials")
	}
	if res := a.do("GET", path+"/topology", nil, "Cookie", teacher); res.status != 404 {
		t.Fatal("ordinary topology access widened")
	}
	a.must(200, a.do("POST", action+"launch", nil, "Cookie", teacher))
	if _, rows := a.list(learner, "/api/ranges"); len(rows) != 1 || rows[0]["id"] != id {
		t.Fatal("seat not reused", rows)
	}
	if r := a.do("GET", path, nil, "Cookie", second); r.status != 404 {
		t.Fatal("other Class exposed a Simulation seat", r.status)
	}
	if r := a.do("GET", path, nil, "Cookie", other); r.status != 404 {
		t.Fatal("cross-seat access")
	}
	a.must(200, a.do("POST", action+"end", nil, "Cookie", teacher))
	if r := a.do("GET", path, nil, "Cookie", learner); r.status != 404 {
		t.Fatal("access after end")
	}
	if r := a.do("POST", action+"launch", nil, "Cookie", teacher); r.status != 409 {
		t.Fatal("ended simulation restarted")
	}
}

func TestSimulationPrivateCTFGradesOnlyLiveSeat(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	a.approvedKali(admin)
	files := ctfCourse()
	files["course.yml"] += `  - key: two
    title: Other private challenge
    blueprint: kali-desktop
    instructions: two.md
    checks:
      - {key: more, kind: flag, description: More, points: 10, answer: ghi}
`
	files["two.md"] = "Another lab."
	course := a.publicCourse(admin, "capture", files)
	a.setVisibility(admin, course, false)
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	var sc map[string]any
	for _, choice := range choices {
		if choice["courseId"] == course && choice["unit"] == "one" {
			sc = choice
		}
	}
	if sc == nil {
		t.Fatal("missing published CTF")
	}
	sc["name"] = "Practice"
	sc["description"] = "Work on one check."
	scenario := a.must(200, a.do("POST", "/api/forge/scenarios", sc, "Cookie", admin))
	sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"name": "Challenge", "scenarioId": scenario["id"], "startsAt": time.Now(), "people": []int{2}}, "Cookie", admin))
	action := fmt.Sprintf("/api/teach/simulations/%v/", sim["id"])
	if a.learn(learner, "capture").status != 404 {
		t.Fatal("private CTF visible before launch")
	}
	a.must(200, a.do("POST", action+"launch", nil, "Cookie", admin))
	_, rows := a.list(learner, "/api/ranges")
	if len(rows) != 1 {
		t.Fatal("missing range")
	}
	id := rows[0]["id"].(float64)
	a.waitState(learner, id, "deploying")
	clear := fmt.Sprintf("%sranges/%v/clear", action, id)
	if res := a.do("POST", clear, nil, "Cookie", admin); res.status == 200 {
		t.Fatal("removed a working seat")
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "ERROR")
	a.waitState(learner, id, "failed")
	a.must(200, a.do("POST", clear, nil, "Cookie", admin))
	a.waitGone(learner, id)
	a.must(200, a.do("POST", action+"deploy", nil, "Cookie", admin))
	_, rows = a.list(learner, "/api/ranges")
	if len(rows) != 1 || rows[0]["id"] == id {
		t.Fatal("failed seat not replaced")
	}
	id = rows[0]["id"].(float64)
	a.waitState(learner, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(learner, id, "deployed")
	path := fmt.Sprintf("/api/learn/simulations/%v", sim["id"])
	_, mine := a.list(learner, path)
	if len(mine) != 1 || mine[0]["unit"] != "one" || mine[0]["task"] == nil || a.learn(learner, "capture").status != 404 {
		t.Fatal("wrong private CTF grant")
	}
	attempt := map[string]any{"action": newAction(), "rangeId": id, "answers": map[string]string{"small": "abc"}}
	first := a.must(202, a.do("POST", path+"/submit", attempt, "Cookie", learner))
	if first["id"] != a.must(202, a.do("POST", path+"/submit", attempt, "Cookie", learner))["id"] {
		t.Fatal("duplicate action")
	}
	eventually(t, "private score", func() bool {
		_, mine := a.list(learner, path)
		return mine[0]["seats"].([]any)[0].(map[string]any)["points"] == 10.0
	})
	_, roster := a.list(admin, "/api/teach/simulations")
	seat := roster[0]["seats"].([]any)[0].(map[string]any)
	if seat["points"] != 10.0 || seat["total"] != 30.0 {
		t.Fatal("score missing")
	}
	a.must(202, a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", id), nil, "Cookie", learner))
	a.waitGone(admin, id)
	repair := a.reviewPair(admin)
	repair["personId"] = seat["personId"]
	a.must(200, a.do("POST", action+"deploy", repair, "Cookie", admin))
	_, roster = a.list(admin, "/api/teach/simulations")
	seat = roster[0]["seats"].([]any)[0].(map[string]any)
	if seat["rangeId"] == nil || seat["rangeId"] == id || seat["points"] != 10.0 || seat["total"] != 30.0 {
		t.Fatal("replacement lost score", seat)
	}
	if a.do("POST", path+"/submit", attempt, "Cookie", learner).status != 409 {
		t.Fatal("reused replaced equipment")
	}
	attempt["rangeId"], attempt["action"] = id, newAction()
	a.must(200, a.do("POST", action+"end", nil, "Cookie", admin))
	if res := a.do("POST", path+"/submit", attempt, "Cookie", learner); res.status != 409 && res.status != 404 {
		t.Fatal("stale Submit", res.status)
	}
	if a.learn(learner, "capture").status != 404 {
		t.Fatal("private CTF visible after end")
	}
}

func (a *app) practicePair(admin, teacher string, cookies ...*string) string {
	a.approvedKali(admin)
	for i, name := range []string{"alex", "bea"} {
		cookie := a.addPerson(name+"@example.com", false, false)
		if i < len(cookies) {
			*cookies[i] = cookie
		}
	}
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	for _, sc := range choices {
		if sc["courseId"] != nil {
			continue
		}
		sc["name"], sc["description"] = "Practice", "Learn the controls"
		scenario := a.must(200, a.do("POST", "/api/forge/scenarios", sc, "Cookie", admin))
		sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"name": "Pair", "startsAt": time.Now().Add(time.Hour), "scenarioId": scenario["id"], "people": []any{a.personID(admin, "alex@example.com"), a.personID(admin, "bea@example.com")}}, "Cookie", teacher))
		return fmt.Sprintf("/api/teach/simulations/%v/", sim["id"])
	}
	a.t.Fatal("missing practice Scenario")
	return ""
}

func (a *app) pairSeats(cookie string) (map[string]any, map[string]any) {
	_, sims := a.list(cookie, "/api/teach/simulations")
	seats := sims[0]["seats"].([]any)
	return seats[0].(map[string]any), seats[1].(map[string]any)
}

func TestSimulationSeatReadiness(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path := a.practicePair(admin, admin)
	first, _ := a.pairSeats(admin)
	if first["readiness"] != "unallocated" {
		t.Error("scheduled", first)
	}
	a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	good, bad := x["rangeId"].(float64), y["rangeId"].(float64)
	a.waitState(admin, good, "deploying")
	a.waitState(admin, bad, "deploying")
	x, _ = a.pairSeats(admin)
	if x["readiness"] != "preparing" {
		t.Error("deploying", x)
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp3").RangeID, "ERROR")
	a.waitState(admin, good, "deployed")
	a.waitState(admin, bad, "failed")
	x, y = a.pairSeats(admin)
	if x["readiness"] != "ready" || y["readiness"] != "failed" || y["rangeId"] != bad {
		t.Error("failed with ID", x, y)
	}
	a.must(200, a.do("POST", fmt.Sprintf("%sranges/%v/clear", path, bad), nil, "Cookie", admin))
	a.waitGone(admin, bad)
	x, y = a.pairSeats(admin)
	if x["rangeId"] != good || y["rangeId"] != nil || y["readiness"] != "removed" {
		t.Error("after clear", x, y)
	}
}

func (a *app) reviewPair(cookie string) map[string]any {
	_, list := a.list(cookie, "/api/teach/simulations")
	return map[string]any{"review": list[0]["review"]}
}

func TestSimulationReleaseOnlyPrepared(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	var alex, bea string
	path := a.practicePair(admin, admin, &alex, &bea)
	before := a.reviewPair(admin)
	a.must(200, a.do("POST", path+"deploy", before, "Cookie", admin))
	x, y := a.pairSeats(admin)
	for i, seat := range []map[string]any{x, y} {
		id := seat["rangeId"].(float64)
		a.waitState(admin, id, "deploying")
		if i == 0 {
			a.must(409, a.do("POST", path+"launch", a.reviewPair(admin), "Cookie", admin))
		}
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, fmt.Sprintf("guildhallp%d", i+2)).RangeID, "SUCCESS")
		a.waitState(admin, id, "deployed")
	}
	a.must(409, a.do("POST", path+"launch", before, "Cookie", admin))
	for _, who := range []string{alex, bea} {
		if _, rows := a.list(who, "/api/ranges"); len(rows) != 0 {
			t.Fatal("prepared Range opened early")
		}
	}
	eventually(t, "preparation jobs complete", func() bool { return len(a.jobs("range")) == 0 })
	ready := a.reviewPair(admin)
	a.must(200, a.do("POST", path+"launch", ready, "Cookie", admin))
	a.must(409, a.do("POST", path+"launch", ready, "Cookie", admin))
	for i, who := range []string{alex, bea} {
		_, rows := a.list(who, "/api/learn/simulations")
		if len(rows) != 1 || rows[0]["state"] != "live" || rows[0]["review"] != nil {
			t.Fatal("expected one private invitation", rows)
		}
		seats := rows[0]["seats"].([]any)
		if len(seats) != 1 || seats[0].(map[string]any)["rangeId"] != []map[string]any{x, y}[i]["rangeId"] {
			t.Fatal("changed seats", seats)
		}
	}
	if len(a.jobs("range")) != 0 {
		t.Fatal("release queued work")
	}
}

func TestSimulationPracticeRepair(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	var alex string
	path := a.practicePair(admin, admin, &alex)
	a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	good, bad := x["rangeId"].(float64), y["rangeId"].(float64)
	a.waitState(admin, good, "deploying")
	a.waitState(admin, bad, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp3").RangeID, "ERROR")
	a.waitState(admin, good, "deployed")
	a.waitState(admin, bad, "failed")
	req := a.reviewPair(admin)
	a.must(409, a.do("POST", path+"launch", req, "Cookie", admin))
	req["partial"] = true
	a.must(200, a.do("POST", path+"launch", req, "Cookie", admin))
	clear := fmt.Sprintf("%sranges/%v/clear", path, bad)
	a.must(200, a.do("POST", clear, nil, "Cookie", admin))
	a.waitGone(admin, bad)
	repair := a.reviewPair(admin)
	repair["personId"] = x["personId"]
	a.must(409, a.do("POST", path+"deploy", repair, "Cookie", admin))
	repair["personId"] = y["personId"]
	a.must(403, a.do("POST", path+"deploy", repair, "Cookie", alex))
	other := a.addPerson("other@example.com", false, true)
	a.must(409, a.do("POST", path+"deploy", repair, "Cookie", other))
	beforeRepair := len(a.ranges(admin))
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- a.do("POST", path+"deploy", repair, "Cookie", admin).status }()
	}
	one, two := <-results, <-results
	if !(one == 200 && two == 409 || two == 200 && one == 409) {
		t.Fatalf("competing repairs: %d %d", one, two)
	}
	a.must(409, a.do("POST", path+"deploy", repair, "Cookie", admin))
	a.must(409, a.do("POST", clear, nil, "Cookie", admin))
	x, y = a.pairSeats(admin)
	if x["rangeId"] != good || y["rangeId"] == nil || y["rangeId"] == bad || len(a.ranges(admin)) != beforeRepair+1 {
		t.Fatal(x, y)
	}
	a.waitState(alex, good, "deployed")
}

func TestSimulationEndStopsOpenConnections(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	var alex string
	path := a.practicePair(admin, admin, &alex)
	course := a.publicCourse(admin, "one-flag", flagCourse())
	a.setVisibility(admin, course, false)
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "one-flag", "personIds": []int{2}}))
	a.must(200, a.do("POST", path+"launch", a.reviewPair(admin), "Cookie", admin))
	x, _ := a.pairSeats(admin)
	id := x["rangeId"].(float64)
	a.waitState(alex, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(alex, id, "deployed")
	desktop, status := a.openDesktop(a.desktop(alex, id), alex)
	if status != 101 {
		t.Fatal(status)
	}
	if got, err := fakevm.AskDesktop(desktop, fakevm.Desktop{Version: 3390, Destination: "x", X224: fakevm.X224Ask}); err != nil || got.Error.Code != 0 {
		t.Fatal("desktop handshake", err)
	}
	res, console, _ := a.dialUpgrade(a.ticket(alex, id), alex)
	defer console.Close()
	if res.StatusCode != 101 {
		t.Fatal("console", res.StatusCode)
	}
	outstanding := a.ticket(alex, id)
	a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
	a.refused(alex, 404, waysIn(id))
	if status := a.redeem(outstanding, alex); status != 404 {
		t.Fatal("stale ticket", status)
	}
	a.must(200, a.learn(alex, "one-flag"))
	for name, c := range map[string]net.Conn{"desktop": desktop, "console": console} {
		started := time.Now()
		c.SetReadDeadline(started.Add(time.Second))
		_, err := io.ReadFull(c, make([]byte, 1))
		if e, ok := err.(net.Error); err == nil || ok && e.Timeout() || time.Since(started) >= time.Second {
			t.Error(name, "still connected", err)
		}
	}
}

func (a *app) runningPair(admin string) (path string, first, second float64) {
	path = a.practicePair(admin, admin)
	a.must(200, a.do("POST", path+"launch", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	first, second = x["rangeId"].(float64), y["rangeId"].(float64)
	for i, id := range []float64{first, second} {
		a.waitState(admin, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, fmt.Sprintf("guildhallp%d", i+2)).RangeID, "SUCCESS")
		a.waitState(admin, id, "deployed")
	}
	return
}

func TestSimulationCleanupSurvivesRestart(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path, first, second := a.runningPair(admin)
	slow := rangeOf(t, a.ludus, "guildhallp3").RangeID
	a.ludus.StallDeleteOnce(slow)
	a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
	a.waitGone(admin, first)
	eventually(t, "one delete in flight", func() bool { return deletes(a.ludus, slow) == 1 })
	x, y := a.pairSeats(admin)
	if x["cleanup"] != "removed" || y["cleanup"] != "removing" {
		t.Error("partial", x, y)
	}
	a.start()
	x, y = a.pairSeats(admin)
	if x["cleanup"] != "removed" || y["cleanup"] != "removing" || y["rangeId"] != second {
		t.Error("restart", x, y)
	}
	a.ludus.RemoveRange(slow)
	a.waitGone(admin, second)
	x, y = a.pairSeats(admin)
	if x["cleanup"] != "removed" || y["cleanup"] != "absent" || deletes(a.ludus, slow) != 1 {
		t.Error("after confirmation", x, y)
	}
}

func TestSimulationEndBeforePreparation(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path := a.practicePair(admin, admin)
	a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
	x, y := a.pairSeats(admin)
	if x["cleanup"] != "unallocated" || y["cleanup"] != "unallocated" {
		t.Fatal(x, y)
	}
}

func TestSimulationCleanupRecovery(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprint("replaced=", replace), func(t *testing.T) {
			a := newApp(t)
			admin := a.adminCookie()
			path, first, second := a.runningPair(admin)
			healthy := rangeOf(t, a.ludus, "guildhallp2").RangeID
			failed := rangeOf(t, a.ludus, "guildhallp3")
			teacher := a.addPerson("coach@example.com", false, true)
			a.rg.Stop(t.Context())
			a.ludus.FailDeleteOnce(failed.RangeID)
			a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
			a.sql("UPDATE jobs SET attempts=$1 WHERE kind='destroy' AND target=$2", jobs.Tries-1, int64(second))
			a.start()
			a.waitTrail(admin, second, "range.destroy_gave_up")
			a.waitGone(admin, first)
			x, y := a.pairSeats(admin)
			if x["cleanup"] != "removed" || y["cleanup"] != "stalled" || y["cleanupId"] != second {
				t.Error("stalled job", x, y)
			}
			retry := fmt.Sprintf("%sranges/%v/retry", path, second)
			a.must(403, a.do("POST", retry, nil, "Cookie", teacher))
			a.must(409, a.do("POST", fmt.Sprintf("%sranges/%v/retry", path, first), nil, "Cookie", admin))
			a.must(409, a.do("POST", fmt.Sprintf("/api/teach/simulations/999/ranges/%v/retry", second), nil, "Cookie", admin))
			if replace {
				a.replace(failed, failed.Owner)
			}
			a.rg.Stop(t.Context())
			a.must(200, a.do("POST", retry, nil, "Cookie", admin))
			a.must(409, a.do("POST", retry, nil, "Cookie", admin))
			if tasks := a.jobs("destroy"); len(tasks) != 1 || tasks[0].Target != int64(second) {
				t.Fatal("wrong retry")
			}
			a.start()
			a.waitGone(admin, second)
			a.must(409, a.do("POST", retry, nil, "Cookie", admin))
			_, y = a.pairSeats(admin)
			want, n := "removed", 2
			if replace {
				want, n = "replaced", 1
			}
			if y["cleanup"] != want || deletes(a.ludus, failed.RangeID) != n || deletes(a.ludus, healthy) != 1 {
				t.Fatal("wrong removal", y)
			}
		})
	}
}

func TestSimulationReviewUsesCurrentRole(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	teacher := a.addPerson("coach@example.com", false, true)
	path := a.practicePair(admin, teacher)
	req := a.reviewPair(admin)
	a.viewAs(admin, "instructor")
	a.must(409, a.do("POST", path+"deploy", req, "Cookie", admin))
	a.viewAs(admin, "admin")
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "coach@example.com")), map[string]any{}, "Cookie", admin))
	a.must(403, a.do("POST", path+"deploy", req, "Cookie", teacher))
}

func TestSimulationAutomaticCleanup(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path, first, second := a.runningPair(admin)
	lr := rangeOf(t, a.ludus, "guildhallp3").RangeID
	a.ludus.FailDeleteOnce(lr)
	a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
	eventually(t, "automatic retry with due time", func() bool {
		_, y := a.pairSeats(admin)
		return y["cleanup"] == "retrying" && y["retryAt"] != nil && y["cleanupId"] == second
	})
	a.must(409, a.do("POST", fmt.Sprintf("%sranges/%v/retry", path, second), nil, "Cookie", admin))
	a.waitGone(admin, first)
	a.waitGone(admin, second)
	_, y := a.pairSeats(admin)
	if y["cleanup"] != "removed" || y["retryAt"] != nil {
		t.Fatal(y)
	}
}

func TestSimulationDirectory(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path := a.practicePair(admin, admin)
	other := a.addPerson("other@example.com", false, true)
	const page = "/api/teach/simulations/page"
	read := func(by, query string) []any {
		return a.must(200, a.do("GET", page+query, nil, "Cookie", by))["items"].([]any)
	}
	rows := read(admin, "")
	if len(rows) != 1 || rows[0].(map[string]any)["participants"] != 2.0 || rows[0].(map[string]any)["seats"] != nil || len(read(other, "")) != 0 || len(read(admin, "?only=attention")) != 0 {
		t.Fatal("scheduled or private roster", rows)
	}
	a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	for i, seat := range []map[string]any{x, y} {
		id := seat["rangeId"].(float64)
		a.waitState(admin, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, fmt.Sprintf("guildhallp%d", i+2)).RangeID, "ERROR")
		a.waitState(admin, id, "failed")
	}
	if rows := read(admin, "?only=attention"); len(rows) != 1 || rows[0].(map[string]any)["issues"] != 2.0 {
		t.Fatal("failed seats", rows)
	}
}

func TestSimulationScheduleChanges(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	var alex, bea string
	path := a.practicePair(admin, admin, &alex, &bea)
	other := a.addPerson("another@example.com", false, true)
	const before = "2027-03-13T23:30:00-05:00"
	const after = "2027-03-14T03:30:00-04:00"
	move := func(when string) map[string]any {
		body := a.reviewPair(admin)
		body["startsAt"] = when
		return body
	}
	first := move(before)
	a.must(400, a.do("POST", path+"reschedule", a.reviewPair(admin), "Cookie", admin))
	a.must(409, a.do("POST", path+"reschedule", first, "Cookie", other))
	a.must(409, a.do("POST", path+"reschedule", map[string]any{"startsAt": before}, "Cookie", admin))
	a.must(200, a.do("POST", path+"reschedule", first, "Cookie", admin))
	stale := a.reviewPair(admin)
	second := move(after)
	a.must(200, a.do("POST", path+"reschedule", second, "Cookie", admin))
	a.must(409, a.do("POST", path+"reschedule", second, "Cookie", admin))
	a.must(409, a.do("POST", path+"cancel", stale, "Cookie", admin))
	for _, who := range []string{alex, bea} {
		_, list := a.list(who, "/api/learn/simulations")
		if len(list) != 1 || list[0]["startsAt"] != "2027-03-14T07:30:00Z" || list[0]["previousStart"] != "2027-03-14T04:30:00Z" {
			t.Fatal("wrong invitation", list)
		}
	}
	a.must(200, a.do("POST", path+"reschedule", move(before), "Cookie", admin))
	a.must(409, a.do("POST", path+"cancel", stale, "Cookie", admin))
	review := a.reviewPair(admin)
	a.must(200, a.do("POST", path+"deploy", review, "Cookie", admin))
	a.must(409, a.do("POST", path+"cancel", review, "Cookie", admin))
	x, y := a.pairSeats(admin)
	for i, seat := range []map[string]any{x, y} {
		id := seat["rangeId"].(float64)
		a.waitState(admin, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, fmt.Sprintf("guildhallp%d", i+2)).RangeID, "SUCCESS")
		a.waitState(admin, id, "deployed")
	}
	a.must(200, a.do("POST", path+"reschedule", move(after), "Cookie", admin))
	left, right := a.pairSeats(admin)
	if left["rangeId"] != x["rangeId"] || right["rangeId"] != y["rangeId"] {
		t.Fatal("changed equipment")
	}
	cancel := a.reviewPair(admin)
	a.must(409, a.do("POST", path+"cancel", cancel, "Cookie", other))
	a.must(403, a.do("POST", path+"cancel", cancel, "Cookie", alex))
	a.must(409, a.do("POST", path+"cancel", nil, "Cookie", admin))
	a.must(200, a.do("POST", path+"cancel", cancel, "Cookie", admin))
	a.must(409, a.do("POST", path+"cancel", cancel, "Cookie", admin))
	a.must(409, a.do("POST", path+"launch", cancel, "Cookie", admin))
	for i, who := range []string{alex, bea} {
		_, list := a.list(who, "/api/learn/simulations")
		if len(list) != 1 || list[0]["cancelled"] != true || list[0]["state"] != "ended" || list[0]["description"] != "" || len(list[0]["seats"].([]any)) != 0 || list[0]["slug"] != nil {
			t.Fatal("unsafe cancellation notice", list)
		}
		id := []map[string]any{x, y}[i]["rangeId"].(float64)
		a.must(404, a.do("GET", fmt.Sprintf("/api/ranges/%v", id), nil, "Cookie", who))
		a.waitGone(admin, id)
	}
	x, y = a.pairSeats(admin)
	if x["cleanup"] != "removed" || y["cleanup"] != "removed" {
		t.Fatal("unconfirmed cleanup", x, y)
	}
}

func TestSimulationCancelRacesRelease(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	path := a.practicePair(admin, admin)
	a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	for i, seat := range []map[string]any{x, y} {
		id := seat["rangeId"].(float64)
		a.waitState(admin, id, "deploying")
		a.ludus.FinishDeploy(rangeOf(t, a.ludus, fmt.Sprintf("guildhallp%d", i+2)).RangeID, "SUCCESS")
		a.waitState(admin, id, "deployed")
	}
	review := a.reviewPair(admin)
	result := make(chan int, 2)
	for _, op := range []string{"cancel", "launch"} {
		go func() { result <- a.do("POST", path+op, review, "Cookie", admin).status }()
	}
	if x, y := <-result, <-result; !(x == 200 && y == 409 || x == 409 && y == 200) {
		t.Fatalf("race returned %d and %d", x, y)
	}
	a.must(409, a.do("POST", path+"cancel", a.reviewPair(admin), "Cookie", admin))
}

func TestSimulationTimedUseUnavailable(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	var alex string
	path := a.practicePair(admin, admin, &alex)
	timed := func() {
		body := a.reviewPair(admin)
		body["timed"] = true
		a.must(400, a.do("POST", path+"launch", body, "Cookie", admin))
	}
	_, runs := a.list(admin, "/api/teach/simulations")
	a.must(400, a.do("POST", "/api/teach/simulations", map[string]any{"name": "Timed", "scenarioId": runs[0]["scenarioId"], "people": []int{2}, "startsAt": time.Now(), "timed": true}, "Cookie", admin))
	timed()
	a.must(200, a.do("POST", path+"deploy", a.reviewPair(admin), "Cookie", admin))
	x, y := a.pairSeats(admin)
	first, late := x["rangeId"].(float64), y["rangeId"].(float64)
	a.waitState(admin, first, "deploying")
	a.waitState(admin, late, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(admin, first, "deployed")
	timed()
	a.must(409, a.do("POST", path+"launch", a.reviewPair(admin), "Cookie", admin))
	a.must(404, a.do("GET", fmt.Sprintf("/api/ranges/%v", first), nil, "Cookie", alex))
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp3").RangeID, "SUCCESS")
	a.waitState(admin, late, "deployed")
	a.start()
	timed()
	if _, rows := a.list(alex, "/api/ranges"); len(rows) != 0 {
		t.Fatal("released after restart")
	}
	a.must(200, a.do("POST", path+"cancel", a.reviewPair(admin), "Cookie", admin))
}

func TestSimulationLabRevision(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	learner := a.addPerson("learner@example.com", false, false)
	other := a.addPerson("stranger@example.com", false, false)
	id := a.publicCourse(admin, "lab", flagCourse())
	a.setVisibility(admin, id, false)
	_, choices := a.list(admin, "/api/forge/scenarios/choices")
	var choice map[string]any
	for _, c := range choices {
		if c["courseId"] == id && c["unit"] == "one" {
			choice = c
		}
	}
	if choice == nil || choice["style"] != "course" {
		t.Fatal("missing Course Lab")
	}
	guide := fmt.Sprintf("/api/courses/%v/guide", id)
	a.must(200, a.do("POST", guide, map[string]any{"revision": 0, "notes": "Original coaching"}, "Cookie", admin))
	choice["name"] = "Practice lab"
	choice["description"] = "Advance text"
	choice["rules"] = "Work alone"
	choice["minutes"] = 45
	sc := a.must(200, a.do("POST", "/api/forge/scenarios", choice, "Cookie", admin))
	sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"scenarioId": sc["id"], "name": "First lab", "people": []int{2}, "startsAt": time.Now()}, "Cookie", admin))
	a.must(200, a.do("POST", guide, map[string]any{"revision": 1, "notes": "Revised coaching"}, "Cookie", admin))
	teacher := a.addPerson("unrelated@example.com", false, true)
	snapshot := fmt.Sprintf("/api/teach/simulations/%v/guide", sim["id"])
	if a.must(200, a.do("GET", snapshot, nil, "Cookie", admin))["notes"] != "Original coaching" || a.do("GET", snapshot, nil, "Cookie", teacher).status != 409 || a.do("GET", snapshot, nil, "Cookie", learner).status != 403 {
		t.Fatal("wrong guide revision or audience")
	}
	choice["previous"] = sc["id"]
	choice["rules"] = "New terms"
	next := a.must(200, a.do("POST", "/api/forge/scenarios", choice, "Cookie", admin))
	if next["id"] == sc["id"] {
		t.Fatal("changed the original")
	}
	path := fmt.Sprintf("/api/learn/simulations/%v", sim["id"])
	_, hidden := a.list(other, path)
	if len(hidden) != 0 {
		t.Fatal("visible to a stranger")
	}
	_, mine := a.list(learner, path)
	if len(mine) != 1 || mine[0]["rules"] != "Work alone" || mine[0]["minutes"] != 45.0 || mine[0]["task"] != nil || mine[0]["guide"] != nil {
		t.Fatal("wrong advance briefing", mine)
	}
	a.must(200, a.do("POST", fmt.Sprintf("/api/teach/simulations/%v/launch", sim["id"]), nil, "Cookie", admin))
	_, mine = a.list(learner, path)
	task := mine[0]["task"].(map[string]any)
	if task["text"] != "Find the flags.\n" || len(task["checks"].([]any)) != 5 || mine[0]["guide"] != nil || a.learn(learner, "lab").status != 404 {
		t.Fatal("wrong live scope")
	}
	for _, raw := range task["checks"].([]any) {
		c := raw.(map[string]any)
		if c["command"] != nil || c["answer"] != nil || c["path"] != nil {
			t.Fatal("leaked check")
		}
	}
}

func TestSimulationHelpPrivacy(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	coach := a.addPerson("coach@example.com", false, true)
	other := a.addPerson("other@example.com", false, true)
	var one, two string
	path := a.practicePair(admin, coach, &one, &two)
	mine := "/api/learn/simulations/1"
	ask := func(cookie string) int {
		return a.do("POST", mine+"/help", map[string]any{"task": "Connection"}, "Cookie", cookie).status
	}
	if ask(one) != 200 || ask(one) != 409 || ask(other) == 200 {
		t.Fatal("help must be delivered once")
	}
	seat := func(cookie string) map[string]any {
		_, list := a.list(cookie, mine)
		return list[0]["seats"].([]any)[0].(map[string]any)
	}
	if seat(two)["help"] != nil {
		t.Fatal("peer request leaked")
	}
	request := seat(one)["help"].(map[string]any)
	respond := func(who, action string) int {
		return a.do("POST", path+"help", map[string]any{"personId": a.personID(admin, "alex@example.com"), "requested": request["requested"], "action": action}, "Cookie", who).status
	}
	if respond(other, "acknowledge") == 200 || respond(coach, "acknowledge") != 200 || seat(one)["help"].(map[string]any)["acknowledged"] == nil {
		t.Fatal("wrong acknowledgement")
	}
	if respond(coach, "resolve") != 200 || seat(one)["help"].(map[string]any)["resolved"] == nil || ask(one) != 200 || respond(coach, "resolve") == 200 {
		t.Fatal("stale response")
	}
}
