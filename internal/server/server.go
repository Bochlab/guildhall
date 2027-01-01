// Package server is Guildhall's HTTP JSON API and the embedded UI.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/certs"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lms"
	"github.com/Bochlab/guildhall/internal/lrs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/org"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// sessionCookie holds the login. A browser that knows the __Host-Http- prefix (Chrome and Edge 140, Firefox 143, by MDN's
// browser-compat-data) takes the cookie only from Guildhall's own answers, over HTTPS, for this host and every
// path. Any other, every Safari among them, takes it as __Host-, from a script too. The publisher site may be a port of
// the same host, and cookies do not tell ports apart: a package's script can read this one in no browser, but could plant
// its own in those, so no package opens in them there (hosting.SharesHost).
const sessionCookie = "__Host-Http-guildhall_session"

type Server struct {
	id     *identity.Identity
	ludus  *ludus.Client
	cat    *catalog.Catalog
	orgs   *org.Orgs
	ranges *ranges.Ranges
	log    *slog.Logger
	url    string // GUILDHALL_URL
	origin string // its scheme and host, which a page of Guildhall names as its Origin
	// plainHTTP: GUILDHALL_URL is http:// and not localhost, so browsers drop the Secure session cookie.
	plainHTTP bool
	// consoles maps each console handle handed out to what it was issued for (issued).
	consoles sync.Map
	// screens maps each active browser transport to its Range, including upgrades in flight.
	screens sync.Map
	// playback is the publisher site (WithPlayback).
	playback Playback
	// cert is the certificate Guildhall serves HTTPS with, nil when it does not (WithCertificate).
	cert *certs.Pair
	// audits keeps the allowlisted events (audit.go).
	audits *audit.Log
	// deliveryOut receives the publisher site's handler (WithDelivery).
	deliveryOut *http.Handler
	// previews are the staff Previews.
	previews *catalog.Previews
	// lrs is who else reads the records, and the copy (WithLRS).
	lrs *lrs.LRS
	// lms are the launches of other LMSs (WithLMS).
	lms *lms.LMS
	// imports holds one of its slots for each upload, large save and Git read under way, which hold their files in memory.
	imports chan struct{}
	// calls holds one of its slots for each large request of an agent, from before it is read. The save in it takes one of
	// imports too, so these are apart.
	calls chan struct{}
	// callWait is how long such a request may take to arrive (WithCallWait).
	callWait time.Duration
	// inner answers a request whose origin was checked, and mux is its routes: an event stream asks them again (events.go).
	inner http.Handler
	mux   *http.ServeMux
	// looks holds one of its slots for each answer a stream reads, and streams counts each person's open ones.
	looks chan struct{}
	// streamIdle is how often a stream with no news speaks (WithStreamIdle).
	streamIdle time.Duration
	streams    openOf
	// desktops counts the remote desktops each person has open.
	desktops openOf
	// hub is who watches which participant's screen, and watches counts the screens each person watches or shares.
	hub     watchHub
	watches openOf
	// watchersSet is held while an Admin changes whether participants are shown who watches.
	watchersSet sync.Mutex
	// desktopCheck is how often an open one is looked at again (WithDesktopCheck).
	desktopCheck time.Duration
	// desktopAnswer is how long the browser may take to answer a ping, or to take what it is sent.
	desktopAnswer time.Duration
}

// New returns the HTTP handler. publicURL is GUILDHALL_URL; ui is the built UI and may be nil.
func New(id *identity.Identity, lc *ludus.Client, cat *catalog.Catalog, rg *ranges.Ranges, log *slog.Logger,
	publicURL string, ui fs.FS, opts ...Option) (http.Handler, error) {
	s := &Server{id: id, ludus: lc, cat: cat, orgs: org.New(cat), ranges: rg, log: log, url: publicURL, imports: make(chan struct{}, 2), calls: make(chan struct{}, 2), looks: make(chan struct{}, 2), streamIdle: defaultStreamIdle, desktopCheck: 20 * time.Second, desktopAnswer: 20 * time.Second, callWait: 30 * time.Second}
	s.hub.news = rg.Tell
	set, err := rg.Settings(context.Background())
	if err != nil {
		return nil, err
	}
	s.hub.hidden = !set.WatchersShown
	for _, o := range opts {
		o(s)
	}
	if s.audits == nil {
		return nil, errors.New("server: no audit log (WithAudit)")
	}
	if s.lrs == nil {
		return nil, errors.New("server: no record store (WithLRS)")
	}
	if s.lms == nil {
		return nil, errors.New("server: no launches of other LMSs (WithLMS)")
	}
	s.previews = cat.NewPreviews(rg.Now)
	if s.deliveryOut != nil {
		*s.deliveryOut = withRequestID(s.delivery())
	}
	mux := http.NewServeMux()
	s.mux, s.inner = mux, s.pinned(s.withKeys(s.withLaunched(mux)))
	if err := s.register(mux, s.routes(ui)); err != nil {
		return nil, err
	}

	// CSRF: reject cross-origin browser requests on every unsafe method.
	csrf := http.NewCrossOriginProtection()
	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("GUILDHALL_URL must be an absolute URL such as https://guildhall.example.com")
	}
	s.plainHTTP = plainHTTP(u)
	s.origin = u.Scheme + "://" + u.Host
	if err := csrf.AddTrustedOrigin(s.origin); err != nil {
		return nil, err
	}
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusForbidden, "cross-origin request refused")
	}))
	return withRequestID(withAppPolicy(u.Scheme == "https", s.withoutSiteHost(withSocketOrigin(s.origin, csrf.Handler(s.inner))))), nil
}

