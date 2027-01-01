package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// Whoever runs a Simulation can watch a participant's Workstation and act on it. A machine shows its desktop to one
// connection at a time, so a second one would throw the participant out: instead the participant's own console page, while
// it is open and somebody watches, sends the pictures it shows, and takes the keys and the pointer of whoever helps.
// Pictures pass through memory alone, the last one of a Range is kept only while somebody watches it, and nothing is
// recorded. The participant's page says who watches and who helps before it sends anything. An Admin can have it leave out
// who only watches, whose name then never leaves the server; who helps or connects is always told.

const (
	maxPicture = 4 << 20 // one picture of a screen
	maxWatches = 12      // screens one person may watch at once, and console pages one participant may share
	maxWaiting = 256     // messages that may wait for a slow browser before it is let go
)

// watchHub is who shows a screen and who watches it, by Range.
type watchHub struct {
	sync.Mutex
	at     map[int64]*seatScreen
	hidden bool   // participants are not told who only watches
	news   func() // a page that shows who is where is another one now
}

type seatScreen struct {
	pages    []*socket // the participant's console pages, the last opened of which is the one shown
	asked    bool      // that page was asked for a picture and has not sent one
	watchers []*socket
	helper   *socket        // the watcher whose keys and pointer the page takes
	remote   map[string]int // who has the Workstation open themselves, by name
	picture  []byte
	n        int  // counts the pictures
	moved    bool // who is there, or what they do, may be another than before
}

// socket is one browser. What is for it waits in out, so that a slow one holds up nobody.
type socket struct {
	name string
	out  chan message
	stop context.CancelFunc
	want bool          // a watcher that asked for a picture and has none
	told []api.Watcher // whom a participant's page was told of last; nil before it was told
	seen int           // the last picture it was sent
}

type message struct {
	picture []byte // or
	says    any
}

func (s *socket) send(m message) {
	select {
	case s.out <- m:
	default:
		s.stop() // it takes nothing any more
	}
}

// with changes what is known of a Range, tells both sides what changed for them, and asks for the next picture when one is
// wanted.
func (h *watchHub) with(id int64, do func(*seatScreen)) {
	h.Lock()
	defer h.Unlock()
	x := h.at[id]
	if x == nil {
		if h.at == nil {
			h.at = map[int64]*seatScreen{}
		}
		x = &seatScreen{remote: map[string]int{}}
		h.at[id] = x
	}
	do(x)
	if x.moved {
		x.moved = false
		h.tell(x)
		h.news()
	}
	if len(x.watchers) == 0 {
		x.picture, x.asked = nil, false
	}
	if len(x.pages)+len(x.watchers)+len(x.remote) == 0 {
		delete(h.at, id)
		return
	}
	wanted := false
	for _, w := range x.watchers {
		switch {
		case !w.want:
		case x.picture != nil && w.seen < x.n:
			w.want, w.seen = false, x.n
			w.send(message{picture: x.picture})
		default:
			wanted = true
		}
	}
	if wanted && !x.asked && len(x.pages) > 0 {
		x.asked = true
		// With no picture here the page sends the one it shows, though it did not change.
		x.pages[len(x.pages)-1].send(message{says: api.ShareMessage{Next: true, Whole: x.picture == nil}})
	}
}

// tell has everybody at a Range told who else is there, once what is done to it is done.
func (x *seatScreen) tell() { x.moved = true }

// tell says to everybody at a Range who else is there. A participant's page hears nothing when that is the same for it.
func (h *watchHub) tell(x *seatScreen) {
	names, told := x.names(), h.toParticipant(x)
	for _, p := range x.pages {
		if p.told == nil || !slices.Equal(p.told, told) {
			p.told = told
			p.send(message{says: api.ShareMessage{Who: told}})
		}
	}
	for _, w := range x.watchers {
		says := api.WatchMessage{On: len(x.pages) > 0, Mine: x.helper == w, Shown: !h.hidden}
		if x.helper != nil {
			says.Helper = x.helper.name
		}
		for _, n := range names {
			if n.Name != w.name {
				says.Others = append(says.Others, n)
			}
		}
		w.send(message{says: says})
	}
}

// names is who is at a Range besides its participant, each once, with the most they do there.
func (x *seatScreen) names() []api.Watcher {
	out := []api.Watcher{}
	for name := range x.remote {
		out = append(out, api.Watcher{Name: name, Does: "remote"})
	}
	if x.helper != nil && x.remote[x.helper.name] == 0 {
		out = append(out, api.Watcher{Name: x.helper.name, Does: "control"})
	}
	for _, w := range x.watchers {
		if !slices.ContainsFunc(out, func(o api.Watcher) bool { return o.Name == w.name }) {
			out = append(out, api.Watcher{Name: w.name, Does: "watch"})
		}
	}
	slices.SortFunc(out, func(a, b api.Watcher) int { return bytes.Compare([]byte(a.Name), []byte(b.Name)) })
	return out
}

