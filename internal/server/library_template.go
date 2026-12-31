package server

import (
	"errors"
	"io"
	"net/http"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

func (s *Server) libraryTemplate(w http.ResponseWriter, r *http.Request, p identity.Person) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 50<<20))
	if err != nil {
		fail(w, 413, "Choose a template archive up to 50 MB.")
		return
	}
	ctx := s.ludus.Pin(r.Context())
	if r.URL.Path == "/api/ludus/library/templates/review" {
		review, e := s.cat.ReviewTemplate(ctx, p.ID, raw)
		if e == nil {
			reply(w, http.StatusOK, review)
			return
		}
		err = e
	} else {
		id, review, e := s.cat.ApproveTemplate(ctx, p.ID, raw, r.Header.Get("X-Guildhall-Review"), func() bool {
			person, err := s.id.Person(ctx, loginToken(r))
			return err == nil && person.ID == p.ID && person.IsAdmin
		})
		if e == nil {
			s.audit(r, "catalog.approve_template", p.Email, "package", review.Name, "reason", "Template digest "+review.Digest)
			reply(w, http.StatusOK, map[string]int64{"id": id})
			return
		}
		err = e
	}
	switch {
	case errors.Is(err, catalog.ErrRecipe):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.As(err, new(*catalog.RefusedError)), errors.Is(err, catalog.ErrRecipeTaken), errors.Is(err, catalog.ErrReviewAgain):
		fail(w, http.StatusConflict, err.Error())
	default:
		s.galaxyOK(w, err)
	}
}
