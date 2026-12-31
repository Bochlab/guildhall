package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ranges"
)

func (s *Server) status(w http.ResponseWriter, r *http.Request, p identity.Person) {
	u, err := s.ranges.Usage(r.Context(), p)
	if err != nil {
		s.internal(w, err)
		return
	}
	st := api.Status{Usage: u}
	var lerr error
	if st.LudusVersion, lerr = s.ludus.Version(r.Context()); ludus.Unready(lerr) { // else the pages say that Ludus does not answer
		st.LudusProblem = notConnected(lerr, p.IsAdmin).Error()
	}
	reply(w, http.StatusOK, st)
}

// waiting counts what waits for p where they may enter, for the menu and the switcher between sites.
func (s *Server) waiting(w http.ResponseWriter, r *http.Request, p identity.Person) {
	n := api.Waiting{}
	var err error
	if instructor.may(p) {
		n.Teach, err = s.cat.WaitingReviews(r.Context(), s.viewer(p).Today)
	}
	if err == nil && p.IsAdmin {
		n.Simulations, err = s.cat.Unled(r.Context())
	}
	if err == nil && author.may(p) {
		var set api.Settings
		if set, err = s.ranges.Settings(r.Context()); err == nil {
			n.Forge, err = s.cat.WaitingProjects(r.Context(), p, *set.SecondPerson)
		}
	}
	if err == nil {
		var l identity.Login
		if l, err = s.session(r); err == nil {
			if n.Org, err = s.orgs.Waiting(r.Context(), l); err == nil && l.Owner {
				var left int
				left, err = s.unled(r.Context(), l)
				n.Org += left
			}
		}
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	reply(w, http.StatusOK, n)
}

// unled counts the Simulations of the Work Roles l is an Owner of that nobody but an Admin may run any more.
func (s *Server) unled(ctx context.Context, l identity.Login) (n int, err error) {
	reach, err := s.orgs.Reach(ctx, l)
	if err != nil {
		return 0, err
	}
	runs, err := s.cat.RoleRuns(ctx, l, reach.Runs)
	for _, x := range runs {
		if x.State != "ended" && len(x.Runners.People) == 0 {
			n++
		}
	}
	return n, err
}

func (s *Server) ludusLink(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	ctx := r.Context()
	set := s.ludus.Settings()
	version, verr := s.ludus.Version(ctx)
	user, uerr := s.ludus.Self(ctx)
	l := api.LudusLink{URL: set.URL, KeyPresent: set.KeyPresent, TrustMode: set.TrustMode, Version: version, Endpoint: set.Endpoint,
		URLFromEnv: set.URLEnv, KeyFromEnv: set.KeyEnv, EndpointFromEnv: set.EndpointEnv}
	l.Tier, _ = s.ludus.Tier(ctx)
	trusted, seen, stopped := s.ludus.Certificate()
	l.Fingerprint = trusted
	if stopped {
		l.NewFingerprint = seen
	}
	l.OtherServer = errors.As(verr, new(*ludus.OtherServerError))

	var refused *ludus.StatusError
	var badChain *tls.CertificateVerificationError
	reachable := verr == nil || errors.As(verr, &refused)
	check := func(name, state, value, detail string) {
		l.Checks = append(l.Checks, api.HealthCheck{Name: name, State: state, Value: value, Detail: detail})
	}

	switch {
	case reachable:
		check("Reachable", "ok", "yes", "Ludus answers at "+l.URL+".")
	case ludus.Unready(verr):
		check("Reachable", "fail", "not called", "Not called: "+verr.Error()+".")
	default:
		check("Reachable", "fail", "no", verr.Error())
	}

	switch {
	case !l.KeyPresent:
		check("Admin key", "fail", "missing", "Enter the API key of a Ludus admin user.")
	case uerr == nil && user.IsAdmin:
		check("Admin key", "ok", user.UserID, "The key belongs to the Ludus admin user "+user.UserID+".")
	case uerr == nil:
		check("Admin key", "fail", "not admin", "The key belongs to "+user.UserID+", which is not a Ludus admin.")
	case errors.As(uerr, &refused):
		check("Admin key", "fail", "refused", "Ludus refused the key: "+refused.Message)
	case ludus.Unready(uerr):
		check("Admin key", "fail", "-", "Not checked: Guildhall does not call this server.")
	default:
		check("Admin key", "fail", "-", "Not checked: Guildhall has no answer from Ludus.")
	}

	switch {
	case version == "" && ludus.Unready(verr):
		check("Version", "fail", "unknown", "Unknown: Guildhall does not call this server.")
	case version == "":
		check("Version", "fail", "unknown", "Unknown until Ludus answers.")
	case ludus.Older(version):
		check("Version", "warn", shortVersion(version), "Ludus "+version+" is older than "+ludus.MinVersion+", the release Guildhall supports. It still connects; plan an upgrade.")
	default:
		check("Version", "ok", shortVersion(version), "Ludus "+version+".")
	}

	switch {
	case stopped && trusted == "":
		check("Certificate", "fail", "not confirmed", "Compare its fingerprint with the one the Ludus host shows, then confirm it. Until then Guildhall sends no key.")
	case stopped:
		check("Certificate", "fail", "changed", "The certificate changed. Check the new fingerprint and trust it to resume.")
	case errors.Is(verr, ludus.ErrCertWrong), errors.As(verr, &badChain):
		check("Certificate", "fail", "rejected", verr.Error()+".")
	case trusted == "":
		check("Certificate", "fail", "none", "No certificate accepted yet.")
	case l.TrustMode == ludus.TrustCAFile:
		check("Certificate", "ok", "CA file", "Verified with LUDUS_CA_FILE.")
	case l.TrustMode == ludus.TrustFingerprint:
		check("Certificate", "ok", "fingerprint", "Matches LUDUS_TLS_FINGERPRINT.")
	default:
		check("Certificate", "ok", "pinned", "Confirmed by an Admin, or a public CA vouches for it.")
	}
	lctx, cancel := context.WithTimeout(ctx, 5*time.Second) // a hung tunnel must not hold up the page
	defer cancel()
	switch t := s.tunnelService(lctx); t.State {
	case "ok":
		check("Tunnel into Ranges", "ok", t.Value, t.Detail)
	case "degraded":
		check("Tunnel into Ranges", "warn", t.Value, t.Detail+" "+t.Recovery)
	default:
		check("Tunnel into Ranges", "fail", t.Value, t.Detail+" "+t.Recovery)
	}
	s.hostingCheck(check)
	switch st, err := s.ranges.Settings(ctx); {
	case err != nil:
		check("Server Budget", "fail", "-", "Not checked: "+err.Error())
	case !st.ServerBudgetOn:
		check("Server Budget", "ok", "off", "Off: Ranges may use any RAM. Turn it on in Settings for a shared server.")
	default:
		check("Server Budget", "ok", fmt.Sprintf("%d GB", st.ServerBudgetGB), fmt.Sprintf("Ranges may use %d GB of RAM.", st.ServerBudgetGB))
	}
	reply(w, http.StatusOK, l)
}

// lookAtLudus asks a server who it is before any key goes to it: the page shows its fingerprint to compare.
func (s *Server) lookAtLudus(w http.ResponseWriter, r *http.Request, _ identity.Person, req api.LudusLookRequest) {
	seen, err := s.ludus.Look(r.Context(), req.URL)
	if !s.ludusSetErr(w, err) {
		return
	}
	reply(w, http.StatusOK, api.LudusSeen{URL: seen.URL, Fingerprint: seen.Fingerprint, Issuer: seen.Issuer, Names: append([]string{}, seen.Names...),
		Expires: seen.Expires, Public: seen.Public, Known: seen.Known})
}

// oldServerGone is what an Admin types to give up the Ludus server Guildhall's Ranges are on.
const oldServerGone = "the old server is gone"

// connectLudus takes up a Ludus server. Another one than Guildhall's Ranges are on is refused, with what is there, until
// the Admin types that the old one is gone; then those Ranges are dropped, without a call to any Ludus.
func (s *Server) connectLudus(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LudusConnectRequest) {
	var lost []db.Range
	var leave *ludus.Leave
	reason := func() string {
		if leave.Answers {
			return ranges.ReasonServerAnswered
		}
		return ranges.ReasonServerSilent
	}
	if req.OldServerGone != "" {
		if strings.ToLower(strings.TrimSpace(req.OldServerGone)) != oldServerGone {
			fail(w, http.StatusUnprocessableEntity, "To give up the old server, type: "+oldServerGone+".")
			return
		}
		leave = &ludus.Leave{Anyway: req.Anyway, Record: func(ctx context.Context, q *db.Queries, rows []db.Range) error {
			lost = rows
			e, _ := event(r, "ludus.old_server_gone", p.Email, "ranges", len(rows), "reason", reason())
			events := []audit.Event{e}
			for _, x := range rows {
				e, _ := event(r, "range.server_gone", p.Email, "range", x.ID, "owner_id", x.PersonID, "ludus_range_id", x.LudusRangeID, "reason", reason())
				events = append(events, e)
			}
			for _, e := range events {
				if err := s.audits.RecordIn(ctx, q, e); err != nil {
					return err
				}
			}
			return nil
		}}
	}
	user, err := s.ludus.Connect(r.Context(), req.URL, req.APIKey, req.Fingerprint, leave)
	if len(lost) > 0 && err == nil {
		s.logAudit(r, "ludus.old_server_gone", p.Email, "ranges", len(lost), "reason", reason())
		for _, x := range lost {
			s.logAudit(r, "range.server_gone", p.Email, "range", x.ID, "owner_id", x.PersonID, "ludus_range_id", x.LudusRangeID, "reason", reason())
		}
	}
	if !s.ludusSetErr(w, err) {
		return
	}
	s.audit(r, "ludus.connect", p.Email, "url", s.ludus.URL(), "ludus_user", user.UserID, "fingerprint", req.Fingerprint)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setLudusEndpoint(w http.ResponseWriter, r *http.Request, p identity.Person) {
	var req api.LudusEndpointRequest
	if !decode(w, r, &req) || !s.ludusSetErr(w, s.ludus.SetEndpoint(r.Context(), req.Endpoint)) {
		return
	}
	s.audit(r, "ludus.set_endpoint", p.Email, "endpoint", s.ludus.Endpoint())
	w.WriteHeader(http.StatusNoContent)
}

// ludusSetErr writes the reply for a refused change of the Ludus connection and reports whether err was nil. What it
// says is for the Admin; it is not logged.
func (s *Server) ludusSetErr(w http.ResponseWriter, err error) bool {
	var why ludus.SetupError
	var other *ludus.OtherServerError
	switch {
	case errors.As(err, &why):
		fail(w, http.StatusUnprocessableEntity, why.Error())
	case errors.As(err, &other):
		reply(w, http.StatusConflict, api.LudusOther{Error: sentence(err), Code: "other_server", OldURL: other.URL, Answers: other.Answers, Here: other.Here, Ranges: other.Ranges, Attempts: other.Attempts})
	case errors.Is(err, ludus.ErrMoving):
		fail(w, http.StatusServiceUnavailable, sentence(err))
	case errors.Is(err, ludus.ErrNotConfirmed), errors.Is(err, ludus.ErrFromEnv), errors.Is(err, ludus.ErrFenced):
		fail(w, http.StatusConflict, sentence(err))
	case err != nil:
		s.internal(w, err)
	}
	return err == nil
}

// sentence is an error's words as a sentence for a page.
func sentence(err error) string {
	m := err.Error()
	return strings.ToUpper(m[:1]) + m[1:] + "."
}

func (s *Server) trustCertificate(w http.ResponseWriter, r *http.Request, p identity.Person, req api.TrustRequest) {
	err := s.ludus.Trust(r.Context(), req.Fingerprint)
	if errors.Is(err, ludus.ErrNothingToTrust) {
		fail(w, http.StatusConflict, err.Error())
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	trusted, _, _ := s.ludus.Certificate()
	s.audit(r, "ludus.trust_certificate", p.Email, "fingerprint", trusted)
	w.WriteHeader(http.StatusNoContent)
}

// shortVersion drops the build after "+": 2.3.11+0eae8f02 reads 2.3.11.
func shortVersion(v string) string {
	short, _, _ := strings.Cut(v, "+")
	return short
}

// Ludus lists every owner's Sources to its admin user. Keep this view Admin-only.
func (s *Server) ludusSources(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	data, err := s.ludus.Sources(ctx, r.URL.Query().Get("source"))
	var status *ludus.StatusError
	switch {
	case err == nil:
		reply(w, http.StatusOK, data)
	case errors.Is(err, ludus.ErrSourceID):
		fail(w, http.StatusBadRequest, "Invalid Source ID.")
	case errors.As(err, &status) && status.Status == http.StatusNotFound:
		fail(w, http.StatusNotFound, "Ludus could not find this Source.")
	case ludus.Unready(err):
		s.internal(w, err)
	default:
		fail(w, http.StatusBadGateway, "Could not read Sources from Ludus.")
	}
}

func (s *Server) library(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	ctx, cancel := context.WithTimeout(s.ludus.Pin(r.Context()), 20*time.Second)
	defer cancel()
	data, err := s.cat.Library(ctx)
	libraryReply(w, data, err)
}

func (s *Server) libraryOffers(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	ctx, cancel := context.WithTimeout(s.ludus.Pin(r.Context()), 20*time.Second)
	defer cancel()
	data, err := s.cat.LibraryOffers(ctx)
	libraryReply(w, data, err)
}

func libraryReply(w http.ResponseWriter, data any, err error) {
	var status *ludus.StatusError
	switch {
	case err == nil:
		reply(w, http.StatusOK, data)
	case errors.As(err, &status) && (status.Status == http.StatusUnauthorized || status.Status == http.StatusForbidden):
		fail(w, http.StatusBadGateway, "Ludus refused access. Check the Admin key and its permissions on the Ludus page.")
	default:
		fail(w, http.StatusBadGateway, "Check the connection on the Ludus page, then retry.")
	}
}
