package catalog

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

// A higher score cannot replace a pass with a failed required Check.
// Rows are newest first. Equal scores keep the first successful evidence.
func (c *Catalog) evidence(ctx context.Context, sim *api.Simulation, person, release int64, key string) error {
	q := db.Or(ctx, c.pool)
	rows, err := q.SimulationEvidence(ctx, db.SimulationEvidenceParams{Simulation: sim.ID, Person: person})
	if err != nil || len(rows) == 0 {
		return err
	}
	u, err := c.RangeUnit(ctx, release, key)
	if err != nil {
		return err
	}
	by := make(map[int64]*api.SimulationSeat)
	required := map[string]bool{}
	for _, k := range u.Checks {
		required[k.Key] = k.Required
	}
	for i := range sim.Seats {
		seat := &sim.Seats[i]
		id := seat.PersonID
		if person != 0 {
			id = person
		}
		by[id] = seat
		seat.Points, seat.Total = 0, 0
	}
	best := map[int64]int{}
	passed := map[int64]bool{}
	for _, a := range rows {
		s := by[a.PersonID]
		if s == nil {
			continue
		}
		t := api.SimulationAttempt{ID: a.ID, At: a.CreatedAt.Time, Points: int(a.Points), Total: int(a.Total), Passed: a.Passed}
		switch {
		case !a.GradedAt.Valid:
			t.Outcome = "grading"
			if a.Note != "" {
				t.Outcome = "waiting"
			}
		case a.GivenBack:
			t.Outcome = "returned"
		default:
			var checks []api.CheckResult
			if err := json.Unmarshal(a.Results, &checks); err != nil {
				return err
			}
			t.Outcome = "unsuccessful"
			if a.Passed {
				t.Outcome = "passed"
			}
			for _, k := range checks {
				if !k.Passed && required[k.Key] && t.Outcome != "technical" {
					t.Outcome = "required"
				}
				if k.Reason != "" && k.Reason != "No answer was given." {
					t.Outcome = "technical"
				}
				t.Results = append(t.Results, api.CheckResult{Key: k.Key, Passed: k.Passed})
			}
			if t.Outcome != "technical" {
				if s.Best == 0 || t.Points >= best[a.PersonID] {
					best[a.PersonID] = t.Points
					s.Best = a.ID
				}
				if s.Counted == 0 || (a.Passed && !passed[a.PersonID]) || (a.Passed == passed[a.PersonID] && a.Points >= s.Points) {
					s.Counted, s.Points, s.Total = a.ID, a.Points, a.Total
					passed[a.PersonID] = a.Passed
				}
			}
		}
		s.Attempts = append(s.Attempts, t)
	}
	if person != 0 && sim.Style == "ctf" && sim.Seats[0].Counted != 0 {
		ahead, err := q.SimulationPlace(ctx, db.SimulationPlaceParams{Simulation: sim.ID, Passed: passed[person], Points: sim.Seats[0].Points})
		if err != nil {
			return err
		}
		sim.Place = int(ahead) + 1
	}
	if person != 0 && sim.Task != nil && len(sim.Seats[0].Attempts) > 0 {
		last := sim.Seats[0].Attempts[0]
		for i, k := range u.Checks {
			for _, r := range last.Results {
				if r.Key == k.Key && !r.Passed && last.Outcome != "technical" {
					// The first coaching prompt only. Later hints may give the solution.
					if len(k.Hints) > 1 {
						sim.Task.Checks[i].Hints = k.Hints[:1]
					}
				}
			}
		}
	}
	return nil
}

// Assistance and feedback are addressed to one seat. Compare the request
// timestamp so a stale roster cannot close the learner's next request.
func (c *Catalog) Assist(ctx context.Context, actor Ask, id, person int64, action, value, previous string, requested time.Time) error {
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx = db.InTx(ctx, tx)
		q := db.New(tx)
		p, err := actor(ctx)
		if err != nil || !eligible(p.Person) || id <= 0 {
			return ErrSimulation
		}
		if action != "ask" {
			runs, err := RunsOf(ctx, q, p, id)
			if err != nil {
				return err
			}
			if !runs.Has(id) {
				return ErrSimulation
			}
		}
		now := db.At(time.Now().UTC().Truncate(time.Microsecond))
		var n int64
		switch action {
		case "ask":
			if value != "Connection" && value != "Briefing" {
				rows, err := c.Simulations(ctx, p, true, id)
				if err != nil {
					return err
				}
				if len(rows) != 1 || rows[0].Task == nil {
					return ErrSimulation
				}
				found := false
				for _, k := range rows[0].Task.Checks {
					if value == k.Key {
						value = k.Description
						found = true
						break
					}
				}
				if !found {
					return ErrSimulation
				}
			}
			n, err = q.AskForHelp(ctx, db.AskForHelpParams{Person: p.ID, Simulation: id, Task: value, At: now})
		case "acknowledge", "resolve":
			n, err = q.RespondToHelp(ctx, db.RespondToHelpParams{Person: person, Simulation: id, At: now, Requested: db.At(requested), Resolve: action == "resolve"})
		case "feedback":
			if len(value) > 4000 || strings.TrimSpace(value) == "" || strings.ContainsRune(value, 0) {
				return ErrSimulation
			}
			n, err = q.ReleaseSimulationFeedback(ctx, db.ReleaseSimulationFeedbackParams{Person: person, Simulation: id, At: now, Feedback: value, Previous: previous})
		default:
			return ErrSimulation
		}
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrSimulation
		}
		return nil
	})
}

func (c *Catalog) SimulationGuide(ctx context.Context, l identity.Login, id int64) (api.InstructorGuide, error) {
	var g api.InstructorGuide
	q := db.Or(ctx, c.pool)
	runs, err := RunsOf(ctx, q, l, id)
	if err != nil {
		return g, err
	}
	if !runs.Has(id) {
		return g, ErrSimulation
	}
	raw, err := q.SimulationGuide(ctx, id)
	if err != nil {
		return g, db.NoRow(err, ErrSimulation)
	}
	err = json.Unmarshal([]byte(raw), &g)
	return g, err
}
