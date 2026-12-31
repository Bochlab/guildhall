package server_test

import (
	"fmt"
	"github.com/Bochlab/guildhall/internal/jobs"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// audited is what the audit keeps of the participants of a Simulation, the oldest first.
func (d *drill) audited(path string) []string {
	d.t.Helper()
	n := path[strings.LastIndex(path, "/")+1:]
	var out []string
	for _, e := range d.auditEvents(d.admin, nil) {
		if e["reason"] == "simulation:"+n && strings.HasPrefix(e["target"].(string), "person:") && !strings.HasSuffix(e["action"].(string), "runner") && e["action"] != "simulation.lead" {
			out = append(out, fmt.Sprint(strings.TrimPrefix(e["action"].(string), "simulation."), " ", strings.TrimPrefix(e["target"].(string), "person:")))
		}
	}
	slices.Reverse(out)
	return out
}

func (d *drill) seats(path string) int {
	d.t.Helper()
	return len(sliceOf(d.see(d.admin, path)["seats"]))
}

// Somebody late gets a seat at any time before End. Adding them starts nothing, unless a Range is asked for with it, and
// then theirs alone. What was decided on an older roster is refused.
func TestSomebodyLateGetsASeat(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	_, coach := d.person("coach", true)
	alex, _ := d.person("alex", false)
	bea, late := d.person("bea", false)
	cal, _ := d.person("cal", false)
	dee, _ := d.person("dee", false)
	gone, _ := d.person("gone", false)
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", gone), map[string]any{"disabled": true}, "Cookie", d.admin))
	path := d.run(coach, "Late", nil, alex)
	mine := strings.Replace(path, "teach", "learn", 1)
	add := func(with map[string]any) resp { return d.act(coach, path, "people", with) }

	stale := d.see(coach, path)["review"]
	d.must(200, add(map[string]any{"people": []any{bea}}))
	if x := d.see(late, mine); x == nil || x["state"] != "scheduled" {
		t.Fatalf("who was added reads %v", x)
	}
	for what, r := range map[string]resp{
		"an older roster":         add(map[string]any{"people": []any{cal}, "review": stale}),
		"no roster":               add(map[string]any{"people": []any{cal}, "review": ""}),
		"somebody there":          add(map[string]any{"people": []any{bea}}),
		"one twice":               add(map[string]any{"people": []any{cal, cal}}),
		"nobody":                  add(map[string]any{"people": []any{}}),
		"a disabled account":      add(map[string]any{"people": []any{gone}}),
		"one of two is not right": add(map[string]any{"people": []any{cal, gone}}),
		"a Range too early":       add(map[string]any{"people": []any{cal}, "deploy": true}),
	} {
		if r.status != 400 && r.status != 409 {
			t.Errorf("added: %s: %d %v", what, r.status, r.body)
		}
	}
	if d.seats(path) != 2 || d.count("SELECT count(*) FROM ranges WHERE person_id <> 1") != 0 {
		t.Fatalf("%d seats and %d Ranges, want 2 and none", d.seats(path), d.count("SELECT count(*) FROM ranges WHERE person_id <> 1"))
	}

	d.up(coach, path)
	d.must(200, add(map[string]any{"people": []any{cal}}))
	if s := d.seat(path, cal); s["rangeId"] != nil || d.count("SELECT count(*) FROM ranges WHERE person_id <> 1") != 2 {
		t.Fatalf("Add only deployed: %v", s)
	}
	if got := d.must(200, add(map[string]any{"people": []any{dee}, "deploy": true})); got["failed"] != 0.0 {
		t.Fatal(got)
	}
	if d.seat(path, dee)["rangeId"] == nil || d.seat(path, cal)["rangeId"] != nil || d.count("SELECT count(*) FROM ranges WHERE person_id <> 1") != 3 {
		t.Fatal("Add and deploy starts one Range, for whom it adds")
	}
	d.deployed(path)
	if got := d.audited(path); !slices.Equal(got, []string{"add bea@example.com", "add cal@example.com", "add dee@example.com"}) {
		t.Errorf("audited: %v", got)
	}
	d.must(200, d.act(coach, path, "end", nil))
	if r := add(map[string]any{"people": []any{gone}}); r.status != 409 {
		t.Errorf("added after End: %d", r.status)
	}
}

// Two people act at the same moment: nobody gets a second seat or Range, and End wins over what comes with it.
func TestTwoPeopleSteerASimulationAtOnce(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	_, coach := d.person("coach", true)
	alex, _ := d.person("alex", false)
	together := func(sends ...func() resp) []int {
		var wg sync.WaitGroup
		out := make([]int, len(sends))
		for i, f := range sends {
			wg.Go(func() { out[i] = f().status })
		}
		wg.Wait()
		return out
	}
	once := func(what string, got []int) {
		t.Helper()
		ok := 0
		for _, s := range got {
			if s == 200 {
				ok++
			} else if s != 400 && s != 409 {
				t.Errorf("%s: %v", what, got)
			}
		}
		if ok != 1 {
			t.Errorf("%s: %v, want one done", what, got)
		}
	}
	send := func(cookie, path, step string, body map[string]any) func() resp {
		return func() resp { return d.do("POST", path+"/"+step, body, "Cookie", cookie) }
	}
	path := d.run(coach, "Busy", nil, alex)
	d.up(coach, path)
	for i := range 3 {
		late, _ := d.person(fmt.Sprintf("late%d", i), false)
		body := map[string]any{"people": []any{late}, "deploy": true, "review": d.see(d.admin, path)["review"]}
		once("added twice", together(send(coach, path, "people", body), send(d.admin, path, "people", body)))
		if n := d.count("SELECT count(*) FROM ranges WHERE person_id = $1", late); n != 1 {
			t.Fatalf("%d Ranges for somebody added twice", n)
		}
		d.deployed(path)
	}

	// The same Range destroyed twice, and its replacement asked for twice.
	was := d.seat(path, alex)["rangeId"].(float64)
	review := d.see(d.admin, path)["review"]
	once("destroyed twice", together(send(coach, path, fmt.Sprintf("ranges/%v/destroy", was), map[string]any{"review": review}), send(d.admin, path, fmt.Sprintf("ranges/%v/destroy", was), map[string]any{"review": review})))
	eventually(t, "the Range gone", func() bool { return d.seat(path, alex)["rangeId"] == nil })
	again := map[string]any{"personId": alex, "review": d.see(d.admin, path)["review"]}
	together(send(coach, path, "deploy", again), send(d.admin, path, "deploy", again))
	if n := d.count("SELECT count(*) FROM ranges WHERE person_id = $1", alex); n != 1 {
		t.Fatalf("%d Ranges after two replacements at once", n)
	}
	d.arrives(alex, d.seat(path, alex)["rangeId"].(float64))
	if r := d.do("POST", path+fmt.Sprintf("/ranges/%v/destroy", was), map[string]any{"review": d.see(d.admin, path)["review"]}, "Cookie", coach); r.status != 409 {
		t.Errorf("a press on the replaced Range: %d", r.status)
	}
	if s := d.seat(path, alex); s["state"] != "deployed" {
		t.Errorf("the new Range is %v", s["state"])
	}

	// End against an addition with a Range.
	for i := range 4 {
		first, _ := d.person(fmt.Sprintf("first%d", i), false)
		run := d.run(coach, fmt.Sprint("Ending ", i), nil, first)
		d.must(200, d.act(coach, run, "deploy", nil))
		late, _ := d.person(fmt.Sprintf("last%d", i), false)
		body := map[string]any{"people": []any{late}, "deploy": true, "review": d.see(d.admin, run)["review"]}
		got := together(send(coach, run, "end", map[string]any{}), send(d.admin, run, "people", body))
		if got[0] != 200 {
			t.Fatalf("End did not win: %v", got)
		}
		eventually(t, "no Range left of a run that ended", func() bool {
			return d.count("SELECT count(*) FROM ranges WHERE person_id = $1", late) == 0
		})
		d.worked()
		if d.see(d.admin, run)["state"] != "ended" || d.count("SELECT count(*) FROM ranges WHERE person_id = $1", late) != 0 {
			t.Fatal("something of it goes on after End")
		}
	}
}

// Suspending, removing and destroying are three things. Suspending closes the Range and keeps it, removing ends the seat and
// keeps what they did, and only a Range somebody says to destroy is destroyed. Nobody else notices.
func TestAParticipantIsSuspendedRemovedAndBack(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	_, coach := d.person("coach", true)
	alexID, alex := d.person("alex", false)
	beaID, bea := d.person("bea", false)
	path := d.run(coach, "Pair", nil, alexID, beaID)
	mine := strings.Replace(path, "teach", "learn", 1)
	d.up(coach, path)
	x, other := d.seat(path, alexID)["rangeId"].(float64), d.seat(path, beaID)["rangeId"].(float64)
	change := func(access string, with map[string]any) resp {
		body := map[string]any{"personId": alexID, "access": access}
		for k, v := range with {
			body[k] = v
		}
		return d.act(coach, path, "seat", body)
	}
	calls := len(d.ludus.Calls())
	open := func() net.Conn {
		t.Helper()
		c, status := d.openDesktop(d.desktop(alex, x), alex)
		if status != 101 {
			t.Fatal(status)
		}
		if got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "x", X224: fakevm.X224Ask}); err != nil || got.Error.Code != 0 {
			t.Fatal("desktop handshake", err)
		}
		return c
	}
	cut := func(what string, c net.Conn) {
		t.Helper()
		started := time.Now()
		c.SetReadDeadline(started.Add(2 * time.Second))
		if _, err := io.ReadFull(c, make([]byte, 1)); err == nil || time.Since(started) >= 2*time.Second { // a deadline is no net.Error here
			t.Errorf("%s: the desktop is still connected: %v", what, err)
		}
	}

	c := open()
	ticket := d.ticket(alex, x)
	d.must(200, change("suspended", nil))
	cut("suspended", c)
	d.refused(alex, 404, waysIn(x))
	if s := d.redeem(ticket, alex); s != 404 {
		t.Errorf("a ticket from before: %d", s)
	}
	if s := d.do("POST", mine+"/help", map[string]any{"task": "Connection"}, "Cookie", alex).status; s == 200 {
		t.Error("who is suspended asks for help")
	}
	view := d.see(alex, mine)
	if view == nil || view["seats"].([]any)[0].(map[string]any)["access"] != "suspended" {
		t.Fatalf("who is suspended reads %v", view)
	}
	if s := d.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", x), nil, "Cookie", alex).status; s != 404 {
		t.Errorf("who is suspended destroys the Range: %d", s)
	}
	if s := d.do("GET", fmt.Sprintf("/api/ranges/%v", other), nil, "Cookie", bea).status; s != 200 {
		t.Errorf("another participant: %d", s)
	}
	for what, r := range map[string]resp{
		"twice":           change("suspended", nil),
		"with a removal":  change("suspended", map[string]any{"destroy": true}),
		"by another word": change("closed", nil),
		"on an old view":  change("open", map[string]any{"review": "x"}),
	} {
		if r.status != 409 {
			t.Errorf("suspended %s: %d", what, r.status)
		}
	}
	d.must(200, change("open", nil))
	cut2 := open()

	// Removed: out at once, and the Range stays until somebody destroys it.
	d.must(200, change("removed", nil))
	cut("removed", cut2)
	d.refused(alex, 404, waysIn(x))
	if v := d.see(alex, mine); v != nil {
		t.Errorf("who was removed reads %v", v)
	}
	if _, list := d.list(alex, "/api/learn/simulations"); len(list) != 0 {
		t.Errorf("who was removed has it in their list: %v", list)
	}
	if s := d.seat(path, alexID); s["access"] != "removed" || s["rangeId"] != x || s["state"] != "deployed" {
		t.Fatalf("the seat: %v", s)
	}
	if got := d.changesIn(calls); len(got) != 0 {
		t.Fatalf("suspending and removing changed Ludus: %v", got)
	}
	// Readmitted, if they still can be.
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", alexID), map[string]any{"disabled": true}, "Cookie", d.admin))
	if r := change("open", nil); r.status != 400 {
		t.Errorf("a disabled account comes back: %d", r.status)
	}
	d.must(200, d.do("POST", fmt.Sprintf("/api/people/%v", alexID), map[string]any{"disabled": false}, "Cookie", d.admin))
	alex = d.signIn("alex@example.com")
	d.must(200, change("open", nil))
	if s := d.seat(path, alexID); s["access"] != "open" || s["rangeId"] != x {
		t.Fatalf("back: %v", s)
	}
	d.must(200, d.do("GET", fmt.Sprintf("/api/ranges/%v", x), nil, "Cookie", alex))

	// Removed with the Range: that one alone goes.
	d.must(200, change("removed", map[string]any{"destroy": true}))
	eventually(t, "the Range gone", func() bool { return d.seat(path, alexID)["rangeId"] == nil })
	if s := d.seat(path, beaID); s["rangeId"] != other || s["state"] != "deployed" {
		t.Fatalf("the other seat: %v", s)
	}
	if r := d.act(coach, path, "deploy", map[string]any{"personId": alexID}); r.status != 409 {
		t.Errorf("a Range for who was removed: %d", r.status)
	}
	if got, want := d.audited(path), []string{"suspend", "restore", "remove", "readmit", "remove"}; strings.Join(got, ",") != strings.Join(want, " alex@example.com,")+" alex@example.com" {
		t.Errorf("audited: %v", got)
	}
	d.must(200, d.act(coach, path, "end", nil))
	if r := change("open", nil); r.status != 409 {
		t.Errorf("back after End: %d", r.status)
	}

	// Suspended before it starts: nothing is deployed for them, and nobody waits for them.
	cal, _ := d.person("cal", false)
	dee, _ := d.person("dee", false)
	next := d.run(coach, "Next", nil, cal, dee)
	d.must(200, d.act(coach, next, "seat", map[string]any{"personId": cal, "access": "suspended"}))
	d.up(coach, next)
	if s := d.seat(next, cal); s["rangeId"] != nil || d.seat(next, dee)["rangeId"] == nil {
		t.Errorf("who is suspended has %v", s["rangeId"])
	}
	for _, x := range sliceOf(d.must(200, d.do("GET", "/api/teach/simulations/page?search=Next", nil, "Cookie", coach))["items"]) {
		if x := x.(map[string]any); x["participants"] != 1.0 || x["ready"] != 1.0 || x["issues"] != 0.0 {
			t.Errorf("the list counts %v", x)
		}
	}
}

