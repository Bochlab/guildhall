package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/server"
)

// drill is a server with a practice Scenario, whose Simulations the tests schedule and steer.
type drill struct {
	*app
	admin    string
	scenario any
}

func newDrill(t *testing.T) *drill {
	t.Helper()
	a := newApp(t)
	d := &drill{app: a, admin: a.adminCookie()}
	a.approvedKali(d.admin)
	_, starts := a.list(d.admin, "/api/forge/scenarios/choices")
	i := slices.IndexFunc(starts, func(x map[string]any) bool { return x["courseId"] == nil })
	starts[i]["name"], starts[i]["description"] = "Practice", "Look around."
	d.scenario = a.must(200, a.do("POST", "/api/forge/scenarios", starts[i], "Cookie", d.admin))["id"]
	return d
}

// plan schedules a Simulation as cookie, and answers with what the server says.
func (d *drill) plan(cookie, name string, who map[string]any, people ...any) resp {
	d.t.Helper()
	return d.do("POST", "/api/teach/simulations", map[string]any{"name": name, "scenarioId": d.scenario, "startsAt": time.Now().Add(time.Hour), "people": people, "who": who}, "Cookie", cookie)
}

// run is plan, which must work, and gives the address of the Simulation.
func (d *drill) run(cookie, name string, who map[string]any, people ...any) string {
	d.t.Helper()
	return fmt.Sprintf("/api/teach/simulations/%v", d.must(200, d.plan(cookie, name, who, people...))["id"])
}

// see is the Simulation at path as cookie sees it, or nil.
func (d *drill) see(cookie, path string) map[string]any {
	d.t.Helper()
	if _, list := d.list(cookie, path); len(list) == 1 {
		return list[0]
	}
	return nil
}

func (d *drill) seat(path string, person any) map[string]any {
	d.t.Helper()
	for _, x := range sliceOf(d.see(d.admin, path)["seats"]) {
		if x := x.(map[string]any); x["personId"] == person {
			return x
		}
	}
	d.t.Fatalf("no seat for %v in %s", person, path)
	return nil
}

// act sends a step with the roster as it is now.
func (d *drill) act(cookie, path, step string, with map[string]any) resp {
	d.t.Helper()
	body := map[string]any{"review": d.see(d.admin, path)["review"]}
	maps.Copy(body, with)
	return d.do("POST", path+"/"+step, body, "Cookie", cookie)
}

func (d *drill) runners(path string) map[string]any {
	d.t.Helper()
	return d.see(d.admin, path)["runners"].(map[string]any)
}

// who changes who may run it, on top of how that is now.
func (d *drill) who(cookie, path string, with map[string]any) resp {
	d.t.Helper()
	now := d.runners(path)
	body := map[string]any{"by": now["by"], "classId": now["classId"], "roleId": now["roleId"], "people": []any{}, "review": now["review"]}
	maps.Copy(body, with)
	return d.do("POST", path+"/who", body, "Cookie", cookie)
}

// up deploys everybody's Range and opens the Simulation.
func (d *drill) up(cookie, path string) {
	d.t.Helper()
	d.must(200, d.act(cookie, path, "deploy", nil))
	d.deployed(path)
	d.must(200, d.act(cookie, path, "launch", nil))
}

// deployed lets every Range of the Simulation that is on its way arrive.
func (d *drill) deployed(path string) {
	d.t.Helper()
	for _, x := range sliceOf(d.see(d.admin, path)["seats"]) {
		if x := x.(map[string]any); x["rangeId"] != nil && x["state"] != "deployed" {
			d.arrives(x["personId"], x["rangeId"].(float64))
		}
	}
}

func (d *drill) arrives(person any, id float64) {
	d.t.Helper()
	d.waitState(d.admin, id, "deploying")
	d.ludus.FinishDeploy(rangeOf(d.t, d.ludus, fmt.Sprintf("guildhallp%v", person)).RangeID, "SUCCESS")
	d.waitState(d.admin, id, "deployed")
}

