package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/org"
	"github.com/Bochlab/guildhall/internal/ranges"
)

func (s *Server) simulationOK(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrScenario), errors.Is(err, catalog.ErrRoster), errors.Is(err, catalog.ErrRoleRoster), errors.Is(err, catalog.ErrRunner), errors.Is(err, catalog.ErrNoRunner), errors.Is(err, catalog.ErrYourself), errors.Is(err, catalog.ErrLead):
		fail(w, 400, err.Error())
	case errors.Is(err, catalog.ErrLeave):
		reply(w, 400, api.Error{Error: err.Error(), Code: "leave"})
	case errors.Is(err, catalog.ErrApproveSelf):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, catalog.ErrSimulation), errors.Is(err, catalog.ErrApprove):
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
	// Who may run it. Without it, whoever schedules it.
	Who api.RunnersRequest `json:"who"`
}

func (s *Server) schedule(w http.ResponseWriter, r *http.Request, p identity.Person, req scheduleRequest) {
	if req.Timed {
		fail(w, http.StatusBadRequest, untimedOnly)
		return
	}
	id, who, err := s.cat.Schedule(r.Context(), s.simulationActor(r, p), api.Simulation{Name: req.Name, Description: req.Description, StartsAt: req.StartsAt, ScenarioID: req.ScenarioID}, req.People, req.Who)
	if s.simulationOK(w, err) {
		s.audit(r, "simulation.schedule", p.Email, "simulation", id)
		s.auditRunners(r, p, id, api.SimulationRunners{By: "named"}, who)
		reply(w, 200, map[string]int64{"id": id})
	}
}

// auditRunners keeps who gained and who lost the right to run a Simulation, by name or by a Class, a Work Role or as an
// Instructor, and who it was handed to.
func (s *Server) auditRunners(r *http.Request, p identity.Person, id int64, was, now api.SimulationRunners) {
	in := fmt.Sprintf("simulation:%d", id)
	if was.By != now.By || was.ClassID != now.ClassID || was.RoleID != now.RoleID {
		what := map[string]string{"class": fmt.Sprintf("class:%d", now.ClassID), "role": fmt.Sprintf("role:%d", now.RoleID), "instructors": "every_instructor", "named": "people_by_name"}[now.By]
		s.audit(r, "simulation.who", p.Email, "simulation", id, "reason", what)
	}
	named := func(x api.SimulationRunners) map[string]bool {
		out := map[string]bool{}
		for _, y := range x.People {
			if slices.Contains(y.How, "named") {
				out[y.Email] = true
			}
		}
		return out
	}
	before, after := named(was), named(now)
	for _, email := range slices.Sorted(maps.Keys(after)) {
		if !before[email] {
			s.audit(r, "simulation.add_runner", p.Email, "person", email, "reason", in)
		}
	}
	for _, email := range slices.Sorted(maps.Keys(before)) {
		if !after[email] {
			s.audit(r, "simulation.remove_runner", p.Email, "person", email, "reason", in)
		}
	}
	from := was.Lead
	if from == nil {
		from = was.Left
	}
	if now.Lead != nil && (from == nil || from.ID != now.Lead.ID) {
		more := []any{"person", now.Lead.Email, "reason", in}
		if from != nil {
			more = append(more, "from", from.Email)
		}
		s.audit(r, "simulation.lead", p.Email, more...)
	}
}

func (s *Server) simulationList(learn bool) asked {
	return shows(s.catalogErr, func(r *http.Request, p identity.Person) (any, error) {
		id := pathID(r)
		if r.PathValue("id") != "" && id <= 0 {
			return []api.Simulation{}, nil
		}
		l, err := s.session(r)
		if err != nil {
			return nil, err
		}
		list, err := s.cat.Simulations(r.Context(), l, learn, id)
		if err == nil && !learn && len(list) > 0 {
			err = s.ranges.SimulationProgress(r.Context(), list)
		}
		for i := range list {
			if learn {
				list[i].WatchersShown = s.hub.shows()
			}
			if learn && len(list[i].Seats) > 0 && list[i].Seats[0].RangeID != 0 {
				list[i].Watchers = s.hub.who(list[i].Seats[0].RangeID)
			}
		}
		return list, err
	})
}

