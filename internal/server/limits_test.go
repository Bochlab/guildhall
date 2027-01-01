package server_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func (a *app) setSettings(cookie string, s map[string]any) resp {
	a.t.Helper()
	return a.do("POST", "/api/settings", s, "Cookie", cookie)
}

func TestLimitsAreOffUntilAnAdminTurnsThemOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	kali := a.publishedDesign(admin, "kali-desktop")["id"]
	r := a.do("GET", "/api/settings", nil, "Cookie", admin)
	if !reflect.DeepEqual(r.body, map[string]any{"rangeLimit": 2.0, "serverBudgetGB": 0.0, "maxDeploys": 3.0, "rangeLifetimeHours": 24.0, "rangeExtension": true,
		"rangeLimitOn": false, "serverBudgetOn": false, "maxDeploysOn": false, "rangeLifetimeOn": false, "trackOutsideRanges": false, "secondPerson": false, "forgeLimitGB": 3.0, "forgeLimitOn": true, "instructorKeys": false, "watchersShown": true}) {
		t.Fatalf("default settings: %d %v", r.status, r.body)
	}
	if _, states := a.link(admin); states["Server Budget"] != "ok" {
		t.Fatalf("checklist with the budget off: %v", states)
	}
	// One person on their own server launches at once, with no limit and no end.
	if rg := a.launch(admin, map[string]any{"blueprintId": kali}); rg["state"] != "launching" {
		t.Fatalf("a launch with the limits off waits: %v", rg)
	}
	a.launch(admin, map[string]any{"blueprintId": kali})
	for _, rg := range a.ranges(admin) {
		if _, ok := rg["endsAt"]; ok || rg["warning"] != false {
			t.Fatalf("a Range with Range Lifetime off: %v", rg)
		}
	}
	if u := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"].(map[string]any); u["rangeLimit"] != 0.0 || u["serverBudgetGB"] != 0.0 || u["rangesUsed"] != 3.0 {
		t.Fatalf("status strip with limits off: %v", u)
	}

	// Only Admins see or change settings, and nonsense is refused.
	trainee := a.addPerson("trainee@example.com", false, false)
	if r := a.do("GET", "/api/settings", nil, "Cookie", trainee); r.status != 403 {
		t.Fatalf("Trainee reads settings: %d", r.status)
	}
	if r := a.setSettings(trainee, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24}); r.status != 403 {
		t.Fatalf("Trainee changes settings: %d", r.status)
	}
	for _, bad := range []map[string]any{
		{"rangeLimit": 0, "maxDeploys": 3, "rangeLifetimeHours": 24},
		{"rangeLimit": 2, "maxDeploys": 0, "rangeLifetimeHours": 24},
		{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 0},
		{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24, "serverBudgetOn": true},    // on, with no budget
		{"rangeLimit": 2, "serverBudgetGB": 1 << 32, "maxDeploys": 3, "rangeLifetimeHours": 24}, // would wrap to 0 in the database's int
	} {
		if r := a.setSettings(admin, bad); r.status != 400 {
			t.Fatalf("settings %v: %d %v", bad, r.status, r.body)
		}
	}

	on := map[string]any{"rangeLimit": 4, "serverBudgetGB": 64, "maxDeploys": 5, "rangeLifetimeHours": 12, "rangeExtension": false,
		"rangeLimitOn": true, "serverBudgetOn": true, "maxDeploysOn": true, "rangeLifetimeOn": true}
	if r := a.setSettings(admin, on); r.status != 204 {
		t.Fatalf("set settings: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/settings", nil, "Cookie", admin); !reflect.DeepEqual(r.body, map[string]any{"rangeLimit": 4.0, "serverBudgetGB": 64.0, "maxDeploys": 5.0,
		"rangeLifetimeHours": 12.0, "rangeExtension": false, "rangeLimitOn": true, "serverBudgetOn": true, "maxDeploysOn": true, "rangeLifetimeOn": true,
		"trackOutsideRanges": false, "secondPerson": false, "forgeLimitGB": 3.0, "forgeLimitOn": true, "instructorKeys": false, "watchersShown": true}) {
		t.Fatalf("settings after a change: %v", r.body)
	}
	if l, _ := a.link(admin); !strings.Contains(fmt.Sprint(l["checks"]), "Ranges may use 64 GB of RAM.") {
		t.Fatalf("checklist with the budget on: %v", l["checks"])
	}
	if acts := a.auditActions(); !strings.Contains(strings.Join(acts, " "), "settings.change") {
		t.Fatalf("no audit line for the settings change: %v", acts)
	}
}

