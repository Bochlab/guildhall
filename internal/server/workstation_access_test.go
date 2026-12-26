package server_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// Each way into a Range's Workstation checks, live in Ludus, that the owner's Ludus user still reaches the Range Guildhall
// made (name with its marker, and number) and that Ludus still lists its Workstation VM. Guildhall
// keeps its own grant to every Range, so without this check a person whose access was revoked in Ludus could still open
// the Workstation through Guildhall.

// workstationRange deploys the starter Course's flags unit for a Trainee and returns it deployed.
func workstationRange(t *testing.T, opts ...func(*ludus.Config)) (a *app, trainee string, id float64, lr fakeludus.Range) {
	a, trainee, id, lr = unitRange(t, false, opts...)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	return a, trainee, id, a.ludus.Ranges()[lr.RangeID]
}

// adminLogin signs the first Admin in again (setup is done by then).
func (a *app) adminLogin() string {
	a.t.Helper()
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
}

// waysIn are the requests that hand out a way into the Range: the .rdp file, a console ticket, the WireGuard config and a
// remote desktop in the browser.
func waysIn(id float64) [][2]string {
	path := fmt.Sprintf("/api/ranges/%d", int(id))
	return [][2]string{{"GET", path + "/rdp"}, {"POST", path + "/console"}, {"GET", path + "/wireguard"}, {"POST", path + "/desktop"}}
}

// secrets are what a refused way in must never carry.
var secrets = []string{"full address", "PrivateKey", fakeludus.ConsolePassword, "ticket", "PVEVNC", "password"}

// safeRefusal checks a refused answer is Guildhall's error and nothing else: a JSON object with only "error", holding none
// of secrets or the values handed out before (also), and headers with no cookie, download or secret.
func (a *app) safeRefusal(what string, body []byte, h http.Header, also ...string) {
	a.t.Helper()
	var e map[string]any
	if err := json.Unmarshal(body, &e); err != nil || len(e) != 1 || e["error"] == nil {
		a.t.Fatalf("%s: the refusal is not Guildhall's error alone: %s", what, body)
	}
	for _, s := range append(slices.Clone(secrets), also...) {
		if s != "" && strings.Contains(string(body), s) {
			a.t.Fatalf("%s disclosed %q: %s", what, s, body)
		}
	}
	for k, vs := range h {
		switch http.CanonicalHeaderKey(k) {
		case "Set-Cookie", "Content-Disposition":
			a.t.Fatalf("%s: the refusal carries %s: %v", what, k, vs)
		}
		for _, v := range vs {
			for _, s := range append(slices.Clone(secrets), also...) {
				if s != "" && strings.Contains(v, s) {
					a.t.Fatalf("%s disclosed %q in %s", what, s, k)
				}
			}
		}
	}
}

// refused checks each of ways answers status with a safe refusal.
func (a *app) refused(cookie string, status int, ways [][2]string) {
	a.t.Helper()
	for _, w := range ways {
		got, body, h := a.raw(w[0], w[1], cookie)
		if got != status {
			a.t.Fatalf("%s %s: %d %s, want %d", w[0], w[1], got, body, status)
		}
		a.safeRefusal(w[0]+" "+w[1], []byte(body), h)
	}
}

// opens checks every way in answers 200.
func (a *app) opens(cookie string, ways [][2]string) {
	a.t.Helper()
	for _, w := range ways {
		if got, body, _ := a.raw(w[0], w[1], cookie); got != 200 {
			a.t.Fatalf("%s %s: %d %s", w[0], w[1], got, body)
		}
	}
}

