package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Bochlab/guildhall/internal/fakevm"
)

// The remote desktop in the browser is a second way to the same screen as the console, and what holds for a console ticket
// holds for its ticket: TestAWayInIsRefusedWhileLudusDeniesItAndOpensOnceThatIsFixed covers handing it out (waysIn).

// desktop asks for a remote desktop and returns the path that redeems it.
func (a *app) desktop(cookie string, id float64) string {
	a.t.Helper()
	path, _ := a.must(200, a.do("POST", fmt.Sprintf("/api/ranges/%d/desktop", int(id)), nil, "Cookie", cookie))["path"].(string)
	return path
}

// openDesktop opens path as a browser does, with the page's origin when one is given.
func (a *app) openDesktop(path, cookie string, origin ...string) (net.Conn, int) {
	a.t.Helper()
	h := http.Header{"Cookie": {cookie}}
	if len(origin) > 0 {
		h["Origin"] = origin
	}
	ctx, cancel := context.WithTimeout(a.t.Context(), 10*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(ctx, a.url+path, &websocket.DialOptions{HTTPHeader: h})
	if res == nil {
		a.t.Fatal(err)
	}
	if err != nil {
		return nil, res.StatusCode
	}
	a.t.Cleanup(func() { c.CloseNow() })
	n := websocket.NetConn(a.t.Context(), c, websocket.MessageBinary)
	n.SetDeadline(time.Now().Add(10 * time.Second))
	return n, res.StatusCode
}

// dialed are the addresses the tunnel was asked to reach on a remote desktop's port.
func (a *app) dialedDesktops() (all []string) {
	a.vm.Set(func(vm *fakevm.VM) {
		for _, d := range vm.Dialed {
			if strings.HasSuffix(d, ":3389") {
				all = append(all, d)
			}
		}
	})
	return all
}

func TestTheBrowserOpensTheWorkstationsDesktopAndNothingElse(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := workstationRange(t)
	r := a.must(200, a.do("POST", fmt.Sprintf("/api/ranges/%d/desktop", int(id)), nil, "Cookie", trainee))
	login := a.ranges(trainee)[id]["login"].(map[string]any)
	if r["username"] != login["username"] || r["password"] != login["password"] {
		t.Fatalf("the login: %v, and the Range shows %v", r, login)
	}
	// Guildhall knows the address, which it gave the Workstation itself. What a machine tells Ludus counts for nothing.
	want, lied := "", slices.Clone(lr.VMs)
	for i, vm := range lied {
		if vm.Name == lr.RangeID+"-desktop" {
			want, lied[i].IP = vm.IP+":3389", "10.0.0.2"
		}
	}
	a.ludus.SetVMs(lr.RangeID, lied)
	path := r["path"].(string)
	c, status := a.openDesktop(path, trainee)
	if status != 101 {
		t.Fatalf("redeem: %d", status)
	}
	// The browser names another machine, which counts for nothing.
	got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "10.0.0.1:22", X224: fakevm.X224Ask})
	if err != nil || got.Error.Code != 0 || len(got.CertChain) != 1 {
		t.Fatalf("the desktop: %+v %v", got, err)
	}
	if d := a.dialedDesktops(); !slices.Equal(d, []string{want}) {
		t.Fatalf("reached %v, and the Workstation is %q", d, want)
	}
	back := make([]byte, 5)
	c.Write([]byte("hello"))
	if _, err := io.ReadFull(c, back); err != nil || !bytes.Equal(back, []byte("hello")) {
		t.Fatalf("through it: %q %v", back, err)
	}
	if _, status := a.openDesktop(path, trainee); status != 404 {
		t.Fatalf("replay: %d", status)
	}
}

func TestADesktopTicketOpensOnlyWhatItWasIssuedFor(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := workstationRange(t)
	admin := a.adminLogin()
	refused := func(what, path, cookie string, want int, origin ...string) {
		t.Helper()
		if _, status := a.openDesktop(path, cookie, origin...); status != want {
			t.Fatalf("%s: %d, want %d", what, status, want)
		}
	}
	// A ticket of one way in is none of the other.
	refused("a console's ticket", strings.Replace(a.ticket(trainee, id), "/console/", "/desktop/", 1), trainee, 404)
	if got := a.redeem(strings.Replace(a.desktop(trainee, id), "/desktop/", "/console/", 1), trainee); got != 404 {
		t.Fatalf("a desktop's ticket at the console: %d", got)
	}
	// Another login, which leaves it to whom it belongs.
	mine := a.desktop(admin, id)
	refused("another login", mine, trainee, 404)
	refused("a page of another site", mine, admin, 403, "https://evil.example")
	if _, status := a.openDesktop(mine, admin); status != 101 {
		t.Fatalf("the Admin's own after those tries: %d", status)
	}
	stale := a.desktop(trainee, id)
	a.offset.Add(int64(2 * time.Minute))
	refused("one left unused for two minutes", stale, trainee, 404)

	moved, path := slices.Clone(lr.VMs), a.desktop(trainee, id)
	for i := range moved {
		if moved[i].Name == lr.RangeID+"-desktop" {
			moved[i].ProxmoxID += 1000
		}
	}
	a.ludus.SetVMs(lr.RangeID, moved)
	refused("the Workstation replaced under its name", path, trainee, 409)
	a.ludus.SetVMs(lr.RangeID, lr.VMs)

	path = a.desktop(trainee, id)
	a.ludus.SetOwner(lr.RangeID, "someone")
	refused("the owner's access revoked", path, trainee, 409)
	a.ludus.SetOwner(lr.RangeID, lr.Owner)

	path = a.desktop(trainee, id)
	a.must(200, a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin))
	refused("the login ended", path, trainee, 401)
	if d := a.dialedDesktops(); len(d) != 0 {
		t.Fatalf("a refused ticket reached %v", d)
	}
}

