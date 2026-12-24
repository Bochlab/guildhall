package server_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/hosting"
)

// Publisher packages play from an origin that is never Guildhall's own: another port of its address unless
// GUILDHALL_DELIVERY_URL names another. An address that is no origin, is Guildhall's own however it is written, or is http://
// beside an https:// Guildhall blocks them, with the reason on the Admin page Ludus.
func TestThePublisherSiteIsAnotherOrigin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ app, url, origin, why string }{
		{app: "https://guildhall.example.com", origin: "https://guildhall.example.com:8444"},
		{app: "https://192.0.2.10:8443/", origin: "https://192.0.2.10:8444"},
		{app: "https://[2001:db8::1]:8443", origin: "https://[2001:db8::1]:8444"},
		{app: "http://localhost:8080", origin: "http://localhost:8444"},
		{app: "https://guildhall.example.com", url: "https://Content.example.net:443/", origin: "https://content.example.net"},
		{app: "https://guildhall.example.com", url: "https://GUILDHALL.example.com:443", why: "own address"},
		{app: "https://guildhall.example.com:8444", why: "own address"},
		{app: "https://guildhall.example.com", url: "https://content.example.net/packages", why: "GUILDHALL_DELIVERY_URL must be"},
		{app: "https://guildhall.example.com", url: "content.example.net", why: "GUILDHALL_DELIVERY_URL must be"},
		{app: "https://guildhall.example.com", url: "http://content.example.net", why: "GUILDHALL_DELIVERY_URL must be https:// as GUILDHALL_URL is"},
		{app: "https://guildhall.example.com", url: "http://guildhall.example.com:8444", why: "GUILDHALL_DELIVERY_URL must be https:// as GUILDHALL_URL is"},
		{app: "http://localhost:8080", url: "https://content.example.net", origin: "https://content.example.net"},
		{app: "", why: "GUILDHALL_URL must be"},
	} {
		h := hosting.New(tc.app, tc.url)
		if h.Ready() != (tc.why == "") || !strings.Contains(h.Reason(), tc.why) || h.Origin() != tc.origin {
			t.Errorf("%q, %q: origin %q, reason %q", tc.app, tc.url, h.Origin(), h.Reason())
		}
	}

	a := newApp(t)
	if c := a.check(a.adminCookie(), "Publisher hosting"); c["state"] != "ok" || !strings.Contains(c["detail"].(string), siteOrigin) {
		t.Fatal(c)
	}
	b := newUnstartedApp(t)
	b.hosting = hosting.New(appURL, appURL)
	b.start()
	if c := b.check(b.adminCookie(), "Publisher hosting"); c["state"] != "fail" || c["value"] != "blocked" || !strings.Contains(c["detail"].(string), "own address") {
		t.Fatal(c)
	}
}

// The publisher site may share Guildhall's host, whose cookies a browser sends to every port. So the login's and the
// single sign-on's cookies carry the prefix that keeps a page from planting or replacing one, in a browser that knows it, and a request a
// package's script makes with the person's login changes nothing and answers nothing that script could read. The same in
// a browser is in web/e2e/publisher.e2e.ts.
func TestAPackagesScriptCannotActAsThePerson(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	if name, _, _ := strings.Cut(admin, "="); !strings.HasPrefix(name, "__Host-Http-") {
		t.Fatalf("the session cookie is %s", name)
	}
	for _, site := range []string{"same-site", "cross-site"} {
		for _, c := range [][2]string{{"POST", "/api/invites"}, {"POST", "/api/logout"}, {"DELETE", "/api/people/1"}} {
			r := a.do(c[0], c[1], map[string]any{"email": "evil@example.com"}, "Cookie", admin, "Origin", siteOrigin, "Sec-Fetch-Site", site)
			if r.status != 403 {
				t.Fatalf("%s %s %s: %d %v", site, c[0], c[1], r.status, r.body)
			}
		}
	}
	if r := a.do("POST", "/api/logout", nil, "Cookie", admin, "Origin", siteOrigin); r.status != 403 { // a browser without Sec-Fetch-Site
		t.Fatalf("by its Origin alone: %d", r.status)
	}
	r := a.do("GET", "/api/me", nil, "Cookie", admin, "Origin", siteOrigin, "Sec-Fetch-Site", "same-site")
	if r.header.Get("Access-Control-Allow-Origin") != "" || r.header.Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("a read from the publisher site: %v", r.header)
	}
	if got := r.header.Get("Strict-Transport-Security"); got != "max-age=2592000" {
		t.Fatalf("an https address, and the browser is told %q", got)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("the person was signed out: %d", r.status)
	}
	if _, people := a.list(admin, "/api/people"); len(people) != 1 {
		t.Fatalf("people: %v", people)
	}
}