// Who was removed keeps what they did: their scores, their feedback and their history, once it is over too.
func TestWhoWasRemovedKeepsTheirResults(t *testing.T) {
	t.Parallel()
	d := &drill{app: newApp(t)}
	d.admin = d.adminCookie()
	d.approvedKali(d.admin)
	_, coach := d.person("coach", true)
	alexID, alex := d.person("alex", false)
	course := d.publicCourse(d.admin, "capture", ctfCourse())
	_, starts := d.list(d.admin, "/api/forge/scenarios/choices")
	i := slices.IndexFunc(starts, func(c map[string]any) bool { return c["courseId"] == course })
	starts[i]["name"], starts[i]["description"] = "Capture", "Find both flags."
	d.scenario = d.must(200, d.do("POST", "/api/forge/scenarios", starts[i], "Cookie", d.admin))["id"]
	path := d.run(coach, "Flags", nil, alexID)
	mine := strings.Replace(path, "teach", "learn", 1)
	d.up(coach, path)
	rangeID := d.seat(path, alexID)["rangeId"]
	submit := func() resp {
		return d.do("POST", mine+"/submit", map[string]any{"rangeId": rangeID, "action": newAction(), "answers": map[string]string{"small": "abc"}}, "Cookie", alex)
	}
	d.must(202, submit())
	eventually(t, "graded", func() bool { return d.seat(path, alexID)["counted"] != nil })
	// Suspended, or taken out with the Range still running, nothing can be handed in.
	for _, access := range []string{"suspended", "removed"} {
		d.must(200, d.act(coach, path, "seat", map[string]any{"personId": alexID, "access": access}))
		if s := submit().status; s != 404 && s != 409 {
			t.Errorf("a Submit while %s: %d", access, s)
		}
		if n := d.count("SELECT count(*) FROM attempts WHERE person_id = $1", alexID); n != 1 {
			t.Errorf("%d attempts while %s", n, access)
		}
		d.must(200, d.act(coach, path, "seat", map[string]any{"personId": alexID, "access": "open"}))
	}
	was := d.seat(path, alexID)
	d.must(200, d.act(coach, path, "seat", map[string]any{"personId": alexID, "access": "removed", "destroy": true}))
	if s := submit().status; s != 404 && s != 409 {
		t.Errorf("a Submit after the removal: %d", s)
	}
	eventually(t, "the Range gone", func() bool { return d.seat(path, alexID)["rangeId"] == nil })
	now := d.seat(path, alexID)
	for _, k := range []string{"points", "total", "counted"} {
		if fmt.Sprint(now[k]) != fmt.Sprint(was[k]) {
			t.Errorf("%s was %v and is %v", k, was[k], now[k])
		}
	}
	d.must(200, d.act(coach, path, "end", nil))
	d.must(200, d.do("POST", path+"/help", map[string]any{"action": "feedback", "personId": alexID, "feedback": "Well found."}, "Cookie", coach))
	if v := d.see(alex, mine); v == nil || v["seats"].([]any)[0].(map[string]any)["feedback"] != "Well found." {
		t.Errorf("after End they read %v", v)
	}
	if _, body, _ := d.raw("GET", "/api/learn/history/page", alex); !strings.Contains(body, "Flags") {
		t.Errorf("their history: %s", body)
	}
}

