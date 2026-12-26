package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lms"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// WithLMS is the other LMSs that launch Range Units here. Required.
func WithLMS(l *lms.LMS) Option { return func(s *Server) { s.lms = l } }

// launchedRoutes are the only routes a login opened by another LMS reaches, and only for its own Range Unit: a path's
// {slug}, {key}, {index} and {id} are checked against the launch (ownPart). Everything else, a route added later too, is
// closed. The value says whether it goes on working in Browse and Review and once the launch has ended.
var launchedRoutes = map[string]bool{
	"GET /api/setup":                                    true,
	"GET /api/me":                                       true,
	"POST /api/logout":                                  true,
	"POST /api/launched/look":                           true,
	"POST /api/launched":                                true,
	"GET /api/launched":                                 true,
	"POST /api/launched/leave":                          true,
	"GET /api/learn/courses/{slug}":                     true,
	"GET /api/courses/{id}/files/{path...}":             true,
	"GET /api/learn/launches/{id}":                      true,
	"GET /api/events":                                   true,
	"GET /api/ranges/{id}":                              true,
	"POST /api/ranges/{id}/destroy":                     true,
	"POST /api/learn/courses/{slug}/units/{key}/launch": false,
	"POST /api/learn/courses/{slug}/units/{key}/hint":   false,
	"POST /api/learn/courses/{slug}/units/{key}/report": false,
	"POST /api/learn/courses/{slug}/aus/{index}/launch": false,
	"POST /api/learn/launches/{id}/start":               false,
	"POST /api/learn/launches/{id}/submit":              false,
	"POST /api/learn/launches/{id}/close":               false,
	"POST /api/ranges/{id}/extend":                      false,
	"GET /api/ranges/{id}/topology":                     false,
	"POST /api/ranges/{id}/power":                       false,
	"POST /api/ranges/{id}/reset":                       false,
	"GET /api/ranges/{id}/rdp":                          false,
	"GET /api/ranges/{id}/wireguard":                    false,
	"POST /api/ranges/{id}/console":                     false,
	"GET /api/ranges/{id}/console/view":                 false,
	"POST /api/ranges/{id}/desktop":                     false,
	"GET /api/ranges/{id}/desktop/view":                 false,
}

type launchedKey struct{}

// launched is the launch the request's login came from, or nil.
func launched(r *http.Request) *db.LmsSession {
	s, _ := r.Context().Value(launchedKey{}).(*db.LmsSession)
	return s
}

// launchedMux is the routes behind withLaunched.
type launchedMux struct {
	*http.ServeMux
	s *Server
}

// withLaunched holds a login that another LMS opened to launchedRoutes.
func (s *Server) withLaunched(mux *http.ServeMux) routes { return launchedMux{mux, s} }

func (m launchedMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s, mux := m.s, m.ServeMux
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" || !strings.HasPrefix(r.URL.Path, "/api/") {
		mux.ServeHTTP(w, r)
		return
	}
	in, ok, err := s.lms.Session(r.Context(), s.id.LoginKey(c.Value))
	if err != nil {
		s.internal(w, err)
		return
	} else if !ok {
		mux.ServeHTTP(w, r)
		return
	}
	_, pattern := mux.Handler(r)
	always, open := launchedRoutes[pattern]
	if open {
		open, err = s.ownPart(r, pattern, in)
	}
	if err != nil {
		s.internal(w, err)
		return
	} else if !open {
		s.audit(r, "access.denied", fmt.Sprintf("person %d (launched)", in.PersonID), "route", pattern)
		fail(w, http.StatusForbidden, "you came from another LMS, for one Range Unit: this is not part of it")
		return
	}
	if !always && (in.EndedAt.Valid || in.Ending) {
		fail(w, http.StatusConflict, "This launch has ended. Open it again from your LMS.")
		return
	} else if !always && in.Mode != cmi5.Normal {
		fail(w, http.StatusConflict, "Your LMS opened this to look at only.")
		return
	}
	if err := s.lms.Seen(r.Context(), &in); err != nil {
		s.internal(w, err)
		return
	}
	mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), launchedKey{}, &in)))
}

