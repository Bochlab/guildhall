package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	pathpkg "path"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// who resolves the person of the request's login as they are when asked: an action on a launch checks access with
// the login, roles, disabled flag and local day of that moment.
func (s *Server) who(r *http.Request) func(context.Context) (catalog.Viewer, error) {
	token := ""
	if c, err := r.Cookie(sessionCookie); err == nil {
		token = c.Value
	}
	return func(ctx context.Context) (catalog.Viewer, error) {
		p, err := s.id.Person(ctx, token)
		return s.viewer(p), err
	}
}

// auErr answers an action on a generated AU that did not succeed; true when there was none.
func (s *Server) auErr(w http.ResponseWriter, err error) bool {
	var ae *catalog.AUError
	switch {
	case err == nil:
		return true
	case errors.Is(err, identity.ErrNoSession):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, catalog.ErrNoLaunch), errors.Is(err, catalog.ErrNoAU):
		fail(w, http.StatusNotFound, err.Error())
	case errors.As(err, &ae):
		// au_closed: the launch is closed or replaced, so the page acting on it opens the AU again rather than retry.
		code := "au"
		if ae == catalog.ErrAUReopen {
			code = "au_closed"
		}
		reply(w, ae.Status, api.Error{Error: ae.Msg, Code: code})
	default:
		s.catalogErr(w, err)
	}
	return false
}

// startAU starts a launched generated AU and answers its view.
func (s *Server) startAU(w http.ResponseWriter, r *http.Request, p identity.Person) {
	v, err := s.cat.StartAU(r.Context(), s.who(r), pathID(r))
	if s.auErr(w, err) {
		s.audit(r, "course.au_start", p.Email, "launch", v.Launch, "course_version", v.CourseID, "au", v.AU, "mode", v.Mode)
		reply(w, http.StatusOK, v)
	}
}

// submitAU submits answers of a Range Unit on the person's launch of its AU. The body names the action, the
// unit and version the page shows, and the answers only; anything more, such as a result or a score, is refused, and
// a unit or version other than the launch's is refused unsubmitted. The Trainee gets the Attempt as they may see it.
func (s *Server) submitAU(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var req api.AUSubmit
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() || req.Unit == "" || req.Version == 0 {
		fail(w, http.StatusBadRequest, "A Submit names its action, unit, version and answers, and nothing else.")
		return
	}
	var at api.Attempt
	var sub catalog.RangeSubmit
	err := s.cat.SubmitAU(r.Context(), s.who(r), pathID(r), req.Action, req.Unit, req.Version, req.AssignmentID,
		func(ctx context.Context, rs catalog.RangeSubmit, check func(context.Context) error) error {
			sub = rs
			var exam *ranges.Exam
			if rs.Sitting != 0 {
				exam = &ranges.Exam{AssignmentID: rs.Sitting, Submits: rs.Submits}
			}
			var err error
			at, err = s.ranges.Submit(ctx, p, ranges.Unit{Course: rs.Slug, Key: rs.Unit, RequireDomain: rs.RequireDomain}, rs.Version, req.Answers, exam,
				ranges.Bind{Launch: rs.Launch, Action: rs.Action, Check: check})
			return err
		})
	var used ranges.ExamSubmitsError
	var down ranges.NotAnsweringError
	var refused ranges.ExamRangeError
	var mismatch ranges.RangeMismatchError
	switch {
	case errors.Is(err, ranges.ErrExamEnded), errors.Is(err, ranges.ErrExamSigned), errors.As(err, &used),
		errors.Is(err, ranges.ErrDomainUnavailable), errors.As(err, &down), errors.Is(err, ranges.ErrLaunchUsed), errors.Is(err, ranges.ErrNoUnitRange), errors.As(err, new(ranges.ReceiptError)),
		errors.Is(err, ranges.ErrRangeReplaced), errors.Is(err, ranges.ErrRangeUnconfirmed), errors.Is(err, ranges.ErrNoTunnel):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &mismatch):
		s.audit(r, "unit.submit_refused", p.Email, "course", sub.Slug, "unit", sub.Unit, "reason", mismatch.Reason)
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &refused):
		s.audit(r, "unit.submit_refused", p.Email, "course", sub.Slug, "unit", sub.Unit, "reason", refused.Reason)
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ranges.ErrLongAnswer):
		fail(w, http.StatusBadRequest, err.Error())
	case s.auErr(w, err):
		s.audit(r, "unit.submit", p.Email, "attempt", at.ID, "course", sub.Slug, "unit", sub.Unit, "course_version", sub.Version, "launch", sub.Launch)
		if sub.Sitting != 0 {
			at = received(at)
		} else {
			at = ranges.LearnerView(at)
		}
		reply(w, http.StatusAccepted, at)
	}
}

// respondAU answers questions of a knowledge check or a quiz.
func (s *Server) respondAU(w http.ResponseWriter, r *http.Request, _ identity.Person, req api.AUResponses) {
	v, err := s.cat.RespondAU(r.Context(), s.who(r), pathID(r), req.Responses)
	if s.auErr(w, err) {
		reply(w, http.StatusOK, v)
	}
}

// saveAU saves responses so far.
func (s *Server) saveAU(w http.ResponseWriter, r *http.Request, _ identity.Person, req api.AUResponses) {
	v, err := s.cat.SaveAU(r.Context(), s.who(r), pathID(r), req.Responses)
	if s.auErr(w, err) {
		reply(w, http.StatusOK, v)
	}
}

// completeAU records a page as read.
func (s *Server) completeAU(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.CompleteAU(r.Context(), s.who(r), pathID(r))
}

// closeAU ends a launch: its session is terminated.
func (s *Server) closeAU(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	if s.auErr(w, s.cat.CloseAU(r.Context(), s.who(r), pathID(r))) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// mediaTypes are the types the launch file route serves, by extension: the audio, video and captions a page names.
var mediaTypes = map[string]string{".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".ogg": "audio/ogg", ".vtt": "text/vtt; charset=utf-8"}

// auFile serves a media or captions file the started unit names, with byte ranges for seeking.
func (s *Server) auFile(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	p := r.PathValue("path")
	ct, ok := mediaTypes[strings.ToLower(pathpkg.Ext(p))]
	if !ok {
		fail(w, http.StatusNotFound, catalog.ErrNoCourseFile.Error())
		return
	}
	b, err := s.cat.AUFile(r.Context(), s.who(r), pathID(r), p)
	if !s.auErr(w, err) {
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}