// keptEverything checks Guildhall deleted nothing: its record of the Range, the Range in Ludus, no call but reads sent to
// Ludus since call before, no owner's WireGuard config fetched since then, and no "not ours" forgetting.
func (a *app) keptEverything(cookie string, id float64, rangeID string, before int) {
	a.t.Helper()
	if _, ok := a.ranges(cookie)[id]; !ok {
		a.t.Fatal("Guildhall forgot the Range")
	}
	if _, ok := a.ludus.Ranges()[rangeID]; !ok {
		a.t.Fatal("the Range is gone from Ludus")
	}
	for _, c := range a.ludus.Calls()[before:] {
		if c.Method != "GET" {
			a.t.Fatalf("a refused way in changed Ludus: %s %s?%s", c.Method, c.Path, c.Query.Encode())
		}
		if c.Path == "/api/v2/user/wireguard" && c.Query.Get("userID") != "guildhall" {
			a.t.Fatalf("a refused way in fetched the owner's WireGuard config: %v", c.Query)
		}
	}
	if slices.Contains(a.auditActions(), "range.not_ours") {
		a.t.Fatal("Guildhall forgot its Range as another's")
	}
}

// ticket asks for a console ticket and returns the path that redeems it.
func (a *app) ticket(cookie string, id float64) string {
	a.t.Helper()
	r := a.do("POST", fmt.Sprintf("/api/ranges/%d/console", int(id)), nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("console: %d %v", r.status, r.body)
	}
	return r.body["path"].(string)
}

// redeem upgrades a console path as cookie and returns the status. A refusal is checked safe.
func (a *app) redeem(path, cookie string) int {
	a.t.Helper()
	res, conn, _ := a.dialUpgrade(path, cookie)
	defer conn.Close()
	if res.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(res.Body)
		q, _ := url.ParseQuery(path[strings.Index(path, "?")+1:])
		a.safeRefusal("console "+path, body, res.Header, q.Get("ticket"))
	}
	return res.StatusCode
}

// consoleViews are the Ludus tickets of the console views that reached Ludus.
func (a *app) consoleViews() []string {
	var out []string
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/vm/console/view" {
			out = append(out, c.Query.Get("ticket"))
		}
	}
	return out
}

func TestAWayInIsRefusedWhileLudusDeniesItAndOpensOnceThatIsFixed(t *testing.T) {
	t.Parallel()
	type fault struct {
		name   string
		status int
		apply  func(a *app, lr fakeludus.Range) (undo func())
	}
	withoutWorkstation := func(lr fakeludus.Range) []ludus.VM {
		return slices.DeleteFunc(slices.Clone(lr.VMs), func(vm ludus.VM) bool { return vm.Name == lr.RangeID+"-desktop" })
	}
	for _, f := range []fault{
		{"the owner's access is revoked", 409, func(a *app, lr fakeludus.Range) func() {
			a.ludus.SetOwner(lr.RangeID, "someone") // Ludus answers 403 for the owner; Guildhall keeps its own
			if !slices.Contains(a.ludus.Ranges()[lr.RangeID].Grants, "guildhall") {
				t.Fatal("Guildhall lost its grant; this test needs it kept")
			}
			return func() { a.ludus.SetOwner(lr.RangeID, lr.Owner) }
		}},
		{"another Range took the ID", 409, func(a *app, lr fakeludus.Range) func() {
			a.replace(lr, lr.Owner) // same number and owner, no marker
			a.ludus.SetVMs(lr.RangeID, lr.VMs)
			return nil
		}},
		{"the Workstation VM is gone", 409, func(a *app, lr fakeludus.Range) func() {
			a.ludus.SetVMs(lr.RangeID, withoutWorkstation(lr))
			return func() { a.ludus.SetVMs(lr.RangeID, lr.VMs) }
		}},
		{"Ludus does not answer", 502, func(a *app, lr fakeludus.Range) func() {
			return a.ludus.StallRangeReads()
		}},
	} {
		t.Run(f.name, func(t *testing.T) {
			a, trainee, id, lr := workstationRange(t, func(c *ludus.Config) { c.Timeout = time.Second })
			ways := waysIn(id)
			a.opens(trainee, ways)
			early := a.ticket(trainee, id)
			views := len(a.consoleViews())
			undo := f.apply(a, lr)
			before := len(a.ludus.Calls())
			a.refused(trainee, f.status, ways)
			// A ticket handed out before the fault opens nothing either.
			if got := a.redeem(early, trainee); got != f.status {
				t.Fatalf("console ticket issued before: %d, want %d", got, f.status)
			}
			if len(a.consoleViews()) != views {
				t.Fatal("a refused console reached Ludus")
			}
			a.keptEverything(trainee, id, lr.RangeID, before)

			if undo == nil {
				return
			}
			undo()
			a.opens(trainee, ways)
			if got := a.redeem(a.ticket(trainee, id), trainee); got != 101 {
				t.Fatalf("a fresh console once fixed: %d", got)
			}
		})
	}
}