// limitsOn turns every limit on with these numbers, as an Admin of a shared server does.
func limitsOn(rangeLimit, budgetGB, maxDeploys any) map[string]any {
	return map[string]any{"rangeLimit": rangeLimit, "serverBudgetGB": budgetGB, "maxDeploys": maxDeploys, "rangeLifetimeHours": 24, "rangeExtension": true,
		"rangeLimitOn": true, "serverBudgetOn": true, "maxDeploysOn": true}
}

func TestLaunchesPastTheRangeLimitAreRefusedAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	kali, ad := bs["kali-desktop"], bs["ad-basic"]
	k := kali["ramGB"].(float64)
	if r := a.setSettings(admin, limitsOn(1, 1000, 3)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}

	id := a.launch(admin, map[string]any{"blueprintId": kali["id"]})["id"].(float64)
	a.waitState(admin, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp1").RangeID, "ERROR")
	a.waitState(admin, id, "failed")

	// A failed Range still counts, and Admins get no exemption.
	r := a.tryLaunch(admin, map[string]any{"blueprintId": ad["id"]})
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "1 of your 1 Ranges") || !strings.Contains(msg, kali["name"].(string)) {
		t.Fatalf("launch past the Range Limit: %d %v", r.status, r.body)
	}
	if len(a.ranges(admin)) != 1 {
		t.Fatal("a refused launch left a Range")
	}

	// The status strip: server RAM out of the budget, and each person's own Ranges.
	if s := a.do("GET", "/api/status", nil, "Cookie", admin).body["usage"]; !reflect.DeepEqual(s, map[string]any{"ramUsedGB": k, "serverBudgetGB": 1000.0, "rangesUsed": 1.0, "rangeLimit": 1.0, "rangeExtension": false, "rangeLifetimeHours": 0.0, "outsideTracked": false}) {
		t.Fatalf("admin's status strip: %v", s)
	}

	// Destroying frees the slot.
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", admin)
	a.waitGone(admin, id)
	a.launch(admin, map[string]any{"blueprintId": ad["id"]})
}

// position returns where a waiting Range stands in the Launch Queue, 0 when it is not waiting.
func position(rg map[string]any) float64 { p, _ := rg["position"].(float64); return p }

