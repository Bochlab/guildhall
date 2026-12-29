package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

// assignment is one Assignment with each of its people's progress, for staff.
func (s *Server) assignment(r *http.Request, p identity.Person) (any, error) {
	return s.cat.Assignment(r.Context(), p, pathID(r), s.viewer(p).Today)
}

func (s *Server) teachHome(r *http.Request, p identity.Person) (any, error) {
	return s.cat.TeachHome(r.Context(), s.viewer(p).Today)
}

func (s *Server) createAssignment(w http.ResponseWriter, r *http.Request, p identity.Person, req api.AssignmentRequest) {
	id, err := s.cat.CreateAssignment(r.Context(), p.Email, req)
	if s.assignmentErr(w, err) {
		args := []any{"assignment", id, "kind", req.Kind, "slug", req.Slug, "people", auditIDs(req.PersonIDs), "classes", auditIDs(req.ClassIDs),
			"opens_on", req.OpensOn, "closes_on", req.ClosesOn, "due_on", req.DueOn}
		if req.Kind == "campaign" { // its Courses in order; never its title or goal, which are free text
			args = append(args, "courses", req.Courses)
		}
		s.audit(r, "assignment.create", p.Email, args...)
		reply(w, http.StatusCreated, api.Created{ID: id})
	}
}

func (s *Server) changeAssignment(w http.ResponseWriter, r *http.Request, p identity.Person, req api.AssignmentRequest) {
	id := pathID(r)
	changed, err := s.cat.UpdateAssignment(r.Context(), id, req)
	if s.assignmentErr(w, err) {
		args := []any{"assignment", id, "kind", req.Kind, "slug", req.Slug, "people", auditIDs(req.PersonIDs), "classes", auditIDs(req.ClassIDs),
			"opens_on", req.OpensOn, "closes_on", req.ClosesOn, "due_on", req.DueOn, "reason", changed}
		if req.Kind == "campaign" {
			args = append(args, "courses", req.Courses)
		}
		s.audit(r, "assignment.change", p.Email, args...)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) removalImpact(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.RemovalImpact(r.Context(), pathID(r))
}

// removeAssignment rechecks assessment revisions in the deletion transaction.
func (s *Server) removeAssignment(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	kind, slug, err := s.cat.DeleteAssignment(r.Context(), id, r.URL.Query().Get("review"))
	if s.assignmentErr(w, err) {
		s.audit(r, "assignment.remove", p.Email, "assignment", id, "kind", kind, "slug", slug)
		w.WriteHeader(http.StatusNoContent)
	}
}

// endExam ends one person's sitting of an Exam early, so it is ready for review.
func (s *Server) endExam(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	if s.assignmentErr(w, s.cat.EndExam(r.Context(), id, person, p.Email)) {
		s.audit(r, "exam.end", p.Email, "assignment", id, "person", person, "sitting", fmt.Sprintf("%d/person:%d", id, person))
		w.WriteHeader(http.StatusNoContent)
	}
}

// assignmentErr writes the reply for a failed Assignment action and reports whether err was nil.
func (s *Server) assignmentErr(w http.ResponseWriter, err error) bool {
	var bad *catalog.AssignmentError
	switch {
	case err == nil:
		return true
	case errors.Is(err, catalog.ErrNoAssignment), errors.Is(err, catalog.ErrNotOnAssignment):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrReviewRemoval), errors.Is(err, catalog.ErrNotExam), errors.Is(err, catalog.ErrExamEnded), errors.Is(err, catalog.ErrExamStarted),
		errors.Is(err, catalog.ErrCampaignKind), errors.Is(err, catalog.ErrCampaignClass), errors.Is(err, catalog.ErrCampaignOrder), errors.Is(err, catalog.ErrCampaignEarned):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		s.internal(w, err)
	}
	return false
}

// auditIDs is a list of IDs for an audit line: empty, not null, when there are none.
func auditIDs(x []int64) []int64 {
	if x == nil {
		return []int64{}
	}
	return x
}

// moveCourse gives a Course's newest release to the people of its Assignments, for staff.
func (s *Server) moveCourse(w http.ResponseWriter, r *http.Request, p identity.Person, req api.CourseMove) {
	id := pathID(r)
	co, out, err := s.cat.MoveCourse(r.Context(), id, req.AssignmentID, req.Everyone, s.viewer(p).Today)
	if errors.Is(err, catalog.ErrNoAssignment) {
		fail(w, http.StatusNotFound, err.Error())
	} else if s.catalogErr(w, err) {
		s.audit(r, "course.move", p.Email, "course", id, "slug", co.Slug, "version", co.Version, "assignment", req.AssignmentID, "everyone", req.Everyone,
			"moved", out.Moved, "kept", out.Kept)
		reply(w, http.StatusOK, out)
	}
}
