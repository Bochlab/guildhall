package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	pathpkg "path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

// A Preview is a Course project played before its release. Every route takes an Author's login; the Preview is that login's alone, and every action rechecks it (catalog.Previews).

// previewErr answers a Preview action that did not succeed; true when there was none.
func (s *Server) previewErr(w http.ResponseWriter, err error) bool {
	var fe *catalog.FolderError
	switch {
	case err == nil:
		return true
	case errors.Is(err, catalog.ErrNoPreview):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, catalog.ErrPreviewStale), errors.As(err, new(*catalog.RefusedError)):
		fail(w, http.StatusConflict, sentence(err))
	case errors.Is(err, catalog.ErrNoProject):
		fail(w, http.StatusNotFound, err.Error())
	case errors.As(err, &fe):
		fail(w, http.StatusUnprocessableEntity, fe.Error())
	default:
		return s.auErr(w, err)
	}
	return false
}

// startPreview builds a Course project's newest revision to play it.
func (s *Server) startPreview(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	// Once the snapshot is built, the login and role are read again: one lost meanwhile publishes nothing.
	allowed := func(context.Context) bool {
		return s.mayAuthor(r, p.ID)
	}
	pv, err := s.previews.Start(r.Context(), p.ID, key, pathID(r), allowed)
	if s.previewErr(w, err) {
		s.audit(r, "catalog.preview_course", p.Email, "project", pathID(r), "revision", pv.Revision)
		reply(w, http.StatusCreated, pv)
	}
}

// mayAuthor reports whether the login of r is still that of person, who has a role that authors, also while they work in
// another: a Preview they began goes on.
func (s *Server) mayAuthor(r *http.Request, person int64) bool {
	l, err := s.id.Session(r.Context(), loginToken(r))
	return err == nil && l.ID == person && (slices.Contains(l.Roles, identity.Author) || slices.Contains(l.Roles, identity.Admin))
}

func (s *Server) getPreview(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	pv, err := s.previews.Get(r.Context(), p.ID, key, r.PathValue("id"))
	if s.previewErr(w, err) {
		reply(w, http.StatusOK, pv)
	}
}

func (s *Server) endPreview(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	if s.previewErr(w, s.previews.End(r.Context(), p.ID, key, r.PathValue("id"))) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// launchPreviewAU launches one AU of a Preview.
func (s *Server) launchPreviewAU(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	var req struct {
		Mode string `json:"mode"`
	}
	if !decode(w, r, &req) {
		return
	}
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		fail(w, http.StatusNotFound, catalog.ErrNoAU.Error())
		return
	}
	id := r.PathValue("id")
	n, err := s.previews.Launch(r.Context(), p.ID, key, id, index, req.Mode, strings.TrimSuffix(s.url, "/")+"/forge/preview/"+id)
	if s.previewErr(w, err) {
		reply(w, http.StatusCreated, map[string]int{"id": n})
	}
}

// previewAU runs one action on a Preview's launch: start, responses, state, complete, close, or grade (a Range
// Unit's simulated grader).
func (s *Server) previewAU(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	n, _ := strconv.Atoi(r.PathValue("n"))
	var req struct {
		Responses map[string]string `json:"responses"`
		Passed    bool              `json:"passed"`
	}
	if !decode(w, r, &req) {
		return
	}
	var act func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error)
	switch r.PathValue("action") {
	case "start":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) { return l.Start(ctx) }
	case "responses":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) {
			return l.Respond(ctx, req.Responses)
		}
	case "state":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) { return l.Save(ctx, req.Responses) }
	case "complete":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) { return l.Complete(ctx) }
	case "grade":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) {
			return l.SimulateGrade(ctx, req.Passed)
		}
	case "close":
		act = func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) { return api.AUView{}, l.Close(ctx) }
	default:
		fail(w, http.StatusNotFound, "not found")
		return
	}
	v, err := s.previews.Play(r.Context(), p.ID, key, r.PathValue("id"), n, act)
	if !s.previewErr(w, err) {
		return
	}
	if r.PathValue("action") == "close" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	reply(w, http.StatusOK, v)
}

// previewAUFile serves a media or captions file the started unit of a Preview's launch names.
func (s *Server) previewAUFile(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	path := r.PathValue("path")
	ct, ok := mediaTypes[strings.ToLower(pathpkg.Ext(path))]
	if !ok {
		fail(w, http.StatusNotFound, catalog.ErrNoCourseFile.Error())
		return
	}
	n, _ := strconv.Atoi(r.PathValue("n"))
	var b []byte
	_, err := s.previews.Play(r.Context(), p.ID, key, r.PathValue("id"), n, func(ctx context.Context, l *catalog.LocalAU) (api.AUView, error) {
		var err error
		b, err = l.File(ctx, path)
		return api.AUView{}, err
	})
	if !s.previewErr(w, err) {
		return
	}
	serveInert(w, r, ct, b)
}

// previewFile serves an image a page of a Preview shows, from its snapshot.
func (s *Server) previewFile(w http.ResponseWriter, r *http.Request, p identity.Person, key string) {
	b, err := s.previews.File(r.Context(), p.ID, key, r.PathValue("id"), r.PathValue("path"))
	if !s.previewErr(w, err) {
		return
	}
	ct, _, _ := strings.Cut(http.DetectContentType(b), ";")
	if !strings.HasPrefix(ct, "image/") || ct == "image/svg+xml" {
		fail(w, http.StatusNotFound, catalog.ErrNoCourseFile.Error())
		return
	}
	serveInert(w, r, ct, b)
}

// serveInert serves b as ct, never to be run or kept.
func serveInert(w http.ResponseWriter, r *http.Request, ct string, b []byte) {
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}
