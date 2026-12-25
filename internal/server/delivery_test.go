package server_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/hosting"
)

// handoffRE is a launch's handoff: its own path on the publisher site, and a token.
var handoffRE = regexp.MustCompile(`^` + regexp.QuoteMeta(siteOrigin) + `/([a-z2-7]{26})/handoff/([A-Z2-7]{26})$`)

// A publisher's AU is handed to the browser on a path of its own on the publisher site, once. The launch answers with the
// single-use handoff and the AU's launch method, and names nothing of its registration. Opening the handoff sets a lease
// cookie for that path alone, clears what an earlier package stored, and redirects to the AU's entry there: its own path
// and query, then the five launch parameters, the endpoint and fetch on the launch's path. The entry then loads with the
// lease; the handoff never works twice.
func TestAPublisherAUIsHandedToItsOwnPathOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	r := a.launchAU(trainee, "geo", 0, nil)
	if r.status != 201 || r.body["state"] != "active" || r.body["launchMethod"] != "OwnWindow" {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	handoff, _ := r.body["url"].(string)
	m := handoffRE.FindStringSubmatch(handoff)
	if m == nil {
		t.Fatalf("the launch's url: %q", handoff)
	}
	reg, _ := a.regOf(0)
	// The answer's fields, by name; its values hold nothing of the registration.
	var keys []string
	for k := range r.body {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"au", "courseId", "id", "launchMethod", "mode", "state", "url"}) {
		t.Fatalf("the launch answer's fields: %v", keys)
	}
	raw, _ := json.Marshal(r.body)
	if leak := leaks(string(raw), reg); leak != "" {
		t.Fatalf("the launch answer carries %s: %s", leak, raw)
	}
	if got := a.launchState(trainee, r.body["id"]); got.status != 200 || got.body["url"] != nil {
		t.Fatalf("the launch read back: %d %v", got.status, got.body)
	}
	// Another launch gets another path.
	if r2 := a.launchAU(trainee, "geo", 2, nil); !handoffRE.MatchString(r2.body["url"].(string)) || strings.Contains(r2.body["url"].(string), m[1]) {
		t.Fatalf("a second launch: %v", r2.body)
	}
	r = a.launchAU(trainee, "geo", 0, nil)
	handoff = r.body["url"].(string)
	origin := baseOf(handoff)
	token := handoffRE.FindStringSubmatch(handoff)[2] // the handoff opened below

	res := a.deliver("GET", handoff, "")
	if res.status != http.StatusSeeOther {
		t.Fatalf("handoff: %d %q", res.status, res.body)
	}
	cookies := res.header.Values("Set-Cookie")
	if len(cookies) != 1 || !strings.HasPrefix(cookies[0], leaseCookie+"=") || strings.Contains(strings.ToLower(cookies[0]), "domain") {
		t.Fatalf("the lease cookie: %q", cookies)
	}
	for _, attr := range []string{"Path=" + strings.TrimPrefix(origin, siteOrigin) + "/;", "Secure", "HttpOnly", "SameSite=Lax"} {
		if !strings.Contains(cookies[0], attr) {
			t.Fatalf("the lease cookie lacks %s: %q", attr, cookies[0])
		}
	}
	if got := res.header.Get("Clear-Site-Data"); got != `"storage"` {
		t.Fatalf("Clear-Site-Data: %q", got)
	}
	lease := strings.TrimPrefix(strings.Split(cookies[0], ";")[0], leaseCookie+"=")
	// The entry, exactly: the publisher's own query stays first, as it was written.
	entry := res.header.Get("Location")
	own := origin + "/content/lesson%20one/index.html?section=1&mode=framed&"
	params, ok := strings.CutPrefix(entry, own)
	if !ok {
		t.Fatalf("the entry: %s", entry)
	}
	q, _ := url.ParseQuery(params)
	var actor map[string]any
	json.Unmarshal([]byte(q.Get("actor")), &actor)
	said := a.statementsOf("launched")
	if len(q) != 5 || q.Get("endpoint") != origin+"/lrs" || q.Get("fetch") != origin+"/fetch" || q.Get("registration") != reg ||
		!jsonEqual(actor, said[2].body["actor"]) || q.Get("activityId") != said[2].body["object"].(map[string]any)["id"] {
		t.Fatalf("the entry's parameters: %v", q)
	}
	// The launched statement names the entry without the launch parameters (cmi5 9.6.3.4).
	if u := said[2].body["context"].(map[string]any)["extensions"].(map[string]any)["https://w3id.org/xapi/cmi5/context/extensions/launchurl"]; u != strings.TrimSuffix(own, "&") {
		t.Fatalf("launchurl %v", u)
	}
	if page := a.deliver("GET", entry, lease); page.status != 200 || page.body != "<script src=../shared/player.js></script>" {
		t.Fatalf("the entry: %d %q", page.status, page.body)
	}
	// Once only.
	again := a.deliver("GET", handoff, "")
	if again.status != 403 || again.header.Get("Set-Cookie") != "" {
		t.Fatalf("the handoff again: %d %v", again.status, again.header)
	}
	// Nothing handed out reaches the log, which has the hand-off and the refusal, or the refusal's answer.
	logs := a.logs.String()
	if !strings.Contains(logs, "publisher delivery handed off") || !strings.Contains(logs, `"outcome":"handoff used"`) {
		t.Fatalf("the log lacks the hand-off or the replay: %v", a.logLines("publisher delivery"))
	}
	if leaks("x"+token+"x", token) == "" {
		t.Fatal("leaks finds no echo of the handoff")
	}
	for what, text := range map[string]string{"the log": logs, "the replay's answer": again.body} {
		if leak := leaks(text, token, lease, reg); leak != "" {
			t.Fatalf("%s holds %q", what, leak)
		}
	}
	// The local audit keeps the hand-off and the refused replay by launch ID, and each answer has its request ID.
	if res.header.Get("X-Request-Id") == "" || again.header.Get("X-Request-Id") == "" {
		t.Fatal("a publisher site answer has no X-Request-Id")
	}
	kept := a.auditRead(admin, url.Values{"action": {"course."}})
	got := map[string]string{}
	for _, e := range kept.body["events"].([]any) {
		e := e.(map[string]any)
		if e["target"] == fmt.Sprintf("launch:%v", r.body["id"]) {
			got[e["action"].(string)] = e["outcome"].(string)
		}
	}
	if got["course.handoff"] != "ok" || got["course.delivery_refused"] != "denied" {
		t.Fatalf("the audit of the launch: %v", got)
	}
	if b, _ := json.Marshal(kept.body); leaks(string(b), token, lease) != "" {
		t.Fatal("the audit holds a token")
	}
}