// ownPart reports whether what the path names is launch in's.
func (s *Server) ownPart(r *http.Request, pattern string, in db.LmsSession) (bool, error) {
	_, shape, _ := strings.Cut(pattern, " ")
	path := strings.Split(r.URL.EscapedPath(), "/")
	for i, name := range strings.Split(shape, "/") {
		if name == "{path...}" {
			return true, nil
		} else if !strings.HasPrefix(name, "{") {
			continue
		}
		got, err := url.PathUnescape(path[i])
		if err != nil {
			return false, nil
		}
		id, _ := strconv.ParseInt(got, 10, 64)
		own := false
		switch name {
		case "{slug}":
			own = got == in.Slug
		case "{key}":
			own = got == in.Unit
		case "{index}":
			own = got == strconv.Itoa(int(in.Au))
		case "{id}":
			switch {
			case strings.HasPrefix(shape, "/api/courses/"):
				own = id == in.CourseID
			case strings.HasPrefix(shape, "/api/learn/launches/"):
				l, err := s.cat.PersonLaunch(r.Context(), in.PersonID, id)
				if err != nil && !errors.Is(err, catalog.ErrNoLaunch) {
					return false, err
				}
				own = err == nil && l.CourseID == in.CourseID && l.AU == int(in.Au)
			case strings.HasPrefix(shape, "/api/ranges/"):
				x, err := s.ranges.Get(r.Context(), db.Person{ID: in.PersonID}, id)
				if err != nil && !errors.Is(err, ranges.ErrNotFound) {
					return false, err
				}
				own = err == nil && x.Course == in.Slug && x.Unit == in.Unit
			}
		}
		if !own {
			return false, nil
		}
	}
	return true, nil
}

// lmsErr writes the reply for a failed action on another LMS and reports whether err was nil.
func (s *Server) lmsErr(w http.ResponseWriter, err error) bool {
	no, bad := lms.Refused(""), lms.BadLMS("")
	switch {
	case err == nil:
		return true
	case errors.As(err, &no):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &bad):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, lms.ErrNoLMS):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, lms.ErrInUse), errors.Is(err, lms.ErrNoSend):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, new(lms.SignedIn)):
		reply(w, http.StatusConflict, api.Error{Error: sentence(err), Code: "signed_in"})
	default:
		s.internal(w, err)
	}
	return false
}

// lookAtLaunch says what the launch URL in the body would open, before anything is done with it.
func (s *Server) lookAtLaunch(w http.ResponseWriter, r *http.Request) {
	var req api.LMSLaunchRequest
	if !decodeUpTo(w, r, &req, 32<<10) {
		return
	}
	look, of, err := s.lms.Look(r.Context(), req)
	if err != nil {
		s.refusedLaunch(w, r, of, err)
		return
	}
	p, err := s.sessionPerson(r)
	if err != nil && !errors.Is(err, identity.ErrNoSession) {
		s.internal(w, err)
		return
	}
	switch {
	case p.LmsID.Valid:
		look.SignedIn = p.LmsName.String
	case err == nil:
		look.SignedIn = p.Email
	}
	reply(w, http.StatusOK, look)
}

// refusedLaunch answers a launch that failed. A refusal goes to the audit with its LMS of, 0 when none is known.
func (s *Server) refusedLaunch(w http.ResponseWriter, r *http.Request, of int64, err error) {
	if no := lms.Refused(""); errors.As(err, &no) {
		why := []any{"reason", err.Error()}
		if of != 0 {
			why = append(why, "lms", of)
		}
		s.audit(r, "lms.launch_refused", "", why...)
	}
	s.lmsErr(w, err)
}

