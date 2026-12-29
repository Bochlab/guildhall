package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	pathpkg "path"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// leaseCookie holds a launch's lease, on the launch's own path of the publisher site. It is SameSite=Lax: the handoff is
// opened from Guildhall's page, so where the site has another hostname the redirect to the entry is still a cross-site
// navigation, on which a browser sends no Strict cookie.
const leaseCookie = "guildhall-lease"

// WithDelivery sets *h to the handler of the publisher site, which cmd/guildhall serves on its own listener.
func WithDelivery(h *http.Handler) Option {
	return func(s *Server) { s.deliveryOut = h }
}

// delivery is the publisher site (docs/dev/publisher-site.md). Each launch of a publisher's AU has a
// path of its own under it, a random label, and there only:
//
//   - GET /{label}/handoff/{token} trades the launch's single-use handoff for the lease cookie and redirects to the
//     AU's entry, on Guildhall's own host name only for the login that launched it;
//   - GET /{label}/content/{path} serves a file of the leased version's package, ranges included;
//   - POST /{label}/fetch answers the cmi5 one-time fetch;
//   - /{label}/lrs/{resource} answers the AU's own xAPI requests.
//
// Every request is checked again: the lease, the launch still active, the login that launched it, the person's
// access. Anything else is 404. Every answer carries the content policy (contentPolicy).
func (s *Server) delivery() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{label}/handoff/{token}", s.handoff)
	mux.HandleFunc("GET /{label}/content/{path...}", s.deliverContent)
	mux.HandleFunc("POST /{label}/fetch", s.deliverFetch)
	mux.HandleFunc("/{label}/lrs/{resource...}", s.deliverXAPI)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { closed(w, http.StatusNotFound) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy", contentPolicy)
		if strings.HasPrefix(s.playback.Hosting.Origin(), "https:") {
			h.Set("Strict-Transport-Security", strictTransport)
		}
		h.Set("X-Frame-Options", "SAMEORIGIN")
		// A service worker would outlive the lease and answer for the site: its script is never served.
		// Nor is a socket opened on it: the site answers plain requests only.
		if r.Header.Get("Service-Worker") != "" || r.Header.Get("Upgrade") != "" {
			closed(w, http.StatusForbidden)
			return
		}
		if !s.playback.Hosting.Serves(r.Host) {
			closed(w, http.StatusNotFound)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// contentPolicy is the publisher site's CSP: a package plays from the publisher site and nothing else. Its
// scripts may run inline, as authoring tools write them, but may connect, load, frame and submit only to that site.
// It does not hold a script that goes elsewhere: no policy a browser knows stops a page from taking itself to another
// address, with what it read in it. So a package is trusted with what a person types into it. Only the site itself may
// frame it; Guildhall's pages may not.
const contentPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; connect-src 'self'; frame-src 'self'; " +
	"worker-src 'self' blob:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"

// closed answers a refusal on the publisher site, saying nothing of why.
func closed(w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	if status == http.StatusNotFound {
		io.WriteString(w, "Not found.\n")
		return
	}
	io.WriteString(w, "This launch is closed. Open the Course from Guildhall in this browser and launch the AU again.\n")
}

// deliveryWho resolves the person of a stored login as the Learn rule sees them now.
func (s *Server) deliveryWho(ctx context.Context, login []byte) (catalog.Viewer, error) {
	p, err := s.id.PersonByLogin(ctx, login)
	return s.viewer(p), err
}

// refused logs a refused delivery request with what Guildhall knows of it, never a token, and answers it.
func (s *Server) refused(w http.ResponseWriter, r *http.Request, err error, launch int64) {
	var de *catalog.DeliveryError
	if !errors.As(err, &de) {
		s.log.Error("publisher delivery", "route", route(r), "launch", launch, "err", diagnosticKind(err))
		if db.IsBusy(err) {
			busy(w, errors.New("Guildhall is busy; try again in a few seconds"))
			return
		}
		closed(w, http.StatusInternalServerError)
		return
	}
	s.log.Warn("publisher delivery refused", "route", route(r), "launch", launch, "outcome", de.Outcome)
	if launch != 0 { // a refusal for a known launch; a request naming none says nothing of anyone
		s.audit(r, "course.delivery_refused", "", "launch", launch, "route", route(r))
	}
	closed(w, http.StatusForbidden)
}

// route names a delivery route for the log and the audit: a fixed name, never its label, token, path or resource.
func route(r *http.Request) string {
	_, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch name, _, _ := strings.Cut(rest, "/"); name {
	case "handoff", "content", "lrs", "fetch":
		return name
	}
	return "other"
}

func (s *Server) handoff(w http.ResponseWriter, r *http.Request) {
	label := r.PathValue("label")
	// The one place this site looks at a login, and only to refuse a link that another login made.
	var login []byte
	if c, err := r.Cookie(sessionCookie); err == nil {
		login = s.id.LoginKey(c.Value)
	}
	by := "" // whose launch it is, for the audit
	lease, entry, launch, err := s.cat.Handoff(r.Context(), label, r.PathValue("token"), login, func(ctx context.Context, login []byte) (catalog.Viewer, error) {
		p, err := s.id.PersonByLogin(ctx, login)
		by = p.Email
		return s.viewer(p), err
	})
	if err != nil {
		s.refused(w, r, err, launch)
		return
	}
	// The packages share the site's storage: each launch starts with none of an earlier one's.
	w.Header().Set("Clear-Site-Data", `"storage"`)
	http.SetCookie(w, &http.Cookie{Name: leaseCookie, Value: lease, Path: "/" + label + "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.Header().Set("Location", entry)
	w.WriteHeader(http.StatusSeeOther)
	s.log.Info("publisher delivery handed off", "launch", launch)
	s.audit(r, "course.handoff", by, "launch", launch)
}

// leased checks the request's lease on its path.
func (s *Server) leased(w http.ResponseWriter, r *http.Request) (catalog.Delivered, bool) {
	lease := ""
	if c, err := r.Cookie(leaseCookie); err == nil {
		lease = c.Value
	}
	d, err := s.cat.Lease(r.Context(), r.PathValue("label"), lease, s.deliveryWho)
	if err != nil {
		s.refused(w, r, err, d.Launch)
		return d, false
	}
	return d, true
}

func (s *Server) deliverContent(w http.ResponseWriter, r *http.Request) {
	d, ok := s.leased(w, r)
	if !ok {
		return
	}
	path := r.PathValue("path")
	if !d.Serves(path) {
		closed(w, http.StatusNotFound)
		return
	}
	f, err := s.cat.Content(r.Context(), d, path)
	if err != nil {
		s.refused(w, r, err, d.Launch)
		return
	}
	defer f.Close()
	if ct := mediaTypes[strings.ToLower(pathpkg.Ext(path))]; ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeContent(w, r, path, time.Time{}, f)
}

// fetchAnswer is the cmi5 fetch answer (section 8.2): always 200 and JSON, a token or an error code.
func fetchAnswer(w http.ResponseWriter, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(body)
}

func (s *Server) deliverFetch(w http.ResponseWriter, r *http.Request) {
	// Only the publisher site's own page may spend a fetch: a page of the same site on another origin, such as Guildhall's
	// on another port, would send the lease cookie along.
	if r.Header.Get("Origin") != s.playback.Hosting.Origin() {
		s.log.Warn("publisher delivery refused", "route", "fetch", "outcome", "another origin")
		closed(w, http.StatusForbidden)
		return
	}
	d, ok := s.leased(w, r)
	if !ok {
		return
	}
	tok, err := s.cat.Fetch(r.Context(), d)
	switch {
	case errors.Is(err, catalog.ErrFetchUsed):
		fetchAnswer(w, map[string]string{"error-code": "1", "error-text": "Already in use."})
	case errors.As(err, new(*catalog.DeliveryError)):
		s.refused(w, r, err, d.Launch) // the launch ended meanwhile
	case err != nil:
		s.log.Error("publisher delivery fetch", "launch", d.Launch, "err", diagnosticKind(err))
		fetchAnswer(w, map[string]string{"error-code": "3", "error-text": "The launch could not start. Launch the AU again."})
	default:
		s.log.Info("publisher delivery fetched", "launch", d.Launch)
		fetchAnswer(w, map[string]string{"auth-token": tok})
	}
}

// deliverXAPI answers one xAPI request of a launch's page. A write must come from the publisher site's own
// page; a read may carry no Origin, as a same-origin GET does not. The whole body is read first, so the lease, the
// launch and the person's access are checked as they are once it came. The log and the audit name the route and the
// rule, never anything of the request.
func (s *Server) deliverXAPI(w http.ResponseWriter, r *http.Request) {
	if o := r.Header.Get("Origin"); o != s.playback.Hosting.Origin() && (o != "" || r.Method != http.MethodGet) {
		s.log.Warn("publisher xAPI refused", "outcome", "another origin")
		closed(w, http.StatusForbidden)
		return
	}
	lease := ""
	if c, err := r.Cookie(leaseCookie); err == nil {
		lease = c.Value
	}
	resource, launch := strings.TrimPrefix(r.PathValue("resource"), "/"), int64(0)
	err := cmi5.HTTP(w, r, resource, catalog.XAPIBody, func(req cmi5.Request) (a cmi5.Answer, err error) {
		token, _ := strings.CutPrefix(req.Header.Get("Authorization"), "Basic ")
		a, launch, err = s.cat.XAPI(r.Context(), r.PathValue("label"), lease, s.deliveryWho, token, req)
		return a, err
	})
	var no *cmi5.Refusal
	switch {
	case errors.As(err, &no):
		s.log.Warn("publisher xAPI refused", "launch", launch, "method", knownMethod(r.Method), "resource", xapiResource(resource), "outcome", no.Rule)
	case err != nil:
		s.refused(w, r, err, launch)
	}
}

// knownMethod and xapiResource name a request's method and xAPI resource for the log: one of a fixed few, else
// "other", never what the page wrote.
func knownMethod(m string) string {
	switch m {
	case "GET", "HEAD", "PUT", "POST", "DELETE", "OPTIONS":
		return m
	}
	return "other"
}

func xapiResource(r string) string {
	switch r {
	case "statements", "activities/state", "agents/profile", "activities", "activities/profile", "agents", "about":
		return r
	}
	return "other"
}