// leaks returns the first of secrets that text holds; empty when it holds none.
func leaks(text string, secrets ...string) string {
	for _, s := range secrets {
		if s != "" && strings.Contains(text, s) {
			return s
		}
	}
	return ""
}

// handedOver launches AU index of geo for the person and opens its handoff: the lease, the entry and the origin.
func (a *app) handedOver(cookie string, index int) (lease, entry, origin string) {
	a.t.Helper()
	r := a.launchAU(cookie, "geo", index, nil)
	if r.status != 201 {
		a.t.Fatalf("launch AU %d: %d %v", index, r.status, r.body)
	}
	handoff := r.body["url"].(string)
	lease, entry = a.openHandoff(handoff)
	return lease, entry, baseOf(handoff)
}

// While the publisher site is blocked, a publisher's AU is not launched at all: the refusal names the publisher site and
// nothing is recorded or reaches Ludus. An authored Course's AU still launches, with no URL.
func TestPublisherPlaybackIsBlockedWithoutItsSite(t *testing.T) {
	t.Parallel()
	for name, mk := range map[string]func(t *testing.T) *hosting.Hosting{
		"Guildhall's own origin": func(*testing.T) *hosting.Hosting { return hosting.New(appURL, appURL) },
		"a listener that stopped": func(t *testing.T) *hosting.Hosting {
			h := hosting.New(appURL, "")
			h.Serve(&http.Server{Addr: "192.0.2.1:1"}) // no address of this machine
			return h
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newUnstartedApp(t)
			a.hosting = mk(t)
			a.start()
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.geoAssigned(admin, "trainee@example.com")
			a.privateCourse(admin, "notes", map[string]string{"course.yml": "title: Notes\nunits:\n  - kind: page\n    key: notes\n    title: Notes\n    page: pages/intro.md\n    move_on: NotApplicable\n", "pages/intro.md": "# Notes\n"})
			if r := a.assign(admin, map[string]any{"kind": "course", "slug": "notes", "personIds": []any{a.personID(admin, "trainee@example.com")}}); r.status != 201 {
				t.Fatalf("assign notes: %d %v", r.status, r.body)
			}
			calls := len(a.ludus.Calls())
			if r := a.launchAU(trainee, "geo", 0, nil); r.status != 409 || !strings.Contains(r.body["error"].(string), "publisher site") {
				t.Fatalf("launch a publisher AU: %d %v", r.status, r.body)
			}
			if ls := a.launches(); len(ls) != 0 {
				t.Fatalf("a blocked launch was made: %v", ls)
			}
			if r := a.launchAU(trainee, "notes", 0, nil); r.status != 201 || r.body["state"] != "active" || r.body["url"] != nil {
				t.Fatalf("launch an authored AU: %d %v", r.status, r.body)
			}
			if n := len(a.ludus.Calls()) - calls; n != 0 {
				t.Fatalf("%d Ludus calls", n)
			}
		})
	}
}