// openLaunch takes a launch by another LMS and signs its person in.
func (s *Server) openLaunch(w http.ResponseWriter, r *http.Request) {
	var req api.LMSLaunchRequest
	if !decodeUpTo(w, r, &req, 32<<10) {
		return
	}
	now, err := s.sessionPerson(r)
	if err != nil && !errors.Is(err, identity.ErrNoSession) {
		s.internal(w, err)
		return
	}
	var was []byte
	session := ""
	if c, err := r.Cookie(sessionCookie); err == nil && now.ID != 0 {
		was, session = s.id.LoginKey(c.Value), catalog.SessionKey(c.Value)
	}
	token := rand.Text()
	in, err := s.lms.Launch(r.Context(), req, now, was, s.id.LoginKey(token), s.id.LoginEnds())
	if err != nil {
		s.refusedLaunch(w, r, in.LmsID, err)
		return
	}
	if string(in.Login) != string(was) { // else the page was loaded again
		s.previews.ForgetSession(session)
		setCookie(w, token, int(identity.SessionTTL/time.Second))
		s.audit(r, "lms.launch", fmt.Sprintf("person %d", in.PersonID), "launch", in.ID, "lms", in.LmsID, "course", in.Slug, "unit", in.Unit)
	}
	v, err := s.lms.View(r.Context(), in)
	if s.lmsErr(w, err) {
		reply(w, http.StatusCreated, v)
	}
}

// launchedView is the launch the login came from.
func (s *Server) launchedView(w http.ResponseWriter, r *http.Request) {
	in := launched(r)
	if in == nil {
		fail(w, http.StatusNotFound, "no launch from another LMS is open in this browser")
		return
	}
	v, err := s.lms.View(r.Context(), *in)
	if s.lmsErr(w, err) {
		reply(w, http.StatusOK, v)
	}
}

// leaveLaunch ends the launch, now or once its last Submit is graded.
func (s *Server) leaveLaunch(w http.ResponseWriter, r *http.Request) {
	in := launched(r)
	if in == nil {
		fail(w, http.StatusNotFound, "no launch from another LMS is open in this browser")
		return
	}
	now, err := s.lms.Leave(r.Context(), in.ID)
	if !s.lmsErr(w, err) {
		return
	}
	v, err := s.lms.View(r.Context(), now)
	if s.lmsErr(w, err) {
		reply(w, http.StatusOK, v)
	}
}

func (s *Server) listLMS(r *http.Request, _ identity.Person) (any, error) {
	return s.lms.List(r.Context())
}

// saveLMS adds an LMS, or changes the one its id names.
func (s *Server) saveLMS(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LMS) {
	id, err := s.lms.Save(r.Context(), req)
	if s.lmsErr(w, err) {
		s.audit(r, "lms.save", p.Email, "lms", id, "name", req.Name, "fetch", req.FetchURL, "endpoint", req.Endpoint, "private", req.Private, "enabled", req.Enabled)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) deleteLMS(w http.ResponseWriter, r *http.Request, p identity.Person) {
	if s.lmsErr(w, s.lms.Delete(r.Context(), pathID(r))) {
		s.audit(r, "lms.delete", p.Email, "lms", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

// lmsLaunches lists an LMS's launches, 50 at a time, those before ?before.
func (s *Server) lmsLaunches(r *http.Request, _ identity.Person) (any, error) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	return s.lms.Launches(r.Context(), pathID(r), before)
}

func (s *Server) sendAgain(w http.ResponseWriter, r *http.Request, p identity.Person) {
	if s.lmsErr(w, s.lms.SendAgain(r.Context(), pathID(r))) {
		s.audit(r, "lms.send_again", p.Email, "launch", pathID(r))
		w.WriteHeader(http.StatusNoContent)
	}
}

// exportCourse downloads a published release as a package for another LMS.
func (s *Server) exportCourse(w http.ResponseWriter, r *http.Request, p identity.Person) {
	c, b, err := s.cat.Export(r.Context(), pathID(r), strings.TrimSuffix(s.url, "/"))
	if no := (*catalog.RefusedError)(nil); errors.As(err, &no) {
		fail(w, http.StatusConflict, no.Reason)
	} else if s.catalogErr(w, err) {
		s.audit(r, "catalog.export_course", p.Email, "course", c.ID, "slug", c.Slug, "version", c.Version)
		attachment(w, "application/zip", fmt.Sprintf("%s-v%d-lms.zip", c.Slug, c.Version))
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	}
}
