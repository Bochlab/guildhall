package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

func (s *Server) simulationOK(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrScenario), errors.Is(err, catalog.ErrRoster):
		fail(w, 400, err.Error())
	case errors.Is(err, catalog.ErrSimulation):
		fail(w, 409, err.Error())
	default:
		return s.catalogErr(w, err)
	}
	return false
}

func (s *Server) scenarios(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Scenarios(r.Context())
}
func (s *Server) scenarioChoices(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.ScenarioChoices(r.Context())
}
func (s *Server) simulationPeople(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.SimulationPeople(r.Context())
}

func (s *Server) newScenario(w http.ResponseWriter, r *http.Request, p identity.Person, req api.Scenario) {
	id, err := s.cat.NewScenario(r.Context(), req)
	if s.simulationOK(w, err) {
		s.audit(r, "scenario.create", p.Email, "scenario", id)
		reply(w, 200, map[string]int64{"id": id})
	}
}

const untimedOnly = "Timed Simulations are unavailable. Guildhall cannot guarantee isolation before release or equal working time."

type scheduleRequest struct {
	Timed       bool      `json:"timed"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	StartsAt    time.Time `json:"startsAt"`
	ScenarioID  int64     `json:"scenarioId"`
	People      []int64   `json:"people"`
}

func (s *Server) schedule(w http.ResponseWriter, r *http.Request, p identity.Person, req scheduleRequest) {
	if req.Timed {
		fail(w, http.StatusBadRequest, untimedOnly)
		return
	}
	id, err := s.cat.Schedule(r.Context(), p.ID, api.Simulation{Name: req.Name, Description: req.Description, StartsAt: req.StartsAt, ScenarioID: req.ScenarioID}, req.People)
	if s.simulationOK(w, err) {
		s.audit(r, "simulation.schedule", p.Email, "simulation", id)
		reply(w, 200, map[string]int64{"id": id})
	}
}
func (s *Server) simulationList(learn bool) asked {
	return shows(s.catalogErr, func(r *http.Request, p identity.Person) (any, error) {
		id := pathID(r)
		if r.PathValue("id") != "" && id <= 0 {
			return []api.Simulation{}, nil
		}
		list, err := s.cat.Simulations(r.Context(), p, learn, id)
		if err == nil && !learn && len(list) > 0 {
			err = s.ranges.SimulationProgress(r.Context(), p, list)
		}
		return list, err
	})
}

// Read the acting session inside each write, including its selected role.
func (s *Server) simulationActor(r *http.Request, by db.Person) func(context.Context) (db.Person, error) {
	return func(ctx context.Context) (db.Person, error) {
		current, err := s.id.Person(ctx, loginToken(r))
		if err != nil || current.ID != by.ID || current.IsAdmin != by.IsAdmin || !staff(current) {
			return db.Person{}, catalog.ErrSimulation
		}
		return current, nil
	}
}

func (s *Server) simulationAction(action string) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		ctx := r.Context()
		var req struct {
			catalog.SimulationDecision
			Timed bool `json:"timed"`
		}
		if r.ContentLength != 0 && !decode(w, r, &req) {
			return
		}
		if req.Timed && action != "cancel" && action != "end" {
			fail(w, http.StatusBadRequest, untimedOnly)
			return
		}
		sim, err := s.cat.SimulationAction(ctx, s.simulationActor(r, p), pathID(r), action, req.SimulationDecision, func(ctx context.Context, q *db.Queries, by db.Person, id int64) error {
			return s.ranges.EndSimulation(ctx, q, by, id, requestID(r), func(rangeID int64, d ranges.DestroyRequest) error {
				return s.recordSeatRemoval(ctx, q, r, by, rangeID, d)
			})
		})
		if !s.simulationOK(w, err) {
			return
		}
		if action == "end" || action == "cancel" {
			ids := make(map[int64]bool, len(sim.Seats))
			for _, seat := range sim.Seats {
				if seat.RangeID > 0 {
					ids[seat.RangeID] = true
				}
			}
			s.screens.Range(func(key, value any) bool {
				if ids[value.(int64)] {
					(*key.(*context.CancelFunc))()
				}
				return true
			})
		}
		s.audit(r, "simulation."+action, p.Email, "simulation", sim.ID)
		if action == "end" || action == "cancel" || action == "reschedule" {
			reply(w, 200, map[string]int{"failed": 0})
			return
		}
		failed := 0
		for _, seat := range sim.Seats {
			if ctx.Err() != nil {
				return
			}
			if seat.RangeID != 0 || req.Partial || req.PersonID != 0 && req.PersonID != seat.PersonID {
				continue
			}
			if err := s.deploySeat(r, p, sim, seat.PersonID, req.PersonID != 0); err != nil {
				if errors.Is(err, catalog.ErrSimulation) {
					s.simulationOK(w, err)
					return
				}
				problem := "Could not deploy. Check capacity and the Scenario’s dependencies, then retry."
				switch {
				case errors.Is(err, catalog.ErrRoster):
					problem = "Account unavailable. Check the participant’s access."
				case errors.Is(err, catalog.ErrChangedStudy):
					problem = "This participant is on another CTF release."
				case errors.Is(err, ranges.ErrUnitHeld):
					problem = "This participant already has this CTF open. Close it before retrying."
				case errors.As(err, new(ranges.LimitError)):
					problem = "This seat exceeds a Range limit. Free capacity before retrying."
				}
				if err := s.cat.SeatProblem(ctx, sim.ID, seat.PersonID, problem); err != nil {
					s.internal(w, err)
					return
				}
				failed++
			}
		}
		reply(w, 200, map[string]int{"failed": failed})
	}
}

func (s *Server) deploySeat(r *http.Request, by db.Person, sim api.Simulation, id int64, repair bool) error {
	ctx := r.Context()
	p, sc, u, err := s.cat.Seat(ctx, sim, id)
	if err != nil {
		return err
	}
	unit := ranges.Unit{Simulation: sim.ID, Course: sim.Slug, CourseID: sc.CourseID, Key: sc.Unit, Checks: u.Checks, RequireDomain: u.RequireDomain,
		Recheck: func(ctx context.Context) error {
			_, err := s.simulationActor(r, by)(ctx)
			if err != nil {
				return err
			}
			if repair {
				// Launch holds the write transaction. A concurrent repair or End invalidates this decision.
				list, err := s.cat.Simulations(ctx, by, false, sim.ID)
				if err != nil {
					return err
				}
				if len(list) != 1 || list[0].Review != sim.Review {
					return catalog.ErrSimulation
				}
			}
			return s.cat.RecheckSeat(ctx, sim, p.ID, by)
		}}
	rg, err := s.ranges.Launch(ctx, p, sc.BlueprintID, "", unit)
	if err == nil {
		s.audit(r, "range.launch", by.Email, "range", rg.ID, "simulation", sim.ID, "owner_id", p.ID)
	}
	return err
}

func (s *Server) inspectSeat(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id, _ := strconv.ParseInt(r.PathValue("range"), 10, 64)
	machines, err := s.ranges.SimulationVMs(r.Context(), p, pathID(r), id)
	if s.rangeErr(w, err) {
		w.Header().Set("Cache-Control", "no-store")
		reply(w, 200, map[string]any{"vms": machines})
	}
}

func (s *Server) recordSeatRemoval(ctx context.Context, q *db.Queries, r *http.Request, p db.Person, id int64, d ranges.DestroyRequest) error {
	action := "range.destroy"
	if d.Retry {
		action = "range.destroy_retry"
	}
	e, _ := event(r, action, p.Email, "range", id, "owner_id", d.OwnerID, "ludus_range_id", d.LudusRangeID, "reason", d.Reason)
	return s.audits.RecordIn(ctx, q, e)
}

func (s *Server) removeSeat(retry bool) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		id, _ := strconv.ParseInt(r.PathValue("range"), 10, 64)
		err := s.ranges.RemoveSeat(r.Context(), retry, s.simulationActor(r, p), pathID(r), id, requestID(r), func(ctx context.Context, q *db.Queries, d ranges.DestroyRequest) error {
			return s.recordSeatRemoval(ctx, q, r, p, id, d)
		})
		if s.simulationOK(w, err) {
			reply(w, 200, struct{}{})
		}
	}
}
