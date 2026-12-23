package server_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// raw fetches path as cookie and returns the status, body, and headers unparsed.
func (a *app) raw(method, path, cookie string) (int, string, http.Header) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func TestTheRangeIsDrawnAsVLANsOfVMsReadLiveFromLudus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["ad-basic"]["id"])
	n := int(a.ranges(admin)[id]["number"].(float64))

	r := a.do("GET", fmt.Sprintf("/api/ranges/%d/topology", int(id)), nil, "Cookie", admin)
	if r.status != 200 {
		t.Fatalf("topology: %d %v", r.status, r.body)
	}
	var got []string
	for _, v := range r.body["vms"].([]any) {
		vm := v.(map[string]any)
		got = append(got, fmt.Sprint(vm["vlan"], " ", vm["hostname"], " ", vm["template"], " ", vm["ip"], " ", vm["poweredOn"], " ", vm["workstation"], " ", vm["router"]))
	}
	lr := rangeOf(t, a.ludus, "guildhallp1").RangeID
	want := []string{
		fmt.Sprintf("0 router debian-13-x64-server-template 10.%d.0.254 true false true", n),
		fmt.Sprintf("30 %s-dc win2022-server-x64-template 10.%d.30.5 true false false", lr, n),
		fmt.Sprintf("30 %s-client win11-22h2-x64-enterprise-template 10.%d.30.40 true true false", lr, n),
		fmt.Sprintf("66 %s-attack kali-x64-desktop-template 10.%d.66.15 true false false", lr, n),
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("topology:\n got %q\nwant %q", got, want)
	}
	if rules := r.body["network"].(map[string]any)["rules"].([]any); len(rules) == 0 {
		t.Fatal("topology has no firewall rules")
	}
}

func TestThePersonPowersTheRangeOffAndOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["kali-desktop"]["id"])
	path := fmt.Sprintf("/api/ranges/%d", int(id))
	powered := func() []any {
		var out []any
		for _, vm := range a.do("GET", path+"/topology", nil, "Cookie", admin).body["vms"].([]any) {
			out = append(out, vm.(map[string]any)["poweredOn"] == true)
		}
		return out
	}

	if r := a.do("POST", path+"/power", map[string]any{"on": false}, "Cookie", admin); r.status != 204 {
		t.Fatalf("power off: %d %v", r.status, r.body)
	}
	if got := fmt.Sprint(powered()); got != "[false false]" {
		t.Fatalf("after power off: %s", got)
	}
	if r := a.do("POST", path+"/power", map[string]any{"on": true}, "Cookie", admin); r.status != 204 {
		t.Fatalf("power on: %d %v", r.status, r.body)
	}
	if got := fmt.Sprint(powered()); got != "[true true]" {
		t.Fatalf("after power on: %s", got)
	}
	lr := rangeOf(t, a.ludus, "guildhallp1").RangeID
	var sent []string
	for _, c := range a.ludus.Calls() {
		if c.Method == "PUT" && c.Query.Get("rangeID") == lr && c.Query.Get("userID") == "guildhallp1" {
			sent = append(sent, c.Path)
		}
	}
	if fmt.Sprint(sent) != "[/api/v2/range/config /api/v2/range/poweroff /api/v2/range/poweron]" {
		t.Fatalf("Ludus calls: %v", sent)
	}
	if got := fmt.Sprint(a.auditActions()); !strings.Contains(got, "range.power_off range.power_on") {
		t.Fatalf("audit: %s", got)
	}

	// A Range still deploying has nothing to power yet.
	second := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, second, "deploying")
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/power", int(second)), map[string]any{"on": false}, "Cookie", admin); r.status != 409 {
		t.Fatalf("power while deploying: %d %v", r.status, r.body)
	}
}

func TestTheRDPFileAndWireGuardConfigAreDownloadsAndTheWorkstationLoginIsShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["kali-desktop"]["id"])
	n := int(a.ranges(admin)[id]["number"].(float64))
	path := fmt.Sprintf("/api/ranges/%d", int(id))

	if login := fmt.Sprint(a.ranges(admin)[id]["login"]); login != "map[password:kali username:kali]" {
		t.Fatalf("Workstation login: %s", login)
	}
	status, body, h := a.raw("GET", path+"/rdp", admin)
	want := fmt.Sprintf("full address:s:10.%d.20.15\r\nusername:s:kali\r\nredirectclipboard:i:1\r\n", n)
	if status != 200 || body != want || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || h.Get("Content-Type") != "application/x-rdp" {
		t.Fatalf(".rdp: %d %q %v", status, body, h)
	}

	// Fetched from Ludus on each download and passed through as it is.
	for range 2 {
		status, body, h = a.raw("GET", path+"/wireguard", admin)
		if status != 200 || !strings.Contains(body, "Endpoint = 192.0.2.10:51820") || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") ||
			h.Get("Cache-Control") != "no-store" {
			t.Fatalf("WireGuard: %d %q %v", status, body, h)
		}
	}
	fetched := 0
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/user/wireguard" && c.Query.Get("userID") == "guildhallp1" {
			fetched++
		}
	}
	if fetched != 2 {
		t.Fatalf("WireGuard configs fetched from Ludus: %d, want 2", fetched)
	}
	if acts := a.auditActions(); slices.ContainsFunc(acts, func(s string) bool { return strings.Contains(s, "wireguard") || strings.Contains(s, "rdp") }) {
		t.Fatalf("downloads are reads and write no audit line: %v", acts)
	}
}

