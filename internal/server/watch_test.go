package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// screen is a browser on one end of a participant's screen: the participant's own console page, or somebody who watches.
type screen struct {
	*app
	c *websocket.Conn
}

func (a *app) screen(path, cookie string) (screen, int) {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(a.t.Context(), 10*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(ctx, a.url+path, &websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie}}})
	if res == nil {
		a.t.Fatal(err)
	}
	if err != nil {
		return screen{}, res.StatusCode
	}
	a.t.Cleanup(func() { c.CloseNow() })
	return screen{a, c}, res.StatusCode
}

func (s screen) says(v any) {
	s.t.Helper()
	b, _ := json.Marshal(v)
	if err := s.c.Write(s.t.Context(), websocket.MessageText, b); err != nil {
		s.t.Fatal(err)
	}
}

func (s screen) shows(picture string) {
	s.t.Helper()
	if err := s.c.Write(s.t.Context(), websocket.MessageBinary, []byte(picture)); err != nil {
		s.t.Fatal(err)
	}
}

// hears reads until a message is as wanted, and fails when none comes. A picture is {"picture": its bytes}.
func (s screen) hears(what string, want func(map[string]any) bool) map[string]any {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 5*time.Second)
	defer cancel()
	var last []string
	for {
		kind, b, err := s.c.Read(ctx)
		if err != nil {
			s.t.Fatalf("%s: %v, after %v", what, err, last)
		}
		m := map[string]any{"picture": string(b)}
		if kind == websocket.MessageText {
			m = nil
			if err := json.Unmarshal(b, &m); err != nil {
				s.t.Fatal(err)
			}
		}
		if want(m) {
			return m
		}
		last = append(last, string(b))
	}
}

// ends waits until the server closes it.
func (s screen) ends(what string) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := s.c.Read(ctx); err != nil {
			if ctx.Err() != nil {
				s.t.Fatalf("%s: it is still open", what)
			}
			return
		}
	}
}

func next(m map[string]any) bool  { return m["next"] == true }
func mine(m map[string]any) bool  { return m["mine"] == true }
func alone(m map[string]any) bool { return m["on"] == true && m["mine"] == nil && m["helper"] == nil }
func shot(p string) func(map[string]any) bool {
	return func(m map[string]any) bool { return m["picture"] == p }
}
func whoIs(want string) func(map[string]any) bool {
	return func(m map[string]any) bool {
		list, told := m["who"].([]any)
		var got []string
		for _, x := range list {
			got = append(got, fmt.Sprint(x.(map[string]any)["name"], " ", x.(map[string]any)["does"]))
		}
		return told && strings.Join(got, ", ") == want
	}
}

const jpeg = "\xff\xd8\xff\xe0 a picture of the screen: "

// liveSeat is a drill whose one participant has a Range in a Simulation that goes on, which coach runs.
type liveSeat struct {
	*drill
	coach, alex       string
	alexID            any
	path, seat, share string
	rangeID           float64
}

func newLiveSeat(t *testing.T) liveSeat {
	t.Helper()
	d := newDrill(t)
	d.desktopCheck = 50 * time.Millisecond
	d.start()
	l := liveSeat{drill: d}
	_, l.coach = d.person("coach", true)
	l.alexID, l.alex = d.person("alex", false)
	l.path = d.run(l.coach, "Watched", nil, l.alexID)
	d.up(l.coach, l.path)
	l.rangeID = d.seat(l.path, l.alexID)["rangeId"].(float64)
	l.seat = fmt.Sprintf("%s/ranges/%v", l.path, l.rangeID)
	l.share = fmt.Sprintf("/api/ranges/%v/share", l.rangeID)
	return l
}

// audits are what the audit keeps of who was at a participant's Workstation, the oldest first.
func (l liveSeat) audits() (out []string) {
	l.t.Helper()
	for _, e := range l.auditEvents(l.admin, nil) {
		if e["target"] == fmt.Sprintf("range:%v", l.rangeID) && strings.HasPrefix(e["action"].(string), "simulation.") {
			if e["reason"] != "simulation:"+l.path[strings.LastIndex(l.path, "/")+1:] {
				l.t.Errorf("%v says no Simulation", e)
			}
			out = append(out, strings.TrimPrefix(e["action"].(string), "simulation."))
		}
	}
	slices.Reverse(out)
	return out
}

