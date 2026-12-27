package server_test

import (
	"reflect"
	"testing"
)

func TestHomeListsOnlyTheLearnersClassesAndCountedProgress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	id := a.personID(admin, "learner@example.com")
	morning := a.newClass(admin, "Morning").body["id"]
	lab := a.newClass(admin, "Lab").body["id"]
	a.must(201, a.newClass(admin, "Unrelated"))
	a.must(204, a.joinClass(admin, id, morning))
	a.must(204, a.joinClass(admin, id, lab))
	if got := a.home(learner)["classes"]; !reflect.DeepEqual(got, []any{"Lab", "Morning"}) {
		t.Errorf("own Class names in order: %v", got)
	}
	if got := a.home(other)["classes"]; got != nil {
		t.Fatalf("unexpected Classes for independent learner: %v", got)
	}
	a.approvedKali(admin)
	files := twoUnitCourse()
	files["course.yml"] += "  - {kind: page, key: sheet, title: Reference, page: one.md, sheet: true, move_on: NotApplicable}\n"
	a.privateCourse(admin, "two-units", files)
	a.must(201, a.assign(admin, map[string]any{"kind": "course", "slug": "two-units", "classIds": []any{morning}}))
	check := func(want float64) {
		t.Helper()
		next, ok := a.home(learner)["continue"].(map[string]any)
		if !ok || next["units"] != 2.0 || next["unitsPassed"] != want {
			t.Errorf("want %v of 2 required Units, got %v", want, next)
		}
	}
	check(0)
	a.passOne(learner, "guildhallp2", "two-units")
	check(1)
	a.must(204, a.leaveClass(admin, id, morning))
	if got := a.home(learner)["classes"]; !reflect.DeepEqual(got, []any{"Lab"}) {
		t.Errorf("Class names after leaving: %v", got)
	}
}