func TestARangeWithNoWorkstationOffersWireGuardOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.editContent(map[string]func(string) string{"blueprints/kali-desktop/guildhall.yml": nil})
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["kali-desktop"]["id"])
	path := fmt.Sprintf("/api/ranges/%d", int(id))

	if r := a.ranges(admin)[id]; r["login"] != nil {
		t.Fatalf("login shown for a Range with no Workstation: %v", r)
	}
	for _, req := range [][2]string{{"GET", path + "/rdp"}, {"POST", path + "/console"}} {
		if status, body, _ := a.raw(req[0], req[1], admin); status != 409 || !strings.Contains(body, "WireGuard") {
			t.Fatalf("%s %s: %d %s", req[0], req[1], status, body)
		}
	}
	if status, _, _ := a.raw("GET", path+"/wireguard", admin); status != 200 {
		t.Fatalf("WireGuard: %d", status)
	}
}

// dialUpgrade sends a WebSocket upgrade for path as cookie and returns the reply and the open connection.
func (a *app) dialUpgrade(path, cookie string) (*http.Response, net.Conn, *bufio.Reader) {
	a.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(a.url, "http://"))
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { conn.Close() })
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: guildhall\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Protocol: binary\r\nCookie: %s\r\n\r\n", path, cookie)
	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	return res, conn, br
}

func TestTheConsoleOpensTheWorkstationThroughAProxyOfTheLudusConsole(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["kali-desktop"]["id"])
	path := fmt.Sprintf("/api/ranges/%d/console", int(id))

	r := a.do("POST", path, nil, "Cookie", admin)
	view, _ := r.body["path"].(string)
	if r.status != 200 || !strings.HasPrefix(view, path+"/view?ticket=") || r.body["password"] != fakeludus.ConsolePassword {
		t.Fatalf("console: %d %v", r.status, r.body)
	}
	// The browser holds Guildhall's handle, never the Ludus ticket.
	lr := rangeOf(t, a.ludus, "guildhallp1")
	q, _ := url.ParseQuery(strings.TrimPrefix(view, path+"/view?"))
	if _, known := a.ludus.ConsoleTicket(q.Get("ticket")); known {
		t.Fatal("the browser was given the Ludus ticket")
	}

	// The login is checked on the upgrade too, and the admin key never goes with it.
	if res, _, _ := a.dialUpgrade(view, "__Host-Http-guildhall_session=nope"); res.StatusCode != 401 {
		t.Fatalf("upgrade without a login: %d", res.StatusCode)
	}
	res, conn, br := a.dialUpgrade(view, admin)
	if res.StatusCode != 101 {
		t.Fatalf("upgrade: %d", res.StatusCode)
	}
	fmt.Fprint(conn, "RFB 003.008\n")
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if line, _ := br.ReadString('\n'); line != "RFB 003.008\n" {
		t.Fatalf("console echoed %q", line)
	}
	// The ticket forwarded names the Workstation, not the router or another VM.
	if views := a.consoleViews(); len(views) != 1 {
		t.Fatalf("console views: %v", views)
	} else if vm, ok := a.ludus.ConsoleTicket(views[0]); !ok || vm != lr.RangeID+"-desktop" {
		t.Fatalf("ticket is for %q", vm)
	}
	// A ticket opens only the Range it was issued for, even on another Range the caller holds.
	other := a.launch(admin, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(admin, other, "deploying")
	again := a.do("POST", path, nil, "Cookie", admin).body["path"].(string)
	moved := strings.Replace(again, path, fmt.Sprintf("/api/ranges/%d/console", int(other)), 1)
	if res, _, _ := a.dialUpgrade(moved, admin); res.StatusCode != 404 {
		t.Fatalf("a ticket used on another Range: %d", res.StatusCode)
	}
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/vm/console/view" && (c.KeyOK || c.Query.Get("ticket") == "") {
			t.Fatalf("console view call: %+v", c)
		}
	}
}