// On Guildhall's own host name only the browser's __Host-Http- rule keeps a package from planting a login, so a browser that
// does not say it has the rule launches no publisher's AU: nothing is recorded, and what is open stays open. On another
// host name, a subdomain too, every browser launches one, as cookies are apart there.
func TestAPackageOnTheSameHostNeedsTheCookieRule(t *testing.T) {
	t.Parallel()
	for url, shared := range map[string]bool{"": true, "https://GUILDHALL.example.com:9000": true,
		"https://content.guildhall.example.com": false, "https://example.com": false, "https://content.example.net:8444": false} {
		if h := hosting.New(appURL, url); !h.Ready() || h.SharesHost() != shared {
			t.Errorf("%q: shares %v, reason %q", url, h.SharesHost(), h.Reason())
		}
	}

	a := newUnstartedApp(t)
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	without := map[string]any{"cookiesApart": false}
	open := a.launchAU(trainee, "geo", 0, nil).body["id"]
	r := a.launchAU(trainee, "geo", 0, without)
	if why, _ := r.body["error"].(string); r.status != 409 || !strings.Contains(why, "current Chrome, Edge or Firefox") || !strings.Contains(why, "GUILDHALL_DELIVERY_URL") {
		t.Fatalf("without the rule: %d %v", r.status, r.body)
	}
	if n := len(a.launches()); n != 1 || a.launchState(trainee, open).body["state"] != "active" {
		t.Fatalf("the refusal left %d launches, the open one %v", n, a.launchState(trainee, open).body["state"])
	}
	a.hosting = hosting.New(appURL, "https://content.example.net")
	a.start()
	if r := a.launchAU(trainee, "geo", 0, without); r.status != 201 {
		t.Fatalf("on another host name: %d %v", r.status, r.body)
	}
}

// The link a launch gives opens only with the very login that launched, so passed on it opens no package in a browser whose
// cookie rule was never tried: not signed out, not as someone else, nor as the same person signed in again there. The
// refusals are alike, name nobody and spend nothing. On another host name no login comes along, and none is asked.
func TestALaunchLinkOpensOnlyWithTheLoginThatLaunched(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	again := "__Host-Http-guildhall_session=" + sessionCookie(t, <-a.loginAsync("trainee@example.com", adminPass)).Value
	ended := "__Host-Http-guildhall_session=" + sessionCookie(t, <-a.loginAsync("trainee@example.com", adminPass)).Value
	if r := a.do("POST", "/api/logout", nil, "Cookie", ended); r.status != 204 {
		t.Fatalf("logout: %d", r.status)
	}
	link := a.launchAU(trainee, "geo", 0, nil).body["url"].(string)
	for who, cookie := range map[string]string{"signed out": "", "someone else": admin, "the same person, another login": again,
		"an ended login": ended, "no login of Guildhall's": "__Host-Http-guildhall_session=nope"} {
		r := a.deliver("GET", link, "", "Cookie", cookie)
		if r.status != 403 || r.header.Get("Set-Cookie") != "" || r.header.Get("Location") != "" ||
			r.body != "This launch is closed. Open the Course from Guildhall in this browser and launch the AU again.\n" {
			t.Errorf("%s: %d %q %v", who, r.status, r.body, r.header)
		}
	}
	value := func(cookie string) string { _, v, _ := strings.Cut(cookie, "="); return v }
	if s := a.logs.String(); !strings.Contains(s, `"outcome":"another login"`) ||
		leaks(s, link[strings.LastIndex(link, "/")+1:], value(trainee), value(admin), value(again), value(ended)) != "" {
		t.Error("the log misses the refusal, or holds a link or a login")
	}
	if r := a.deliver("GET", link, ""); r.status != 303 {
		t.Fatalf("the login that launched, after the refusals: %d %q", r.status, r.body)
	}

	a.hosting = hosting.New(appURL, "https://content.example.net")
	a.start()
	link = a.launchAU(trainee, "geo", 0, nil).body["url"].(string)
	if r := a.deliver("GET", link, "", "Cookie", ""); r.status != 303 {
		t.Fatalf("on another host name: %d %q", r.status, r.body)
	}
}

