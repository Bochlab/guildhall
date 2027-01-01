package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

type startRequest struct {
	Version int64 `json:"version"`
}

func (s *Server) startCourse(w http.ResponseWriter, r *http.Request, _ identity.Person, req startRequest) {
	if s.catalogErr(w, s.cat.StartCourse(r.Context(), s.who(r), r.PathValue("slug"), req.Version)) {
		reply(w, 200, struct{}{})
	}
}
func (s *Server) activeCourses(r *http.Request, p identity.Person) (any, error) {
	return s.cat.ActiveCourses(r.Context(), p, s.viewer(p).Today)
}
func (s *Server) teachingCounts(r *http.Request, p identity.Person) (any, error) {
	return s.cat.TeachingCounts(r.Context(), s.viewer(p).Today)
}
func (s *Server) guide(w http.ResponseWriter, r *http.Request, p identity.Person) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := pathID(r)
	g, err := s.cat.Guide(r.Context(), id)
	if s.catalogErr(w, err) {
		s.audit(r, "guide.read", p.Email, "course", id)
		reply(w, 200, g)
	}
}

type guideEdit struct {
	Revision *int64  `json:"revision"`
	Notes    *string `json:"notes"`
}

func (s *Server) writeGuide(w http.ResponseWriter, r *http.Request, p identity.Person, req guideEdit) {
	if req.Revision == nil || req.Notes == nil || *req.Revision < 0 || len(*req.Notes) > 64000 || strings.ContainsRune(*req.Notes, 0) {
		fail(w, 400, "Send the revision and up to 64 KB of instructor notes.")
		return
	}
	id := pathID(r)
	err := s.cat.WriteGuide(r.Context(), id, *req.Revision, *req.Notes)
	if errors.Is(err, catalog.ErrChangedStudy) {
		fail(w, 409, err.Error())
		return
	}
	if s.catalogErr(w, err) {
		s.audit(r, "guide.write", p.Email, "course", id)
		reply(w, 200, struct{}{})
	}
}

func (s *Server) paths(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Paths(r.Context())
}
func (s *Server) changePath(action string) asked {
	return sent(func(w http.ResponseWriter, r *http.Request, p identity.Person, d api.PathDraft) {
		id, err := s.cat.ChangePath(r.Context(), d, action)
		switch {
		case errors.Is(err, catalog.ErrPath):
			fail(w, 400, err.Error())
		case errors.Is(err, catalog.ErrChangedStudy):
			fail(w, 409, err.Error())
		case s.catalogErr(w, err):
			s.audit(r, "path."+action, p.Email, "path", id)
			reply(w, 200, map[string]int64{"id": id})
		}
	})
}

func (s *Server) pathCourses(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.PathCourses(r.Context())
}