// Read the acting session inside each write, including its selected role.
func (s *Server) simulationActor(r *http.Request, by db.Person) catalog.Ask {
	return func(ctx context.Context) (identity.Login, error) {
		current, err := s.id.Session(ctx, loginToken(r))
		if err != nil || current.ID != by.ID || current.IsAdmin != by.IsAdmin || !runner.lets(current) {
			return identity.Login{}, catalog.ErrSimulation
		}
		return current, nil
	}
}

// closeScreens ends each open way into these Ranges. No new one opens, as the seat is closed already.
func (s *Server) closeScreens(ids ...int64) {
	s.screens.Range(func(key, value any) bool {
		if slices.Contains(ids, value.(int64)) {
			(*key.(*context.CancelFunc))()
		}
		return true
	})
}

// audited is how the removal of a seat's Range gets into the audit, in the transaction that starts it.
func (s *Server) audited(ctx context.Context, q *db.Queries, r *http.Request, by db.Person) func(int64, ranges.DestroyRequest) error {
	return func(rangeID int64, d ranges.DestroyRequest) error {
		return s.recordSeatRemoval(ctx, q, r, by, rangeID, d)
	}
}

// runnerChoices is what whoever asks may choose from to say who runs a Simulation.
func (s *Server) runnerChoices(r *http.Request, reach org.Reach) (any, error) {
	return s.cat.RunnerChoices(r.Context(), reach.Login, reach.Runs)
}

// setRunners chooses who may run a Simulation, or hands it to somebody else.
func (s *Server) setRunners(w http.ResponseWriter, r *http.Request, p identity.Person, req api.RunnersRequest) {
	id := pathID(r)
	was, now, err := s.cat.SetRunners(r.Context(), func(ctx context.Context) (identity.Login, func(int64) bool, error) {
		l, err := s.id.Session(ctx, loginToken(r))
		if err != nil || l.ID != p.ID {
			return l, nil, catalog.ErrSimulation
		}
		reach, err := s.orgs.Reach(ctx, l)
		return l, reach.Runs, err
	}, id, req)
	if !s.simulationOK(w, err) {
		return
	}
	s.auditRunners(r, p, id, was, now)
	reply(w, http.StatusOK, now)
}

// addParticipants gives more people a seat. Without deploy nothing starts; with it a Range starts for these people alone.
func (s *Server) addParticipants(w http.ResponseWriter, r *http.Request, p identity.Person, req api.AddParticipants) {
	sim, err := s.cat.AddParticipants(r.Context(), s.simulationActor(r, p), pathID(r), req)
	if !s.simulationOK(w, err) {
		return
	}
	for _, x := range sim.Seats {
		if slices.Contains(req.People, x.PersonID) {
			s.audit(r, "simulation.add", p.Email, "person", x.Email, "reason", fmt.Sprintf("simulation:%d", sim.ID), "deploy", req.Deploy)
		}
	}
	failed := 0
	if req.Deploy {
		var ok bool
		if failed, ok = s.deploySeats(w, r, p, sim, req.People, false); !ok {
			return
		}
	}
	reply(w, http.StatusOK, map[string]int{"failed": failed})
}

