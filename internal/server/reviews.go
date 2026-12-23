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

// reviews lists the Exams ready for an Instructor's sign-off, the oldest first.
func (s *Server) reviews(r *http.Request, p identity.Person) (any, error) {
	return s.cat.ExamReviews(r.Context(), s.viewer(p).Today)
}

// review shows one person's Exam with every Attempt they made through the Assignment, for staff only.
func (s *Server) review(r *http.Request, p identity.Person) (any, error) {
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	return s.cat.ExamReview(r.Context(), pathID(r), person, s.viewer(p).Today, p.ID)
}

// reviewErr writes the reply for a failed review action and reports whether err was nil.
func (s *Server) reviewErr(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, catalog.ErrNoReview):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrBadResult), errors.Is(err, catalog.ErrNoteTooLong):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrNotReady), errors.Is(err, catalog.ErrSignedOff), errors.Is(err, catalog.ErrGrading), errors.As(err, new(catalog.UnsubmittedError)):
		fail(w, http.StatusConflict, err.Error())
	default:
		s.internal(w, err)
	}
	return false
}

// signOff decides one person's Exam, passed or failed with an optional note. It is final.
func (s *Server) signOff(w http.ResponseWriter, r *http.Request, p identity.Person, d api.SignOff) {
	id := pathID(r)
	person, _ := strconv.ParseInt(r.PathValue("person"), 10, 64)
	couldRead, err := s.cat.SignOff(r.Context(), id, person, s.viewer(p).Today, d, p.ID, p.Email)
	if errors.Is(err, catalog.ErrOwnExam) {
		s.forbid(w, r, p, err.Error())
	} else if s.reviewErr(w, err) {
		line := []any{"assignment", id, "person", person, "result", d.Result, "sitting", fmt.Sprintf("%d/person:%d", id, person)}
		if couldRead != "" {
			line = append(line, "reason", "the person "+couldRead)
		}
		s.audit(r, "exam.signoff", p.Email, line...)
		w.WriteHeader(http.StatusNoContent)
	}
}