// toParticipant is what of names the participant is told. It is never nil.
func (h *watchHub) toParticipant(x *seatScreen) []api.Watcher {
	return slices.DeleteFunc(x.names(), func(w api.Watcher) bool { return h.hidden && w.Does == "watch" })
}

// who is what the participant of a Range is told of who is there, for a page that has no console open.
func (h *watchHub) who(id int64) []api.Watcher {
	h.Lock()
	defer h.Unlock()
	if x := h.at[id]; x != nil {
		return h.toParticipant(x)
	}
	return nil
}

// shows reports whether participants are told who only watches, and show changes it, for everybody who is there now too.
func (h *watchHub) shows() bool { h.Lock(); defer h.Unlock(); return !h.hidden }

func (h *watchHub) show(watchers bool) {
	h.Lock()
	defer h.Unlock()
	h.hidden = !watchers
	for _, x := range h.at {
		h.tell(x)
	}
	h.news()
}

// let ends the help of w, if it helps, and has the participant's page let go of every key.
func (x *seatScreen) let(w *socket) bool {
	if x.helper != w || w == nil {
		return false
	}
	x.helper = nil
	for _, p := range x.pages {
		p.send(message{says: api.ShareMessage{Release: true}})
	}
	return true
}

// converse runs one browser's socket until either side ends it: it sends what waits, hands what comes to heard, and looks
// at the right to it again every desktopCheck.
func (s *Server) converse(w http.ResponseWriter, r *http.Request, name string, still func(context.Context) bool, join func(*socket), heard func(*socket, websocket.MessageType, []byte) bool) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // withSocketOrigin compared it
	if err != nil {
		return // Accept answered
	}
	defer c.CloseNow()
	c.SetReadLimit(maxPicture)
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	me := &socket{name: name, out: make(chan message, maxWaiting), stop: stop}
	join(me)
	go func() {
		defer stop()
		every := time.NewTicker(s.desktopCheck)
		defer every.Stop()
		for {
			var m message
			looked := false
			select {
			case <-ctx.Done():
				return
			case m = <-me.out:
			case <-every.C:
				if looked = true; !still(ctx) {
					return
				}
			}
			at, done := context.WithTimeout(ctx, s.desktopAnswer) // from now: the wait above is not the browser's
			var err error
			switch {
			case looked:
				err = c.Ping(at)
			case m.picture != nil:
				err = c.Write(at, websocket.MessageBinary, m.picture)
			default:
				var b []byte
				if b, err = json.Marshal(m.says); err == nil {
					err = c.Write(at, websocket.MessageText, b)
				}
			}
			done()
			if err != nil {
				return
			}
		}
	}()
	for {
		kind, b, err := c.Read(ctx)
		if err != nil || !heard(me, kind, b) {
			return
		}
	}
}

// picture reports whether b starts as a WebP, JPEG or PNG picture does. A browser shows it as a picture and nothing else.
func picture(b []byte) bool {
	return len(b) > 12 && (string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" || bytes.HasPrefix(b, []byte("\xff\xd8\xff")) || bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")))
}

// shareScreen is the participant's own console page: it hears who watches, and sends its pictures when asked.
func (s *Server) shareScreen(w http.ResponseWriter, r *http.Request, p identity.Person, id int64) {
	r, stop := s.watchScreen(r, id)
	defer stop()
	if !s.rangeErr(w, s.ranges.MayShare(r.Context(), p, id)) {
		return
	}
	if !s.watches.count(p.ID, 1, maxWatches) {
		fail(w, http.StatusTooManyRequests, "too many consoles of yours are open: close some")
		return
	}
	defer s.watches.count(p.ID, -1, maxWatches)
	var me *socket
	s.converse(w, r, "", func(ctx context.Context) bool {
		now, err := s.sessionPerson(r)
		return err == nil && s.ranges.MayShare(ctx, now, id) == nil
	}, func(x *socket) {
		me = x
		s.hub.with(id, func(at *seatScreen) {
			at.pages, at.asked, at.picture = append(at.pages, me), false, nil
			at.tell()
		})
	}, func(me *socket, kind websocket.MessageType, b []byte) bool {
		if kind != websocket.MessageBinary || !picture(b) {
			return false
		}
		s.hub.with(id, func(at *seatScreen) {
			if at.pages[len(at.pages)-1] == me && at.asked {
				at.asked, at.picture = false, b
				at.n++
			}
		})
		return true
	})
	if me != nil {
		s.hub.with(id, func(at *seatScreen) {
			at.pages = slices.DeleteFunc(at.pages, func(x *socket) bool { return x == me })
			at.asked, at.picture = false, nil
			if len(at.pages) == 0 {
				at.let(at.helper)
			}
			at.tell()
		})
	}
}