// changeSeat suspends, removes or brings back one participant.
func (s *Server) changeSeat(w http.ResponseWriter, r *http.Request, p identity.Person, req api.SeatChange) {
	id := pathID(r)
	was, now, err := s.cat.ChangeSeat(r.Context(), s.simulationActor(r, p), id, req, func(ctx context.Context, q *db.Queries, by db.Person, rangeID int64) error {
		return s.ranges.DestroySeatIn(ctx, q, by, id, rangeID, requestID(r), s.audited(ctx, q, r, by))
	})
	if !s.simulationOK(w, err) {
		return
	}
	if now.Access != catalog.SeatOpen && was.RangeID != 0 {
		s.closeScreens(was.RangeID)
	}
	action := map[string]string{catalog.SeatSuspended: "simulation.suspend", catalog.SeatRemoved: "simulation.remove"}[now.Access]
	if now.Access == catalog.SeatOpen {
		action = "simulation.restore"
		if was.Access == catalog.SeatRemoved {
			action = "simulation.readmit"
		}
	}
	s.audit(r, action, p.Email, "person", was.Email, "reason", fmt.Sprintf("simulation:%d", id), "range", was.RangeID)
	reply(w, http.StatusOK, struct{}{})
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
			return s.ranges.EndSimulation(ctx, q, by, id, requestID(r), s.audited(ctx, q, r, by))
		})
		if !s.simulationOK(w, err) {
			return
		}
		if action == "end" || action == "cancel" {
			for _, seat := range sim.Seats {
				s.closeScreens(seat.RangeID)
			}
		}
		s.audit(r, "simulation."+action, p.Email, "simulation", sim.ID)
		if action == "end" || action == "cancel" || action == "reschedule" {
			reply(w, 200, map[string]int{"failed": 0})
			return
		}
		if req.Partial {
			reply(w, 200, map[string]int{"failed": 0})
			return
		}
		people := []int64{req.PersonID}
		if req.PersonID == 0 {
			people = nil
			for _, seat := range sim.Seats {
				people = append(people, seat.PersonID)
			}
		}
		if failed, ok := s.deploySeats(w, r, p, sim, people, req.PersonID != 0); ok {
			reply(w, 200, map[string]int{"failed": failed})
		}
	}
}

// deploySeats starts a Range for each of people whose seat is open and has none, and counts those that could not. It is
// false once it wrote the reply itself. repair says that the roster has to be the one that was decided on.
func (s *Server) deploySeats(w http.ResponseWriter, r *http.Request, p identity.Person, sim api.Simulation, people []int64, repair bool) (failed int, ok bool) {
	ctx := r.Context()
	for _, seat := range sim.Seats {
		if ctx.Err() != nil {
			return failed, false
		}
		if seat.RangeID != 0 || seat.Access != catalog.SeatOpen || !slices.Contains(people, seat.PersonID) {
			continue
		}
		if err := s.deploySeat(r, p, sim, seat.PersonID, repair); err != nil {
			if errors.Is(err, catalog.ErrSimulation) {
				s.simulationOK(w, err)
				return failed, false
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
				return failed, false
			}
			failed++
		}
	}
	return failed, true
}

func (s *Server) deploySeat(r *http.Request, by db.Person, sim api.Simulation, id int64, repair bool) error {
	ctx := r.Context()
	p, sc, u, err := s.cat.Seat(ctx, sim, id)
	if err != nil {
		return err
	}
	unit := ranges.Unit{Simulation: sim.ID, Course: sim.Slug, CourseID: sc.CourseID, Key: sc.Unit, Checks: u.Checks, RequireDomain: u.RequireDomain,
		Recheck: func(ctx context.Context) error {
			l, err := s.simulationActor(r, by)(ctx)
			if err != nil {
				return err
			}
			if repair {
				// Launch holds the write transaction. A concurrent repair or End invalidates this decision.
				list, err := s.cat.Simulations(ctx, l, false, sim.ID)
				if err != nil {
					return err
				}
				if len(list) != 1 || list[0].Review != sim.Review {
					return catalog.ErrSimulation
				}
			}
			return s.cat.RecheckSeat(ctx, sim, p.ID, l)
		}}
	rg, err := s.ranges.Launch(ctx, p, sc.BlueprintID, "", unit)
	if err == nil {
		s.audit(r, "range.launch", by.Email, "range", rg.ID, "simulation", sim.ID, "owner_id", p.ID)
	}
	return err
}

func (s *Server) inspectSeat(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id, _ := strconv.ParseInt(r.PathValue("range"), 10, 64)
	l, err := s.session(r)
	if err != nil {
		s.internal(w, err)
		return
	}
	machines, err := s.ranges.SimulationVMs(r.Context(), l, pathID(r), id)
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

func (s *Server) removeSeat(how string) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		id, _ := strconv.ParseInt(r.PathValue("range"), 10, 64)
		err := s.ranges.RemoveSeat(r.Context(), how, s.simulationActor(r, p), pathID(r), id, requestID(r), func(ctx context.Context, q *db.Queries, d ranges.DestroyRequest) error {
			return s.recordSeatRemoval(ctx, q, r, p, id, d)
		})
		if s.simulationOK(w, err) {
			s.closeScreens(id)
			reply(w, 200, struct{}{})
		}
	}
}