// A person has a few desktops open and no more, and one that is closed makes room.
func TestAPersonHasOnlySoManyDesktopsOpen(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := workstationRange(t)
	open := func(cookie string) (net.Conn, int) { return a.openDesktop(a.desktop(cookie, id), cookie) }
	var last net.Conn
	for i := range 5 {
		c, status := open(trainee)
		if status != 101 {
			t.Fatalf("desktop %d: %d", i+1, status)
		}
		last = c
	}
	if _, status := open(trainee); status != 429 {
		t.Fatalf("one too many: %d", status)
	}
	if _, status := open(a.adminLogin()); status != 101 {
		t.Fatalf("somebody else's: %d", status)
	}
	last.Close()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, status := open(trainee); status == 101 {
			return
		} else if time.Now().After(end) {
			t.Fatalf("after one closed: %d", status)
		}
	}
}

// An open desktop ends with the right to it: when the Range is destroyed, and when the login ends.
func TestAnOpenDesktopEndsWithTheRightToIt(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := workstationRange(t)
	a.desktopCheck = 50 * time.Millisecond
	a.start()
	admin := a.adminLogin()
	open := func(cookie string) net.Conn {
		t.Helper()
		c, status := a.openDesktop(a.desktop(cookie, id), cookie)
		if status != 101 {
			t.Fatalf("open: %d", status)
		}
		if got, err := fakevm.AskDesktop(c, fakevm.Desktop{Version: 3390, Destination: "x", X224: fakevm.X224Ask}); err != nil || got.Error.Code != 0 {
			t.Fatalf("the desktop: %+v %v", got, err)
		}
		return c
	}
	echo := func(c net.Conn) error {
		c.Write([]byte("hello"))
		_, err := io.ReadFull(c, make([]byte, 5))
		return err
	}
	ended := func(what string, c net.Conn) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); echo(c) == nil; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: the desktop is still open", what)
			}
		}
	}
	mine, theirs := open(trainee), open(admin)
	time.Sleep(200 * time.Millisecond) // it was looked at a few times
	if echo(mine) != nil || echo(theirs) != nil {
		t.Fatal("a desktop ended while its person may have it")
	}
	a.must(204, a.do("POST", "/api/logout", nil, "Cookie", trainee))
	ended("signed out", mine)
	if err := echo(theirs); err != nil {
		t.Fatalf("somebody else's ended with it: %v", err)
	}
	a.destroyRange(admin, id)
	ended("the Range destroyed", theirs)
}

// Without the tunnel there is no remote desktop, and the page goes on with the console, which needs none.
func TestWithoutTheTunnelTheConsoleIsWhatIsLeft(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := workstationRange(t)
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = silent() })
	r := a.do("POST", fmt.Sprintf("/api/ranges/%d/desktop", int(id)), nil, "Cookie", trainee)
	if b, _ := json.Marshal(r.body); r.status != 503 || strings.Contains(string(b), "ticket") {
		t.Fatalf("without the tunnel: %d %s", r.status, b)
	}
	if got := a.redeem(a.ticket(trainee, id), trainee); got != 101 {
		t.Fatalf("the console: %d", got)
	}
}

// The page of a screen may compile WebAssembly, which the remote desktop client is made of. No other page may, and none
// runs text as a script.
func TestOnlyTheScreensPageMayCompileWebAssembly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	for path, wasm := range map[string]bool{"/console/1": true, "/": false, "/ranges": false, "/consoles": false, "/api/me": false, "/launch/x/console/1": false} {
		csp := a.do("GET", path, nil, "Cookie", admin).header.Get("Content-Security-Policy")
		_, rest, _ := strings.Cut(csp, "script-src ")
		script, _, _ := strings.Cut(rest, ";")
		if want := map[bool]string{true: "'self' 'wasm-unsafe-eval'", false: "'self'"}[wasm]; script != want {
			t.Errorf("%s: scripts from %s, want %s", path, script, want)
		}
	}
}
