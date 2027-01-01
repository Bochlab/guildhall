package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
	"github.com/Bochlab/guildhall/internal/rdp"
)

// ssePoll is how often a deploy log's stream checks for news.
const ssePoll = time.Second

// launch takes only a Blueprint ID; the Ludus user always comes from the logged-in person's record.
func (s *Server) launch(w http.ResponseWriter, r *http.Request, p identity.Person, req api.LaunchRequest) {
	if !s.catalogErr(w, s.cat.MayLaunch(r.Context(), s.viewer(p), req.BlueprintID)) {
		return
	}
	rg, err := s.ranges.Launch(r.Context(), p, req.BlueprintID, req.Workstation, ranges.Unit{})
	if s.launchErr(w, err) {
		s.audit(r, "range.launch", p.Email, "range", rg.ID, "blueprint", rg.Blueprint, "version", rg.BlueprintVersion)
		reply(w, http.StatusAccepted, rg)
	}
}

// launchErr writes the reply for a refused launch and reports whether err was nil.
func (s *Server) launchErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ranges.ErrNoBlueprint):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrWorkstation):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ranges.ErrLudusAway):
		fail(w, http.StatusBadGateway, err.Error())
	case errors.Is(err, ranges.ErrRetired), errors.Is(err, ranges.ErrReplaced), errors.Is(err, ranges.ErrNotCandidate), errors.Is(err, ranges.ErrUnitHeld), errors.As(err, new(ranges.LimitError)), errors.As(err, new(ranges.RoleError)), errors.As(err, new(ranges.ReceiptError)), errors.As(err, new(ranges.UnitError)),
		errors.As(err, new(ranges.NotInstalledError)):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		return s.auErr(w, err)
	}
	return err == nil
}

func (s *Server) settings(r *http.Request, _ identity.Person) (any, error) {
	return s.ranges.Settings(r.Context())
}

