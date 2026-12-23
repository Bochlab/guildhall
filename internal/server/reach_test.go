package server_test

import (
	"fmt"
	"testing"
)

func (a *app) reach(cookie string, id int64) map[string]any {
	a.t.Helper()
	r := a.do("GET", fmt.Sprintf("/api/courses/%d/reach", id), nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("reach of %d: %d %v", id, r.status, r.body)
	}
	return r.body
}

// Who worked on a version is counted from that version's own Attempts and player launches, never from the Course's
// other versions.
func TestTheReachCountsWorkByVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	first := a.addPerson("trainee@example.com", false, false)
	v1, v2 := a.geoV1Approved(admin, first)
	second := a.addPerson("second@example.com", false, false)
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "second@example.com")}}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	a.playAU(first, "geo", 0, "") // v1 only
	want := func(id int64, worked, assigned float64) {
		t.Helper()
		r := a.reach(admin, id)
		if r["worked"] != worked || r["assigned"] != assigned || r["assignments"] != float64(2) {
			t.Fatalf("reach of %d: %v, want worked %v assigned %v", id, r, worked, assigned)
		}
	}
	want(v1, 1, 2)
	want(v2, 0, 2)
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	want(v2, 0, 2) // approved, nobody has used it yet: the v1 work stays v1's
	a.moved(admin, v2, 0, false)
	a.playAU(second, "geo", 0, "")
	want(v2, 1, 2)
	want(v1, 1, 2)
	if r := a.do("GET", fmt.Sprintf("/api/courses/%d/reach", v2), nil, "Cookie", second); r.status != 403 {
		t.Fatalf("a Trainee read the reach: %d", r.status)
	}
}

// A Range Unit launched and destroyed with no Submit is work on the version it was launched from: it counts there in
// both decisions, never on another version.
func TestARangeLaunchWithoutASubmitCountsOnItsVersion(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	first := a.addPerson("first@example.com", false, false)
	second := a.addPerson("second@example.com", false, false)
	a.approvedKali(admin)
	v1 := int64(a.publicCourse(admin, "one-flag", oneFlagCourse()).(float64))
	launchAndDestroy := func(cookie string) {
		t.Helper()
		rg := a.launchUnit(cookie, "one-flag", "one").body["id"].(float64)
		a.waitState(cookie, rg, "deploying")
		a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(rg)), nil, "Cookie", cookie)
		a.waitGone(cookie, rg)
	}
	launchAndDestroy(first)
	files := oneFlagCourse()
	files["one.md"] = "Find it again.\n"
	a.writeCourse("one-flag", files)
	v2 := int64(a.submitCourse(admin, "one-flag").body["courseId"].(float64))
	worked := func(id int64) any { t.Helper(); return a.reach(admin, id)["worked"] }
	if w1, w2 := worked(v1), worked(v2); w1 != 1.0 || w2 != 0.0 {
		t.Fatalf("before v2 is approved: v1 %v, v2 %v", w1, w2)
	}
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	if w1, w2 := worked(v1), worked(v2); w1 != 1.0 || w2 != 0.0 {
		t.Fatalf("v2 approved, unused: v1 %v, v2 %v", w1, w2)
	}
	launchAndDestroy(second)
	if w1, w2 := worked(v1), worked(v2); w1 != 1.0 || w2 != 1.0 {
		t.Fatalf("after a launch on v2: v1 %v, v2 %v", w1, w2)
	}
}
