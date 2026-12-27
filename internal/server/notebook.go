package server

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

func (s *Server) courseNotebook(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	w.Header().Set("Cache-Control", "private, no-store")
	draft, err := s.cat.CourseNotebook(r.Context(), s.who(r), r.PathValue("slug"))
	if s.notebookErr(w, err) {
		reply(w, http.StatusOK, draft)
	}
}

type notebookSave struct {
	Viewer   *int64  `json:"viewer"`
	Version  *int64  `json:"version"`
	Revision *int64  `json:"revision"`
	Notes    *string `json:"notes"`
	Report   *string `json:"report"`
}

func (s *Server) saveCourseNotebook(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	w.Header().Set("Cache-Control", "private, no-store")
	var req notebookSave
	if !decode(w, r, &req) {
		return
	}
	if req.Viewer == nil || req.Version == nil || *req.Version <= 0 || req.Revision == nil || *req.Revision < 0 || req.Notes == nil || req.Report == nil {
		fail(w, http.StatusBadRequest, "viewer, Course version, revision, notes and report are required")
		return
	}
	for _, text := range []string{*req.Notes, *req.Report} {
		if utf8.RuneCountInString(text) > 32000 || strings.ContainsRune(text, 0) {
			fail(w, http.StatusBadRequest, "notes and report may each contain up to 32,000 characters and cannot contain NUL")
			return
		}
	}
	draft := api.CourseNotebook{Viewer: *req.Viewer, Version: *req.Version, Revision: *req.Revision, Notes: *req.Notes, Report: *req.Report}
	if s.notebookErr(w, s.cat.SaveCourseNotebook(r.Context(), s.who(r), r.PathValue("slug"), draft)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) notebookErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, identity.ErrNoSession):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, catalog.ErrNotebookViewer):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, catalog.ErrNotebookChanged):
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "changed"})
	default:
		return s.catalogErr(w, err)
	}
	return false
}
