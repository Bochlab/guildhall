package server_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

type assessedCampaign struct {
	admin, learner, base, submit, review string
	class, person                        any
}

func (a *app) assessedCampaign() assessedCampaign {
	admin := a.adminCookie()
	learner := a.addPersonAs(admin, "writer@example.com", false, false)
	person := a.personID(admin, "writer@example.com")
	a.privateCourse(admin, "first", quizCourse("First"))
	a.privateCourse(admin, "second", quizCourse("Second"))
	class := a.newClass(admin, "Writing").body["id"]
	a.must(204, a.joinClass(admin, person, class))
	r := a.assign(admin, map[string]any{"kind": "campaign", "title": "Writing", "goal": "Explain.", "courses": []string{"first", "second"}, "classIds": []any{class}})
	a.must(201, r)
	id := r.body["id"]
	base := fmt.Sprintf("/api/assignments/%v", id)
	rubric := api.CampaignRubric{Instructions: "Explain.", PassMark: 50, Sections: []api.RubricSection{{Title: "Work", Weight: 100, Criteria: []api.RubricCriterion{{Key: "proof", Title: "Evidence", Guide: "Explain.", Max: 10, Source: "manual"}}}}}
	a.must(204, a.do("POST", base+"/rubric", rubric, "Cookie", admin))
	return assessedCampaign{admin, learner, base, fmt.Sprintf("/api/learn/campaigns/%v/portfolio", id), fmt.Sprintf("%s/portfolios/%v", base, person), class, person}
}

func TestCampaignRemovalRequiresCurrentReview(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	c := a.assessedCampaign()
	impact := c.base + "/impact"
	a.must(403, a.do("GET", impact, nil, "Cookie", c.learner))
	read := func(submissions, feedback, grades int) string {
		t.Helper()
		r := a.do("GET", impact, nil, "Cookie", c.admin)
		a.must(200, r)
		if r.body["submissions"] != float64(submissions) || r.body["feedback"] != float64(feedback) || r.body["grades"] != float64(grades) || strings.Contains(fmt.Sprint(r.body), "private") || r.body["rubric"] != true {
			t.Fatalf("unexpected impact %v", r.body)
		}
		return r.body["review"].(string)
	}
	remove := func(cookie, token string, want int) {
		t.Helper()
		a.must(want, a.do("POST", c.base+"/delete?review="+token, nil, "Cookie", cookie))
	}
	empty := read(0, 0, 0)
	a.must(204, a.do("POST", c.submit, api.PortfolioRequest{Text: "private text"}, "Cookie", c.learner))
	remove(c.admin, empty, 409)
	submitted := read(1, 0, 0)
	m := api.MarkingRequest{Revision: 1, Marks: map[string]float64{"proof": 8}, Feedback: "private feedback"}
	a.must(204, a.do("POST", c.review, m, "Cookie", c.admin))
	remove(c.admin, submitted, 409)
	draft := read(1, 1, 0)
	m.Revision = 2
	m.Feedback = "private revision"
	held, release := a.holdQuery("SaveCampaignPortfolio")
	defer release()
	marking, deleting := make(chan resp, 1), make(chan resp, 1)
	go func() { marking <- a.do("POST", c.review, m, "Cookie", c.admin) }()
	a.awaitHold(held, marking)
	waiting := a.queries.waitingHTTP.Load()
	go func() { deleting <- a.do("POST", c.base+"/delete?review="+draft, nil, "Cookie", c.admin) }()
	a.waitsForWriter(waiting, deleting)
	release()
	a.must(204, <-marking)
	a.must(409, <-deleting)
	m.Revision = 3
	m.Release = true
	a.must(204, a.do("POST", c.review, m, "Cookie", c.admin))
	a.must(204, a.leaveClass(c.admin, c.person, c.class))
	token := read(1, 1, 1)
	restore := a.failQuery("RemovalPortfolios", "cannot read assessment")
	a.must(500, a.do("GET", impact, nil, "Cookie", c.admin))
	remove(c.admin, token, 500)
	restore()
	remove(c.learner, token, 403)
	remove(c.admin, "", 409)
	remove(c.admin, token, 204)
}