// invited adds somebody, and gives who they are and their login.
func (d *drill) person(name string, instructor bool) (id any, cookie string) {
	d.t.Helper()
	cookie = d.addPerson(name+"@example.com", false, instructor)
	return d.personID(d.admin, name+"@example.com"), cookie
}

// analysts is an Organization with an Owner, and a Work Role with a trainer who is no Instructor and one person in it.
type analysts struct {
	*team
	role              any
	trainer, learner  string
	trainerID, person any
}

func (d *drill) analysts(name string) analysts {
	d.t.Helper()
	low := strings.ToLower(name)
	x := analysts{team: d.organization(d.admin, name, low+"-owner@example.com")}
	x.role = x.team.role("Analyst")
	x.trainerID, x.trainer = x.team.trainer(low+"-trainer@example.com", x.role)
	x.person, x.learner = x.member(low + "-person@example.com")
	if _, got := d.several(x.owner, x.at("/people"), map[string]any{"do": "assign", "targetId": x.role, "people": chosen(x.person)}); got[0]["done"] != true {
		d.t.Fatal(got)
	}
	return x
}

func runNames(list []map[string]any) string {
	var out []string
	for _, x := range list {
		out = append(out, x["name"].(string))
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// Each way to say who runs a Simulation lets those people in and nobody else: in the list, the pages, the live updates and
// every action, also one somebody adds later.
func TestOnlyThoseChosenRunASimulation(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	soc, net := d.analysts("SOC"), d.analysts("Networks")
	alex, learner := d.person("alex", false)
	_, one := d.person("one", true)
	twoID, two := d.person("two", true)
	threeID, three := d.person("three", true)
	class := d.must(201, d.newClass(one, "Evening"))["id"]
	if r := d.teach(one, class, twoID, true); r.status >= 300 {
		t.Fatal(r.status, r.body)
	}
	byName := d.run(one, "By name", nil, alex)
	byClass := d.run(one, "By Class", map[string]any{"by": "class", "classId": class}, alex)
	byRole := d.run(soc.trainer, "By role", map[string]any{"by": "role", "roleId": soc.role}, soc.person)
	open := d.run(d.admin, "Everybody", map[string]any{"by": "instructors"}, alex)

	sees := func(who, cookie, want string) {
		t.Helper()
		status, list := d.list(cookie, "/api/teach/simulations")
		if status != 200 || runNames(list) != want {
			t.Errorf("%s reads %d %q, want %q", who, status, runNames(list), want)
		}
		var page []map[string]any
		for _, x := range sliceOf(d.must(200, d.do("GET", "/api/teach/simulations/page", nil, "Cookie", cookie))["items"]) {
			page = append(page, x.(map[string]any))
		}
		if runNames(page) != want {
			t.Errorf("%s reads %q on the page, want %q", who, runNames(page), want)
		}
	}
	sees("who scheduled them", one, "By Class,By name,Everybody")
	sees("another Instructor of the Class", two, "By Class,Everybody")
	sees("an Instructor of neither", three, "Everybody")
	sees("the trainer", soc.trainer, "By role")
	sees("a trainer of another role", net.trainer, "")
	sees("an Admin", d.admin, "By Class,By name,By role,Everybody")
	for _, cookie := range []string{learner, soc.owner, soc.learner} {
		if status, _ := d.list(cookie, "/api/teach/simulations"); status != 403 {
			t.Errorf("somebody who runs none reads the list: %d", status)
		}
	}
	d.must(204, d.leaves(one, class, twoID))
	sees("who teaches the Class no more", two, "Everybody")

	// Whoever may not run it reads nothing of it and changes nothing, whatever the route.
	d.up(soc.trainer, byRole)
	rangeID := d.seat(byRole, soc.person)["rangeId"].(float64)
	d.must(200, d.do("POST", strings.Replace(byRole, "teach", "learn", 1)+"/help", map[string]any{"task": "Connection"}, "Cookie", soc.learner))
	d.worked()
	tables := []string{"simulations", "simulation_seats", "simulation_staff", "ranges", "simulation_help"}
	was := d.everyRow()
	review := d.see(d.admin, byRole)["review"]
	tried := 0
	for _, route := range server.Routes() {
		method, path, ok := strings.Cut(route, " ")
		if !ok || !strings.HasPrefix(path, "/api/teach/simulations/{id}") {
			continue
		}
		path = strings.NewReplacer("/api/teach/simulations/{id}", byRole, "{range}", fmt.Sprint(rangeID)).Replace(path)
		for who, cookie := range map[string]string{"an Instructor of no part in it": three, "a trainer of another role": net.trainer, "the Owner": soc.owner, "the participant": soc.learner} {
			if who == "the Owner" && strings.HasSuffix(path, "/who") {
				continue // theirs to say
			}
			tried++
			status, body, _ := d.answer(method, path, cookie, map[string]any{"review": review, "personId": soc.person, "people": []any{alex}, "access": "removed", "destroy": true,
				"startsAt": time.Now().Add(2 * time.Hour), "by": "instructors", "action": "acknowledge", "deploy": true})
			if status == 200 && strings.TrimSpace(body) != "[]" || status >= 500 {
				t.Errorf("%s: %s %s answers %d %s", who, method, path, status, body)
			}
			if strings.Contains(body, "@example.com") {
				t.Errorf("%s: %s %s names people: %s", who, method, path, body)
			}
		}
	}
	if tried < 50 {
		t.Fatalf("only %d tries", tried)
	}
	now := d.everyRow()
	for _, table := range tables {
		if was[table] != nil && !reflect.DeepEqual(was[table], now[table]) {
			t.Errorf("%s changed\n%v\nto\n%v", table, was[table], now[table])
		}
	}
	for who, cookie := range map[string]string{"an Instructor": three, "a trainer of another role": net.trainer} {
		if r := d.do("GET", fmt.Sprintf("/api/ranges/%v", rangeID), nil, "Cookie", cookie); r.status != 404 {
			t.Errorf("%s opens the Range: %d", who, r.status)
		}
	}
	if d.see(two, byName) != nil || d.see(two, byClass) != nil || d.see(two, open) == nil {
		t.Error("the single page answers otherwise than the list")
	}

	if r := d.act(soc.trainer, byRole, "people", map[string]any{"people": []any{alex}}); r.status != 400 {
		t.Errorf("somebody without the Work Role is added: %d", r.status)
	}

	// Who may be chosen, and what for.
	for what, r := range map[string]resp{
		"a trainer without their role":              d.plan(soc.trainer, "x", nil, soc.person),
		"a trainer for another role":                d.plan(soc.trainer, "x", map[string]any{"by": "role", "roleId": net.role}, net.person),
		"a trainer for somebody not in the role":    d.plan(soc.trainer, "x", map[string]any{"by": "role", "roleId": soc.role}, alex),
		"an Instructor for a Class of others":       d.plan(three, "x", map[string]any{"by": "class", "classId": class}, alex),
		"an Instructor for a role elsewhere":        d.plan(three, "x", map[string]any{"by": "role", "roleId": soc.role}, soc.person),
		"a learner by name":                         d.plan(one, "x", map[string]any{"by": "named", "people": []any{alex}}, alex),
		"an Instructor from elsewhere by a trainer": d.plan(soc.trainer, "x", map[string]any{"by": "role", "roleId": soc.role, "people": []any{threeID}}, soc.person),
		"nobody":                    d.who(one, byName, map[string]any{"by": "named", "people": []any{}, "leave": true}),
		"who asks, without a word":  d.who(one, byName, map[string]any{"by": "named", "people": []any{threeID}}),
		"somebody else as its lead": d.who(one, byName, map[string]any{"leadId": threeID}),
	} {
		if r.status != 400 {
			t.Errorf("chosen: %s: %d %v", what, r.status, r.body)
		}
	}
	if r := d.who(one, byName, map[string]any{"by": "named", "people": []any{threeID}}); r.status != 400 || r.body["code"] != "leave" {
		t.Errorf("gave it away without saying so: %d %v", r.status, r.body)
	}
	d.must(200, d.who(one, byName, map[string]any{"by": "named", "people": []any{threeID}, "leave": true}))
	sees("who was chosen instead", three, "By name,Everybody")
	sees("who left it", one, "By Class,Everybody")
}

// answer is a request and its answer as it stands.
func (a *app) answer(method, path, cookie string, body any) (int, string, http.Header) {
	a.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+path, strings.NewReader(string(b)))
	req.Header.Set("Cookie", cookie)
	if method == "GET" {
		req.Body, req.ContentLength = nil, 0
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	said, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(said), res.Header
}

// leaves takes a Class from one of its Instructors.
func (d *drill) leaves(cookie string, class, person any) resp {
	d.t.Helper()
	return d.teach(cookie, class, person, false)
}

// A trainer runs a Simulation of their Work Role from start to end with no other right, and what they had open closes with
// the tick. When nobody is left, the Owners and the Admins are told; an Owner hands it to an Instructor of the
// Organization, never to themself, and what waited goes to whoever leads it now.
func TestARoleSimulationGoesOnWithSomebodyElse(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	soc := d.analysts("SOC")
	coachID, coach := d.member2(soc, "coach@example.com")
	outsider, _ := d.person("outsider", true)
	path := d.run(soc.trainer, "Night drill", map[string]any{"by": "role", "roleId": soc.role}, soc.person)
	if x := d.runners(path); x["lead"].(map[string]any)["id"] != soc.trainerID || len(sliceOf(x["people"])) != 1 {
		t.Fatalf("who runs it: %v", x)
	}
	if m := d.me(soc.trainer); fmt.Sprint(m["sites"]) != "[learn arena teach org]" || m["isInstructor"] != false {
		t.Fatalf("the trainer: %v", m)
	}
	d.up(soc.trainer, path)
	mine := strings.Replace(path, "teach", "learn", 1)
	rangeID := d.seat(path, soc.person)["rangeId"]
	d.must(200, d.do("POST", mine+"/help", map[string]any{"task": "Connection"}, "Cookie", soc.learner))
	views := []string{path + "/guide", fmt.Sprintf("%s/ranges/%v", path, rangeID)}
	for _, v := range views {
		if s, _, _ := d.raw("GET", v, soc.trainer); s != 200 && !strings.HasSuffix(v, "guide") {
			t.Fatalf("the trainer reads %s: %d", v, s)
		}
	}
	news := d.events("/api/events?on="+path, soc.trainer)
	if first := <-news; !strings.Contains(first, path) {
		t.Fatal(first)
	}

	waits := func(cookie, site string) any {
		return d.must(200, d.do("GET", "/api/waiting", nil, "Cookie", cookie))[site]
	}
	if waits(soc.owner, "org") != 0.0 || waits(d.admin, "simulations") != 0.0 {
		t.Fatal("somebody is told while the trainer is there")
	}
	old := d.runners(path)["review"]
	d.must(204, d.tick(soc.owner, soc.role, soc.trainerID, false))
	for open := true; open; {
		select {
		case _, open = <-news:
		case <-time.After(10 * time.Second):
			t.Fatal("the live update of a former trainer goes on")
		}
	}
	for _, v := range append(views, path) {
		if s, body, _ := d.raw("GET", v, soc.trainer); s != 403 {
			t.Errorf("after the tick was taken: %s: %d %s", v, s, body)
		}
	}
	for _, step := range []string{"end", "help", "people", "seat", "who"} {
		if r := d.act(soc.trainer, path, step, nil); r.status != 403 {
			t.Errorf("after the tick was taken: %s: %d", step, r.status)
		}
	}
	x := d.runners(path)
	if x["lead"] != nil || x["left"].(map[string]any)["id"] != soc.trainerID || len(sliceOf(x["people"])) != 0 {
		t.Fatalf("nobody is left: %v", x)
	}
	if waits(soc.owner, "org") != 1.0 || waits(d.admin, "simulations") != 1.0 {
		t.Fatalf("told: the Owner %v, an Admin %v", waits(soc.owner, "org"), waits(d.admin, "simulations"))
	}
	if d.see(soc.learner, mine)["lead"] != nil || d.see(soc.learner, mine)["runners"] != nil {
		t.Error("the participant reads who runs it, or a lead who is gone")
	}

	// The Owner says who, and reads nothing of who takes part.
	status, body, _ := d.raw("GET", "/api/org/simulations", soc.owner)
	if status != 200 || !strings.Contains(body, "Night drill") || strings.Contains(body, "soc-person") || strings.Contains(body, "seats") {
		t.Fatalf("the Owner reads %d %s", status, body)
	}
	owner := d.personID(d.admin, "soc-owner@example.com")
	refusals := map[string]map[string]any{
		"an answer from before": {"people": []any{coachID}, "review": old},
		"themself":              {"people": []any{owner}},
		"somebody elsewhere":    {"people": []any{outsider}},
		"another use of it":     {"by": "instructors"},
		"no person at all":      {"people": []any{}},
	}
	for what, with := range refusals {
		if r := d.who(soc.owner, path, with); r.status != 400 && r.status != 409 {
			t.Errorf("the Owner chooses %s: %d %v", what, r.status, r.body)
		}
	}
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", owner), map[string]any{"isInstructor": true}, "Cookie", d.admin))
	if r := d.who(soc.owner, path, map[string]any{"people": []any{owner}}); r.status != 400 || !strings.Contains(r.body["error"].(string), "themself") {
		t.Errorf("an Owner who is an Instructor gives it to themself: %d %v", r.status, r.body)
	}
	if d.see(coach, path) != nil {
		t.Fatal("the coach sees it before they were chosen")
	}
	d.must(200, d.who(soc.owner, path, map[string]any{"people": []any{coachID}}))
	x = d.runners(path)
	if x["lead"].(map[string]any)["id"] != coachID || x["left"] != nil || waits(soc.owner, "org") != 0.0 || waits(d.admin, "simulations") != 0.0 {
		t.Fatalf("handed over: %v", x)
	}
	help := d.see(coach, path)["seats"].([]any)[0].(map[string]any)["help"].(map[string]any)
	d.must(200, d.do("POST", path+"/help", map[string]any{"personId": soc.person, "requested": help["requested"], "action": "acknowledge"}, "Cookie", coach))
	if got := d.seat(path, soc.person)["rangeId"]; got != rangeID {
		t.Fatalf("the hand-over changed the Range from %v to %v", rangeID, got)
	}
	d.must(200, d.act(coach, path, "end", nil))
	var kept []string
	for _, e := range d.auditEvents(d.admin, nil) {
		if s := e["action"].(string); strings.HasPrefix(s, "simulation.") && s != "simulation.deploy" && s != "simulation.launch" {
			kept = append(kept, fmt.Sprint(s, " ", e["target"], " ", e["reason"], " by ", e["principal"]))
		}
	}
	slices.Reverse(kept)
	n := path[strings.LastIndex(path, "/")+1:]
	want := []string{
		"simulation.schedule simulation:" + n + " <nil> by soc-trainer@example.com",
		"simulation.who simulation:" + n + " role:" + fmt.Sprint(soc.role) + " by soc-trainer@example.com",
		"simulation.lead person:soc-trainer@example.com simulation:" + n + " by soc-trainer@example.com",
		"simulation.add_runner person:coach@example.com simulation:" + n + " by soc-owner@example.com",
		"simulation.lead person:coach@example.com simulation:" + n + " by soc-owner@example.com",
		"simulation.end simulation:" + n + " <nil> by coach@example.com",
	}
	if !slices.Equal(kept, want) {
		t.Errorf("the audit keeps\n%s\nwant\n%s", strings.Join(kept, "\n"), strings.Join(want, "\n"))
	}
}

// member2 adds an Instructor to an Organization.
func (d *drill) member2(o analysts, email string) (id any, cookie string) {
	d.t.Helper()
	id, cookie = o.member(email)
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": true}, "Cookie", d.admin))
	return id, cookie
}