// The publisher site serves nothing but a launch's own routes: its bare origin, another host, and any other path
// answer 404, with the site's headers and no CORS.
func TestThePublisherSiteServesOnlyLaunchRoutes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	lease, _, origin := a.handedOver(trainee, 0)
	for _, u := range []string{siteOrigin + "/", siteOrigin + "/content/wrap.html", strings.Replace(origin, "guildhall.example.com", "other.example.com", 1) + "/content/wrap.html", origin + "/", origin + "/api/v1/about", origin + "/fetch-url/1", origin + "/handoff/"} {
		r := a.deliver("GET", u, lease)
		if r.status != 404 || len(r.body) > 100 {
			t.Fatalf("%s: %d %q", u, r.status, r.body)
		}
		siteHeaders(t, u, r)
	}
	// A launch's route under a label no launch was given is refused as a closed launch: no lease, handoff or fetch holds there.
	k := a.kept()
	unissued := siteOrigin + "/" + strings.Repeat("a", 26)
	for _, x := range [][2]string{{"GET", unissued + "/handoff/" + strings.Repeat("A", 26)}, {"GET", unissued + "/content/wrap.html"}, {"POST", unissued + "/fetch"}} {
		r := a.deliver(x[0], x[1], lease, "Origin", siteOrigin)
		if r.status != 403 || r.header.Get("Set-Cookie") != "" {
			t.Fatalf("%s %s: %d %q", x[0], x[1], r.status, r.body)
		}
		siteHeaders(t, x[1], r)
	}
	if a.kept() != k {
		t.Fatal("a request under an unissued label changed something")
	}
}

// siteHeaders checks the headers every answer of the publisher site carries, and that it sets no cookie.
func siteHeaders(t *testing.T, what string, r dresp) {
	t.Helper()
	for k, v := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff",
		"Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin", "X-Frame-Options": "SAMEORIGIN",
		"Strict-Transport-Security": "max-age=2592000"} {
		if got := r.header.Get(k); got != v {
			t.Fatalf("%s: %s is %q", what, k, got)
		}
	}
	if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self'") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Fatalf("%s: Content-Security-Policy %q", what, csp)
	}
	for _, k := range []string{"Access-Control-Allow-Origin", "Set-Cookie"} {
		if r.header.Get(k) != "" {
			t.Fatalf("%s: %s %q", what, k, r.header.Get(k))
		}
	}
}