// pinned ties each request to the Ludus server Guildhall works with when it comes in: what it reads of people and Ranges is
// that server's, and is never used on another one.
func (s *Server) pinned(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(s.ludus.Pin(r.Context())))
	})
}

// withoutSiteHost refuses every request on the publisher site's own host name, where a package's script can plant a login.
func (s *Server) withoutSiteHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.playback.Hosting.Claims(r.Host) {
			fail(w, http.StatusMisdirectedRequest, "This address is for publishers' packages only. Open Guildhall at "+s.url+".")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func plainHTTP(u *url.URL) bool {
	if u.Scheme != "http" || u.Hostname() == "localhost" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip == nil || !ip.IsLoopback()
}

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	needed, err := s.id.SetupNeeded(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	reply(w, http.StatusOK, api.SetupStatus{Needed: needed, SSO: s.id.SSO(), PlainHTTP: s.plainHTTP})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var req api.SetupRequest
	if !decode(w, r, &req) {
		return
	}
	p, err := s.id.Setup(r.Context(), req.Token, req.Email, req.Password, req.Alone)
	switch {
	case errors.Is(err, identity.ErrSetupDone):
		fail(w, http.StatusGone, err.Error())
	case errors.Is(err, identity.ErrBadToken), errors.Is(err, identity.ErrNoSetupToken):
		s.audit(r, "setup.refused", "", "reason", err.Error())
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, identity.ErrBadEmail), errors.Is(err, identity.ErrBadPassword):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, identity.ErrBusy):
		busy(w, err)
	case err != nil:
		s.internal(w, err)
	default:
		s.audit(r, "setup.first_admin", p.Email, "person", p.Email)
		if req.Alone {
			s.audit(r, "settings.second_person_off", p.Email)
		}
		reply(w, http.StatusCreated, me(p))
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req api.LoginRequest
	if !decode(w, r, &req) {
		return
	}
	token, p, err := s.id.Login(r.Context(), client(r), req.Email, req.Password)
	switch {
	case errors.Is(err, identity.ErrBadLogin):
		s.audit(r, "login.refused", loginActor(req.Email), "reason", "wrong email or password")
		fail(w, http.StatusUnauthorized, err.Error())
		return
	case errors.Is(err, identity.ErrTooMany):
		s.audit(r, "login.refused", loginActor(req.Email), "reason", "too many failures")
		fail(w, http.StatusTooManyRequests, err.Error())
		return
	case errors.Is(err, identity.ErrBusy):
		busy(w, err)
		return
	case errors.Is(err, identity.ErrDisabled):
		s.audit(r, "login.refused", loginActor(req.Email), "reason", "disabled")
		fail(w, http.StatusForbidden, err.Error())
		return
	case err != nil:
		s.internal(w, err)
		return
	}
	setCookie(w, token, int(identity.SessionTTL/time.Second))
	s.audit(r, "login", p.Email)
	reply(w, http.StatusOK, me(p))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	// The login is deleted whatever state it is in; only a store failure leaves it, and the reply says so.
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		email, err := s.id.Logout(r.Context(), c.Value)
		switch {
		case errors.Is(err, identity.ErrNoSession): // already ended
		case err != nil:
			s.internal(w, err)
			return
		default:
			s.audit(r, "logout", email)
		}
		s.previews.ForgetSession(catalog.SessionKey(c.Value))
	}
	setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// revokeAll signs everyone out but the Admin who asks, who stays in so an Admin always remains.
func (s *Server) revokeAll(w http.ResponseWriter, r *http.Request, p identity.Person) {
	c, _ := r.Cookie(sessionCookie) // admin found the login by it
	n, err := s.id.RevokeAll(r.Context(), c.Value)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.audit(r, "sessions.revoke_all", p.Email, "ended", n)
	reply(w, http.StatusOK, api.SessionsRevoked{Ended: n})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, p identity.Person) {
	l, err := s.session(r)
	s.replyMe(w, r, l, err)
}

// viewAs has this login work in one role of its person, or in all again. They need no right they gave up to do so, and
// no other login of theirs changes.
func (s *Server) viewAs(w http.ResponseWriter, r *http.Request, _ identity.Person, req api.ViewAs) {
	l, err := s.id.WorkAs(r.Context(), loginToken(r), req.Role)
	s.replyMe(w, r, l, err)
}

