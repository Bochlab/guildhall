package server

import (
	"net/http"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

// home returns the person's own Home: the next activity to Continue and what is assigned to them.
func (s *Server) home(w http.ResponseWriter, r *http.Request, p identity.Person) {
	v := s.viewer(p)
	assigned, err := s.cat.MyAssignments(r.Context(), v)
	if err != nil {
		s.internal(w, err)
		return
	}
	worked, err := s.cat.WorkedOn(r.Context(), p.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	cs, err := s.cat.LearnCourses(r.Context(), v)
	if err != nil {
		s.internal(w, err)
		return
	}
	ptrs := make([]*api.LearnCourse, len(cs))
	for i := range cs {
		ptrs[i] = &cs[i]
	}
	cards, err := s.cat.DueCards(r.Context(), p.ID, cs)
	if err != nil {
		s.internal(w, err)
		return
	}
	if s.progress(w, r, p, ptrs) {
		reply(w, http.StatusOK, api.Home{Continue: catalog.Next(cs, worked, assigned), Assigned: assigned, Today: v.Today, Cards: cards})
	}
}
