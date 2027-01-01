package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/certs"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// readyWithin bounds the readiness read of the database.
const readyWithin = 2 * time.Second

// live is liveness: the process serves. It calls nothing, so it also answers while the database is down.
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, map[string]string{"status": "live"})
}

// ready is readiness: the app's database answers within readyWithin. It is public, so it says nothing
// else: the cause is for Admins on the Admin page Health and in the log.
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyWithin)
	defer cancel()
	if err := within(ctx, s.ranges.Ready); err != nil {
		s.log.Warn("not ready: the database does not answer", "err", diagnosticKind(err))
		reply(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready"})
		return
	}
	reply(w, http.StatusOK, map[string]string{"status": "ready"})
}

// within runs fn and returns its error, or ctx's once ctx ends first: the answer is bounded even when what fn calls
// does not give up at the deadline itself. fn runs on to its end in the background.
func within(ctx context.Context, fn func(context.Context) error) error {
	done := make(chan error, 1)
	go func() { done <- fn(ctx) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// probeWithin bounds each service check: a hung dependency is down, and the page still answers.
const probeWithin = 3 * time.Second

// service is one row of Service health: how to check it, and what an operator does when it is not ok.
type service struct {
	name, recovery string
	check          func(ctx context.Context) api.ServiceCheck
}

// healthWithin bounds the whole Service health read, the Admin's sign-in check included: a stalled database or a
// pool with no connection free cannot hold the page.
const healthWithin = 5 * time.Second

// healthLate is the generic answer once healthWithin passes; it names no cause.
var healthLate = func() string {
	b, _ := json.Marshal(api.Error{Error: "The health check did not answer in time; try again in a moment", Code: "health_timeout"})
	return string(b)
}()

// health is the Admin page Health, for Admins: every service checked at once, each within
// probeWithin, and the work waiting on them. Every check only reads: reading the page changes nothing.
func (s *Server) health(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	ctx := r.Context()
	if ctx.Err() != nil { // the sign-in check outlived healthWithin: the answer is gone, so nothing is probed
		return
	}
	out := api.ServiceHealth{CheckedAt: time.Now().UTC()}
	var wg sync.WaitGroup
	wg.Go(func() { out.Work = s.checkWork(ctx) })
	out.Services = s.checkServices(ctx)
	wg.Wait()
	reply(w, http.StatusOK, out)
}

func (s *Server) checkServices(ctx context.Context) []api.ServiceCheck {
	list := s.serviceList()
	out := make([]api.ServiceCheck, len(list))
	var wg sync.WaitGroup
	for i, sv := range list {
		wg.Go(func() {
			pctx, cancel := context.WithTimeout(ctx, probeWithin)
			defer cancel()
			done := make(chan api.ServiceCheck, 1)
			go func() { done <- sv.check(pctx) }()
			var c api.ServiceCheck
			select {
			case c = <-done:
			case <-pctx.Done():
				c = api.ServiceCheck{State: "down", Value: "no answer", Detail: fmt.Sprintf("%s did not answer within %s.", sv.name, probeWithin)}
			}
			c.Name = sv.name
			if c.State != "ok" && c.Recovery == "" {
				c.Recovery = sv.recovery
			}
			out[i] = c
		})
	}
	wg.Wait()
	return out
}

func healthy(value, detail string) api.ServiceCheck {
	return api.ServiceCheck{State: "ok", Value: value, Detail: detail}
}

func unwell(state, value, detail string) api.ServiceCheck {
	return api.ServiceCheck{State: state, Value: value, Detail: detail}
}

// said is what an error may show an Admin: for an answer of Ludus, its status, never what it sent back, which may echo a
// login or a secret; Guildhall's own words otherwise.
func said(err error) string {
	var ls *ludus.StatusError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "no answer in time"
	case errors.As(err, &ls):
		return fmt.Sprintf("Ludus answered %d", ls.Status)
	}
	return err.Error()
}

// refusal reports whether an HTTP status is a refusal of Guildhall's key or login, not an outage.
func refusal(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

func (s *Server) serviceList() []service {
	p, engine := s.playback, s.ranges.Engine()
	list := []service{
		{"Database", map[string]string{
			"SQLite":   "Guildhall cannot work without its database: check that the disk with its data directory has space and can be written, and read Guildhall's log.",
			"Postgres": "Guildhall cannot work without its database: check that the Postgres in DATABASE_URL runs and can be reached from here, and read its log.",
		}[engine],
			func(ctx context.Context) api.ServiceCheck {
				if err := s.ranges.Ready(ctx); err != nil {
					return unwell("down", "no answer", engine+" does not answer: "+err.Error()+".")
				}
				return healthy(engine, engine+" answers.")
			}},
		{"Ludus", "Open the Admin page Ludus for each check of the connection, the key and the certificate.", s.ludusService},
		{"Tunnel into Ranges", "", s.tunnelService},
		{"Publisher hosting", "Built-in Courses still play. Fix GUILDHALL_DELIVERY_URL or free the port, then restart Guildhall.",
			func(context.Context) api.ServiceCheck {
				if why := p.Hosting.Reason(); why != "" {
					return unwell("down", "blocked", "Publisher packages cannot be delivered: "+why+".")
				}
				return healthy("ready", "Publisher packages are delivered from "+p.Hosting.Origin()+".")
			}},
		{"Forge storage", "See the Database row.", s.forgeService},
	}
	if s.cert != nil {
		list = append(list, service{"HTTPS certificate", "Put the whole renewed pair at GUILDHALL_TLS_CERT and GUILDHALL_TLS_KEY, where Guildhall's user can read both. It is used within a minute, without a restart.", s.certService})
	}
	return list
}

// WithCertificate gives Service health the certificate Guildhall serves HTTPS with; nil when it does not.
func WithCertificate(p *certs.Pair) Option { return func(s *Server) { s.cert = p } }

// certService is the row of Guildhall's own certificate: whether it is still valid, and whether a newer one was refused.
func (s *Server) certService(context.Context) api.ServiceCheck {
	from, expires, refused := s.cert.Status()
	at := expires.UTC().Format(time.RFC3339)
	why := ""
	if refused != nil {
		why = " The files on disk are refused: " + refused.Error() + "."
	}
	switch now := time.Now(); {
	case now.Before(from):
		return unwell("down", "not valid yet", "The certificate in use on both ports is not valid until "+from.UTC().Format(time.RFC3339)+"."+why)
	case now.After(expires):
		return unwell("down", "expired", "The certificate in use on both ports expired at "+at+"."+why)
	case refused != nil:
		return unwell("degraded", "renewal refused", "Both ports go on with the last good certificate, which expires at "+at+"."+why)
	}
	return healthy("until "+at, "Both ports use a certificate that expires at "+at+".")
}

// tunnelService is the row of the WireGuard tunnel the grader reaches Ranges through. It tells apart a tunnel that never
// connected, one that is down, and one that works while a Range does not answer.
func (s *Server) tunnelService(ctx context.Context) api.ServiceCheck {
	const meanwhile = " Launches and the console work without it; Submits that read a VM wait, and none is used up."
	st := s.ranges.Tunnel().Status()
	down := func(value, detail, recovery string) api.ServiceCheck {
		c := unwell("down", value, detail+meanwhile)
		c.Recovery = recovery
		return c
	}
	udp := "Check that Guildhall's machine may send UDP to " + st.Endpoint + " and that WireGuard runs on the Ludus server (wg show wg0). " +
		"If that address cannot be reached from here, set another one on the Admin page Ludus."
	switch {
	case st.Err != nil:
		return down("not set up", "Guildhall has no tunnel yet: "+st.Err.Error()+".", "Guildhall tries again every minute. See the Ludus row.")
	case st.Handshake.IsZero():
		return down("never connected", "The Ludus WireGuard server at "+st.Endpoint+" has never answered.", udp)
	case !st.Up():
		return down("down", "The Ludus WireGuard server at "+st.Endpoint+" last answered at "+st.Handshake.UTC().Format(time.RFC3339)+".", udp)
	}
	cctx, cancel := context.WithTimeout(ctx, probeWithin*2/3) // so the row says this, not that the probe ran out of time
	defer cancel()
	if s.ranges.Tunnel().Check(cctx) != nil {
		return down("no answer", "The tunnel was up at "+st.Handshake.UTC().Format(time.RFC3339)+", but Ludus does not answer through it now.",
			"It connects again by itself within a minute when the server is back. If this comes and goes, something else uses the WireGuard config of the Ludus user "+st.User+": only this Guildhall may.")
	}
	if u, ok := s.ranges.Unreached(); ok {
		c := unwell("degraded", "Range not reached", "The tunnel works, but a VM of the Range "+u.Range+" did not answer the grader at "+u.At.UTC().Format(time.RFC3339)+".")
		c.Recovery = "Check that the Range is powered on, and that the Ludus user " + st.User + " still has access to it in Ludus."
		return c
	}
	return healthy("up", "The grader reaches Ranges through WireGuard as the Ludus user "+st.User+".")
}

// ludusService is the Ludus row: Ludus answers its version check, and the key is an admin's. A refusal (401, 403)
// is the key's; any other failed answer is an outage; neither is ever ok.
func (s *Server) ludusService(ctx context.Context) api.ServiceCheck {
	if err := s.ludus.Settings().Err; errors.Is(err, ludus.ErrCertChanged) {
		return unwell("down", "certificate changed", "Guildhall stopped calling Ludus: its certificate changed. Check and trust the new one on the Admin page Ludus.")
	} else if err != nil {
		return unwell("down", "not connected", sentence(err))
	}
	own := cmp.Or(s.ludus.Settings().User, "of the admin key")
	failed := func(step string, err error) api.ServiceCheck {
		var se *ludus.StatusError
		switch {
		case errors.Is(err, ludus.ErrRecord):
			return staleRecord("down", "Ludus refuses every call of Guildhall", own)
		case ludus.Unready(err):
			return unwell("down", "not called", sentence(err))
		case errors.As(err, &se) && refusal(se.Status):
			return unwell("degraded", "key refused", fmt.Sprintf("Ludus refused the admin key: the %s answered %d.", step, se.Status))
		case errors.As(err, &se):
			return unwell("down", fmt.Sprintf("error %d", se.Status), fmt.Sprintf("Ludus answered %d to the %s.", se.Status, step))
		}
		return unwell("down", "unreachable", "Ludus does not answer the "+step+" ("+said(err)+").")
	}
	version, err := s.ludus.Version(ctx)
	if err != nil {
		return failed("version check", err)
	}
	user, err := s.ludus.Self(ctx)
	switch {
	case err != nil:
		return failed("key check", err)
	case !user.IsAdmin:
		return unwell("degraded", "not admin", "The key belongs to "+user.UserID+", which is not a Ludus admin.")
	}
	if others := slices.DeleteFunc(s.ludus.Broken(), func(u string) bool { return u == "" }); len(others) > 0 {
		return staleRecord("degraded", "Ludus refuses every call for "+strings.Join(others, ", "), strings.Join(others, ", "))
	}
	return healthy(shortVersion(version), "Ludus "+version+" answers to the admin key.")
}

// staleRecord is the row for a Ludus user whose record still names a Range that is gone.
func staleRecord(state, what, user string) api.ServiceCheck {
	c := unwell(state, "stale record", what+": its record of the user "+user+" still names a Range that is gone.")
	c.Recovery = "Take the missing Range out of that record on the Ludus server: see \"Ludus answers every call with Error saving user\" in the troubleshooting guide. What waits goes on by itself."
	return c
}

// forgeService says how much of its limit the Forge keeps, while there is time to make room.
func (s *Server) forgeService(ctx context.Context) api.ServiceCheck {
	st, err := s.cat.Storage(ctx)
	if err != nil {
		return unwell("down", "not read", "The database does not answer ("+err.Error()+").")
	}
	used := catalog.Size(st.Used)
	if st.Limit == 0 {
		return healthy(used, "The Forge keeps "+used+" of revisions and releases, and has no limit.")
	}
	share := st.Used * 100 / st.Limit
	value := fmt.Sprintf("%d%% used", share)
	detail := "The Forge keeps " + used + " of the " + catalog.Size(st.Limit) + " it may."
	if share < 80 {
		return healthy(value, detail)
	}
	if st.Largest != "" {
		detail += " " + st.Largest + " takes most: " + catalog.Size(st.LargestBytes) + "."
	}
	c := unwell("degraded", value, detail+" Past the limit nobody can save, upload, pull or make a release. Everything else goes on.")
	c.Recovery = "Clear old revisions of a project, under Revisions on its page in the Forge, or delete a project. If the volume has room, raise the Forge limit in Settings."
	return c
}

// lagLimit is how long work may wait before its row reads degraded.
const lagLimit = 5 * time.Minute

// gradeLimit is how long a Submit may wait for its grade before staff are told: a short outage mends itself.
const gradeLimit = time.Hour

// healthActions are the safe recovery actions.
var healthActions = map[string]bool{"grades": true}

// healthAction runs one safe recovery action, for Admins.
func (s *Server) healthAction(w http.ResponseWriter, r *http.Request, p identity.Person) {
	action := r.PathValue("action")
	if !healthActions[action] {
		fail(w, http.StatusNotFound, "no such recovery action")
		return
	}
	n, err := s.ranges.RunNow(r.Context(), action)
	if err != nil {
		s.audit(r, "health.action", p.Email, "recovery", action, "outcome", "failed")
		s.internal(w, err)
		return
	}
	s.audit(r, "health.action", p.Email, "recovery", action, "queued", n)
	reply(w, http.StatusOK, api.HealthAction{Queued: n})
}

// checkWork reads the totals of the background work within probeWithin. Every row is down when they cannot be read.
func (s *Server) checkWork(ctx context.Context) []api.WorkCheck {
	ctx, cancel := context.WithTimeout(ctx, probeWithin)
	defer cancel()
	var wk ranges.Work
	err := within(ctx, func(ctx context.Context) error {
		var err error
		wk, err = s.ranges.Work(ctx)
		return err
	})
	names := []string{"Job queue", "Grading"}
	if err != nil {
		out := make([]api.WorkCheck, len(names))
		for i, n := range names {
			out[i] = api.WorkCheck{Name: n, State: "down", Counts: []api.WorkCount{}, Detail: "Not read: the database does not answer (" + err.Error() + ").",
				Recovery: "See the Database row."}
		}
		return out
	}
	counts := func(kv ...any) []api.WorkCount {
		out := []api.WorkCount{}
		for i := 0; i+1 < len(kv); i += 2 {
			out = append(out, api.WorkCount{Name: kv[i].(string), Value: kv[i+1].(int64)})
		}
		return out
	}
	lagging := func(seconds int64) bool { return time.Duration(seconds)*time.Second > lagLimit }
	state := func(degraded bool) string {
		if degraded {
			return "degraded"
		}
		return "ok"
	}

	jobs := api.WorkCheck{Name: "Job queue", State: state(lagging(wk.JobsOldest)), Counts: counts("waiting", wk.JobsWaiting), OldestSeconds: wk.JobsOldest,
		Detail:   "Background jobs due and not yet taken: Range deploys, grading and sweeps.",
		Recovery: "Jobs wait when Guildhall's workers are busy or stopped. Check Guildhall's log; a restart resumes every job."}

	late := time.Duration(wk.GradesOldest)*time.Second > gradeLimit
	grading := api.WorkCheck{Name: "Grading", State: state(wk.GradesFailed > 0 || late || len(wk.Exams) > 0), OldestSeconds: wk.GradesOldest,
		Counts: counts("waiting", wk.GradesWaiting, "failed", wk.GradesFailed, "given back this week", wk.GradesBack),
		Detail: "Attempts waiting for their grade, those whose grading failed every time it was tried, and those given back, which do not count: their Range went before it could be read, or they waited 3 days. An Exam's Submit waits without a limit."}
	if late {
		grading.Recovery = "An Attempt says itself why it waits (on its person's progress page): most often the tunnel or Ludus, in Services here. Its Range stays until it is graded, for 3 days at most; then the Submit is given back, except an Exam's."
	}
	if wk.GradesFailed > 0 {
		grading.Recovery = "Read why in the Guildhall log (\"giving up on a job\"), fix the cause, then Grade again: each failed Attempt is graded once, on the evidence there is now."
		grading.Action = "grades"
	}
	if len(wk.Exams) > 0 {
		grading.Recovery = strings.TrimSpace(grading.Recovery + " Exam Submits that wait: " + strings.Join(wk.Exams, "; ") + ". Each is graded once its Range can be read. To give one back instead, destroy its Range.")
	}

	return []api.WorkCheck{jobs, grading}
}
