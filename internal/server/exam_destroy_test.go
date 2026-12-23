package server_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// An Exam taker cannot take back a Submit that waits by destroying the Range: they are asked first, and then it counts
// as used. An ordinary Submit costs nothing, so nobody is asked (TestASubmitWhoseRangeGoesIsNeverAFailedOne).
func TestDestroyingARangeUsesUpItsOwnersWaitingExamSubmit(t *testing.T) {
	t.Parallel()
	w := waitingSubmit(t, true)
	path := fmt.Sprintf("/api/ranges/%d/destroy", int(w.id))
	for _, body := range []any{nil, map[string]any{}, map[string]any{"useSubmit": false}} {
		r := w.do("POST", path, body, "Cookie", w.trainee)
		if r.status != 409 || r.body["code"] != "submit_waits" || !strings.Contains(errText(r), "counts as used") {
			t.Fatalf("destroy without a word on the Submit: %d %v", r.status, r.body)
		}
	}
	if r := w.ranges(w.trainee)[w.id]; r["state"] != "deployed" || w.staff()["gradedAt"] != nil {
		t.Fatalf("after the question: %v, %v", r, w.staff())
	}
	if u := w.examUnit(w.trainee, "one"); u["submitsUsed"] != 1.0 {
		t.Fatalf("the unit while its Submit waits: %v", u)
	}

	if r := w.do("POST", path, map[string]any{"useSubmit": true}, "Cookie", w.trainee); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	at := w.staff()
	if at["gradedAt"] == nil || at["givenBack"] == true || at["passed"] != false || at["points"] != 0.0 || !strings.Contains(fmt.Sprint(at["note"]), "counts as used") {
		t.Fatalf("the Submit once its owner destroyed the Range: %v", at)
	}
	w.tunnelBack()
	w.waitGone(w.trainee, w.id)
	if now := w.staff(); now["gradedAt"] != at["gradedAt"] {
		t.Fatalf("graded again: %v", now)
	}
	if u := w.examUnit(w.trainee, "one"); u["submitsUsed"] != 1.0 || u["blocked"] == nil {
		t.Fatalf("the unit after: %v", u)
	}
	if acts := actions(w.rangeAudit(w.admin, w.id)); slices.Contains(acts, "range.destroy_failed") {
		t.Fatalf("the question reads as a failure: %v", acts)
	}
}
