package server_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestLearnerViewIsReadOnlyAndOmitsGradingMaterial(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.approvedKali(admin)
	trainee := a.addPerson("reader@example.com", false, false)
	f := draftFiles()
	f["course.yml"] = strings.Replace(f["course.yml"], "title: Basics", "title: Basics\ntags: [active-directory]", 1)
	a.writeCourse("draft", f)
	a.must(200, a.upload(admin, "courses/draft"))
	url := fmt.Sprintf("/api/forge/projects/%d", a.projectID("courses/draft"))
	before := a.counts(admin)
	a.must(403, a.do("GET", url, nil, "Cookie", trainee))
	d := a.must(200, a.do("GET", url, nil, "Cookie", admin))
	view, ok := d["learnerView"].(map[string]any)
	if !ok || view["title"] != "Basics" || view["xp"] != float64(10) || d["livePublic"] != false {
		t.Fatal("expected a private draft with the Rank E lab")
	}
	s, err := js(view)
	if err != nil || !strings.Contains(s, "active-directory") || !strings.Contains(s, "Kali") {
		t.Fatal("the card needs the Course topic and approved Range design")
	}
	for _, private := range []string{"CANARY-preview-flag", "Which letter", "Yes: x", "vm_name", "Leave a file."} {
		if strings.Contains(s, private) {
			t.Fatal("the learner view included a solution, configuration or file body")
		}
	}
	if a.counts(admin) != before {
		t.Fatal("looking at a Course changed learner or Range state")
	}
}