// watchSeat shows whoever runs a Simulation a participant's screen, and passes on their keys and pointer once they help.
func (s *Server) watchSeat(w http.ResponseWriter, r *http.Request, p identity.Person) {
	sim, id := pathID(r), seatRange(r)
	r, stop := s.watchScreen(r, id)
	defer stop()
	if !s.rangeErr(w, s.maySeat(r.Context(), r, sim, id)) {
		return
	}
	if !s.watches.count(p.ID, 1, maxWatches) {
		fail(w, http.StatusTooManyRequests, "too many screens of yours are open: close some")
		return
	}
	defer s.watches.count(p.ID, -1, maxWatches)
	var me *socket
	helped := func() { s.auditSeat(r, p, "simulation.control_end", sim, id) }
	s.converse(w, r, named(p), func(ctx context.Context) bool { return s.maySeat(ctx, r, sim, id) == nil }, func(x *socket) {
		me = x
		s.auditSeat(r, p, "simulation.watch", sim, id)
		s.hub.with(id, func(at *seatScreen) { at.watchers = append(at.watchers, me); at.tell() })
	}, func(me *socket, kind websocket.MessageType, b []byte) bool {
		var says api.WatchRequest
		if kind != websocket.MessageText || json.Unmarshal(b, &says) != nil {
			return false
		}
		began, ended := false, false
		s.hub.with(id, func(at *seatScreen) {
			if says.Next {
				me.want = true
			}
			if says.Control != nil {
				if *says.Control && at.helper == nil && len(at.pages) > 0 {
					at.helper, began = me, true
				} else if !*says.Control {
					ended = at.let(me)
				}
				at.tell()
			}
			if says.Input != nil && at.helper == me && len(at.pages) > 0 {
				at.pages[len(at.pages)-1].send(message{says: api.ShareMessage{Input: says.Input}})
			}
		})
		if began {
			s.auditSeat(r, p, "simulation.control", sim, id)
		} else if ended {
			helped()
		}
		return true
	})
	if me != nil {
		ended := false
		s.hub.with(id, func(at *seatScreen) {
			ended = at.let(me)
			at.watchers = slices.DeleteFunc(at.watchers, func(x *socket) bool { return x == me })
			at.tell()
		})
		if ended {
			helped()
		}
	}
}

func seatRange(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("range"), 10, 64)
	return id
}

// named is what a participant is told somebody is called.
func named(p identity.Person) string {
	if p.Name != "" {
		return p.Name
	}
	return p.Email
}

func (s *Server) auditSeat(r *http.Request, p identity.Person, action string, sim, id int64) {
	s.audit(r, action, p.Email, "range", id, "reason", fmt.Sprintf("simulation:%d", sim))
}

// maySeat is nil while whoever asks may run the Simulation now and the Range is of one of its seats.
func (s *Server) maySeat(ctx context.Context, r *http.Request, sim, id int64) error {
	l, err := s.session(r)
	if err != nil {
		return ranges.ErrNotFound
	}
	return s.ranges.MayInspect(ctx, l, sim, id)
}

// remoteSeat opens the Workstation of a participant who has no console open, for whoever runs the Simulation: its remote
// desktop, or its plain screen. While the participant looks at it, it is refused, as it would take the screen from them.
func (s *Server) remoteSeat(way string) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		sim, id := pathID(r), seatRange(r)
		if !s.rangeErr(w, s.maySeat(r.Context(), r, sim, id)) {
			return
		}
		if s.hub.shown(id) {
			fail(w, http.StatusConflict, errShown)
			return
		}
		s.handOut(w, r, p, s.seatWay(r, way, sim, id))
	}
}

const errShown = "The participant has the Workstation open. Watch it, and take control there."

// shown reports whether the participant has a console page open.
func (h *watchHub) shown(id int64) bool {
	h.Lock()
	defer h.Unlock()
	return h.at[id] != nil && len(h.at[id].pages) > 0
}

// remoteView carries what remoteSeat handed out, and says so to the participant while it is open.
func (s *Server) remoteView(way string) asked {
	return func(w http.ResponseWriter, r *http.Request, p identity.Person) {
		sim, id := pathID(r), seatRange(r)
		in := s.seatWay(r, way, sim, id)
		in.opened = func() func() {
			name := named(p)
			s.hub.with(id, func(at *seatScreen) { at.remote[name]++; at.tell() })
			s.auditSeat(r, p, "simulation.remote", sim, id)
			return func() {
				s.hub.with(id, func(at *seatScreen) {
					if at.remote[name]--; at.remote[name] <= 0 {
						delete(at.remote, name)
					}
					at.tell()
				})
				s.auditSeat(r, p, "simulation.remote_end", sim, id)
			}
		}
		s.carry(w, r, p, in)
	}
}