func TestTheConsoleHandleIsGuildhallsAndForwardsTheLudusTicketOnce(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := workstationRange(t)
	path := a.ticket(trainee, id)
	q, _ := url.ParseQuery(path[strings.Index(path, "?")+1:])
	if _, known := a.ludus.ConsoleTicket(q.Get("ticket")); known {
		t.Fatal("the browser was given the Ludus ticket itself")
	}
	if got := a.redeem(path, trainee); got != 101 {
		t.Fatalf("redeem: %d", got)
	}
	views := a.consoleViews()
	if len(views) != 1 {
		t.Fatalf("console views forwarded: %v", views)
	}
	if vm, ok := a.ludus.ConsoleTicket(views[0]); !ok || vm != lr.RangeID+"-desktop" {
		t.Fatalf("forwarded ticket %q opens %q", views[0], vm)
	}
	if got := a.redeem(path, trainee); got != 404 || len(a.consoleViews()) != 1 {
		t.Fatalf("replay: %d, views %v", got, a.consoleViews())
	}
}

func TestAConsoleTicketOpensOnlyTheVMItWasIssuedFor(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := workstationRange(t)
	path := a.ticket(trainee, id)
	// The Workstation is replaced by a VM of the same name under another Proxmox ID.
	moved := slices.Clone(lr.VMs)
	for i := range moved {
		if moved[i].Name == lr.RangeID+"-desktop" {
			moved[i].ProxmoxID += 1000
		}
	}
	a.ludus.SetVMs(lr.RangeID, moved)
	if got := a.redeem(path, trainee); got != 409 || len(a.consoleViews()) != 0 {
		t.Fatalf("a ticket for the replaced VM: %d, views %v", got, a.consoleViews())
	}
}

func TestAnUnusedConsoleTicketAgesOutAndOpensOnlyForWhoAskedForIt(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := workstationRange(t)
	admin := a.adminLogin()

	stale := a.ticket(trainee, id)
	a.offset.Add(int64(2 * time.Minute))
	if got := a.redeem(stale, trainee); got != 404 {
		t.Fatalf("a ticket left unused for two minutes: %d", got)
	}
	// An Admin's ticket for the Trainee's Range is the Admin's. The Trainee's try leaves it usable.
	mine := a.ticket(admin, id)
	if got := a.redeem(mine, trainee); got != 404 {
		t.Fatalf("another login redeemed the Admin's ticket: %d", got)
	}
	if len(a.consoleViews()) != 0 {
		t.Fatal("a refused ticket reached Ludus")
	}
	if got := a.redeem(mine, admin); got != 101 {
		t.Fatalf("the Admin's own ticket after the Trainee's try: %d", got)
	}
	if got := a.redeem(mine, admin); got != 404 {
		t.Fatalf("replayed: %d", got)
	}
}

func TestWireGuardIsHandedOutOnceTheRangeIsDeployed(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := unitRange(t, false)
	before := len(a.ludus.Calls())
	a.refused(trainee, 409, waysIn(id)[2:])
	for _, c := range a.ludus.Calls()[before:] {
		if c.Path == "/api/v2/user/wireguard" {
			t.Fatalf("fetched the owner's config for a Range still deploying: %v", c.Query)
		}
	}
}
