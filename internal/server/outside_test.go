package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
)

// outside returns the Ranges made outside Guildhall that the person sees, by Ludus Range ID.
func (a *app) outside(cookie string) map[string]map[string]any {
	a.t.Helper()
	status, body, _ := a.raw("GET", "/api/outside-ranges", cookie)
	if status != 200 {
		a.t.Fatalf("outside Ranges: %d %s", status, body)
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		a.t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, r := range list {
		out[r["rangeId"].(string)] = r
	}
	return out
}

// ludusUser makes the staff member's Ludus user, as Show my Ludus key does, and returns its ID.
func (a *app) ludusUser(cookie string) string {
	a.t.Helper()
	r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("ludus key: %d %v", r.status, r.body)
	}
	return r.body["userID"].(string)
}

// lowestFree is the lowest Range number the fake Ludus has not given out.
func (a *app) lowestFree() int {
	used := map[int]bool{}
	for _, r := range a.ludus.Ranges() {
		used[r.RangeNumber] = true
	}
	n := 1
	for used[n] {
		n++
	}
	return n
}

const outsideConfig = "ludus:\n  - vm_name: probe\n    hostname: probe\n    template: debian-13-x64-server-template\n    vlan: 10\n    ip_last_octet: 10\n    ram_gb: 6\n    cpus: 2\n"

func TestRangesMadeOutsideGuildhallAreNotTrackedUntilAnAdminTurnsItOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, true)
	au := a.ludusUser(alice)
	if got := a.do("GET", "/api/settings", nil, "Cookie", admin).body["trackOutsideRanges"]; got != false {
		t.Fatalf("tracking on a fresh install: %v", got)
	}
	ramBefore := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any)["ramUsedGB"].(float64)

	n := a.lowestFree()
	a.ludus.AddRange("alice-test", n, au)
	a.ludus.SetConfig("alice-test", outsideConfig)
	a.ludus.FinishDeploy("alice-test", "SUCCESS")
	a.ludus.AddRange("orphan", n+1, "")
	before := len(a.ludus.Calls())
	a.rounds("GetSettings") // which the sweep reads first
	// Off, a sweep asks Ludus nothing about them: no users, no holders, no configs.
	for _, c := range a.ludus.Calls()[before:] {
		if c.Path == "/api/v2/user/all" || strings.HasSuffix(c.Path, "/users") || c.Path == "/api/v2/range/config" {
			t.Fatalf("a sweep with tracking off asked Ludus %s %s?%s", c.Method, c.Path, c.Query.Encode())
		}
	}
	if got := a.outside(admin); len(got) != 0 {
		t.Fatalf("the Admin sees %v with tracking off", got)
	}
	if u := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any); u["ramUsedGB"] != ramBefore {
		t.Fatalf("RAM with tracking off: %v, before %v", u["ramUsedGB"], ramBefore)
	}

	// On, they are read and their RAM counts.
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24, "trackOutsideRanges": true}); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	eventually(t, "both listed", func() bool { got := a.outside(admin); return got["alice-test"] != nil && got["orphan"] != nil })
	if u := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any); u["ramUsedGB"].(float64) < ramBefore+6-0.001 {
		t.Fatalf("RAM with tracking on: %v, before %v", u["ramUsedGB"], ramBefore)
	}

	// Off again, the list empties and their RAM no longer counts.
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24, "trackOutsideRanges": false}); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	eventually(t, "the list emptied", func() bool { return len(a.outside(admin)) == 0 })
	if u := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any); u["ramUsedGB"] != ramBefore {
		t.Fatalf("RAM with tracking off again: %v, before %v", u["ramUsedGB"], ramBefore)
	}
}

func TestTurningTrackingOffEmptiesTheListAtOnceEvenDuringASweep(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	paused, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	// The first sweep that writes what it read stops there, holding the setting, until the test lets it go on.
	a.publishing = func() { once.Do(func() { close(paused); <-resume }) }
	a.start()
	admin := a.adminCookie()
	ramBefore := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any)["ramUsedGB"].(float64)
	a.ludus.AddRange("orphan", a.lowestFree(), "")
	a.ludus.SetConfig("orphan", outsideConfig)
	a.ludus.FinishDeploy("orphan", "SUCCESS")

	// Turned on, the first sweep reads orphan and is writing it, not yet committed, when an Admin turns tracking off.
	a.track(admin, false)
	<-paused
	saved := make(chan resp)
	waiting := a.queries.waitingHTTP.Load()
	go func() {
		saved <- a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 4, "trackOutsideRanges": false})
	}()
	a.waitsForWriter(waiting, saved) // the sweep
	close(resume)
	if r := <-saved; r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	check := func(when string) {
		if got := a.outside(admin); len(got) != 0 {
			t.Fatalf("%s: listed %v", when, got)
		}
		if u := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any); u["ramUsedGB"] != ramBefore {
			t.Fatalf("%s: RAM %v, before %v", when, u["ramUsedGB"], ramBefore)
		}
	}
	check("right after Save")
	a.rounds("GetSettings") // which the sweep reads first
	check("after more sweeps")
}

