package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/identity"
)

func (s *Server) reviewGalaxy(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var req api.GalaxyRequest
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(s.ludus.Pin(r.Context()), time.Minute)
	defer cancel()
	data, err := s.cat.ReviewGalaxy(ctx, p.ID, req)
	if s.galaxyOK(w, err) {
		reply(w, http.StatusOK, data)
	}
}

func (s *Server) installGalaxy(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var req api.GalaxyRequest
	if !decode(w, r, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(s.ludus.Pin(r.Context()), 3*time.Minute)
	defer cancel()
	target := req.Kind + " " + req.Name + " " + req.Version
	approved := ""
	version, err := s.cat.InstallGalaxy(ctx, p.ID, req, func(digest string) bool {
		person, err := s.id.Person(ctx, loginToken(r))
		if err != nil || person.ID != p.ID || !person.IsAdmin {
			return false
		}
		approved = digest
		s.audit(r, "catalog.approve_galaxy", p.Email, "package", target, "reason", "Global SHA-256 "+digest)
		return true
	})
	if approved != "" {
		outcome := audit.OK
		if err != nil {
			outcome = audit.Failed
		}
		s.audit(r, "catalog.install_galaxy", p.Email, "package", target, "outcome", outcome, "reason", "Global SHA-256 "+approved)
	}
	if s.galaxyOK(w, err) {
		reply(w, http.StatusOK, map[string]string{"version": version})
	}
}

func (s *Server) galaxyOK(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, catalog.ErrGalaxyInput):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, catalog.ErrGalaxyChanged):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, catalog.ErrGalaxyAccess):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, catalog.ErrRegistry), errors.Is(err, catalog.ErrGalaxyInventory), errors.Is(err, catalog.ErrGalaxyInstall):
		fail(w, http.StatusBadGateway, err.Error())
	default:
		s.internal(w, err)
	}
	return false
}

func (s *Server) galaxyPins(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	pins, err := s.cat.GalaxyPins(r.Context())
	if s.galaxyOK(w, err) {
		out := []api.LibraryItem{}
		for _, p := range pins {
			out = append(out, api.LibraryItem{Kind: p.Kind, Name: p.Name, Version: p.Version, Scope: "global"})
		}
		reply(w, http.StatusOK, out)
	}
}
