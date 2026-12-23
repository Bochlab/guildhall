package catalog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

// A Campaign opens its Courses in order while every Course before reads clear, or through an opening recorded for
// exactly the current versions; counts each Course that reads clear;
// never opens on credit alone; and says why it waits.
func TestCampaignProgressKeepsCreditAndOpeningApart(t *testing.T) {
	ok := func(v int64) stepEvidence { return stepEvidence{ordinary: true, clear: true, version: v} }
	todo := func(v int64) stepEvidence { return stepEvidence{ordinary: true, version: v} }
	opened := func(pos int, prereqs ...int64) campaignOpening { return campaignOpening{pos, prereqs} }
	for _, c := range []struct {
		name     string
		steps    []stepEvidence
		recorded []campaignOpening
		open     string
		done     int
		waiting  string
		record   string
	}{
		{"a fresh member", []stepEvidence{todo(1), todo(2), todo(3)}, nil, "100", 0, "", "[]"},
		{"a late joiner with the first passed", []stepEvidence{ok(1), todo(2), todo(3)}, nil, "110", 1, "", "[{2 [1]}]"},
		{"the second earned out of order", []stepEvidence{todo(1), ok(2), todo(3)}, nil, "100", 1, "", "[]"},
		{"every Course passed", []stepEvidence{ok(1), ok(2), ok(3)}, []campaignOpening{opened(2, 1)}, "111", 3, "", "[{3 [1 2]}]"},
		{"a Course made an Exam is never opened or skipped", []stepEvidence{ok(1), {}, ok(3)}, nil, "100", 2, "Course 2 is no longer an ordinary Course", "[]"},
		{"a retired first Course closes later Courses", []stepEvidence{{retired: true}, ok(2), todo(3)}, []campaignOpening{opened(3, 1, 2)}, "000", 1, "Course 1 was retired", "[]"},
		{"credit on an unchanged version survives replacement of an earlier Course", []stepEvidence{todo(9), ok(2), todo(3)}, []campaignOpening{opened(3, 1, 2)}, "100", 1, "Course 1 has a new version", "[]"},
		{"a retired Course stays required", []stepEvidence{ok(1), {retired: true}}, []campaignOpening{opened(2, 1)}, "10", 1, "Course 2 was retired", "[]"},
		{"a Course replaced after it counted", []stepEvidence{todo(5), todo(2)}, []campaignOpening{opened(2, 1)}, "10", 0, "Course 1 has a new version", "[]"},
		{"a Course never passed has not changed", []stepEvidence{todo(1), todo(2)}, []campaignOpening{opened(2, 1)}, "11", 0, "", "[]"},
	} {
		p := progressOf(c.steps, c.recorded)
		if p.complete != (c.done == len(c.steps) && c.waiting == "") {
			t.Errorf("%s: complete %t", c.name, p.complete)
		}
		open := ""
		for _, o := range p.open {
			open += map[bool]string{true: "1", false: "0"}[o]
		}
		record := fmt.Sprint(p.record)
		if p.record == nil {
			record = "[]"
		}
		if open != c.open || p.done != c.done || (c.waiting == "") != (p.waiting == "") || !strings.Contains(p.waiting, c.waiting) || record != c.record {
			t.Errorf("%s: open %s done %d waiting %q record %s, want open %s done %d waiting %q record %s", c.name, open, p.done, p.waiting, record, c.open, c.done, c.waiting, c.record)
		}
	}
}

func TestNextSkipsWorkGrantedOnlyByCompletedCampaigns(t *testing.T) {
	au, done := 1, false
	courses := []api.LearnCourse{{ID: 4, Slug: "first", Units: []api.LearnUnit{{AU: &au, Satisfied: &done}}}}
	worked := []Work{{CourseID: 4, AU: au}}
	finished := api.MyAssignment{Kind: "campaign", Open: true, Receipt: &api.CampaignReceipt{}, Steps: []api.CampaignStep{{Slug: "first"}}}
	if got := Next(courses, worked, []api.MyAssignment{finished}); got != nil {
		t.Fatalf("Continue on a replacement through a completed Campaign: %v", got)
	}
	other := finished
	other.Receipt = nil
	for _, grant := range []api.MyAssignment{other, {Kind: "course", Slug: "first", Open: true}} {
		if got := Next(courses, worked, []api.MyAssignment{grant, finished}); got == nil || !got.Started {
			t.Fatalf("lost Continue through a separate grant: %v", grant)
		}
	}
}