// A launch's files are served to its lease alone, on its path alone, from the version it launched, ranges included.
// Without the lease, with another person's, on another launch's path, after a relaunch or once moved to a new
// version, the answer is 403; a path that is not a file of the package is 404. A
// request for a service worker's script is refused.
func TestAssetsAreServedOnlyToTheirLease(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	other := a.addPerson("other@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com", "other@example.com")
	lease, entry, origin := a.handedOver(trainee, 0)
	otherLease, _, otherOrigin := a.handedOver(other, 0)
	js := origin + "/content/shared/player.js"
	if r := a.deliver("GET", js, lease); r.status != 200 || r.body != "console.log(1)" || r.header.Get("Content-Type") == "" {
		t.Fatalf("a file: %d %v %q", r.status, r.header, r.body)
	} else {
		siteHeaders(t, "a file", r)
	}
	if r := a.deliver("GET", js, lease, "Range", "bytes=2-5"); r.status != 206 || r.body != "nsol" || r.header.Get("Content-Range") != "bytes 2-5/14" {
		t.Fatalf("a range: %d %v %q", r.status, r.header, r.body)
	}
	if r := a.deliver("HEAD", js, lease); r.status != 200 || r.header.Get("Content-Length") != "14" || r.body != "" {
		t.Fatalf("HEAD: %d %v %q", r.status, r.header, r.body)
	}
	for name, x := range map[string]struct {
		url, lease string
		status     int
		headers    []string
	}{
		"no lease":                   {js, "", 403, nil},
		"a forged lease":             {js, "x" + lease, 403, nil},
		"another person's lease":     {js, otherLease, 403, nil},
		"on another launch's path":   {otherOrigin + "/content/shared/player.js", lease, 403, nil},
		"not in the package":         {origin + "/content/shared/nope.js", lease, 404, nil},
		"a folder":                   {origin + "/content/shared/", lease, 404, nil},
		"a folder without its slash": {origin + "/content/lesson%20one", lease, 404, nil},
		"another course's path":      {origin + "/content/1/1/wrap.html", lease, 404, nil},
		"a service worker's script":  {js, lease, 403, []string{"Service-Worker", "script"}},
	} {
		r := a.deliver("GET", x.url, x.lease, x.headers...)
		if r.status != x.status {
			t.Fatalf("%s: %d %q", name, r.status, r.body)
		}
		siteHeaders(t, name, r)
	}
	for _, p := range []string{"/content/../wrap.html", "/content/%2e%2e/wrap.html", "/content/shared/../../wrap.html", "/content/shared%2F..%2F..%2Fwrap.html"} {
		req, _ := http.NewRequest("GET", origin+"/", nil)
		req.URL.Opaque = strings.TrimPrefix(origin, siteOrigin) + p
		req.Header.Set("Cookie", leaseCookie+"="+lease)
		res, err := a.dclient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode == 200 {
			t.Fatalf("%s was served", p)
		}
	}
	// The entry still loads; relaunching the AU ends this launch, and its lease with it.
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("the entry: %d", r.status)
	}
	newLease, newEntry, _ := a.handedOver(trainee, 0)
	if r := a.deliver("GET", js, lease); r.status != 403 {
		t.Fatalf("an ended launch's lease: %d", r.status)
	}
	// Moved to a new version: the old launch's lease ends, and a new launch plays the new version.
	z := zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>new</p>", "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(2)"})
	a.writeCourse("geo", map[string]string{"cmi5.zip": z})
	v2 := a.submitFolder(admin, "geo")
	if r := a.approveCourse(admin, v2); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	if r := a.deliver("GET", newEntry, newLease); r.status != 200 {
		t.Fatalf("a v1 lease once v2 is approved, which moves nobody: %d", r.status)
	}
	a.moved(admin, v2, 0, true)
	if r := a.deliver("GET", newEntry, newLease); r.status != 403 {
		t.Fatalf("a v1 lease after v2: %d", r.status)
	}
	v2Lease, v2Entry, _ := a.handedOver(trainee, 0)
	if r := a.deliver("GET", v2Entry, v2Lease); r.status != 200 || r.body != "<p>new</p>" {
		t.Fatalf("the v2 entry: %d %q", r.status, r.body)
	}
}

// fetchAll posts the fetch of a launch n times at once, as its page would, and returns the answers.
func (a *app) fetchAll(origin, lease string, n int) []map[string]string {
	a.t.Helper()
	out := make([]map[string]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			r := a.deliver("POST", origin+"/fetch", lease, "Origin", siteOrigin)
			if r.status != 200 || r.header.Get("Content-Type") != "application/json" {
				a.t.Errorf("fetch: %d %v %q", r.status, r.header, r.body)
				return
			}
			json.Unmarshal([]byte(r.body), &out[i])
		})
	}
	wg.Wait()
	return out
}

// Of many fetches at once exactly one gets a token. Every other, and every later one, gets the cmi5 "already in use"
// error. A fetch without the lease, or from another origin, is refused and spends nothing. Guildhall keeps the token's
// digest only.
func TestExactlyOneFetchOfManySucceeds(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	lease, _, origin := a.handedOver(trainee, 0)
	for name, r := range map[string]dresp{
		"no lease":       a.deliver("POST", origin+"/fetch", "", "Origin", siteOrigin),
		"another origin": a.deliver("POST", origin+"/fetch", lease, "Origin", appURL),
		"no origin":      a.deliver("POST", origin+"/fetch", lease),
		"a GET":          a.deliver("GET", origin+"/fetch", lease, "Origin", siteOrigin),
	} {
		if r.status == 200 {
			t.Fatalf("%s: %d %q", name, r.status, r.body)
		}
	}
	answers := a.fetchAll(origin, lease, 8)
	var tokens []string
	for _, b := range answers {
		if tok := b["auth-token"]; tok != "" {
			tokens = append(tokens, tok)
		} else if b["error-code"] != "1" {
			t.Fatalf("a fetch: %v", b)
		}
	}
	if len(tokens) != 1 {
		t.Fatalf("%d fetches got a token: %v", len(tokens), answers)
	}
	if b, _ := base64.StdEncoding.DecodeString(tokens[0]); !strings.HasPrefix(string(b), ":") || len(b) < 33 {
		t.Fatalf("the token is not Basic ':<secret>': %q", b)
	}
	if again := a.fetchAll(origin, lease, 1)[0]; again["error-code"] != "1" {
		t.Fatalf("a later fetch: %v", again)
	}
	logs := a.logs.String()
	for _, secret := range []string{tokens[0], lease} {
		if strings.Contains(logs, secret) {
			t.Fatal("the log holds a token")
		}
	}
	var session string
	if err := a.pool.QueryRowContext(context.Background(), "SELECT session FROM launches").Scan(&session); err != nil || strings.Contains(session, tokens[0]) {
		t.Fatalf("the stored session: %v %s", err, session)
	}
}