// One machine may answer on the site's host name and on Guildhall's, by DNS or as a name beside its IP address. A package can
// plant a login on its own name in a browser without the cookie rule, so Guildhall answers nothing there, on any port and
// with any login, and still answers on its own name and on others that reach it.
func TestGuildhallAnswersNothingOnThePublisherSitesOwnHostName(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.start()
	admin := a.adminCookie()
	get := func(host, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", a.url+path, nil)
		req.Host = host
		req.Header.Set("Cookie", admin)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for site, names := range map[string][]string{
		"https://content.example.net:8444":    {"content.example.net", "Content.Example.net:8443"},
		"https://guildhall.example.com.:8444": {"guildhall.example.com.", "guildhall.example.com.:443"},
		"https://192.0.2.10:8444":             {"192.0.2.10", "192.0.2.10:8443"},
		"https://[2001:db8::1]:8444":          {"[2001:db8::1]", "[2001:db8::1]:8443"},
	} {
		a.hosting = hosting.New(appURL, site)
		if !a.hosting.Ready() || a.hosting.SharesHost() {
			t.Fatalf("%s: %q, shares %v", site, a.hosting.Reason(), a.hosting.SharesHost())
		}
		a.start()
		for _, host := range names {
			for _, path := range []string{"/", "/api/me", "/api/oidc/callback?code=a&state=b"} {
				if code, body := get(host, path); code != http.StatusMisdirectedRequest || !strings.Contains(body, appURL) {
					t.Errorf("%s: %s%s answers %d %q", site, host, path, code, body)
				}
			}
		}
		for _, host := range []string{"guildhall.example.com", "guildhall.example.com:8443", "other.example.org"} {
			if code, _ := get(host, "/api/me"); code != 200 {
				t.Errorf("%s: %s answers %d", site, host, code)
			}
		}
	}
	a.hosting = hosting.New(appURL, "") // Guildhall's own host name, by default
	a.start()
	if code, _ := get("guildhall.example.com", "/api/me"); code != 200 {
		t.Errorf("on the shared name: %d", code)
	}
}

// The other way round: a browser sends the login to the publisher site too, as cookies do not tell ports apart. The site
// takes it for nothing: only a launch's own lease opens that launch, and none of Guildhall's routes is there.
func TestThePublisherSiteTakesNoLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	base := baseOf(a.launchAU(trainee, "geo", 0, nil).body["url"].(string))
	for _, cookie := range []string{trainee, admin} {
		for _, c := range []struct {
			method, url string
			want        int
		}{
			{"GET", base + "/content/lesson%20one/index.html", 403},
			{"POST", base + "/fetch", 403},
			{"GET", base + "/lrs/activities/state", 403},
			{"GET", siteOrigin + "/", 404},
			{"GET", siteOrigin + "/api/me", 404},
			{"GET", siteOrigin + "/api/people", 404},
			{"POST", siteOrigin + "/api/logout", 404},
		} {
			r := a.deliver(c.method, c.url, "", "Cookie", cookie, "Origin", siteOrigin)
			if r.status != c.want || r.header.Get("Set-Cookie") != "" {
				t.Errorf("%s %s with a login: %d %q %v", c.method, c.url, r.status, r.body, r.header)
			}
		}
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", trainee); r.status != 200 {
		t.Fatalf("the person was signed out: %d", r.status)
	}
}