// keeps waits for the audit to hold want, as the last of it is written once a browser is gone.
func (l liveSeat) keeps(want ...string) {
	l.t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if got := l.audits(); slices.Equal(got, want) {
			return
		} else if time.Now().After(end) {
			l.t.Fatalf("the audit has %v, want %v", got, want)
		}
	}
}

// Whoever runs a Simulation sees what the participant sees, who is told of it first, and nobody else does.
func TestWhoRunsASimulationWatchesAParticipantsScreen(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	_, other := l.person("other", true)
	_, bea := l.person("bea", false)
	watch, share := l.seat+"/watch", l.share
	for what, x := range map[string]struct {
		path, cookie string
		want         int
	}{
		"an Instructor who does not run it":    {watch, other, 404},
		"the participant":                      {watch, l.alex, 403},
		"another learner":                      {watch, bea, 403},
		"another learner's console page":       {share, bea, 404},
		"whoever runs it as if it were theirs": {share, l.coach, 404},
		"an Admin, whose Range it is not":      {share, l.admin, 404},
		"a Range that is no seat of it":        {l.path + "/ranges/999/watch", l.coach, 404},
		"a Simulation that has no such Range":  {"/api/teach/simulations/999/ranges/" + fmt.Sprint(l.rangeID) + "/watch", l.coach, 404},
	} {
		if _, status := l.screen(x.path, x.cookie); status != x.want {
			t.Errorf("%s: %d, want %d", what, status, x.want)
		}
	}

	coach, status := l.screen(watch, l.coach)
	if status != 101 {
		t.Fatalf("watch: %d", status)
	}
	coach.says(map[string]any{"next": true})
	if m := coach.hears("nobody shows anything", func(m map[string]any) bool { return m["picture"] == nil }); m["on"] != false {
		t.Fatalf("before the participant opens it: %v", m)
	}
	alex, status := l.screen(share, l.alex)
	if status != 101 {
		t.Fatalf("share: %d", status)
	}
	// The name comes before anybody asks for a picture.
	if m := alex.hears("who watches", func(map[string]any) bool { return true }); !whoIs("coach@example.com watch")(m) {
		t.Fatalf("the participant is told %v first", m)
	}
	if m := alex.hears("a picture is wanted", next); m["whole"] != true {
		t.Fatalf("the first picture may be one that did not change: %v", m)
	}
	alex.shows(jpeg + "1")
	coach.hears("the first picture", shot(jpeg+"1"))
	coach.says(map[string]any{"next": true})
	if m := alex.hears("the next one is wanted", next); m["whole"] != nil {
		t.Fatalf("the same picture twice: %v", m)
	}
	// Somebody who comes later sees what is there, though nothing moves.
	admin, _ := l.screen(watch, l.admin)
	admin.says(map[string]any{"next": true})
	admin.hears("the picture that is there", shot(jpeg+"1"))
	alex.hears("both are named", whoIs(adminEmail+" watch, coach@example.com watch"))
	alex.shows(jpeg + "2")
	coach.hears("the second picture", shot(jpeg+"2"))
	if x := l.see(l.alex, strings.Replace(l.path, "teach", "learn", 1)); len(sliceOf(x["watchers"])) != 2 {
		t.Errorf("the participant's Simulation page names %v", x["watchers"])
	}
	if x := l.see(l.coach, l.path); x["watchers"] != nil {
		t.Errorf("the roster says who watches: %v", x["watchers"])
	}
	l.keeps("watch", "watch")

	// What is no picture ends the page that sent it, and is passed on to nobody.
	coach.says(map[string]any{"next": true})
	alex.hears("one more is wanted", next)
	alex.shows("<script>alert(1)</script>")
	alex.ends("no picture")
	coach.hears("the page is gone", func(m map[string]any) bool {
		if m["picture"] != nil {
			t.Fatalf("passed on: %v", m)
		}
		return m["on"] == false
	})
}

