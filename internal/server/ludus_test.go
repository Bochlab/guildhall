package server_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// adminCookie creates the first Admin and returns their session cookie header.
func (a *app) adminCookie() string {
	a.t.Helper()
	a.createAdmin()
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		a.t.Fatalf("login: %d %v", r.status, r.body)
	}
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
}

// link opens the Admin page Ludus and returns it with each check's state by name.
func (a *app) link(cookie string) (map[string]any, map[string]string) {
	a.t.Helper()
	r := a.do("GET", "/api/ludus", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("ludus link: %d %v", r.status, r.body)
	}
	if b, _ := json.Marshal(r.body); strings.Contains(string(b), fakeludus.Key) {
		a.t.Fatalf("the admin key was shown: %s", b)
	}
	states := map[string]string{}
	for _, c := range r.body["checks"].([]any) {
		c := c.(map[string]any)
		states[c["name"].(string)] = c["state"].(string)
	}
	return r.body, states
}

// allOK reports whether every connection check passed.
func allOK(states map[string]string) bool {
	for _, s := range states {
		if s != "ok" {
			return false
		}
	}
	return len(states) == 7
}

func TestLudusLinkShowsTheConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	page, states := a.link(cookie)
	if page["url"] != a.ludus.URL || page["keyPresent"] != true || page["version"] != "2.3.11+0eae8f02" ||
		page["tier"] != "Community" || page["trustMode"] != "confirmed" || page["fingerprint"] != a.ludus.Fingerprint() {
		t.Fatalf("page: %v", page)
	}
	if !allOK(states) {
		t.Fatalf("checks: %v", states)
	}
	for _, c := range a.ludus.Calls() {
		if !c.KeyOK {
			t.Fatalf("call without the admin key: %+v", c)
		}
	}
	// Reads write no audit line.
	if got := a.auditActions(); !slices.Equal(got, []string{"setup.first_admin", "login"}) {
		t.Fatalf("audit lines: %v", got)
	}

	if r := a.do("GET", "/api/status", nil, "Cookie", cookie); r.status != 200 || r.body["ludusVersion"] != "2.3.11+0eae8f02" {
		t.Fatalf("status strip: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/status", nil); r.status != 401 {
		t.Fatalf("status strip without login: want 401, got %d", r.status)
	}

	a.ludus.SetEntitlements([]string{"PRO_ROLES", "WEB_UI", "ENTERPRISE_PLUGIN"})
	if page, _ := a.link(cookie); page["tier"] != "Enterprise" {
		t.Fatalf("tier: %v", page["tier"])
	}
}

func TestOnlyAdminsOpenTheLudusLink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	if r := a.do("GET", "/api/ludus", nil); r.status != 401 {
		t.Fatalf("no login: want 401, got %d", r.status)
	}
	// shortcut: demote the Admin in SQL because nothing creates a Trainee yet; use invites once they exist.
	a.sql("UPDATE people SET is_admin = false")
	if r := a.do("GET", "/api/ludus", nil, "Cookie", cookie); r.status != 403 {
		t.Fatalf("Trainee: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/ludus/trust", map[string]string{"fingerprint": "x"}, "Cookie", cookie); r.status != 403 {
		t.Fatalf("Trainee trust: want 403, got %d", r.status)
	}
	if r := a.do("GET", "/api/status", nil, "Cookie", cookie); r.status != 200 {
		t.Fatalf("Trainee status strip: %d", r.status)
	}
}

func TestChecklistWarnsOnOldLudusAndFailsOnNonAdminKey(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	a.ludus.SetVersion("2.3.10+abc")
	a.ludus.SetAdmin(false)
	page, states := a.link(cookie)
	if page["version"] != "2.3.10+abc" || states["Reachable"] != "ok" || states["Version"] != "warn" ||
		states["Admin key"] != "fail" || states["Certificate"] != "ok" {
		t.Fatalf("page %v checks %v", page, states)
	}
	// Each row's short reading, for the right of the row; the sentence stays in the detail.
	values := map[string]string{}
	for _, c := range page["checks"].([]any) {
		c := c.(map[string]any)
		values[c["name"].(string)] = c["value"].(string)
	}
	if values["Version"] != "2.3.10" || values["Admin key"] != "not admin" || values["Reachable"] != "yes" {
		t.Fatalf("short values: %v", values)
	}
	if r := a.do("GET", "/api/status", nil, "Cookie", cookie); r.body["ludusVersion"] != "2.3.10+abc" {
		t.Fatalf("an old Ludus must still connect: %v", r.body)
	}

	b := newApp(t, func(c *ludus.Config) { c.APIKey = "wrong" })
	_, states = b.link(b.adminCookie())
	if states["Reachable"] != "ok" || states["Admin key"] != "fail" {
		t.Fatalf("wrong key: %v", states)
	}
}

