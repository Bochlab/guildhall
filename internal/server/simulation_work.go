package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/Bochlab/guildhall/internal/api"
	"net/http"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

type simulationSubmit struct {
	Action  string
	RangeID int64
	Answers map[string]string
}

func (s *Server) participant(r *http.Request, p db.Person) catalog.Ask {
	return func(ctx context.Context) (identity.Login, error) {
		current, err := s.id.Session(ctx, loginToken(r))
		if err != nil || current.ID != p.ID {
			return identity.Login{}, catalog.ErrSimulation
		}
		return current, nil
	}
}

func (s *Server) submitSimulation(w http.ResponseWriter, r *http.Request, p identity.Person, req simulationSubmit) {
	id := pathID(r)
	if id <= 0 || !cmi5.IsUUID(req.Action) || req.RangeID <= 0 {
		fail(w, 400, "Open your current Simulation and try again.")
		return
	}
	ctx := r.Context()
	list, err := s.cat.Simulations(ctx, identity.Login{Person: p}, true, id)
	if !s.simulationOK(w, err) {
		return
	}
	if len(list) != 1 || list[0].Task == nil || list[0].State != "live" || list[0].Seats[0].RangeID != req.RangeID {
		fail(w, 409, "This exercise is no longer available on that Range.")
		return
	}
	sim := list[0]
	_, sc, u, err := s.cat.Seat(ctx, sim, p.ID)
	if !s.simulationOK(w, err) {
		return
	}
	who := s.participant(r, p)
	at, err := s.ranges.Submit(ctx, p, ranges.Unit{Simulation: id, Course: sim.Slug, Key: sc.Unit, RequireDomain: u.RequireDomain}, sc.CourseID, req.Answers, nil,
		ranges.Bind{Equipment: req.RangeID, Action: req.Action, Check: func(ctx context.Context) error { _, err := who(ctx); return err }})
	var down ranges.NotAnsweringError
	var mismatch ranges.RangeMismatchError
	switch {
	case errors.Is(err, ranges.ErrSeatGrading):
		fail(w, 409, err.Error())
	case errors.Is(err, ranges.ErrLongAnswer):
		fail(w, 400, err.Error())
	case errors.Is(err, ranges.ErrNoUnitRange), errors.Is(err, ranges.ErrDomainUnavailable), errors.Is(err, ranges.ErrNoTunnel), errors.Is(err, ranges.ErrRangeUnconfirmed), errors.As(err, &down), errors.As(err, &mismatch), errors.As(err, new(ranges.ReceiptError)), errors.Is(err, ranges.ErrRangeReplaced):
		fail(w, 409, "Your Range is unavailable for grading. Check its status or request help.")
	case s.simulationOK(w, err):
		s.audit(r, "simulation.submit", p.Email, "simulation", id, "attempt", at.ID)
		reply(w, 202, map[string]int64{"id": at.ID})
	}
}

type helpRequest struct{ Task string }

func (s *Server) askSimulation(w http.ResponseWriter, r *http.Request, p identity.Person, req helpRequest) {
	id := pathID(r)
	if s.simulationOK(w, s.cat.Assist(r.Context(), s.participant(r, p), id, p.ID, "ask", req.Task, "", time.Time{})) {
		s.audit(r, "simulation.help", p.Email, "simulation", id)
		reply(w, 200, struct{}{})
	}
}

type responseRequest struct {
	Action    string
	PersonID  int64
	Requested time.Time
	Feedback  string
	Previous  string
}

func (s *Server) assistSimulation(w http.ResponseWriter, r *http.Request, p identity.Person, req responseRequest) {
	id := pathID(r)
	if req.Action == "ask" {
		fail(w, 400, "Choose a response.")
		return
	}
	if s.simulationOK(w, s.cat.Assist(r.Context(), s.simulationActor(r, p), id, req.PersonID, req.Action, req.Feedback, req.Previous, req.Requested)) {
		s.audit(r, "simulation."+req.Action, p.Email, "simulation", id, "participant", req.PersonID)
		reply(w, 200, struct{}{})
	}
}

// approveSeat approves what a participant did, which counts for the Work Roles that ask for this Simulation.
func (s *Server) approveSeat(w http.ResponseWriter, r *http.Request, p identity.Person, req api.SeatApproval) {
	who, err := s.cat.ApproveSeat(r.Context(), s.simulationActor(r, p), pathID(r), req.PersonID, req.Approve)
	if s.simulationOK(w, err) {
		s.audit(r, map[bool]string{true: "simulation.approve", false: "simulation.take_back_approval"}[req.Approve], p.Email, "person", who.Email, "reason", fmt.Sprintf("simulation:%d", pathID(r)))
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) simulationGuide(w http.ResponseWriter, r *http.Request, p identity.Person) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := pathID(r)
	l, err := s.session(r)
	if err != nil {
		s.internal(w, err)
		return
	}
	g, err := s.cat.SimulationGuide(r.Context(), l, id)
	if s.simulationOK(w, err) {
		s.audit(r, "guide.read", p.Email, "simulation", id)
		reply(w, 200, g)
	}
}
