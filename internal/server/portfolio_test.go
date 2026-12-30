package server_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/api"
)

func TestCampaignPortfolioMarking(t *testing.T) {
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	learner := a.addPerson("learner@example.com", false, false)
	outsider := a.addPerson("outsider@example.com", false, false)
	person := a.personID(admin, "learner@example.com")
	other := a.personID(admin, "outsider@example.com")
	a.privateCourse(admin, "first", map[string]string{"course.yml": "title: First\nunits:\n" + quizUnit})
	a.privateCourse(admin, "second", quizCourse("Second"))
	class := a.newClass(instructor, "Portfolio class").body["id"]
	if r := a.joinClass(admin, person, class); r.status != http.StatusNoContent {
		t.Fatalf("join class: %d %v", r.status, r.body)
	}
	colleague := a.addPerson("other-teacher@example.com", false, true)
	second := a.newClass(colleague, "Other class").body["id"]
	if r := a.joinClass(admin, person, second); r.status != 204 {
		t.Fatalf("second class: %d", r.status)
	}
	campaign := map[string]any{
		"kind": "campaign", "title": "A portfolio", "goal": "Explain your work.",
		"courses": []string{"first", "second"}, "classIds": []any{class},
	}
	assignment := a.assign(instructor, campaign)
	if assignment.status != http.StatusCreated {
		t.Fatalf("assign: %d %v", assignment.status, assignment.body)
	}
	id := assignment.body["id"]
	staffPath := fmt.Sprintf("/api/assignments/%v/portfolios/%v", id, person)
	rubricPath := fmt.Sprintf("/api/assignments/%v/rubric", id)
	learnerPath := fmt.Sprintf("/api/learn/campaigns/%v/portfolio", id)
	call := func(want int, cookie, method, path string, body any) map[string]any {
		t.Helper()
		r := a.do(method, path, body, "Cookie", cookie)
		if r.status != want {
			t.Fatalf("%s %s: got %d %v, want %d", method, path, r.status, r.body, want)
		}
		return r.body
	}
	rubric := api.CampaignRubric{
		Instructions: "Describe your work.", PassMark: 50, Gates: []string{"Explained"},
		Sections: []api.RubricSection{{Title: "Portfolio", Weight: 100, Criteria: []api.RubricCriterion{
			{Key: "writeup", Title: "Explanation", Guide: "Show how you reached the conclusion.", Max: 10, Source: "manual"},
			{Key: "quiz", Title: "Quiz", Guide: "Complete the first quiz.", Max: 10, Source: "range", Course: "first", Unit: "check"},
		}}},
	}
	call(403, learner, "GET", rubricPath, nil)
	call(403, learner, "POST", rubricPath, rubric)
	call(403, learner, "GET", staffPath, nil)
	call(403, learner, "POST", staffPath, api.MarkingRequest{})
	if got := call(200, instructor, "GET", rubricPath, nil); got["rubric"] != nil || got["mark"] != nil {
		t.Fatalf("rubric before attaching: %v", got)
	}
	// Teaching this learner in another Class does not grant access to the Campaign.
	call(403, colleague, "GET", rubricPath, nil)
	call(403, colleague, "POST", rubricPath, rubric)
	call(400, instructor, "POST", rubricPath, rubric)
	rubric.Sections[0].Criteria[1].Source = "quiz"
	call(204, instructor, "POST", rubricPath, rubric)
	call(409, instructor, "POST", rubricPath, rubric)
	call(404, outsider, "GET", learnerPath, nil)
	call(404, outsider, "POST", learnerPath, api.PortfolioRequest{Text: "Outsider"})
	call(404, instructor, "GET", fmt.Sprintf("/api/assignments/%v/portfolios/%v", id, other), nil)

	check := func(cookie, path, work string, revision int, feedback string) {
		t.Helper()
		got := call(200, cookie, "GET", path, nil)
		if got["revision"] != float64(revision) || got["text"] != work || got["rubric"] == nil {
			t.Fatalf("portfolio: %v, want revision %d and text %q", got, revision, work)
		}
		mark, _ := got["mark"].(map[string]any)
		if feedback != "" {
			if mark["feedback"] != feedback {
				t.Fatalf("feedback: %v, want %q", mark, feedback)
			}
		} else if cookie == learner && mark != nil {
			t.Fatalf("private mark reached learner: %v", mark)
		} else if mark != nil && mark["feedback"] != "" {
			t.Fatalf("draft was kept after an edit: %v", mark)
		}
	}
	roster := func(cookie string, want any, done float64) {
		t.Helper()
		progress := call(200, cookie, "GET", fmt.Sprintf("/api/classes/%v/progress", class), nil)
		if strings.Contains(fmt.Sprint(progress), "First draft") || strings.Contains(fmt.Sprint(progress), "Private feedback") {
			t.Fatal("Class progress included private portfolio contents")
		}
		for _, member := range progress["members"].([]any) {
			row := member.(map[string]any)
			if row["email"] == "learner@example.com" {
				campaign := row["campaigns"].([]any)[0].(map[string]any)
				if campaign["portfolio"] != want || campaign["stepsDone"] != done {
					t.Fatalf("portfolio %v, want %v with %v Courses done, got %v", campaign["portfolio"], want, done, campaign["stepsDone"])
				}
				return
			}
		}
		t.Fatal("learner missing")
	}
	roster(instructor, nil, 0)
	check(learner, learnerPath, "", 0, "")
	call(400, learner, "POST", learnerPath, map[string]any{"text": "Missing revision"})
	call(400, instructor, "POST", staffPath, map[string]any{"feedback": "Missing revision"})
	review := api.MarkingRequest{Marks: map[string]float64{"writeup": 9}, Gates: []bool{true}, Feedback: "Private feedback", Release: true}
	call(409, instructor, "POST", staffPath, review)
	call(400, learner, "POST", learnerPath, api.PortfolioRequest{Text: "   "})
	call(400, learner, "POST", learnerPath, api.PortfolioRequest{Text: strings.Repeat("界", 32001)})
	call(204, learner, "POST", learnerPath, api.PortfolioRequest{Text: "First draft"})
	call(409, learner, "POST", learnerPath, api.PortfolioRequest{Text: "Old draft"})

	review.Release, review.Revision = false, 1
	call(204, instructor, "POST", staffPath, review)
	roster(instructor, "submitted", 0)
	roster(admin, "submitted", 0)
	roster(colleague, nil, 0)
	check(instructor, staffPath, "First draft", 2, "Private feedback")
	check(learner, learnerPath, "First draft", 2, "")
	history := func() string {
		return fmt.Sprint(call(200, learner, "GET", "/api/learn/history/page?only=portfolio", nil))
	}
	if h := history(); !strings.Contains(h, "found:0") || strings.Contains(h, "Private feedback") {
		t.Fatal(h)
	}
	call(409, instructor, "POST", staffPath, review)
	restore := a.failQuery("commit after SaveCampaignPortfolio", "portfolio commit failed")
	call(500, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 2, Text: "Failed draft"})
	restore()
	check(instructor, staffPath, "First draft", 2, "Private feedback")
	call(204, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 2, Text: "Second draft"})
	check(instructor, staffPath, "Second draft", 3, "")
	if prev, ok := call(200, instructor, "GET", staffPath, nil)["previous"].(map[string]any); !ok || prev["feedback"] != "Private feedback" {
		t.Fatal("lost previous review")
	}
	if got := call(200, learner, "GET", learnerPath, nil); got["previous"] != nil || got["sharedFeedback"] != nil {
		t.Fatal("private draft leaked")
	}

	review.Release, review.Revision, review.Feedback = true, 3, "Released feedback"
	restore = a.failQuery("RecordAuditEvent", "portfolio audit failed")
	call(500, instructor, "POST", staffPath, review)
	restore()
	check(learner, learnerPath, "Second draft", 3, "")
	call(204, instructor, "POST", staffPath, review)
	check(learner, learnerPath, "Second draft", 4, "Released feedback")
	roster(instructor, "released", 0)
	if h := history(); !strings.Contains(h, "found:1") || strings.Contains(h, "Second draft") || strings.Contains(h, "Released feedback") {
		t.Fatal(h)
	}
	detail := fmt.Sprintf("/api/learn/history/page?record=portfolio-%v", id)
	if h := fmt.Sprint(call(200, learner, "GET", detail, nil)); !strings.Contains(h, "Released feedback") || strings.Contains(h, "Second draft") || strings.Contains(h, "Private feedback") {
		t.Fatal(h)
	}
	call(404, outsider, "GET", detail, nil)
	score := func(cookie, path string, complete bool, total float64) {
		t.Helper()
		got := call(200, cookie, "GET", path, nil)
		mark, _ := got["mark"].(map[string]any)
		if mark["complete"] != complete || mark["total"] != total {
			t.Fatalf("mark: %v, want complete=%t with total %v", mark, complete, total)
		}
	}
	score(learner, learnerPath, false, 45)
	a.answerAU(learner, "first", "check", "zqwrong")
	a.answerAU(learner, "first", "check", "zqright")
	score(learner, learnerPath, false, 45)
	score(instructor, staffPath, false, 45)
	repeat := review
	repeat.Revision, repeat.Feedback = 4, "Replacement"
	call(409, instructor, "POST", staffPath, repeat)
	check(learner, learnerPath, "Second draft", 4, "Released feedback")
	score(learner, learnerPath, false, 45)
	call(409, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 4, Text: "Overwrite"})
	audits := a.auditEvents(admin, url.Values{"action": {"campaign.portfolio_release"}})
	if len(audits) != 1 || audits[0]["principal"] != "instructor@example.com" ||
		audits[0]["target"] != fmt.Sprintf("portfolio:%v/person:%v", id, person) ||
		strings.Contains(fmt.Sprint(audits[0]), "Released feedback") {
		t.Fatalf("release audit: %v", audits)
	}
	review.Release, review.Revision = false, 4
	call(204, instructor, "POST", staffPath, review)
	check(learner, learnerPath, "Second draft", 5, "")
	call(404, learner, "GET", detail, nil)
	roster(instructor, "submitted", 1)
	score(instructor, staffPath, true, 95)
	call(204, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 5, Text: "Third draft"})

	campaign["closesOn"] = dayFrom(-1)
	call(204, instructor, "POST", fmt.Sprintf("/api/assignments/%v", id), campaign)
	check(learner, learnerPath, "Third draft", 6, "")
	call(409, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 6, Text: "After close"})
	review.Revision = 6
	review.Feedback = "Revise the time reference."
	review.ShareFeedback = true
	call(204, instructor, "POST", staffPath, review)

	got := call(200, learner, "GET", learnerPath, nil)
	if !strings.Contains(fmt.Sprint(got["sharedFeedback"]), review.Feedback) || got["mark"] != nil || got["previous"] != nil {
		t.Fatal("feedback must share only the explicit note")
	}
	call(403, colleague, "GET", staffPath, nil)
	call(403, colleague, "POST", staffPath, review)
	call(200, admin, "GET", staffPath, nil)
	colleagueID := a.personID(admin, "other-teacher@example.com")
	if r := a.teach(admin, class, colleagueID, true); r.status != 204 {
		t.Fatal("add second reviewer", r.status)
	}
	call(200, colleague, "GET", staffPath, nil)
	roster(colleague, "submitted", 1)
	if r := a.teach(admin, class, colleagueID, false); r.status != 204 {
		t.Fatal("remove second reviewer", r.status)
	}
	call(403, colleague, "GET", staffPath, nil)
	if r := a.joinClass(admin, colleagueID, class); r.status != 204 {
		t.Fatal("join as a learner", r.status)
	}
	roster(colleague, nil, 1)
	// Admins retain staff access to Class progress even while learning in the Class.
	adminID := a.personID(admin, adminEmail)
	if r := a.joinClass(admin, adminID, class); r.status != 204 {
		t.Fatal("enroll admin", r.status)
	}
	roster(admin, nil, 1)
	call(403, admin, "GET", staffPath, nil)
	if r := a.leaveClass(admin, adminID, class); r.status != 204 {
		t.Fatal("unenroll admin", r.status)
	}
	roster(admin, "submitted", 1)
	call(200, colleague, "GET", learnerPath, nil)
	call(403, colleague, "GET", staffPath, nil)
	call(403, colleague, "POST", fmt.Sprintf("/api/assignments/%v/portfolios/%v", id, colleagueID), review)
	if r := a.leaveClass(admin, person, second); r.status != 204 {
		t.Fatalf("leave other class: %d", r.status)
	}
	call(200, learner, "GET", learnerPath, nil)
	if r := a.joinClass(admin, person, second); r.status != 204 {
		t.Fatalf("rejoin other class: %d", r.status)
	}
	if r := a.leaveClass(admin, person, class); r.status != http.StatusNoContent {
		t.Fatalf("leave class: %d %v", r.status, r.body)
	}
	call(404, learner, "GET", learnerPath, nil)
	call(404, learner, "POST", learnerPath, api.PortfolioRequest{Revision: 6, Text: "Former member"})
	call(404, instructor, "GET", staffPath, nil)
	call(404, instructor, "POST", staffPath, review)
	remove := fmt.Sprintf("/api/assignments/%v/delete", id)
	call(409, instructor, "POST", remove, nil)
	impact := call(200, instructor, "GET", fmt.Sprintf("/api/assignments/%v/impact", id), nil)
	if impact["submissions"] != float64(1) {
		t.Fatal("removal missed former member")
	}
	call(204, instructor, "POST", remove+"?review="+impact["review"].(string), nil)
	if n := a.count("SELECT count(*) FROM campaign_portfolios WHERE assignment_id = $1", id); n != 0 {
		t.Fatalf("deleted assignment retained %d portfolios", n)
	}
}