// The last one who watched left while the page was asked for a change. The next one is shown the screen all the same, though
// nothing on it moves.
func TestAStillScreenIsShownToWhoComesNext(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	alex, _ := l.screen(l.share, l.alex)
	for i := range 2 {
		coach, _ := l.screen(l.seat+"/watch", l.coach)
		coach.says(map[string]any{"next": true})
		alex.hears(fmt.Sprint("all of it is wanted, time ", i+1), func(m map[string]any) bool { return m["next"] == true && m["whole"] == true })
		alex.shows(jpeg)
		coach.hears("the screen", shot(jpeg))
		coach.says(map[string]any{"next": true})
		alex.hears("a change is wanted", next)
		coach.c.CloseNow()
		alex.hears("nobody is left", whoIs(""))
	}
}

// Nothing moves on a screen, so nothing is sent for longer than a browser may take to answer. It stays open all the same: the
// wait for the next look at it is not the browser's.
func TestAStillScreenStaysOpen(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	l.desktopCheck, l.desktopAnswer = time.Second, time.Second // as long as each other, as they are outside the tests
	l.start()
	alex, _ := l.screen(l.share, l.alex)
	alex.hears("nobody is there", whoIs(""))
	time.AfterFunc(2500*time.Millisecond, func() { l.screen(l.seat+"/watch", l.coach) })
	alex.hears("it is still open when somebody comes", whoIs("coach@example.com watch"))
}

// One of those who watch takes the keyboard and the pointer at a time, and the participant is told who.
func TestOnePersonAtATimeHelpsOnAParticipantsScreen(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	alex, _ := l.screen(l.share, l.alex)
	coach, _ := l.screen(l.seat+"/watch", l.coach)
	admin, _ := l.screen(l.seat+"/watch", l.admin)
	key := func(code string) map[string]any {
		return map[string]any{"input": map[string]any{"do": "key", "code": code}}
	}
	pressed := func(m map[string]any) bool { return m["input"] != nil }

	coach.hears("the screen is there", alone)
	coach.says(key("KeyA"))                                                 // without taking control it goes nowhere
	learn := l.follow(strings.Replace(l.path, "teach", "learn", 1), l.alex) // the page the participant has beside it, or instead
	waitEvent(t, learn, `"does":"watch"`)
	coach.says(map[string]any{"control": true})
	coach.hears("control", mine)
	waitEvent(t, learn, `"does":"control"`)
	alex.hears("who helps", whoIs(adminEmail+" watch, coach@example.com control"))
	admin.says(map[string]any{"control": true})
	admin.hears("somebody helps already", func(m map[string]any) bool { return m["helper"] == "coach@example.com" && m["mine"] == nil })
	admin.says(key("KeyB"))
	coach.says(key("KeyC"))
	if m := alex.hears("a key", pressed); m["input"].(map[string]any)["code"] != "KeyC" {
		t.Fatalf("a key of who does not help came through: %v", m)
	}
	coach.says(map[string]any{"control": false})
	alex.hears("every key is let go", func(m map[string]any) bool { return m["release"] == true })
	admin.hears("nobody helps", alone)
	admin.says(map[string]any{"control": true})
	admin.hears("control goes to the other", mine)
	// It ends with who has it, too.
	admin.c.CloseNow()
	alex.hears("let go again", func(m map[string]any) bool { return m["release"] == true })
	alex.hears("one is left", whoIs("coach@example.com watch"))
	l.keeps("watch", "watch", "control", "control_end", "control", "control_end")
}

