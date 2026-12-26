package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

// classes lists every Class with its members, for staff, who assign to them.
func (s *Server) classes(r *http.Request, p identity.Person) (any, error) {
	return s.cat.Classes(r.Context(), p)
}

// classProgress is a Class's members against the Courses they are taking, for staff.
func (s *Server) classProgress(r *http.Request, p identity.Person) (any, error) {
	return s.cat.ClassProgress(r.Context(), p, pathID(r), s.viewer(p).Today)
}

func (s *Server) createClass(w http.ResponseWriter, r *http.Request, p identity.Person, req api.ClassRequest) {
	id, name, err := s.cat.CreateClass(r.Context(), p, req.Name)
	if s.classErr(w, err) {
		s.audit(r, "class.create", p.Email, "class", id, "name", name)
		reply(w, http.StatusCreated, api.Created{ID: id})
	}
}

func (s *Server) renameClass(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	var req api.ClassRequest
	if !decode(w, r, &req) {
		return
	}
	name, was, err := s.cat.RenameClass(r.Context(), id, req.Name)
	if s.classErr(w, err) {
		s.audit(r, "class.rename", p.Email, "class", id, "name", name, "was", was)
		w.WriteHeader(http.StatusNoContent)
	}
}

// deleteClass deletes a Class; its members keep what they did and the Ranges they hold.
func (s *Server) deleteClass(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	name, err := s.cat.DeleteClass(r.Context(), id)
	if s.classErr(w, err) {
		s.audit(r, "class.delete", p.Email, "class", id, "name", name)
		w.WriteHeader(http.StatusNoContent)
	}
}

// setLearner has a person learn in a Class, or no more. Whether the caller may, SetLearner asks.
func (s *Server) setLearner(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	var req api.ClassLearner
	if !decode(w, r, &req) {
		return
	}
	m, err := s.cat.SetLearner(r.Context(), p, id, req.PersonID, req.Learns)
	s.placed(w, r, p, id, m, err)
}

// setInstructor has a person teach a Class, or teach it no more. Whether the caller may, SetInstructor asks.
func (s *Server) setInstructor(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	var req api.ClassInstructor
	if !decode(w, r, &req) {
		return
	}
	m, err := s.cat.SetInstructor(r.Context(), p, id, req.PersonID, req.Teaches)
	s.placed(w, r, p, id, m, err)
}

// placed answers for the change of a person's place in the Class id, with an audit line for each thing that did change.
func (s *Server) placed(w http.ResponseWriter, r *http.Request, p identity.Person, id int64, m catalog.Place, err error) {
	if errors.Is(err, catalog.ErrNotYours) {
		s.forbid(w, r, p, err.Error())
		return
	}
	if !s.classErr(w, err) {
		return
	}
	for _, x := range []struct {
		is, was bool
		what    string
	}{{m.Learns, m.Learned, "learner"}, {m.Teaches, m.Taught, "instructor"}} {
		if x.is != x.was {
			action := "class.remove_" + x.what
			if x.is {
				action = "class.add_" + x.what
			}
			s.audit(r, action, p.Email, "person", m.Email, "reason", fmt.Sprintf("class:%d", id))
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// classErr writes the reply for a failed Class action and reports whether err was nil.
func (s *Server) classErr(w http.ResponseWriter, err error) bool {
	var bad *catalog.ClassError
	switch {
	case err == nil:
		return true
	case errors.Is(err, catalog.ErrNoClass), errors.Is(err, catalog.ErrNoMember):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrClassTaken), errors.Is(err, catalog.ErrNotStaff), errors.Is(err, catalog.ErrLastTeaches):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		s.internal(w, err)
	}
	return false
}