func TestAPublisherLaunchSurvivesALoginReadError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	lease, entry, origin := a.handedOver(trainee, 0)

	// Fail only the login read, after the delivery itself was found.
	unavailable := errors.New("could not read the login")
	c := catalog.New(a.pool, nil, nil)
	d, err := c.Lease(t.Context(), strings.TrimPrefix(origin, siteOrigin+"/"), lease, func(context.Context, []byte) (catalog.Viewer, error) {
		return catalog.Viewer{}, unavailable
	})
	if !errors.Is(err, unavailable) || d.Serves("shared/player.js") {
		t.Fatalf("failed login read gave access or lost the error: %v", err)
	}
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("retry on the same launch: %d", r.status)
	}
	a.do("POST", "/api/logout", nil, "Cookie", trainee)
	if r := a.deliver("GET", entry, lease); r.status != 403 {
		t.Fatalf("after signing out: %d", r.status)
	}
}

// A delivery lasts only as long as the login that launched it, the person's access and the launch: logging out, a
// disable, signing everyone out, losing the Assignment, a move to a new version and relaunching each end
// the lease at once, for files and the fetch alike. Retiring the Course ends nothing for who started it.
func TestADeliveryEndsWithItsLoginAccessOrLaunch(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(a *app, admin, trainee string, asg any){
		"logout": func(a *app, _, trainee string, _ any) { a.do("POST", "/api/logout", nil, "Cookie", trainee) },
		"disable": func(a *app, admin, _ string, _ any) {
			if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "trainee@example.com")), map[string]any{"isAdmin": false, "isInstructor": false, "disabled": true}, "Cookie", admin); r.status != 200 {
				a.t.Fatalf("disable: %d %v", r.status, r.body)
			}
		},
		"sign everyone out": func(a *app, admin, _ string, _ any) { a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin) },
		"Assignment removed": func(a *app, admin, _ string, asg any) {
			if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", asg), nil, "Cookie", admin); r.status != 204 {
				a.t.Fatalf("remove: %d %v", r.status, r.body)
			}
		},
		"retired": func(a *app, admin, _ string, _ any) {
			if r := a.do("POST", fmt.Sprintf("/api/courses/%v/retire", a.courseVersions(admin, "geo")[0]["id"]), nil, "Cookie", admin); r.status != 204 {
				a.t.Fatalf("retire: %d %v", r.status, r.body)
			}
		},
		"moved": func(a *app, admin, _ string, asg any) {
			a.writeCourse("geo", map[string]string{"cmi5.zip": zipOf(a.t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": "<p>new</p>",
				"quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(2)"})})
			v2 := a.submitFolder(admin, "geo")
			if r := a.approveCourse(admin, v2); r.status != 200 {
				a.t.Fatalf("approve v2: %d %v", r.status, r.body)
			}
			a.moved(admin, v2, asg, true)
		},
		"relaunched": func(a *app, _, trainee string, _ any) { a.launchAU(trainee, "geo", 2, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.geoAssigned(admin)
			asg := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}})
			if asg.status != 201 {
				t.Fatalf("assign: %d %v", asg.status, asg.body)
			}
			lease, entry, origin := a.handedOver(trainee, 0)
			if r := a.deliver("GET", entry, lease); r.status != 200 {
				t.Fatalf("before: %d", r.status)
			}
			end(a, admin, trainee, asg.body["id"])
			if name == "retired" {
				if r := a.deliver("GET", entry, lease); r.status != 200 || len(a.openLaunches()) != 1 {
					t.Fatalf("a retirement ended a started launch: %d %v", r.status, a.openLaunches())
				}
				return
			}
			if r := a.deliver("GET", entry, lease); r.status != 403 {
				t.Fatalf("a file after: %d %q", r.status, r.body)
			}
			if r := a.deliver("POST", origin+"/fetch", lease, "Origin", siteOrigin); r.status != 403 {
				t.Fatalf("the fetch after: %d %q", r.status, r.body)
			}
			if v := a.verbs(); len(v) != 0 {
				t.Fatalf("recorded %v", v)
			}
			if open := a.openLaunches(); name != "relaunched" && len(open) != 0 {
				t.Fatalf("its session is still open: %v", open)
			}
		})
	}
}