func (s *Server) setSettings(w http.ResponseWriter, r *http.Request, p identity.Person, req api.Settings) {
	was, err := s.ranges.Settings(r.Context())
	if err == nil {
		err = s.ranges.SetSettings(r.Context(), req)
	}
	switch {
	case errors.Is(err, ranges.ErrBadSettings):
		fail(w, http.StatusBadRequest, err.Error())
	case err != nil:
		s.internal(w, err)
	default:
		what := []any{"range_limit", req.RangeLimit, "server_budget_gb", req.ServerBudgetGB, "max_deploys", req.MaxDeploys, "range_lifetime_hours", req.RangeLifetimeHours, "range_extension", req.RangeExtension}
		if req.ForgeLimitOn != nil {
			what = append(what, "forge_limit_gb", req.ForgeLimitGB, "forge_limit_on", *req.ForgeLimitOn)
		}
		s.audit(r, "settings.change", p.Email, what...)
		if req.InstructorKeys != nil && *req.InstructorKeys != *was.InstructorKeys {
			s.audit(r, map[bool]string{true: "settings.instructor_keys_on", false: "settings.instructor_keys_off"}[*req.InstructorKeys], p.Email)
		}
		if req.SecondPerson != nil && *req.SecondPerson != *was.SecondPerson {
			s.audit(r, map[bool]string{true: "settings.second_person_on", false: "settings.second_person_off"}[*req.SecondPerson], p.Email)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// setWatchersShown counts at once: on the pages that are open too.
func (s *Server) setWatchersShown(w http.ResponseWriter, r *http.Request, p identity.Person, req api.WatchersRequest) {
	s.watchersSet.Lock() // two Admins at once leave the pages as the database has it
	defer s.watchersSet.Unlock()
	changed, err := s.ranges.SetWatchersShown(r.Context(), req.Shown)
	if err != nil {
		s.internal(w, err)
		return
	}
	if changed {
		s.audit(r, map[bool]string{true: "settings.watchers_shown_on", false: "settings.watchers_shown_off"}[req.Shown], p.Email)
	}
	s.hub.show(req.Shown)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listRanges(r *http.Request, p identity.Person) (any, error) {
	list, err := s.ranges.List(r.Context(), p)
	if err == nil {
		err = s.cat.ClosedTo(r.Context(), s.viewer(p), list)
	}
	if err == nil {
		err = s.addWhy(r.Context(), p, list)
	}
	return list, err
}

func (s *Server) getRange(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	rg, err := s.ranges.Get(r.Context(), p, id)
	if !s.rangeErr(w, err) {
		return
	}
	one := []api.Range{rg}
	if s.rangeErr(w, s.addWhy(r.Context(), p, one)) {
		reply(w, http.StatusOK, one[0])
	}
}

// addWhy fills in why each failed Range of list failed, where p may read the deploy log it comes from.
func (s *Server) addWhy(ctx context.Context, p identity.Person, list []api.Range) error {
	for i, rg := range list {
		if rg.State != "failed" || !readsLog(p, rg) {
			continue
		}
		why, err := s.ranges.Why(ctx, rg.ID)
		if errors.Is(err, ranges.ErrNotFound) {
			continue // destroyed since
		} else if err != nil {
			return err
		}
		list[i].Why = why
	}
	return nil
}

func (s *Server) destroyRange(w http.ResponseWriter, r *http.Request, p identity.Person) {
	id, ok := rangeID(w, r)
	if !ok {
		s.audit(r, "range.destroy_refused", p.Email)
		return
	}
	var req api.DestroyRequest
	if r.ContentLength != 0 && !decode(w, r, &req) {
		return
	}
	// The request's event commits with the destroy it starts: if it cannot be kept, nothing starts.
	action := func(d ranges.DestroyRequest) string {
		if d.Retry {
			return "range.destroy_retry"
		}
		return "range.destroy"
	}
	details := func(d ranges.DestroyRequest) []any {
		return []any{"range", id, "owner_id", d.OwnerID, "ludus_range_id", d.LudusRangeID, "reason", d.Reason}
	}
	d, err := s.ranges.Destroy(r.Context(), p, id, req.UseSubmit, requestID(r), func(ctx context.Context, q *db.Queries, d ranges.DestroyRequest) error {
		e, _ := event(r, action(d), p.Email, details(d)...)
		return s.audits.RecordIn(ctx, q, e)
	})
	switch {
	case errors.Is(err, ranges.ErrSubmitWaits): // a question: nothing was asked for yet
		reply(w, http.StatusConflict, api.Error{Error: err.Error(), Code: "submit_waits"})
		return
	case errors.Is(err, ranges.ErrNotFound):
		// Named only by the ID asked for: whether it is someone else's Range or none at all stays unsaid.
		s.audit(r, "range.destroy_refused", p.Email, "range", id)
	case err != nil:
		s.audit(r, "range.destroy_failed", p.Email, details(d)...)
	default:
		s.logAudit(r, action(d), p.Email, details(d)...)
	}
	if s.rangeErr(w, err) {
		w.WriteHeader(http.StatusAccepted)
	}
}

func (s *Server) listOutside(r *http.Request, p identity.Person) (any, error) {
	return s.ranges.ListOutside(r.Context(), p)
}

func (s *Server) extendRange(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	rg, err := s.ranges.Extend(r.Context(), p, id)
	if errors.Is(err, ranges.ErrExtended) || errors.Is(err, ranges.ErrNoExtension) {
		fail(w, http.StatusConflict, err.Error())
	} else if s.rangeErr(w, err) {
		s.audit(r, "range.extend", p.Email, "range", id, "ends_at", rg.EndsAt)
		reply(w, http.StatusOK, rg)
	}
}

// resetRange rolls the person's own Range of a Range Unit back to right after deploy.
func (s *Server) resetRange(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	if s.rangeErr(w, s.ranges.Reset(r.Context(), p, id)) {
		s.audit(r, "range.reset", p.Email, "range", id)
		w.WriteHeader(http.StatusAccepted)
	}
}

func (s *Server) power(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	var req api.PowerRequest
	if !decode(w, r, &req) {
		return
	}
	if s.rangeErr(w, s.ranges.Power(r.Context(), p, id, req.On)) {
		action := "range.power_off"
		if req.On {
			action = "range.power_on"
		}
		s.audit(r, action, p.Email, "range", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// wayIn is a way to a Workstation's screen in the browser: whose Range, how it is reached, and what holds it open.
type wayIn struct {
	way     string // "console", the VM's own screen over Ludus, or "desktop", its remote desktop; "seat-" before it for a runner's
	id      int64
	view    string                                                               // the address that redeems a handle
	console func(context.Context) (ticket, password string, vmid int, err error) // a new ticket of Ludus's
	vm      func(context.Context) (int, error)                                   // the VM the console opens, as Ludus lists it now
	desktop func(context.Context) (ranges.Desktop, error)                        // where the remote desktop is now
	may     func(context.Context) error                                          // nil while the right to it stands
	opened  func() (closed func())                                               // told while it is open, if anybody is
}

// ownWay is the way of a Range's owner or an Admin.
func (s *Server) ownWay(r *http.Request, way string, p identity.Person, id int64) wayIn {
	return wayIn{way: way, id: id, view: fmt.Sprintf("/api/ranges/%d/%s/view", id, way),
		console: func(ctx context.Context) (string, string, int, error) { return s.ranges.Console(ctx, p, id) },
		vm:      func(ctx context.Context) (int, error) { return s.ranges.ConsoleVM(ctx, p, id) },
		desktop: func(ctx context.Context) (ranges.Desktop, error) { return s.ranges.Desktop(ctx, p, id) },
		may: func(ctx context.Context) error {
			now, err := s.sessionPerson(r)
			if err == nil {
				err = s.ranges.MayUse(ctx, now, id)
			}
			return err
		}}
}

// seatWay is the way of whoever runs the Simulation that the Range is a seat of.
func (s *Server) seatWay(r *http.Request, way string, sim, id int64) wayIn {
	seat := func(ctx context.Context) (ranges.Seat, error) {
		l, err := s.session(r)
		if err != nil {
			return ranges.Seat{}, ranges.ErrNotFound
		}
		return s.ranges.Seat(ctx, l, sim, id)
	}
	return wayIn{way: "seat-" + way, id: id, view: fmt.Sprintf("/api/teach/simulations/%d/ranges/%d/%s/view", sim, id, way),
		console: func(ctx context.Context) (string, string, int, error) {
			at, err := seat(ctx)
			if err != nil {
				return "", "", 0, err
			}
			return at.Console(ctx)
		},
		vm: func(ctx context.Context) (int, error) {
			at, err := seat(ctx)
			if err != nil {
				return 0, err
			}
			return at.ConsoleVM(ctx)
		},
		desktop: func(ctx context.Context) (ranges.Desktop, error) {
			at, err := seat(ctx)
			if err != nil {
				return ranges.Desktop{}, err
			}
			return at.Desktop(ctx)
		},
		may: func(ctx context.Context) error { return s.maySeat(ctx, r, sim, id) }}
}

// console returns where the browser opens a VNC console of the Range's Workstation, and its password. The path holds
// an unguessable handle of Guildhall's, never the Ludus ticket, which stays here until the handle is redeemed.
func (s *Server) console(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	s.handOut(w, r, p, s.ownWay(r, "console", p, id))
}

// desktop returns where the browser opens the remote desktop of the Range's Workstation, and the login it ships with,
// which the Range shows its people anyway. It is refused while the tunnel does not work: the console needs none.
func (s *Server) desktop(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	s.handOut(w, r, p, s.ownWay(r, "desktop", p, id))
}

// handOut answers with the address that opens in, once.
func (s *Server) handOut(w http.ResponseWriter, r *http.Request, p identity.Person, in wayIn) {
	if strings.HasSuffix(in.way, "console") {
		ticket, password, vmid, err := in.console(r.Context())
		if s.rangeErr(w, err) {
			reply(w, http.StatusOK, api.Console{Path: s.issue(w, in, issued{personID: p.ID, vmID: vmid, ticket: ticket}), Password: password})
		}
		return
	}
	d, err := in.desktop(r.Context())
	if !s.rangeErr(w, err) {
		return
	}
	if t := s.ranges.Tunnel(); t == nil || !t.Status().Up() {
		fail(w, http.StatusServiceUnavailable, "Guildhall has no tunnel into the Ranges now")
		return
	}
	reply(w, http.StatusOK, api.Desktop{Path: s.issue(w, in, issued{personID: p.ID, vmID: d.VM}), Username: d.Username, Password: d.Password, Windows: d.Windows})
}

// consoleTTL is how long a console handle Guildhall handed out may be redeemed. The browser redeems it at once.
const consoleTTL = time.Minute

// issued is a console handle handed out: the way in, the Range and VM it opens, the person it was handed to, the Ludus
// ticket it stands for when the way is the VNC console, and when.
type issued struct {
	way               string // of its wayIn
	rangeID, personID int64
	vmID              int
	ticket            string
	at                time.Time
}

// errConsoleVM is the Workstation VM having changed under its name since the console was handed out.
var errConsoleVM = errors.New("the Workstation VM changed since this console was opened; open it again from the Range page")

// issue keeps t under a new handle, and returns the path that redeems it.
func (s *Server) issue(w http.ResponseWriter, in wayIn, t issued) string {
	t.way, t.rangeID, t.at = in.way, in.id, s.ranges.Now()
	s.consoles.Range(func(k, v any) bool { // unused handles age out
		if t.at.Sub(v.(issued).at) > consoleTTL {
			s.consoles.CompareAndDelete(k, v)
		}
		return true
	})
	handle := rand.Text()
	s.consoles.Store(handle, t)
	w.Header().Set("Cache-Control", "no-store")
	return in.view + "?" + url.Values{"ticket": {handle}}.Encode()
}

// redeem uses up the handle r carries, or writes why it opens nothing. A handle opens only the Range and VM it was issued
// for, the way it was issued for, once, for the person it was issued to, within consoleTTL. A refused request for another
// person's handle leaves it to them. The caller still asks Ludus whether the VM is the same.
func (s *Server) redeem(w http.ResponseWriter, r *http.Request, p identity.Person, in wayIn, hidden func() error) (issued, bool) {
	handle := r.URL.Query().Get("ticket")
	v, ok := s.consoles.Load(handle)
	t, _ := v.(issued)
	if ok && s.ranges.Now().Sub(t.at) > consoleTTL {
		s.consoles.CompareAndDelete(handle, v)
		ok = false
	}
	if !ok || t.way != in.way || t.rangeID != in.id || t.personID != p.ID {
		if !s.rangeErr(w, hidden()) {
			return issued{}, false // another's Range stays unknown
		}
		fail(w, http.StatusNotFound, "no such console; open it again from the Range page")
		return issued{}, false
	}
	if !s.consoles.CompareAndDelete(handle, v) { // used once: a second redemption racing this one loses
		fail(w, http.StatusNotFound, "no such console; open it again from the Range page")
		return issued{}, false
	}
	return t, true
}

// Register before checking the Range so End either cancels this connection or
// has already removed its grant when we look. No provider polling is needed.
func (s *Server) watchScreen(r *http.Request, id int64) (*http.Request, func()) {
	ctx, cancel := context.WithCancel(r.Context())
	s.screens.Store(&cancel, id)
	return r.WithContext(ctx), func() { s.screens.Delete(&cancel); cancel() }
}

// consoleView and desktopView redeem what console and desktop handed out.
func (s *Server) consoleView(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	s.carry(w, r, p, s.ownWay(r, "console", p, id))
}

func (s *Server) desktopView(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	s.carry(w, r, p, s.ownWay(r, "desktop", p, id))
}

// carry redeems the handle r has for in and carries the screen, checking the login and the Range again: only while Ludus
// confirms that the owner reaches the Range and lists that same VM.
func (s *Server) carry(w http.ResponseWriter, r *http.Request, p identity.Person, in wayIn) {
	r, stop := s.watchScreen(r, in.id)
	defer stop()
	t, ok := s.redeem(w, r, p, in, func() error {
		if in.opened != nil {
			return in.may(r.Context())
		}
		_, err := s.ranges.Get(r.Context(), p, in.id)
		return err
	})
	if !ok {
		return
	}
	if strings.HasSuffix(in.way, "console") {
		s.carryConsole(w, r, in, t)
	} else {
		s.carryDesktop(w, r, p, in, t)
	}
}

// carryConsole proxies the console's WebSocket to Ludus.
func (s *Server) carryConsole(w http.ResponseWriter, r *http.Request, in wayIn, t issued) {
	vmid, err := in.vm(r.Context())
	if !s.rangeErr(w, err) {
		return
	}
	if vmid != t.vmID {
		fail(w, http.StatusConflict, errConsoleVM.Error())
		return
	}
	ctx := r.Context()
	if in.opened != nil {
		defer in.opened()()
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		go func() {
			defer cancel()
			s.whileMay(ctx, in.may, nil)
		}()
	}
	out := r.Clone(ctx)
	out.URL.RawQuery = url.Values{"ticket": {t.ticket}}.Encode()
	s.ludus.ConsoleView(w, out)
}

// whileMay returns once the right to a screen is gone: the login, the Range and who may use it are looked at every
// desktopCheck. alive, if any, is asked then too.
func (s *Server) whileMay(ctx context.Context, may func(context.Context) error, alive func() error) {
	for every := time.NewTicker(s.desktopCheck); ; {
		select {
		case <-ctx.Done():
			every.Stop()
			return
		case <-every.C:
		}
		if may(ctx) != nil || alive != nil && alive() != nil {
			every.Stop()
			return
		}
	}
}

// carryDesktop carries the remote desktop over the tunnel. Which VM it reaches is worked out here: nothing the browser
// says names one.
func (s *Server) carryDesktop(w http.ResponseWriter, r *http.Request, p identity.Person, in wayIn, t issued) {
	if !s.desktops.count(p.ID, 1, maxDesktops) {
		fail(w, http.StatusTooManyRequests, "too many desktops of yours are open: close some")
		return
	}
	defer s.desktops.count(p.ID, -1, maxDesktops)
	d, err := in.desktop(r.Context())
	if !s.rangeErr(w, err) {
		return
	}
	if d.VM != t.vmID {
		fail(w, http.StatusConflict, errConsoleVM.Error())
		return
	}
	// withSocketOrigin compared the origin, on every route.
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return // Accept answered
	}
	defer c.CloseNow()
	if in.opened != nil {
		defer in.opened()()
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// It ends with the right to it. The ping is for a proxy in front, which ends a quiet socket, and for a browser that is
	// gone, which answers none.
	go func() {
		defer cancel()
		s.whileMay(ctx, in.may, func() error {
			alive, done := context.WithTimeout(ctx, s.desktopAnswer)
			defer done()
			return c.Ping(alive)
		})
	}()
	err = rdp.Serve(ctx, websocket.NetConn(ctx, c, websocket.MessageBinary), d.Address, func(ctx context.Context) (net.Conn, error) {
		return s.ranges.Tunnel().Dial(ctx, "tcp", d.Address)
	})
	if err != nil {
		s.log.Info("no remote desktop", "request", requestID(r), "err", diagnosticKind(err))
	}
}

// maxDesktops is how many remote desktops a person may have open at once: each holds a connection through the tunnel.
const maxDesktops = 5

// WithDesktopCheck sets how often an open remote desktop is looked at again, and how long its browser may take to answer.
func WithDesktopCheck(every, answer time.Duration) Option {
	return func(s *Server) { s.desktopCheck, s.desktopAnswer = every, answer }
}

// rdp downloads a .rdp file for the Range's Workstation. It holds no password.
func (s *Server) rdp(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	host, template, err := s.ranges.Workstation(r.Context(), p, id)
	if s.rangeErr(w, err) {
		download(w, "application/x-rdp", fmt.Sprintf("guildhall-%d.rdp", id), ranges.RDP(host, template))
	}
}

// wireGuard passes the owner's WireGuard config through from Ludus; Guildhall never stores it.
func (s *Server) wireGuard(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	conf, err := s.ranges.WireGuard(r.Context(), p, id)
	if s.rangeErr(w, err) {
		// wg-quick names the interface after the file, at most 15 characters.
		download(w, "text/plain; charset=utf-8", fmt.Sprintf("guildhall-%d.conf", id), []byte(conf))
	}
}

func download(w http.ResponseWriter, contentType, name string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write(body)
}

func (s *Server) topology(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	t, err := s.ranges.Topology(r.Context(), p, id)
	if s.rangeErr(w, err) {
		reply(w, http.StatusOK, t)
	}
}

// readsLog reports whether p may read the deploy log of a Range they reach. Ludus prints every VM's role_vars in it: a
// Range Unit's grading secrets, and the flags and logins of a design, which a CTF or an Exam may use too. An Author reads
// every design in the Forge anyway.
func readsLog(p identity.Person, rg api.Range) bool {
	return staff(p) || p.IsAuthor && rg.Course == ""
}

// rangeLog streams the deploy log of one Range, new lines only. Once no deploy is running it sends the last lines and
// an end event, and stops asking Ludus: Ludus reads the whole file at every ask (2.3.11, log_operations.go).
func (s *Server) rangeLog(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	rg, err := s.ranges.Get(r.Context(), p, id)
	if !s.rangeErr(w, err) {
		return
	}
	if !readsLog(p, rg) {
		s.forbid(w, r, p, "a deploy log is shown to staff only, as it can hold flags and credentials")
		return
	}
	cursor := 0
	s.stream(w, r, p, func(p identity.Person) (any, bool, error) {
		rg, err := s.ranges.Get(r.Context(), p, id) // before the log, so a finished deploy's log is whole
		if err != nil {
			return nil, false, err // destroyed, or the session changed hands
		}
		if !readsLog(p, rg) { // the right went, though still logged in
			return nil, false, errForbidden
		}
		done := rg.State == "deployed" || rg.State == "failed" || rg.State == "destroying"
		text, next, err := s.ranges.Log(r.Context(), p, id, cursor)
		if errors.Is(err, ranges.ErrNotFound) {
			return nil, false, err
		} else if err != nil {
			return nil, false, nil // no log yet, or Ludus is busy: try again
		}
		if next < cursor { // a new deploy started a new log
			cursor = 0
			return nil, false, nil
		}
		// Ludus repeats the last partial line when nothing is new, so send whole new lines only, and a last partial
		// line once the deploy is over.
		lines := strings.SplitAfter(text, "\n")
		n := min(next-cursor, len(lines))
		cursor = next
		out := strings.Join(lines[:n], "")
		if last := lines[len(lines)-1]; done && n < len(lines) && !strings.HasSuffix(last, "\n") {
			out += last
		}
		if done {
			err = errStreamDone
		}
		if out == "" {
			return nil, false, err
		}
		return api.LogLines{Text: out}, true, err
	})
}

var (
	// errStreamDone, from a stream's poll, sends what the poll returned and then an end event, and ends the stream.
	errStreamDone = errors.New("the stream is done")
	errForbidden  = errors.New("forbidden")
)

// stream writes server-sent events until the client goes away, the session ends, or poll fails. poll runs every
// ssePoll as the person logged in now. When poll returns errStreamDone, its value is sent, then an "end" event, which
// tells the browser not to reconnect.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, who identity.Person, poll func(identity.Person) (any, bool, error)) {
	end, ok := s.openStream(w, r, who)
	if !ok {
		return
	}
	defer end()
	rc := http.NewResponseController(w)
	for tick := 0; ; tick++ {
		p, err := s.sessionPerson(r)
		if err != nil {
			return
		}
		v, send, err := poll(p)
		done := errors.Is(err, errStreamDone)
		if err != nil && !done {
			return
		}
		msg := ""
		if send {
			b, _ := json.Marshal(v)
			msg = fmt.Sprintf("data: %s\n\n", b)
		} else if tick%15 == 0 {
			msg = ": keepalive\n\n" // so a proxy does not cut a quiet stream
		}
		if done {
			msg += "event: end\ndata: \n\n"
		}
		if msg != "" {
			if _, err := fmt.Fprint(w, msg); err != nil || rc.Flush() != nil || done {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(ssePoll):
		}
	}
}

func rangeID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusNotFound, ranges.ErrNotFound.Error())
	}
	return id, err == nil
}

// rangeErr writes the reply for a failed Range action and reports whether err was nil.
func (s *Server) rangeErr(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ranges.ErrNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ranges.ErrNoWorkstation), errors.Is(err, ranges.ErrNotDeployed), errors.Is(err, ranges.ErrNoReset), errors.Is(err, ranges.ErrResetBusy),
		errors.Is(err, ranges.ErrNoAccess), errors.Is(err, ranges.ErrNotOurs), errors.Is(err, ranges.ErrNoWorkstationVM):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, ranges.ErrLudusUnanswered):
		fail(w, http.StatusBadGateway, ranges.ErrLudusUnanswered.Error())
	case err != nil:
		s.internal(w, err)
	}
	return err == nil
}
