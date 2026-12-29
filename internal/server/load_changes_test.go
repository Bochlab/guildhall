package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
)

const loadRounds = 4

func loadEmail(i int) string { return fmt.Sprintf("p%03d@example.com", i) }

// Each round has distinct authors for a new submission and a release of
// previously submitted work. The last learner joins and leaves on alternate rounds.
type loadCampaign struct {
	class, extra      any
	learner, progress string
	reviews           []string
}

func (a *app) loadCampaign(admin, teacher string, learners []string) loadCampaign {
	c := loadCampaign{class: a.newClass(teacher, "Portfolio class").body["id"], extra: a.personID(admin, loadEmail(2*loadRounds))}
	c.progress = fmt.Sprintf("/api/classes/%v/progress", c.class)
	var people []any
	for i := range 2 * loadRounds {
		person := a.personID(admin, loadEmail(i))
		if r := a.joinClass(admin, person, c.class); r.status != 204 {
			a.t.Fatalf("portfolio roster: %d", r.status)
		}
		people = append(people, person)
	}
	assignment := a.assign(teacher, map[string]any{"kind": "campaign", "title": "Writing", "goal": "Explain your work.", "courses": []string{"course-0", "course-1"}, "classIds": []any{c.class}})
	if assignment.status != 201 {
		a.t.Fatalf("campaign: %d %v", assignment.status, assignment.body)
	}
	id := assignment.body["id"]
	rubric := api.CampaignRubric{Instructions: "Describe your work.", PassMark: 50, Sections: []api.RubricSection{{Title: "Portfolio", Weight: 100, Criteria: []api.RubricCriterion{{Key: "proof", Title: "Evidence", Guide: "Explain your conclusion.", Max: 10, Source: "manual"}}}}}
	if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/rubric", id), rubric, "Cookie", teacher); r.status != 204 {
		a.t.Fatalf("rubric: %d %v", r.status, r.body)
	}
	c.learner = fmt.Sprintf("/api/learn/campaigns/%v/portfolio", id)
	for i, person := range people[loadRounds:] {
		c.reviews = append(c.reviews, fmt.Sprintf("/api/assignments/%v/portfolios/%v", id, person))
		if r := a.do("POST", c.learner, api.PortfolioRequest{Text: "Initial submission"}, "Cookie", learners[loadRounds+i]); r.status != 204 {
			a.t.Fatalf("seed submission: %d", r.status)
		}
	}
	return c
}

func (c loadCampaign) change(a *app, round int, admin, teacher, learner string, send func(string, string, any)) {
	var wg sync.WaitGroup
	reached, release := a.holdQuery("SaveCampaignPortfolio")
	defer wg.Wait()
	defer release()
	wg.Go(func() { send(c.learner, learner, api.PortfolioRequest{Text: "My evidence"}) })
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		a.t.Fatal("submission never reached the delayed query")
	}
	wg.Go(func() {
		send(c.reviews[round], teacher, api.MarkingRequest{Revision: 1, Marks: map[string]float64{"proof": 8}, Feedback: "Clear", Release: true})
	})
	wg.Go(func() {
		send(fmt.Sprintf("/api/classes/%v/learners", c.class), admin, map[string]any{"personId": c.extra, "learns": round%2 == 0})
	})
	time.Sleep(100 * time.Millisecond)
}

// Follow one session through its own stream. A snapshot on reconnect cannot
// satisfy a later write. Match the notification tag to the full GET response.
type progressWatch struct {
	cancel context.CancelFunc
	tags   chan string
}

func watchProgress(t *testing.T, base, path, cookie string) progressWatch {
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	tags := make(chan string, 16)
	go func() {
		defer close(tags)
		req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/events?on="+path, nil)
		if err != nil {
			return
		}
		req.Header.Set("Cookie", cookie)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return
		}
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			data, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var event struct{ Path, Tag string }
			if json.Unmarshal([]byte(data), &event) != nil || event.Path != path || event.Tag == "" {
				return
			}
			select {
			case tags <- event.Tag:
			case <-ctx.Done():
				return
			}
		}
	}()
	w := progressWatch{cancel, tags}
	w.next(t)
	return w
}

func (w progressWatch) next(t *testing.T) string {
	t.Helper()
	select {
	case tag, ok := <-w.tags:
		if !ok {
			t.Fatal("progress stream closed")
		}
		return tag
	case <-time.After(10 * time.Second):
		t.Fatal("progress notification timed out")
		return ""
	}
}

func (w progressWatch) verify(t *testing.T, round int, read func() ([]byte, string, bool)) int {
	t.Helper()
	b, tag, ok := read()
	if !ok {
		t.Fatal("cannot read progress")
	}
	var progress struct {
		Members []struct {
			Email     string
			Campaigns []struct{ Portfolio string }
		}
	}
	if err := json.Unmarshal(b, &progress); err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, m := range progress.Members {
		if len(m.Campaigns) != 1 {
			t.Fatal("missing campaign")
		}
		states[m.Email] = m.Campaigns[0].Portfolio
	}
	_, joined := states[loadEmail(2*loadRounds)]
	if joined != (round%2 == 0) || states[loadEmail(round)] != "submitted" || states[loadEmail(round+loadRounds)] != "released" {
		t.Fatalf("round %d: unexpected progress %v", round, states)
	}
	for count := 1; ; count++ {
		if w.next(t) == tag {
			return count
		}
	}
}