// A publisher's AU in an Exam sitting stays with the version the sitting is bound to: approving a new version does not
// end its lease, as it does an ordinary Assignment's.
func TestAPinnedExamSittingKeepsItsDelivery(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false) // guildhallp2
	a.approvedKali(admin)
	exam := func(page string) map[string]string {
		return map[string]string{
			"cmi5.zip":   zipOf(t, map[string]string{"cmi5.xml": geologyXML, "lesson one/index.html": page, "quiz two/index.html": "<p>quiz</p>", "wrap.html": "<p>bye</p>", "shared/player.js": "console.log(1)"}),
			"course.yml": "style: exam\nunits:\n  - kind: range\n    key: one\n    title: One\n    blueprint: kali-desktop\n    instructions: one.md\n    submits: 3\n    checks:\n      - {key: fixed, kind: flag, description: The answer, points: 10, answer: abc}\n",
			"one.md":     "Find it.\n",
		}
	}
	a.writeCourse("exam", exam("<p>v1</p>"))
	if r := a.approveCourse(admin, a.submitFolder(admin, "exam")); r.status != 200 {
		t.Fatalf("approve the Exam: %d %v", r.status, r.body)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{a.personID(admin, "trainee@example.com")}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
		t.Fatalf("assign: %d %v", r.status, r.body)
	}
	r := a.launchAU(trainee, "exam", 0, nil)
	if r.status != 201 {
		t.Fatalf("launch: %d %v", r.status, r.body)
	}
	lease, entry := a.openHandoff(r.body["url"].(string))
	// Guildhall's own entries in the package (the Range Unit's generated AU) are never served on the publisher site.
	pkg := a.do("GET", fmt.Sprintf("/api/courses/%v/package", a.courseVersions(admin, "exam")[0]["id"]), nil, "Cookie", admin)
	var generated string
	for _, f := range pkg.body["manifest"].(map[string]any)["files"].([]any) {
		if p := f.(map[string]any)["path"].(string); strings.HasPrefix(p, "guildhall/v1/au/") {
			generated = p
		}
	}
	if generated == "" {
		t.Fatalf("no generated entry in the package: %v", pkg.body["manifest"])
	}
	if r := a.deliver("GET", baseOf(entry)+"/content/"+generated, lease); r.status != 404 {
		t.Fatalf("a generated entry: %d %q", r.status, r.body)
	}
	if r := a.deliver("GET", entry, lease); r.status != 200 {
		t.Fatalf("the publisher's page beside it: %d", r.status)
	}
	// The first Submit binds the sitting to v1.
	a.examUnitDeployed(trainee, "guildhallp2", "one")
	if r := a.submitUnit(trainee, "exam", "one", map[string]string{"fixed": "abc"}); r.status != 202 {
		t.Fatalf("submit: %d %v", r.status, r.body)
	}
	// The Submit's launch of the Range Unit's AU ended every other launch of the registration:
	// the publisher's AU is launched again.
	lease, entry = a.openHandoff(a.launchAU(trainee, "exam", 0, nil).body["url"].(string))
	a.writeCourse("exam", exam("<p>v2</p>"))
	if r := a.approveCourse(admin, a.submitFolder(admin, "exam")); r.status != 200 {
		t.Fatalf("approve v2: %d %v", r.status, r.body)
	}
	if r := a.deliver("GET", entry, lease); r.status != 200 || r.body != "<p>v1</p>" {
		t.Fatalf("the sitting's AU after v2: %d %q %v", r.status, r.body, a.logLines("publisher delivery refused"))
	}
}

// A handoff is checked when it is opened: once the login that launched it has ended, it gives no lease.
func TestAHandoffOpenedAfterItsLoginEndedIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	handoff := a.launchAU(trainee, "geo", 0, nil).body["url"].(string)
	a.do("POST", "/api/logout", nil, "Cookie", trainee)
	if r := a.deliver("GET", handoff, ""); r.status != 403 || r.header.Get("Set-Cookie") != "" {
		t.Fatalf("the handoff after logout: %d %q", r.status, r.body)
	}
}

