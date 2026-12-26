package catalog

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

func TestCampaignMark(t *testing.T) {
	b, err := os.ReadFile("../../courses/goad-rubric.json")
	if err != nil {
		t.Fatal(err)
	}
	var r api.CampaignRubric
	if err = json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	courses := strings.Fields("quay-directory quay-session quay-boundaries quay-evidence quay-recovery quay-board")
	if err := validateRubric(r, courses); err != nil {
		t.Fatal(err)
	}
	in := api.MarkingRequest{Release: true, Feedback: "Explain the evidence.", Marks: map[string]float64{}, Gates: make([]bool, len(r.Gates))}
	for i := range in.Gates {
		in.Gates[i] = true
	}
	auto := map[string]float64{}
	for _, s := range r.Sections {
		for _, c := range s.Criteria {
			if c.Source == "manual" {
				in.Marks[c.Key] = float64(c.Max)
			} else {
				auto[c.Key] = float64(c.Max)
			}
		}
	}
	check := func(total float64, complete, passed bool) {
		t.Helper()
		m, err := markPortfolio(r, in, auto)
		if err != nil || m.Total != total || m.Complete != complete || m.Passed != passed || !m.Released {
			t.Fatalf("result %+v, error %v", m, err)
		}
	}
	check(100, true, true)
	in.Gates[0] = false
	check(100, true, false)
	in.Gates[0] = true
	delete(auto, "handover")
	check(98.25, false, false)
	auto["handover"] = 4
	check(99.65, true, false)
	auto["handover"] = 5
	in.Marks["architecture"] = 0
	in.Marks["evidence"] = 10
	check(91.25, true, true)
	in.Marks["evidence"] = 9.75
	check(91.16, true, false)
	for k, v := range map[string]float64{"unknown": 0, "handover": 5, "architecture": 16, "priorities": -1, "written": math.NaN(), "oral": 1.11} {
		invalid := in
		invalid.Marks = map[string]float64{k: v}
		if _, err := markPortfolio(r, invalid, auto); err == nil {
			t.Errorf("accepted %s=%v", k, v)
		}
	}
	if err := validateRubric(r, courses[1:]); err == nil {
		t.Error("accepted course outside Campaign")
	}
	s := &r.Sections[0]
	s.Criteria = append(s.Criteria, s.Criteria[0])
	if err := validateRubric(r, courses); err == nil {
		t.Error("accepted duplicate")
	}
	s.Criteria[len(s.Criteria)-1].Key = "reused"
	if err := validateRubric(r, courses); err == nil {
		t.Error("double-counted automatic unit")
	}
}
