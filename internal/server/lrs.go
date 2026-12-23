package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lrs"
)

// WithLRS is what of the record store reaches outside Guildhall. Required.
func WithLRS(l *lrs.LRS) Option { return func(s *Server) { s.lrs = l } }

// maxRead bounds the body of a reader's request: at most a query, sent as a form.
const maxRead = 64 << 10

// readRecords answers an outside reader's xAPI request. Its credential is looked up on every request, so a removed one
// ends at once; only about, which says nothing of the records, asks none.
func (s *Server) readRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	resource := strings.TrimSuffix(r.PathValue("resource"), "/")
	err := cmi5.HTTP(w, r, resource, maxRead, func(req cmi5.Request) (cmi5.Answer, error) {
		var a cmi5.Access
		if resource != "about" {
			var err error
			if a, err = s.lrs.Access(r.Context(), req.Header.Get("Authorization")); errors.Is(err, lrs.ErrNoReader) {
				return cmi5.Answer{Header: http.Header{"Www-Authenticate": {`Basic realm="Guildhall records"`}}}, &cmi5.Refusal{Status: http.StatusUnauthorized, Rule: "no such credential"}
			} else if err != nil {
				return cmi5.Answer{}, err
			}
		}
		return cmi5.Serve(r.Context(), a, req)
	})
	if no := (*cmi5.Refusal)(nil); err != nil && !errors.As(err, &no) {
		s.internal(w, err)
	}
}

func (s *Server) recordStore(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	readers, err := s.lrs.Readers(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	c, err := s.lrs.Copy(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	reply(w, http.StatusOK, api.RecordStore{Endpoint: strings.TrimSuffix(s.url, "/") + strings.TrimSuffix(lrs.Base, "/"), Readers: readers, Copy: c})
}

func (s *Server) addReader(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LRSReader) {
	made, err := s.lrs.AddReader(r.Context(), req.Name, req.Course)
	switch {
	case errors.Is(err, lrs.ErrBadReader):
		fail(w, http.StatusBadRequest, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "records.reader_add", p.Email, "reader", made.ID, "course", made.Course)
		w.Header().Set("Cache-Control", "no-store")
		reply(w, http.StatusCreated, made)
	}
}

func (s *Server) removeReader(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id := pathID(r)
	_, err := s.lrs.RemoveReader(r.Context(), id)
	switch {
	case errors.Is(err, lrs.ErrNoReader):
		fail(w, http.StatusNotFound, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "records.reader_remove", p.Email, "reader", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) setCopy(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LRSCopy) {
	err := s.lrs.SetCopy(r.Context(), req)
	switch {
	case errors.Is(err, lrs.ErrBadCopy):
		fail(w, http.StatusBadRequest, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "records.copy_change", p.Email, "enabled", req.Enabled)
		w.WriteHeader(http.StatusNoContent)
	}
}