func TestLaunchesPastTheServerBudgetWaitInTheLaunchQueue(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	kali, ad := bs["kali-desktop"], bs["ad-basic"]
	for _, b := range []map[string]any{kali, ad} { // so that anyone may launch them
		id := a.testDeploy(admin, b["id"])
		if r := a.approveBlueprint(admin, b["id"], "E"); r.status != 200 {
			t.Fatalf("approve %v: %d %v", b["name"], r.status, r.body)
		}
		a.installAll(admin)
		a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", admin)
		a.waitGone(admin, id)
	}
	k, d := kali["ramGB"].(float64), ad["ramGB"].(float64)
	// Room for two kali-desktop or one ad-basic, but not ad-basic beside kali-desktop.
	budget := d + k - 1
	if 2*k > budget || d > budget {
		t.Fatalf("the starter's RAM no longer suits this test: kali %g, ad %g", k, d)
	}
	if r := a.setSettings(admin, limitsOn(2, budget, 10)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	launch := func(cookie string, b map[string]any) map[string]any {
		return a.launch(cookie, map[string]any{"blueprintId": b["id"]})
	}

	// kali-desktop in use: ad-basic does not fit and waits; kali-desktop behind it fits and starts.
	first := launch(admin, kali)
	if first["state"] != "launching" || position(first) != 0 {
		t.Fatalf("a launch that fits: %v", first)
	}
	a.waitState(admin, first["id"].(float64), "deploying")
	waiting := launch(instructor, ad)
	if waiting["state"] != "queued" || position(waiting) != 1 {
		t.Fatalf("a launch over the Server Budget: %v", waiting)
	}
	small := launch(trainee, kali)
	if small["state"] != "launching" {
		t.Fatalf("a launch that fits behind one that does not: %v", small)
	}
	second := launch(trainee, ad)
	if second["state"] != "queued" || position(second) != 2 {
		t.Fatalf("a second waiting launch: %v", second)
	}
	a.waitState(trainee, small["id"].(float64), "deploying")

	// A waiting Range counts toward its owner's Range Limit, not the server's RAM, and nothing of it is in Ludus.
	r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": kali["id"]}, "Cookie", trainee)
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, "2 of your 2 Ranges") {
		t.Fatalf("launch past the Range Limit with one waiting: %d %v", r.status, r.body)
	}
	if u := a.do("GET", "/api/status", nil, "Cookie", instructor).body["usage"].(map[string]any); u["rangesUsed"] != 1.0 || u["ramUsedGB"] != 2*k {
		t.Fatalf("the status strip with a launch waiting: %v", u)
	}
	if n := len(a.ludus.Ranges()); n != 2 {
		t.Fatalf("Ludus holds %d Ranges, want only the 2 started", n)
	}
	// Admins see everyone's waiting launches; a Trainee sees only their own, with its place in the whole line.
	all := a.ranges(admin)
	if len(all) != 4 || position(all[waiting["id"].(float64)]) != 1 || position(all[second["id"].(float64)]) != 2 {
		t.Fatalf("the Admin's Ranges page: %v", all)
	}
	if mine := a.ranges(trainee); len(mine) != 2 || position(mine[second["id"].(float64)]) != 2 {
		t.Fatalf("the Trainee's Ranges page: %v", mine)
	}

	// Leaving the line takes nothing from Ludus.
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", second["id"]), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("cancel a waiting launch: %d %v", r.status, r.body)
	}
	a.waitGone(trainee, second["id"].(float64))

	// Destroying the two kali-desktop Ranges makes room, and the waiting launch starts with nobody acting.
	for id, rg := range a.ludus.Ranges() {
		if rg.RangeState == "DEPLOYING" {
			a.ludus.FinishDeploy(id, "SUCCESS")
		}
	}
	for _, x := range []struct {
		cookie string
		id     any
	}{{admin, first["id"]}, {trainee, small["id"]}} {
		a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", x.id), nil, "Cookie", x.cookie)
		if x.id == first["id"] {
			a.waitGone(admin, first["id"].(float64))
			if got := a.ranges(admin)[waiting["id"].(float64)]["state"]; got != "queued" {
				t.Fatalf("the waiting launch with one kali-desktop still in use: %v", got)
			}
		}
		a.waitGone(x.cookie, x.id.(float64))
	}
	started := a.waitState(instructor, waiting["id"].(float64), "deploying")
	if position(started) != 0 {
		t.Fatalf("a started Range: %v", started)
	}

	// Raising the budget starts a waiting launch too.
	later := launch(trainee, ad)
	if later["state"] != "queued" || position(later) != 1 {
		t.Fatalf("a launch with the budget full: %v", later)
	}
	if r := a.setSettings(admin, limitsOn(2, 2*d, 10)); r.status != 204 {
		t.Fatalf("raise the budget: %d %v", r.status, r.body)
	}
	a.waitState(trainee, later["id"].(float64), "deploying")

	// Lowered below what a waiting launch needs, the budget leaves it waiting, saying why.
	stuck := launch(admin, ad)
	if stuck["state"] != "queued" {
		t.Fatalf("a launch with the budget full: %v", stuck)
	}
	if r := a.setSettings(admin, limitsOn(2, d-1, 10)); r.status != 204 {
		t.Fatalf("lower the budget: %d %v", r.status, r.body)
	}
	eventually(t, "a waiting launch says it can never fit", func() bool {
		rg := a.ranges(admin)[stuck["id"].(float64)]
		msg, _ := rg["error"].(string)
		return rg["state"] == "queued" && strings.Contains(msg, "more than the whole Server Budget")
	})

	// A launch that could never fit is refused at once rather than waiting for ever.
	r = a.tryLaunch(admin, map[string]any{"blueprintId": ad["id"]})
	if msg, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(msg, fmt.Sprintf("needs %g GB", d)) || !strings.Contains(msg, fmt.Sprintf("%g GB", d-1)) {
		t.Fatalf("a launch bigger than the whole budget: %d %v", r.status, r.body)
	}
}

func TestRangeUnitLaunchesAndTestDeploysWaitInTheLaunchQueueToo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	id := a.approvedCourse(admin)
	a.setVisibility(admin, id, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	for rid := range a.ranges(admin) { // the test deploy that approved kali-desktop
		a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(rid)), nil, "Cookie", admin)
		a.waitGone(admin, rid)
	}
	ad := a.submitted(admin)["ad-basic"]
	if r := a.setSettings(admin, limitsOn(2, ad["ramGB"], 10)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	// A test deploy of ad-basic fills the budget; a Range Unit and another test deploy wait behind it.
	if first := a.launch(admin, map[string]any{"blueprintId": ad["id"]}); first["state"] != "launching" {
		t.Fatalf("a test deploy that fits: %v", first)
	}
	r := a.launchUnit(trainee, "good", "one")
	if r.status != 202 || r.body["state"] != "queued" || position(r.body) != 1 {
		t.Fatalf("a Range Unit launch with the budget full: %d %v", r.status, r.body)
	}
	test := a.launch(admin, map[string]any{"blueprintId": ad["id"]})
	if test["state"] != "queued" || position(test) != 2 {
		t.Fatalf("a test deploy with the budget full: %v", test)
	}
	// With the limits off nothing waits, those already in line included.
	if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24}); r.status != 204 {
		t.Fatalf("turn the limits off: %d %v", r.status, r.body)
	}
	a.waitState(trainee, r.body["id"].(float64), "deploying")
	a.waitState(admin, test["id"].(float64), "deploying")
}