// A handoff opened after its time is refused, with the login and access still good, and gives no lease.
func TestAnExpiredHandoffGivesNoLease(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.handoffTTL = time.Millisecond
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.geoAssigned(admin, "trainee@example.com")
	handoff := a.launchAU(trainee, "geo", 0, nil).body["url"].(string)
	time.Sleep(50 * time.Millisecond) // the handoff's time is the real one, and has to pass
	if r := a.deliver("GET", handoff, ""); r.status != 403 || r.header.Get("Set-Cookie") != "" {
		t.Fatalf("an expired handoff: %d %q", r.status, r.body)
	}
	if !strings.Contains(a.logs.String(), `"outcome":"handoff expired"`) {
		t.Fatalf("the refusal: %v", a.logLines("publisher delivery refused"))
	}
	// The login and access were good all along: the person launches again.
	if r := a.launchAU(trainee, "geo", 0, nil); r.status != 201 {
		t.Fatalf("a new launch: %d %v", r.status, r.body)
	}
}

// A delivery ends for good once access to it ends: the Assignment given back, with or without a request between, is a
// new grant and needs a new launch, which continues the same registration. While a second Assignment still gives the
// Course, removing the first ends nothing.
func TestAGrantGivenBackNeedsANewLaunch(t *testing.T) {
	t.Parallel()
	for name, x := range map[string]struct{ askBetween, second bool }{
		"refused between":     {askBetween: true},
		"nothing asked":       {},
		"a second Assignment": {second: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.geoAssigned(admin)
			assign := func() any {
				r := a.assign(admin, map[string]any{"kind": "course", "slug": "geo", "personIds": []any{a.personID(admin, "trainee@example.com")}})
				if r.status != 201 {
					t.Fatalf("assign: %d %v", r.status, r.body)
				}
				return r.body["id"]
			}
			first := assign()
			if x.second {
				assign()
			}
			lease, entry, origin := a.handedOver(trainee, 0)
			if r := a.deliver("GET", entry, lease); r.status != 200 {
				t.Fatalf("before: %d", r.status)
			}
			if r := a.do("POST", fmt.Sprintf("/api/assignments/%v/delete", first), nil, "Cookie", admin); r.status != 204 {
				t.Fatalf("remove: %d %v", r.status, r.body)
			}
			if x.second {
				if r := a.deliver("GET", entry, lease); r.status != 200 {
					t.Fatalf("with the second Assignment still there: %d", r.status)
				}
				return
			}
			if x.askBetween {
				if r := a.deliver("GET", entry, lease); r.status != 403 {
					t.Fatalf("without the Assignment: %d", r.status)
				}
			}
			assign()
			if r := a.deliver("GET", entry, lease); r.status != 403 {
				t.Fatalf("the old lease once assigned again: %d", r.status)
			}
			if r := a.deliver("POST", origin+"/fetch", lease, "Origin", siteOrigin); r.status != 403 {
				t.Fatalf("the old fetch once assigned again: %d %q", r.status, r.body)
			}
			newLease, newEntry, _ := a.handedOver(trainee, 0)
			if r := a.deliver("GET", newEntry, newLease); r.status != 200 {
				t.Fatalf("a new launch: %d", r.status)
			}
			regOf := func(entry string) string {
				q, _ := url.ParseQuery(strings.SplitN(entry, "?", 2)[1])
				return q.Get("registration")
			}
			if regOf(newEntry) != regOf(entry) {
				t.Fatal("the new launch is in another registration")
			}
		})
	}
}