// jobs lists the jobs of kind waiting or running.
func (a *app) jobs(kind string) []db.Job {
	a.t.Helper()
	rows, err := a.pool.QueryContext(context.Background(), "SELECT target, attempts, error, run_at FROM jobs WHERE kind = $1 ORDER BY target", kind)
	if err != nil {
		a.t.Fatal(err)
	}
	defer rows.Close()
	var out []db.Job
	for rows.Next() {
		j := db.Job{Kind: kind}
		if err := rows.Scan(&j.Target, &j.Attempts, &j.Error, &j.RunAt); err != nil {
			a.t.Fatal(err)
		}
		out = append(out, j)
	}
	return out
}

// ran is how many queries named name were sent since the counts were last taken.
func (a *app) ran(name string) int {
	a.queries.mu.Lock()
	defer a.queries.mu.Unlock()
	return a.queries.n[name]
}

// track turns on tracking of the Ranges made outside Guildhall, with Range Lifetime on or off.
func (a *app) track(admin string, lifetimeOn bool) {
	a.t.Helper()
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 4, "rangeLifetimeOn": lifetimeOn, "trackOutsideRanges": true}); r.status != 204 {
		a.t.Fatalf("settings: %d %v", r.status, r.body)
	}
}

func TestRangesMadeOutsideGuildhallAreTheirOwnersToSeeAndNeverDestroyed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.instructorKeys(true)
	a.ludus.SetCreateDefaultRange(true) // each Ludus user comes with an empty default Range, which is not shown
	admin := a.adminCookie()
	alice := a.addPerson("alice@example.com", false, true)
	bob := a.addPerson("bob@example.com", false, true)
	au := a.ludusUser(alice)
	bu := a.ludusUser(bob)
	a.track(admin, true)
	ramBefore := a.do("GET", "/api/status", nil, "Cookie", alice).body["usage"].(map[string]any)["ramUsedGB"].(float64)

	// Made with staff keys: one of alice's, deployed; one for nobody; one of a Ludus user Guildhall did not create.
	n := a.lowestFree()
	a.ludus.AddRange("alice-test", n, au)
	a.ludus.SetConfig("alice-test", outsideConfig)
	a.ludus.FinishDeploy("alice-test", "SUCCESS")
	a.ludus.AddRange("orphan", n+1, "")
	a.ludus.AddRange("theirs", n+2, "someone")
	a.ludus.AddRange("assigned", n+3, "someone")
	a.ludus.Assign("assigned", au) // another Ludus user's Range, assigned to alice
	a.ludus.AddUser("carol-own", false)
	carol := a.addPerson("carol@example.com", false, true)
	if r := a.do("POST", "/api/people/"+fmt.Sprint(a.personID(admin, "carol@example.com"))+"/ludus-user", map[string]any{"ludusUserID": "carol-own"}, "Cookie", admin); r.status/100 != 2 {
		t.Fatalf("link: %d %v", r.status, r.body)
	}
	a.ludus.AddRange("carol-test", n+4, "carol-own") // a linked Ludus user's Range stays its own
	// Nor is a linked Ludus user's key Guildhall's to reset: whoever holds it would lose access.
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", carol); r.status != 409 || r.body["apiKey"] != nil {
		t.Fatalf("carol's Ludus key: %d %v", r.status, r.body)
	}
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == "carol-own" {
			t.Fatalf("Guildhall reset the key of a linked Ludus user: %v", c)
		}
	}

	eventually(t, "a sweep after all were made", func() bool { return a.outside(admin)["orphan"] != nil && a.outside(alice)["alice-test"] != nil })
	got := a.outside(alice)
	if len(got) != 1 || !reflect.DeepEqual(got["alice-test"], map[string]any{"rangeId": "alice-test", "number": float64(n), "state": "deployed", "owner": "alice@example.com"}) {
		t.Fatalf("alice sees %v", got)
	}
	if got := a.outside(bob); len(got) != 0 {
		t.Fatalf("bob sees %v", got)
	}
	if got := a.outside(carol); len(got) != 0 {
		t.Fatalf("carol sees %v", got)
	}
	// An Admin sees every one, the one no Ludus user holds too, as with Guildhall's own Ranges.
	if got := a.outside(admin); len(got) != 2 || got["orphan"] == nil || got["orphan"]["owner"] != "" || got["alice-test"] == nil {
		t.Fatalf("the Admin sees %v", got)
	}
	// Default Ranges are not asked about: each sweep would ask once per person.
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/ranges/"+au+"/users" || c.Path == "/api/v2/ranges/"+bu+"/users" {
			t.Fatalf("asked who holds a default Range: %v", c)
		}
	}

	// Its VMs' RAM as Ludus lists it, the router's too, counts in the server's use; it does not count toward a Range
	// Limit. Guildhall never reads an outside Range's config: that would keep it active in Ludus.
	usage := a.do("GET", "/api/status", nil, "Cookie", alice).body["usage"].(map[string]any)
	if usage["ramUsedGB"] != ramBefore+6+2 || usage["rangesUsed"] != 0.0 {
		t.Fatalf("usage: %v, RAM before %v", usage, ramBefore)
	}
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/range/config" && c.Method == "GET" {
			t.Fatalf("read the config of %s", c.Query.Get("rangeID"))
		}
	}

	// No one, not even an Admin, can destroy one through Guildhall.
	for _, c := range []struct{ who, id string }{{alice, "alice-test"}, {admin, "orphan"}, {admin, "alice-test"}} {
		if r := a.do("POST", "/api/outside-ranges/"+c.id+"/destroy", nil, "Cookie", c.who); r.status/100 == 2 {
			t.Fatalf("destroy %s: %d %v", c.id, r.status, r.body)
		}
	}

	// A launch is refused while alice's own Ludus user holds a role the Blueprint uses.
	bs := a.submitted(admin)
	a.must(200, a.approveBlueprint(admin, bs["kali-desktop"]["id"], "E"))
	a.ludus.SetUserRoles(au, "guildhall_xrdp")
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": bs["kali-desktop"]["id"]}, "Cookie", alice); r.status != 409 ||
		!strings.Contains(r.body["error"].(string), "guildhall_xrdp") {
		t.Fatalf("launch with her own copy of a role: %d %v", r.status, r.body)
	}
	a.ludus.SetUserRoles(au)
	// Guildhall skips the numbers outside Ranges hold, and lists only its own Range among its own.
	id := a.launch(alice, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	if got := a.waitState(alice, id, "deploying")["number"].(float64); got >= float64(n) && got <= float64(n+4) {
		t.Fatalf("launched on number %v, which an outside Range holds", got)
	}
	if got := a.outside(alice); len(got) != 1 {
		t.Fatalf("alice sees %v", got)
	}

	// The Range Lifetime is on and long past: Guildhall's own Range ends, the outside ones stay.
	a.advance(5 * time.Hour)
	eventually(t, "alice's own Range destroyed at the end of its lifetime", func() bool { return len(a.ranges(alice)) == 0 })
	// The runner removes the job after the Range disappears. Only Alice's own job may still be there.
	eventually(t, "the destroy job for Alice's Range ends", func() bool {
		jobs := a.jobs("destroy")
		for _, job := range jobs {
			if job.Target != int64(id) {
				t.Fatalf("queued a destroy for another Range: %d", job.Target)
			}
		}
		return len(jobs) == 0
	})
	// Two more sweeps complete after it, each past every Range's end.
	swept := a.ran("AnyLifetimeEnded")
	eventually(t, "two more sweeps", func() bool { return a.ran("AnyLifetimeEnded") >= swept+2 })
	for _, keep := range []string{"alice-test", "orphan", "theirs", "assigned", "carol-test", au} {
		if _, ok := a.ludus.Ranges()[keep]; !ok {
			t.Fatalf("%s was destroyed", keep)
		}
	}
	for _, c := range a.ludus.Calls() {
		if id := c.Query.Get("rangeID"); c.Method != "GET" && slices.Contains([]string{"alice-test", "orphan", "theirs", "assigned", "carol-test"}, id) {
			t.Fatalf("Guildhall changed a Range it did not make: %v", c)
		}
	}
	// Nor is a destroy of one ever queued.
	if jobs := a.jobs("destroy"); len(jobs) != 0 {
		t.Fatalf("queued %d outside destroys", len(jobs))
	}
}
