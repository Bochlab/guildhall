package server_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// asking has everybody given ask Ludus for its version again and again, as Guildhall's own user, until stop.
func (a *app) asking(cookies ...string) (stop func()) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	for _, cookie := range cookies {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				case <-time.After(3 * time.Millisecond):
					a.do("GET", "/api/status", nil, "Cookie", cookie)
				}
			}
		})
	}
	stop = sync.OnceFunc(func() { close(done); wg.Wait() })
	a.t.Cleanup(stop)
	return stop
}

// manySeats runs a Simulation with n participants until all their Ranges are deployed, and returns its path and their logins.
func (a *app) manySeats(admin string, n int) (path string, people []string) {
	a.t.Helper()
	first := a.practicePair(admin, admin, new(string), new(string))
	_, sims := a.list(admin, "/api/teach/simulations")
	var ids []any
	for i := range n {
		email := fmt.Sprintf("seat%d@example.com", i)
		people = append(people, a.addPerson(email, false, false))
		ids = append(ids, a.personID(admin, email))
	}
	a.must(200, a.do("POST", first+"end", nil, "Cookie", admin))
	for id := range a.ranges(admin) { // the one that tested the Range design
		a.destroyRange(admin, id)
		a.waitGone(admin, id)
	}
	sim := a.must(200, a.do("POST", "/api/teach/simulations", map[string]any{"name": "Many", "startsAt": time.Now().Add(time.Hour), "scenarioId": sims[0]["scenarioId"], "people": ids}, "Cookie", admin))
	path = fmt.Sprintf("/api/teach/simulations/%v/", sim["id"])
	_, sims = a.list(admin, "/api/teach/simulations")
	i := slices.IndexFunc(sims, func(x map[string]any) bool { return x["id"] == sim["id"] })
	a.must(200, a.do("POST", path+"launch", map[string]any{"review": sims[i]["review"]}, "Cookie", admin))
	eventually(a.t, "every Range deploys", func() bool {
		ready := 0
		for id, r := range a.ludus.Ranges() {
			if r.RangeState == "DEPLOYING" {
				a.ludus.FinishDeploy(id, "SUCCESS")
			}
		}
		for _, r := range a.ranges(admin) {
			if r["state"] == "deployed" {
				ready++
			}
		}
		return ready == n
	})
	return path, people
}

// Ludus saves the whole record of a user with each call. While pages and participants go on asking, many launches at once
// lose no access that Guildhall's user was given, and many Ranges that end at once leave none that is gone in anybody's
// record: Ludus would answer 500 to all they ask from then on.
func TestLudusStillAnswersAfterManyRangesEndAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.ludus.SlowSaves(5 * time.Millisecond)
	stop := a.asking(admin, admin, admin)
	path, people := a.manySeats(admin, 5)
	for id, r := range a.ludus.Ranges() {
		if strings.HasPrefix(r.Owner, "guildhallp") && !slices.Equal(r.Grants, []string{"guildhall"}) {
			t.Errorf("who has access to %s of %s: %v", id, r.Owner, r.Grants)
		}
	}
	a.asking(people...)
	a.must(200, a.do("POST", path+"end", nil, "Cookie", admin))
	for end := time.Now().Add(within); len(a.ranges(admin)) > 0 && time.Now().Before(end) && len(a.ludus.StaleUsers()) == 0; {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	if s := a.ludus.StaleUsers(); len(s) > 0 {
		t.Fatalf("Ludus refuses all that %v ask from now on", s)
	}
	if left := a.ranges(admin); len(left) > 0 {
		t.Fatalf("Ranges left: %v", left)
	}
	if st := a.must(200, a.do("GET", "/api/status", nil, "Cookie", admin)); st["ludusVersion"] == "" {
		t.Fatalf("Ludus no longer answers: %v", st)
	}
}