// replyMe answers with who is logged in, unless err says why not.
func (s *Server) replyMe(w http.ResponseWriter, r *http.Request, l identity.Login, err error) {
	var xp map[int64]int
	var key bool
	if err == nil {
		xp, err = s.ranges.XP(r.Context(), l.ID)
	}
	if err == nil {
		key, err = s.ranges.MayHoldKey(r.Context(), l.Person)
	}
	switch {
	case errors.Is(err, identity.ErrNotTheirRole):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, identity.ErrNoSession):
		fail(w, http.StatusUnauthorized, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		m := me(l.Person)
		m.XP, m.Launched, m.Sites, m.Roles, m.ViewAs, m.LudusKey = xp[l.ID], l.LmsID.Valid, sitesOf(l), l.Roles, l.ViewAs, key
		reply(w, http.StatusOK, m)
	}
}

// asking returns the login that asks, or writes the error reply.
func (s *Server) asking(w http.ResponseWriter, r *http.Request) (identity.Login, bool) {
	l, err := s.session(r)
	if errors.Is(err, identity.ErrNoSession) {
		fail(w, http.StatusUnauthorized, err.Error())
		return l, false
	} else if err != nil {
		s.internal(w, err)
		return l, false
	}
	if a, ok := w.(*answer); ok {
		a.admin = l.IsAdmin
	}
	return l, true
}

// person returns who is logged in, or writes the error reply.
func (s *Server) person(w http.ResponseWriter, r *http.Request) (identity.Person, bool) {
	l, ok := s.asking(w, r)
	return l.Person, ok
}

// session is the login of r. An API key is one too, with the rights identity.ByKey gives it.
func (s *Server) session(r *http.Request) (identity.Login, error) {
	if k, ok := keyed(r); ok {
		return k.Login, nil
	}
	return s.id.Session(r.Context(), loginToken(r))
}

func (s *Server) sessionPerson(r *http.Request) (identity.Person, error) {
	l, err := s.session(r)
	return l.Person, err
}

// loginToken is the session token r carries, or empty.
func loginToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func tryAgain(w http.ResponseWriter, why string) {
	w.Header().Set("Retry-After", "5")
	reply(w, http.StatusServiceUnavailable, api.Error{Error: why, Code: "busy"})
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	if ludus.Unready(err) { // not a fault: an Admin has something to do first
		a, ok := w.(*answer)
		fail(w, http.StatusServiceUnavailable, sentence(notConnected(err, ok && a.admin)))
		return
	}
	request := w.Header().Get("X-Request-Id")
	code := request[:min(8, len(request))]
	s.log.Error("request failed", "code", code, "request", request, "err", diagnosticKind(err))
	if db.IsBusy(err) { // nothing of the write was kept
		tryAgain(w, "Guildhall is busy. Try again in a few seconds.")
		return
	}
	fail(w, http.StatusInternalServerError, "Something went wrong in Guildhall. Try again, and if it happens again, give an Admin the code "+code+": Guildhall's log says there what it was.")
}

// readErr reports whether a read worked, and answers when it did not: nothing can be wrong with it but Guildhall.
func (s *Server) readErr(w http.ResponseWriter, err error) bool {
	if err != nil {
		s.internal(w, err)
	}
	return err == nil
}

// answer is what a request is answered on, and whether an Admin asked (person).
type answer struct {
	http.ResponseWriter
	admin bool
}

// Unwrap is for http.ResponseController: streams flush, and the console takes the connection over.
func (a *answer) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// errNotConnected is what anyone but an Admin reads of a ludus.Unready error, which says what of the server is wrong.
var errNotConnected = errors.New("the Ludus server is not connected right now. An Admin has to look at the connection")

func notConnected(err error, admin bool) error {
	if admin {
		return err
	}
	return errNotConnected
}

func me(p identity.Person) api.Me {
	return api.Me{ID: p.ID, Email: p.Email, Name: p.Name, IsAdmin: p.IsAdmin, IsInstructor: p.IsInstructor, IsAuthor: p.IsAuthor, Avatar: p.Avatar}
}

func setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool { return decodeUpTo(w, r, v, 1<<20) }

// decodeUpTo is decode with a body of at most limit bytes.
func decodeUpTo(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) { reply(w, status, api.Error{Error: msg}) }

// busy answers a sign-in that found every password check taken (identity.SignInLimits).
func busy(w http.ResponseWriter, err error) {
	w.Header().Set("Retry-After", "5")
	fail(w, http.StatusServiceUnavailable, err.Error())
}

// Errors can embed the full URL, remote response or a database value. Keep
// the request ID and failure class without rendering untrusted text.
func diagnosticKind(err error) string {
	switch {
	case db.IsBusy(err):
		return "database busy"
	case errors.Is(err, context.Canceled):
		return "request cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline exceeded"
	default:
		return fmt.Sprintf("%T", err)
	}
}