func TestAConfirmedCertificateIsPinnedAndAChangeStopsCalls(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	first := a.ludus.Fingerprint()
	if page, states := a.link(cookie); page["fingerprint"] != first || !allOK(states) {
		t.Fatalf("the confirmed one: %v %v", page, states)
	}

	// The pin survives a restart: the new process must not trust a swapped server on its own first call.
	a.start()
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	cookie = "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	a.ludus.RotateCertificate(t)
	second := a.ludus.Fingerprint()

	calls := len(a.ludus.Calls())
	page, states := a.link(cookie)
	if page["fingerprint"] != first || page["newFingerprint"] != second || states["Certificate"] != "fail" || states["Reachable"] != "fail" {
		t.Fatalf("after the change: %v %v", page, states)
	}
	a.link(cookie)
	a.do("GET", "/api/status", nil, "Cookie", cookie)
	if got := len(a.ludus.Calls()); got != calls {
		t.Fatalf("Guildhall sent %d requests to the changed server", got-calls)
	}

	if r := a.do("POST", "/api/ludus/trust", map[string]string{"fingerprint": first}, "Cookie", cookie); r.status != 409 {
		t.Fatalf("trusting a fingerprint other than the new one: want 409, got %d", r.status)
	}
	if r := a.do("POST", "/api/ludus/trust", map[string]string{"fingerprint": strings.ToLower(second)}, "Cookie", cookie); r.status != 204 {
		t.Fatalf("trust: %d %v", r.status, r.body)
	}
	if page, states := a.link(cookie); page["fingerprint"] != second || page["newFingerprint"] != "" || !allOK(states) {
		t.Fatalf("after trust: %v %v", page, states)
	}
	if r := a.do("POST", "/api/ludus/trust", map[string]string{"fingerprint": second}, "Cookie", cookie); r.status != 409 {
		t.Fatalf("trust with nothing changed: want 409, got %d", r.status)
	}
	if got := a.auditActions(); !slices.Equal(got, []string{"setup.first_admin", "login", "login", "ludus.trust_certificate"}) {
		t.Fatalf("audit lines: %v", got)
	}
}

// One start with another server's address, such as from a shell variable Compose took before .env, leaves nothing behind:
// back on the right address Guildhall works again, and never offers the other server's certificate as this one's.
func TestAStartWithAWrongAddressLeavesNoStop(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	right := a.cfg.URL
	elsewhere := fakeludus.New(t)
	elsewhere.RotateCertificate(t)
	startAt := func(url string) (map[string]any, map[string]string) {
		a.cfg.URL = url
		a.start()
		r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
		return a.link("__Host-Http-guildhall_session=" + sessionCookie(t, r).Value)
	}
	if page, states := startAt(elsewhere.URL); page["newFingerprint"] != elsewhere.Fingerprint() || states["Certificate"] != "fail" || len(elsewhere.Calls()) != 0 {
		t.Fatalf("at the wrong address: %v %v, %d calls", page, states, len(elsewhere.Calls()))
	}
	if page, states := startAt(right); page["newFingerprint"] != "" || !allOK(states) {
		t.Fatalf("back at the right one: %v %v", page, states)
	}
}

func TestCAFileAndFingerprintReplaceTheConfirmation(t *testing.T) {
	t.Parallel()
	caFile := func(f *fakeludus.Server) func(*ludus.Config) {
		return func(c *ludus.Config) {
			path := filepath.Join(t.TempDir(), "ca.pem")
			checkFixture(t, os.WriteFile(path, f.CertificatePEM(), 0o600))
			c.CAFile = path
		}
	}
	other := fakeludus.New(t) // a different server, with a certificate the settings do not name

	for _, tc := range []struct {
		name  string
		opt   func(*app) func(*ludus.Config)
		mode  string
		trust bool
	}{
		{"CA file", func(a *app) func(*ludus.Config) { return caFile(a.ludus) }, "ca-file", true},
		{"wrong CA file", func(*app) func(*ludus.Config) { return caFile(other) }, "ca-file", false},
		{"fingerprint", func(a *app) func(*ludus.Config) {
			return func(c *ludus.Config) { c.Fingerprint = a.ludus.Fingerprint() }
		}, "fingerprint", true},
		{"wrong fingerprint", func(*app) func(*ludus.Config) {
			return func(c *ludus.Config) { c.Fingerprint = other.Fingerprint() }
		}, "fingerprint", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newUnstartedApp(t)
			tc.opt(a)(&a.cfg)
			a.sql("UPDATE ludus_connection SET trusted = '', seen = ''")
			a.start()
			page, states := a.link(a.adminCookie())
			if page["trustMode"] != tc.mode || allOK(states) != tc.trust {
				t.Fatalf("page %v checks %v", page, states)
			}
			if !tc.trust {
				if states["Certificate"] != "fail" || len(a.ludus.Calls()) != 0 {
					t.Fatalf("an unverified server was called: checks %v, %d calls", states, len(a.ludus.Calls()))
				}
			}
		})
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	elsewhere := fakeludus.New(t)
	a.ludus.RedirectTo(elsewhere.URL)
	// Following it would reach a server with another certificate and trip the stop.
	if _, states := a.link(cookie); states["Admin key"] != "fail" || states["Certificate"] != "ok" {
		t.Fatalf("checks after a redirect: %v", states)
	}
	if n := len(elsewhere.Calls()); n != 0 {
		t.Fatalf("the redirect target received %d requests", n)
	}
}
