package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// advance moves Guildhall's clock on, so a test does not wait real time.
func (a *app) advance(d time.Duration) { a.offset.Add(int64(d)) }

func endsAt(t *testing.T, r map[string]any) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, r["endsAt"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestARangeIsWarnedExtendedAndDestroyedAtTheEndOfItsLifetime(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	test := a.testDeploy(admin, bs["ad-basic"]["id"])
	if r := a.approveBlueprint(admin, bs["ad-basic"]["id"], "C"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(test)), nil, "Cookie", admin)
	a.waitGone(admin, test)
	owner := a.addPerson("trainee@example.com", false, false)
	id := a.launch(owner, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64)
	a.waitState(owner, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(owner, id, "deployed")

	// Range Lifetime is off on a fresh install. Turned on long after the launch,
	// it gives the Range a full lifetime from then rather than destroying it at once.
	a.advance(100 * time.Hour)
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 0, "rangeLifetimeOn": true}); r.status != 400 {
		t.Fatalf("a lifetime of 0: %d %v", r.status, r.body)
	}
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 4, "rangeExtension": false, "rangeLifetimeOn": true}); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	a.rounds(lifetimeSweep)
	r := a.ranges(owner)[id]
	end := endsAt(t, r)
	if d := end.Sub(time.Now().Add(100 * time.Hour)); r["state"] != "deployed" || d < 4*time.Hour-time.Minute || d > 4*time.Hour || r["warning"] != false || r["extended"] != false {
		t.Fatalf("after turning Range Lifetime on: ends in %v, %v", d, r)
	}

	// One hour before the end the owner is warned, and the warning reaches the live list.
	list := a.follow("/api/ranges", owner)
	a.advance(3*time.Hour + time.Second)
	a.adminLogin() // any write makes the stream look, and without one it does within the minute
	waitEvent(t, list, `"warning":true`)

	extend := fmt.Sprintf("/api/ranges/%d/extend", int(id))
	if r := a.do("POST", extend, nil, "Cookie", a.addPerson("other@example.com", false, false)); r.status != 404 {
		t.Fatalf("someone else extends: %d", r.status)
	}
	// An Admin may turn Range extension off, and then no Range is extended.
	if r := a.do("POST", extend, nil, "Cookie", owner); r.status != 409 || !strings.Contains(r.body["error"].(string), "turned off") {
		t.Fatalf("extend while extension is off: %d %v", r.status, r.body)
	}
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "serverBudgetGB": 1000, "maxDeploys": 3, "rangeLifetimeHours": 4, "rangeExtension": true, "rangeLifetimeOn": true}); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	if r := a.do("POST", extend, nil, "Cookie", owner); r.status != 200 || r.body["extended"] != true || r.body["warning"] != false ||
		!endsAt(t, r.body).Equal(end.Add(4*time.Hour)) {
		t.Fatalf("extend: %d %v", r.status, r.body)
	}
	if r := a.do("POST", extend, nil, "Cookie", owner); r.status != 409 {
		t.Fatalf("a second extension: %d %v", r.status, r.body)
	}

	// The timer is in Guildhall's records, so it survives a restart.
	a.start()
	a.advance(4 * time.Hour)
	if a.ranges(owner)[id]["state"] != "deployed" {
		t.Fatal("destroyed before the extended end")
	}
	// It is in its last hour again, so it is extended again, and once more only in the next last hour.
	if r := a.do("POST", extend, nil, "Cookie", owner); r.status != 200 || !endsAt(t, r.body).Equal(end.Add(8*time.Hour)) {
		t.Fatalf("extend again in the last hour: %d %v", r.status, r.body)
	}
	if r := a.do("POST", extend, nil, "Cookie", owner); r.status != 409 || !strings.Contains(r.body["error"].(string), "last hour") {
		t.Fatalf("extend again with hours left: %d %v", r.status, r.body)
	}
	a.advance(4 * time.Hour)
	if a.ranges(owner)[id]["state"] != "deployed" {
		t.Fatal("destroyed before the end it was extended to again")
	}
	before := len(a.ludus.Calls())
	lr := rangeOf(t, a.ludus, "guildhallp2")
	a.advance(time.Hour)
	a.waitGone(owner, id)
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"DELETE /range/" + lr.RangeID + "/vms", "DELETE /ranges/revoke/guildhall/" + lr.RangeID, "DELETE /range"}) {
		t.Fatalf("destroy calls: %v", got)
	}
	acts := a.auditActions()
	for _, want := range []string{"range.extend", "range.lifetime_ended", "range.destroyed"} {
		if !slices.Contains(acts, want) {
			t.Fatalf("no audit line %s in %v", want, acts)
		}
	}
}
