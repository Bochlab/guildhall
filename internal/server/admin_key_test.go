package server_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// refuseKeyAt makes Ludus stop taking Guildhall's key right as the first call beginning with call arrives, so that call is
// the first it refuses, and reports when it did.
func (a *app) refuseKeyAt(call string) <-chan struct{} {
	refused := make(chan struct{})
	var once sync.Once
	a.ludus.During(func(c string) {
		if fakeludus.Is(c, call) {
			once.Do(func() { a.ludus.DropKey(fakeludus.Key); close(refused) })
		}
	})
	return refused
}

// While Ludus refuses Guildhall's key, as after a new one was made there, no Range is failed for it, whatever Guildhall was
// doing with it: it waits, says so, and goes on once the key is good again.
func TestARefusedAdminKeyFailsNoRange(t *testing.T) {
	t.Parallel()
	for call, state := range map[string]string{
		"GET /api/v2/user/all":            "launching", // before the person's Ludus user is made
		"POST /api/v2/user":               "launching",
		"POST /api/v2/ranges/create":      "launching",
		"PUT /api/v2/ansible/role":        "launching", // the grader
		"PUT /api/v2/range/config":        "launching",
		"POST /api/v2/ranges/assign":      "launching",
		"POST /api/v2/range/deploy":       "launching",
		"GET /api/v2/range":               "deploying",
		"POST /api/v2/snapshots/create":   "snapshotting",
		"POST /api/v2/snapshots/rollback": "resetting",
		"PUT /api/v2/range/poweron":       "resetting",
		"DELETE /api/v2/range/*/vms":      "destroying",
		"DELETE /api/v2/ranges/revoke":    "destroying",
		"DELETE /api/v2/range":            "destroying",
	} {
		t.Run(strings.ReplaceAll(call, "/", " "), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.approvedKali(admin)
			a.publicCourse(admin, "states", stateCourse())
			var id float64
			var refused <-chan struct{}
			var lr fakeludus.Range
			at := func(s string) {
				if s == state {
					refused = a.refuseKeyAt(call)
				}
			}
			waits := func() {
				t.Helper()
				select {
				case <-refused:
				case <-time.After(20 * time.Second):
					t.Fatalf("Guildhall never called %s; its calls: %v", call, a.ludus.Calls())
				}
				eventually(t, "the reason it waits", func() bool {
					return strings.Contains(fmt.Sprint(a.ranges(trainee)[id]["error"]), "does not accept Guildhall's connection")
				})
				a.goesOn() // several more tries
				for _, x := range append(a.jobs("range"), a.jobs("destroy")...) {
					if x.Attempts > 0 || x.Error != "" {
						t.Fatalf("a try was used up: %v", x)
					}
				}
				if r := a.ranges(trainee)[id]; r["state"] != state {
					t.Fatalf("while Ludus refuses the key: %v", r)
				}
				a.ludus.During(nil)
				a.ludus.AddKey(fakeludus.Key, "guildhall", true)
			}
			at("launching")
			id = a.launchUnit(trainee, "states", "one").body["id"].(float64)
			if state == "launching" {
				waits()
			}
			if r := a.waitState(trainee, id, "deploying"); r["error"] != "" {
				t.Fatalf("deploying: %v", r)
			}
			lr = rangeOf(t, a.ludus, "guildhallp2")
			if state == "deploying" {
				at("deploying")
				waits()
				eventually(t, "the reason goes", func() bool { return a.ranges(trainee)[id]["error"] == "" })
			}
			at("snapshotting")
			a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
			if state == "snapshotting" {
				waits()
			}
			if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
				t.Fatalf("deployed: %v", r)
			}
			at("resetting")
			if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/reset", int(id)), nil, "Cookie", trainee); r.status != 202 {
				t.Fatalf("reset: %d %v", r.status, r.body)
			}
			if state == "resetting" {
				waits()
			}
			if r := a.waitState(trainee, id, "deployed"); r["error"] != "" {
				t.Fatalf("deployed again: %v", r)
			}
			at("destroying")
			a.destroyRange(trainee, id)
			if state == "destroying" {
				waits()
			}
			a.waitGone(trainee, id)
			if left := a.ludus.Ranges()[lr.RangeID]; left.RangeID != "" {
				t.Fatalf("left in Ludus: %v", left)
			}
		})
	}
}

// A new admin key entered on the page while a Range deploys carries on with it.
func TestANewAdminKeyCarriesOnWithADeploy(t *testing.T) {
	t.Parallel()
	a, admin := newUnconnectedApp(t)
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	id := a.launch(admin, map[string]any{"blueprintId": a.submitted(admin)["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, id, "deploying")
	a.ludus.DropKey(fakeludus.Key) // Ludus made a new one, which ends the old
	eventually(t, "the reason it waits", func() bool { return a.ranges(admin)[id]["error"] != "" })
	if r := a.ranges(admin)[id]; r["state"] != "deploying" {
		t.Fatalf("a deploy after the key was replaced in Ludus: %v", r)
	}
	a.ludus.AddKey("guildhall.second", "guildhall", true)
	if r := a.connect(admin, a.ludus.URL, "guildhall.second"); r.status != 204 {
		t.Fatalf("the new key: %d %v", r.status, r.body)
	}
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp1").RangeID, "SUCCESS")
	if r := a.waitState(admin, id, "deployed"); r["error"] != "" {
		t.Fatalf("deployed: %v", r)
	}
}

// A person's Ludus user is still deleted when Ludus refused the key for a while, however long that took.
func TestARefusedAdminKeyHoldsUpADeletedLudusUser(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	id, _ := a.deployedKali(trainee, "guildhallp2", a.submitted(admin)["kali-desktop"]["id"])
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	person := a.personID(admin, "trainee@example.com")
	a.do("POST", fmt.Sprintf("/api/people/%v", person), map[string]any{"disabled": true}, "Cookie", admin)
	refused := a.refuseKeyAt("DELETE /api/v2/user")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", person), nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	<-refused
	a.goesOn()
	left := a.jobs("ludus_user")
	if len(left) != 1 {
		t.Fatalf("the jobs: %v", left)
	}
	for _, x := range left {
		if x.Attempts > 0 || x.Error != "" {
			t.Fatalf("a try was used up: %v", x)
		}
	}
	a.ludus.During(nil)
	a.ludus.AddKey(fakeludus.Key, "guildhall", true)
	eventually(t, "the Ludus user gone", func() bool { _, there := a.ludus.User("guildhallp2"); return !there })
}