// Before Ludus deletes a Range, its VMs are gone and Guildhall's own user has no access to it any more: then the delete
// changes nothing in the record that every other call of Guildhall saves. When Ludus does not take the access away, the
// delete runs alone instead.
func TestARangeIsDeletedOnlyOnceGuildhallsUserNoLongerHasIt(t *testing.T) {
	t.Parallel()
	for _, refused := range []bool{false, true} {
		t.Run(fmt.Sprint("refused=", refused), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			id, lr := a.deployedKali(admin, "guildhallp1", a.submitted(admin)["kali-desktop"]["id"])
			if got := a.ludus.Ranges()[lr].Grants; !slices.Equal(got, []string{"guildhall"}) {
				t.Fatalf("while it runs: %v", got)
			}
			if refused {
				a.ludus.FailTimes("DELETE", "/api/v2/ranges/revoke/guildhall/"+lr, "", 100)
			}
			a.ludus.SlowSaves(5 * time.Millisecond)
			var mu sync.Mutex
			var order []string
			var beside []string // what Ludus was asked as Guildhall's user while it deleted
			deleting := false
			a.ludus.During(func(call string) {
				mu.Lock()
				defer mu.Unlock()
				switch call {
				case "DELETE /api/v2/range/" + lr + "/vms", "DELETE /api/v2/ranges/revoke/guildhall/" + lr:
					order = append(order, strings.Fields(call)[1])
				case "DELETE /api/v2/range":
					deleting = true
					now := a.ludus.Ranges()[lr]
					order = append(order, fmt.Sprintf("delete vms=%d grants=%v", len(now.VMs), now.Grants))
				case "GET /api/v2/":
					if deleting {
						beside = append(beside, call)
					}
				}
			})
			a.destroyRange(admin, id)
			a.waitGone(admin, id)
			want := []string{"/api/v2/range/" + lr + "/vms", "/api/v2/ranges/revoke/guildhall/" + lr, "delete vms=0 grants=[]"}
			if refused {
				want[2] = "delete vms=0 grants=[guildhall]"
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(order, want) {
				t.Errorf("calls %q, want %q", order, want)
			}
			if s := a.ludus.StaleUsers(); len(s) > 0 {
				t.Errorf("Ludus refuses all that %v ask, beside %v", s, beside)
			}
		})
	}
}

// Removing VMs takes Ludus minutes. Meanwhile Guildhall's pages still ask it, and another person's Range still answers.
func TestASlowRemovalHoldsUpNobodyElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	first, second := a.addPerson("first@example.com", false, false), a.addPerson("second@example.com", false, false)
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	id, lr := a.deployedKali(first, "guildhallp2", kali)
	other, _ := a.deployedKali(second, "guildhallp3", kali)
	reached, release := a.ludus.HoldRequest("DELETE", "/api/v2/range/"+lr+"/vms")
	defer release()
	a.destroyRange(first, id)
	<-reached
	from := time.Now()
	if st := a.must(200, a.do("GET", "/api/status", nil, "Cookie", second)); st["ludusVersion"] == "" {
		t.Errorf("Ludus did not answer: %v", st)
	}
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/power", other), map[string]any{"on": true}, "Cookie", second); r.status/100 != 2 {
		t.Errorf("power: %d %v", r.status, r.body)
	}
	if took := time.Since(from); took > 2*time.Second {
		t.Errorf("held up for %s", took)
	}
	release()
	a.waitGone(first, id)
}

// A record that names a Range that is gone stops every call of that user. Health names it, a Range that needs one of those
// calls waits instead of failing, and all goes on once the record was repaired.
func TestHealthNamesARecordThatStopsLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	kali := a.submitted(admin)["kali-desktop"]["id"]
	row := func() map[string]any {
		t.Helper()
		for _, x := range a.must(200, a.do("GET", "/api/health", nil, "Cookie", admin))["services"].([]any) {
			if x := x.(map[string]any); x["name"] == "Ludus" {
				return x
			}
		}
		t.Fatal("no row Ludus")
		return nil
	}
	a.ludus.Stale("guildhall")
	got := row()
	if got["state"] != "down" || got["value"] != "stale record" || !strings.Contains(fmt.Sprint(got["detail"]), "guildhall") || !strings.Contains(fmt.Sprint(got["recovery"]), "Ludus server") {
		t.Errorf("Health: %v", got)
	}
	id := a.launch(admin, map[string]any{"blueprintId": kali})["id"].(float64)
	eventually(t, "the Range says that it waits", func() bool { return a.ranges(admin)[id]["error"] != "" })
	if r := a.ranges(admin)[id]; r["state"] != "launching" {
		t.Errorf("it did not wait: %v", r)
	}
	a.ludus.Repair()
	a.waitState(admin, id, "deploying")
	if got := row(); got["state"] != "ok" {
		t.Errorf("after the repair: %v", got)
	}
	a.ludus.Stale("guildhallp1") // a person's user: Guildhall works, and nothing of that person's
	eventually(t, "Health names the person's Ludus user", func() bool {
		got := row()
		return got["state"] == "degraded" && strings.Contains(fmt.Sprint(got["detail"]), "guildhallp1")
	})
	a.ludus.Repair()
	eventually(t, "Health is well again", func() bool { return row()["state"] == "ok" })
}