// Watching ends with the right to it: the Range, the seat, the Simulation, the login and who runs it.
func TestWatchingEndsWithTheRightToIt(t *testing.T) {
	t.Parallel()
	for what, end := range map[string]func(l liveSeat){
		"who runs it": func(l liveSeat) {
			me := l.personID(l.admin, adminEmail)
			l.must(200, l.who(l.admin, l.path, map[string]any{"people": []any{me}, "lead": me}))
		},
		"signed out": func(l liveSeat) { l.must(204, l.do("POST", "/api/logout", nil, "Cookie", l.coach)) },
		"the seat": func(l liveSeat) {
			l.must(200, l.act(l.coach, l.path, "seat", map[string]any{"personId": l.alexID, "access": "suspended"}))
		},
		"the end": func(l liveSeat) { l.must(200, l.act(l.coach, l.path, "end", nil)) },
	} {
		t.Run(what, func(t *testing.T) {
			t.Parallel()
			l := newLiveSeat(t)
			alex, _ := l.screen(l.share, l.alex)
			coach, _ := l.screen(l.seat+"/watch", l.coach)
			coach.says(map[string]any{"next": true})
			alex.hears("a picture is wanted", next)
			alex.shows(jpeg)
			coach.hears("a picture", shot(jpeg))
			end(l)
			coach.ends(what)
			if what == "the seat" || what == "the end" {
				alex.ends(what)
				if _, status := l.screen(l.share, l.alex); status != 404 {
					t.Errorf("the participant shares again: %d", status)
				}
			}
			// Whoever runs it still looks into the Range of somebody suspended.
			if _, status := l.screen(l.seat+"/watch", l.coach); status == 101 && what != "the seat" {
				t.Error("it opens again")
			}
		})
	}
}

// Nobody is at the Workstation, so whoever runs the Simulation opens it themselves, and the participant can read that. While
// the participant looks at it, it is not taken from them.
func TestWhoRunsASimulationOpensAWorkstationNobodyIsAt(t *testing.T) {
	t.Parallel()
	l := newLiveSeat(t)
	_, other := l.person("other", true)
	ask := func(cookie, way string) resp { return l.do("POST", l.seat+"/"+way, nil, "Cookie", cookie) }
	for _, way := range []string{"desktop", "console"} {
		if r := ask(other, way); r.status != 404 || strings.Contains(fmt.Sprint(r.body), "ticket") {
			t.Errorf("%s for who does not run it: %d %v", way, r.status, r.body)
		}
	}
	path := l.must(200, ask(l.coach, "desktop"))["path"].(string)
	// It opens at its own address alone, for whom it was handed to.
	if _, status := l.openDesktop(strings.Replace(path, l.seat, fmt.Sprintf("/api/ranges/%v", l.rangeID), 1), l.coach); status != 404 {
		t.Errorf("a runner's ticket at the participant's address: %d", status)
	}
	if _, status := l.openDesktop(path, l.admin); status != 404 {
		t.Errorf("somebody else's ticket: %d", status)
	}
	c, status := l.openDesktop(path, l.coach)
	if status != 101 {
		t.Fatalf("remote: %d", status)
	}
	if got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "x", X224: fakevm.X224Ask}); err != nil || got.Error.Code != 0 {
		t.Fatalf("the desktop: %+v %v", got, err)
	}
	learn := strings.Replace(l.path, "teach", "learn", 1)
	if x := sliceOf(l.see(l.alex, learn)["watchers"]); len(x) != 1 || x[0].(map[string]any)["does"] != "remote" {
		t.Fatalf("the participant reads %v", x)
	}
	alex, _ := l.screen(l.share, l.alex)
	alex.hears("who has it open", whoIs("coach@example.com remote"))
	for _, way := range []string{"desktop", "console"} {
		if r := ask(l.coach, way); r.status != 409 {
			t.Errorf("%s while the participant is there: %d %v", way, r.status, r.body)
		}
	}
	me := l.personID(l.admin, adminEmail)
	l.must(200, l.who(l.admin, l.path, map[string]any{"people": []any{me}, "lead": me}))
	if _, err := io.ReadAll(c); err != nil && strings.Contains(err.Error(), "timeout") {
		t.Fatal("it stays open for who does not run it any more")
	}
	alex.hears("nobody is there", whoIs(""))
	l.keeps("remote", "remote_end")
}
