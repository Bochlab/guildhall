package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/identity"
)

// launchAU launches one AU of a Course for the person, through the one launch path every AU takes.
func (s *Server) launchAU(w http.ResponseWriter, r *http.Request, p identity.Person, req api.AULaunchRequest) {
	switch req.Mode {
	case "", cmi5.Normal, cmi5.Browse, cmi5.Review:
	default:
		fail(w, http.StatusBadRequest, "mode is Normal, Browse or Review")
		return
	}
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 {
		fail(w, http.StatusNotFound, catalog.ErrNoAU.Error())
		return
	}
	slug := r.PathValue("slug")
	token := ""
	if c, err := r.Cookie(sessionCookie); err == nil {
		token = c.Value
	}
	l, err := s.cat.Launch(r.Context(), s.who(r), slug, index, catalog.Want{Version: req.Version, Unit: req.Unit, CookiesApart: req.CookiesApart}, req.Mode, s.url+"/courses/"+url.PathEscape(slug), s.id.LoginKey(token))
	switch {
	case errors.Is(err, identity.ErrNoSession):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, catalog.ErrNoAU):
		fail(w, http.StatusNotFound, err.Error())
	case s.catalogErr(w, err):
		s.audit(r, "course.launch", p.Email, "course", slug, "course_version", l.CourseID, "au", index, "mode", l.Mode, "launch", l.ID)
		reply(w, http.StatusCreated, l)
	}
}

// launchStatus is one of the person's own launches.
func (s *Server) launchStatus(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	l, err := s.cat.PersonLaunch(r.Context(), p.ID, id)
	if errors.Is(err, catalog.ErrNoLaunch) {
		fail(w, http.StatusNotFound, err.Error())
	} else if err != nil {
		s.internal(w, err)
	} else {
		at, exam, err := s.ranges.LaunchAttempt(r.Context(), p.ID, id)
		if err != nil {
			s.internal(w, err)
			return
		}
		if at != nil && exam {
			x := received(*at)
			at = &x
		}
		l.Attempt = at
		reply(w, http.StatusOK, l)
	}
}