// One Range is replaced with the results and the other seats left alone, and no second one is made before the first is gone.
func TestOneSeatsRangeIsReplaced(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	_, coach := d.person("coach", true)
	alexID, alex := d.person("alex", false)
	beaID, _ := d.person("bea", false)
	path := d.run(coach, "Pair", nil, alexID, beaID)
	d.up(coach, path)
	x, other := d.seat(path, alexID)["rangeId"].(float64), d.seat(path, beaID)["rangeId"].(float64)
	destroy := func(id any) resp { return d.act(coach, path, fmt.Sprintf("ranges/%v/destroy", id), nil) }
	for what, id := range map[string]any{"no Range": 9999, "no number": "x"} {
		if r := destroy(id); r.status == 200 || r.status >= 500 {
			t.Errorf("destroyed %s: %d", what, r.status)
		}
	}
	d.must(200, destroy(x))
	if r := d.act(coach, path, "deploy", map[string]any{"personId": alexID}); r.status == 200 && d.count("SELECT count(*) FROM ranges WHERE person_id = $1", alexID) > 1 {
		t.Error("a second Range before the first is gone")
	}
	eventually(t, "the Range gone", func() bool { s := d.seat(path, alexID); return s["rangeId"] == nil })
	d.must(200, d.act(coach, path, "deploy", map[string]any{"personId": alexID}))
	next := d.seat(path, alexID)["rangeId"].(float64)
	if next == x {
		t.Fatal("the same Range")
	}
	d.arrives(alexID, next)
	d.must(200, d.do("GET", fmt.Sprintf("/api/ranges/%v", next), nil, "Cookie", alex))
	if r := destroy(x); r.status != 409 {
		t.Errorf("a press on the old Range: %d", r.status)
	}
	if s := d.seat(path, alexID); s["rangeId"] != next || s["state"] != "deployed" {
		t.Errorf("after it: %v", s)
	}
	if s := d.seat(path, beaID); s["rangeId"] != other || s["state"] != "deployed" {
		t.Errorf("the other seat: %v", s)
	}
}

