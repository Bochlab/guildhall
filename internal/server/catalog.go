package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ludus"
)

func (s *Server) blueprints(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Review(r.Context())
}

// banner serves a Blueprint version's own banner.png: an Approved one's to anyone logged in, any other to staff and Authors.
func (s *Server) banner(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	b, _, err := s.cat.Banner(r.Context(), id)
	if err == nil && !content.may(p) {
		// A Candidate is not for Trainees to see, nor a Private Blueprint they were not given.
		if ok, e := s.cat.MaySee(r.Context(), s.viewer(p), id); e != nil || !ok {
			err = cmp.Or(e, catalog.ErrNoBlueprint)
		}
	}
	if s.catalogErr(w, err) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // a version's banner never changes
		w.Write(b)
	}
}

// designs lists the Approved Blueprints the person may see, without what only approvers see.
func (s *Server) designs(r *http.Request, p identity.Person) (any, error) {
	return s.cat.OpenDesigns(r.Context(), s.viewer(p))
}

// setBlueprintVisibility makes a Blueprint Public or Private, every version of it.
func (s *Server) setBlueprintVisibility(w http.ResponseWriter, r *http.Request, p identity.Person, req api.Visibility) {
	id := pathID(r)
	slug, err := s.cat.SetBlueprintVisibility(r.Context(), id, req.Public)
	if s.catalogErr(w, err) {
		s.audit(r, "catalog.blueprint_visibility", p.Email, "slug", slug, "public", req.Public)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) retireBlueprint(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	if s.catalogErr(w, s.cat.Retire(r.Context(), id)) {
		s.audit(r, "catalog.retire_blueprint", p.Email, "blueprint", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) dependencies(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.Dependencies(r.Context())
}

// dependencyFiles returns one Dependency version's files as stored, for its read-only view.
func (s *Server) dependencyFiles(r *http.Request, _ identity.Person) (any, error) {
	return s.cat.DependencyFiles(r.Context(), pathID(r))
}

// installDependency installs an approved Dependency on the Ludus server: an Admin's explicit action.
func (s *Server) installDependency(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var reviewed *api.InstallRequest // the body is optional
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&reviewed); err != nil && !errors.Is(err, io.EOF) {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	id := pathID(r)
	done, err := s.cat.Install(r.Context(), id, reviewed)
	s.auditInstall(r, p, done)
	if s.catalogErr(w, err) {
		if done.BuildOnly {
			s.audit(r, "catalog.build_template", p.Email, "dependency", id, "name", done.Dependency.Name)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// catalogErr writes the reply for a failed Catalog action and reports whether err was nil.
func (s *Server) catalogErr(w http.ResponseWriter, err error) bool {
	var blocked *catalog.BlockedError
	var folder *catalog.FolderError
	var installBlocked *catalog.InstallBlockedError
	var closed *catalog.ClosedError
	var refused *ludus.StatusError
	var ambiguous *catalog.AmbiguousTemplateError
	var historical *catalog.HistoricalError
	switch {
	case err == nil:
		return true
	case errors.As(err, new(catalog.ChangedError)):
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "changed"})
	case errors.As(err, &ambiguous):
		reply(w, http.StatusConflict, api.Error{Error: "Install is blocked: " + err.Error(), Code: "ambiguous_template"})
	case errors.As(err, &historical):
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "historical_dependency"})
	case errors.Is(err, catalog.ErrNoBlueprint), errors.Is(err, catalog.ErrNoDependency),
		errors.Is(err, catalog.ErrNoCourseFolder), errors.Is(err, catalog.ErrNoCourse),
		errors.Is(err, catalog.ErrNoCourseFile), errors.Is(err, catalog.ErrNoProject):
		fail(w, http.StatusNotFound, err.Error())
	case errors.As(err, &folder):
		fail(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, catalog.ErrBadRank):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.As(err, &blocked), errors.As(err, &closed), errors.Is(err, catalog.ErrNotCandidate), errors.Is(err, catalog.ErrReplaced), errors.Is(err, catalog.ErrNotApproved),
		errors.Is(err, catalog.ErrNotApprovedDependency), errors.Is(err, catalog.ErrManaged), errors.As(err, &installBlocked),
		errors.Is(err, catalog.ErrCourseNotApproved), errors.Is(err, catalog.ErrExamPublic), errors.Is(err, catalog.ErrExamDesign), errors.Is(err, catalog.ErrNotCurrent):
		fail(w, http.StatusConflict, err.Error())
	case errors.As(err, &refused):
		fail(w, http.StatusBadGateway, "Ludus refused: "+err.Error())
	default:
		s.internal(w, err)
	}
	return false
}