// A relaunch and the handoff or fetch of the launch it ends are ordered: when the relaunch ends the launch first, the
// handoff gives no lease and the fetch no token; when the handoff or the fetch comes first, it
// holds exactly once, and the relaunch ends the launch after it.
func TestARelaunchAndTheEarlierHandoffOrFetchAreOrdered(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		name, hold string
		fetch      bool
	}{
		{"handoff after the relaunch", "turn", false},
		{"fetch after the relaunch", "turn", true},
		{"handoff before the relaunch", "RedeemHandoff", false},
		{"fetch before the relaunch", "SaveLaunch", true},
	} {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.geoAssigned(admin, "trainee@example.com")
			var lease, handoff, origin string
			if x.fetch {
				lease, _, origin = a.handedOver(trainee, 0)
			} else {
				handoff = a.launchAU(trainee, "geo", 0, nil).body["url"].(string)
			}
			reached, release := a.holdQuery(x.hold)
			done := make(chan dresp, 1)
			go func() {
				if x.fetch {
					done <- a.deliver("POST", origin+"/fetch", lease, "Origin", siteOrigin)
				} else {
					done <- a.deliver("GET", handoff, "")
				}
			}()
			<-reached
			relaunched := make(chan resp, 1)
			go func() { relaunched <- a.launchAU(trainee, "geo", 2, nil) }()
			before := x.hold != "turn"
			if !before {
				if r := <-relaunched; r.status != 201 {
					t.Fatalf("relaunch: %d %v", r.status, r.body)
				}
			}
			release()
			r := <-done
			if before {
				if r2 := <-relaunched; r2.status != 201 {
					t.Fatalf("relaunch: %d %v", r2.status, r2.body)
				}
			}
			switch {
			case !before && (r.status != 403 || r.header.Get("Set-Cookie") != ""):
				t.Fatalf("after the relaunch: %d %q %v", r.status, r.body, r.header)
			case before && !x.fetch && (r.status != 303 || r.header.Get("Set-Cookie") == ""):
				t.Fatalf("the handoff before the relaunch: %d %q", r.status, r.body)
			case before && x.fetch && !strings.Contains(r.body, "auth-token"):
				t.Fatalf("the fetch before the relaunch: %d %q", r.status, r.body)
			}
			if before && !x.fetch {
				lease := strings.TrimPrefix(strings.Split(r.header.Get("Set-Cookie"), ";")[0], leaseCookie+"=")
				if r := a.deliver("GET", r.header.Get("Location"), lease); r.status != 403 {
					t.Fatalf("the lease once relaunched: %d", r.status)
				}
			}
		})
	}
}

// Access that ends ends the delivery at that moment, though no request comes before it is given back: a learner taken
// off an Assignment and put back on the same one, or a Course made Private and Public again, leaves the old window
// closed, while a new launch plays in the same registration. While a second Assignment still
// gives the Course, taking the learner off the first ends nothing.
func TestAccessThatEndsEndsTheDeliveryAtOnce(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"same Assignment", "Public", "a second Assignment"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			admin := a.adminCookie()
			trainee := a.addPerson("trainee@example.com", false, false)
			a.addPerson("other@example.com", false, false)
			v1 := a.geoAssigned(admin)
			tid, oid := a.personID(admin, "trainee@example.com"), a.personID(admin, "other@example.com")
			reach := func(ids ...any) map[string]any {
				return map[string]any{"kind": "course", "slug": "geo", "personIds": ids}
			}
			var asg any
			switch name {
			case "Public":
				if r := a.setVisibility(admin, v1, true); r.status != 204 {
					t.Fatalf("make it Public: %d %v", r.status, r.body)
				}
			default:
				r := a.assign(admin, reach(tid, oid))
				if r.status != 201 {
					t.Fatalf("assign: %d %v", r.status, r.body)
				}
				asg = r.body["id"]
				if name == "a second Assignment" {
					a.assign(admin, reach(tid))
				}
			}
			lease, entry, origin := a.handedOver(trainee, 0)
			if r := a.deliver("GET", entry, lease); r.status != 200 {
				t.Fatalf("before: %d", r.status)
			}
			change := func(on bool) {
				var r resp
				if name == "Public" {
					r = a.setVisibility(admin, v1, on)
				} else if on {
					r = a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), reach(tid, oid), "Cookie", admin)
				} else {
					r = a.do("POST", fmt.Sprintf("/api/assignments/%v", asg), reach(oid), "Cookie", admin)
				}
				if r.status != 204 {
					t.Fatalf("change (%v): %d %v", on, r.status, r.body)
				}
			}
			change(false)
			if name == "a second Assignment" {
				if r := a.deliver("GET", entry, lease); r.status != 200 {
					t.Fatalf("with the second Assignment still there: %d", r.status)
				}
				return
			}
			change(true) // no request between
			if r := a.deliver("GET", entry, lease); r.status != 403 {
				t.Fatalf("the old window once access is back: %d", r.status)
			}
			if r := a.deliver("POST", origin+"/fetch", lease, "Origin", siteOrigin); r.status != 403 {
				t.Fatalf("the old fetch once access is back: %d %q", r.status, r.body)
			}
			newLease, newEntry, _ := a.handedOver(trainee, 0)
			if r := a.deliver("GET", newEntry, newLease); r.status != 200 {
				t.Fatalf("a new launch: %d", r.status)
			}
			regOf := func(entry string) string {
				q, _ := url.ParseQuery(strings.SplitN(entry, "?", 2)[1])
				return q.Get("registration")
			}
			if regOf(newEntry) != regOf(entry) {
				t.Fatal("the new launch is in another registration")
			}
		})
	}
}