// A Range that Ludus does not remove while the Simulation goes on is said to be stuck, also of somebody who was taken out,
// and only an Admin starts its removal again.
func TestAStuckRemovalShowsWhileItGoesOn(t *testing.T) {
	t.Parallel()
	d := newDrill(t)
	_, coach := d.person("coach", true)
	alexID, _ := d.person("alex", false)
	beaID, _ := d.person("bea", false)
	path := d.run(coach, "Pair", nil, alexID, beaID)
	d.up(coach, path)
	x := d.seat(path, alexID)["rangeId"].(float64)
	issues := func() any {
		return sliceOf(d.must(200, d.do("GET", "/api/teach/simulations/page", nil, "Cookie", coach))["items"])[0].(map[string]any)["issues"]
	}
	if issues() != 0.0 {
		t.Fatal("something waits before anything went wrong")
	}
	d.rg.Stop(t.Context())
	d.ludus.FailDeleteOnce(rangeOf(t, d.ludus, fmt.Sprintf("guildhallp%v", alexID)).RangeID)
	d.must(200, d.act(coach, path, "seat", map[string]any{"personId": alexID, "access": "removed", "destroy": true}))
	if s := d.seat(path, alexID); s["cleanup"] != "removing" {
		t.Errorf("on its way: %v", s)
	}
	d.sql("UPDATE jobs SET attempts=$1 WHERE kind='destroy' AND target=$2", jobs.Tries-1, int64(x))
	d.start()
	d.waitTrail(d.admin, x, "range.destroy_gave_up")
	eventually(t, "a stuck removal", func() bool { return d.seat(path, alexID)["cleanup"] == "stalled" })
	if d.seat(path, alexID)["cleanupId"] != x || d.see(coach, path)["seats"].([]any)[0].(map[string]any)["cleanupId"] != nil {
		t.Error("an Admin alone reads which job it is")
	}
	if issues() != 1.0 {
		t.Errorf("the list says that %v wait", issues())
	}
	retry := fmt.Sprintf("%s/ranges/%v/retry", path, x)
	d.must(403, d.do("POST", retry, nil, "Cookie", coach))
	d.must(200, d.do("POST", retry, nil, "Cookie", d.admin))
	eventually(t, "the Range gone", func() bool { return d.seat(path, alexID)["rangeId"] == nil })
	if s := d.seat(path, beaID); s["state"] != "deployed" || d.see(d.admin, path)["state"] != "live" || issues() != 0.0 {
		t.Errorf("afterwards: %v, %v wait", s, issues())
	}
}
