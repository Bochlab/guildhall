package server_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/server"
)

// otherLMS is another cmi5 LMS and its record store. It plays the package's AUs by Guildhall's own LMS engine, which refuses
// whatever breaks a rule of cmi5.
type otherLMS struct {
	t    *testing.T
	url  string
	aus  []exportedAU
	mu   sync.Mutex
	regs map[string]*lmsReg
	hits []string // each request that came in
	// answer, when set, is asked first: true is that it answered.
	answer  func(w http.ResponseWriter, r *http.Request) bool
	mode    string
	returns string
	mastery *float64 // instead of the package's
	refused []string
}

type lmsReg struct {
	*cmi5.Registration
	mem      *cmi5.Memory
	sessions map[string]*cmi5.Session // by fetch path, then token
}

type exportedAU struct {
	ID      string  `xml:"id,attr"`
	Mastery float64 `xml:"masteryScore,attr"`
	MoveOn  string  `xml:"moveOn,attr"`
	URL     string  `xml:"url"`
}

// lmsApp is Guildhall with another LMS that an Admin allows, and the package exported from Course slug.
func lmsApp(t *testing.T, prepare ...func(*app)) (*app, *otherLMS, string) {
	t.Helper()
	a := newUnstartedApp(t)
	a.dialLMS = func(private bool) func(context.Context, string, string) (net.Conn, error) {
		return new(net.Dialer).DialContext
	}
	for _, f := range prepare {
		f(a)
	}
	a.start()
	admin := a.adminCookie()
	l := &otherLMS{t: t, regs: map[string]*lmsReg{}, mode: cmi5.Normal, returns: "https://return.example/done"}
	srv := httptest.NewServer(l)
	t.Cleanup(srv.Close)
	l.url = srv.URL
	if r := a.do("POST", "/api/lms", map[string]any{"name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": true, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin); r.status != 204 {
		t.Fatalf("allow the LMS: %d %v", r.status, r.body)
	}
	return a, l, admin
}

// withFlags publishes the flags Course, private, and takes its package into the LMS.
func (a *app) withFlags(l *otherLMS, admin string) any {
	a.t.Helper()
	a.approvedKali(admin)
	id := a.privateCourse(admin, "flags", flagCourse())
	l.aus = exported(a.t, a.exportOf(admin, id))
	return id
}

func (a *app) exportOf(cookie string, id any) []byte {
	a.t.Helper()
	status, body, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/export", id), cookie)
	if status != 200 {
		a.t.Fatalf("export: %d %s", status, body)
	}
	return []byte(body)
}

func exported(t *testing.T, pkg []byte) []exportedAU {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil || len(z.File) != 1 || z.File[0].Name != "cmi5.xml" {
		t.Fatalf("the package: %v %v", z, err)
	}
	f, _ := z.File[0].Open()
	var cs struct {
		AUs []exportedAU `xml:"au"`
	}
	if err := xml.NewDecoder(f).Decode(&cs); err != nil {
		t.Fatal(err)
	}
	return cs.AUs
}

func (l *otherLMS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hits = append(l.hits, r.Method+" "+r.URL.Path)
	if l.answer != nil && l.answer(w, r) {
		return
	}
	for _, g := range l.regs {
		if s := g.sessions[r.URL.Path]; s != nil && r.Method == "POST" {
			if token, ok := g.Fetch(s); ok {
				g.sessions["Basic "+token] = s
				json.NewEncoder(w).Encode(map[string]string{"auth-token": token})
			} else {
				json.NewEncoder(w).Encode(map[string]string{"error-code": "1", "error-text": "<b>used</b>"})
			}
			return
		}
		if s := g.sessions[r.Header.Get("Authorization")]; s != nil {
			err := cmi5.HTTP(w, r, strings.TrimPrefix(r.URL.Path, "/xapi/"), 1<<20, func(q cmi5.Request) (cmi5.Answer, error) {
				if q.Resource == "statements" { // the AU may ask whether one is there; one sent twice is refused, as CATAPULT does
					id, _ := url.ParseQuery(q.RawQuery)
					b, _ := g.mem.Statement(r.Context(), id.Get("statementId"))
					switch {
					case q.Method == "GET" && b != nil:
						return cmi5.Answer{Status: 200, Body: b}, nil
					case q.Method == "GET":
						return cmi5.Answer{Status: 404}, nil
					case b != nil:
						return cmi5.Answer{Status: 403}, nil
					}
				}
				return g.Serve(r.Context(), s, q)
			})
			if err != nil {
				l.refused = append(l.refused, err.Error())
			}
			return
		}
	}
	http.Error(w, "no", http.StatusUnauthorized)
}

// launch launches the package's AU i for learner, in the one registration they have there, and returns the launch as
// Guildhall's page reads it from its URL.
func (l *otherLMS) launch(learner string, i int) map[string]any {
	l.t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	g := l.regs[learner]
	if g == nil {
		aus := make([]cmi5.AU, len(l.aus))
		for i, x := range l.aus {
			aus[i] = cmi5.AU{Publisher: x.ID, MoveOn: x.MoveOn, Mastery: &l.aus[i].Mastery}
			if l.mastery != nil {
				aus[i].Mastery = l.mastery
			}
		}
		mem := &cmi5.Memory{}
		g = &lmsReg{&cmi5.Registration{Code: cmi5.UUID(), Actor: cmi5.Agent("https://campus.example", learner), Course: cmi5.New(cmi5.UUID(), "https://campus.example/c", aus), Records: mem}, mem, map[string]*cmi5.Session{}}
		l.regs[learner] = g
	}
	s, err := g.Launch(context.Background(), i, l.mode, l.aus[i].URL, l.returns)
	if err != nil {
		l.t.Fatal(err)
	}
	g.sessions["/fetch/"+s.ID] = s
	u, err := url.Parse(l.aus[i].URL)
	if err != nil {
		l.t.Fatal(err)
	}
	actor, _ := json.Marshal(g.Actor)
	p := strings.Split(u.Path, "/")
	return map[string]any{"release": p[2], "unit": p[3], "endpoint": l.url + "/xapi/", "fetch": l.url + "/fetch/" + s.ID, "actor": string(actor),
		"registration": g.Code, "activityId": g.Course.AUs[i].ID}
}

// told are the verbs the LMS has of learner from the AU, by launch, in order.
func (l *otherLMS) told(learner string) (out [][]string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	last := ""
	for _, s := range l.regs[learner].mem.Statements {
		if s.Session != last {
			out, last = append(out, nil), s.Session
		}
		if !s.LMS {
			out[len(out)-1] = append(out[len(out)-1], s.Verb[strings.LastIndex(s.Verb, "/")+1:])
		}
	}
	return out
}

// scaled is the score in the last statement of verb.
func (l *otherLMS) scaled(learner, verb string) (out any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.regs[learner].mem.Statements {
		var b map[string]any
		if json.Unmarshal(s.Body, &b); strings.HasSuffix(s.Verb, "/"+verb) {
			out = get(b, "result", "score", "scaled")
		}
	}
	return out
}

func (l *otherLMS) waitTold(learner string, want ...[]string) {
	l.t.Helper()
	var got [][]string
	defer func() {
		if l.t.Failed() {
			l.t.Logf("the LMS has %v and refused %v", got, l.refused)
		}
	}()
	eventually(l.t, fmt.Sprintf("the LMS has %v", want), func() bool {
		got = l.told(learner)
		return slices.EqualFunc(got, want, slices.Equal[[]string])
	})
}

func (l *otherLMS) setAnswer(f func(http.ResponseWriter, *http.Request) bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.answer = f
}

func (l *otherLMS) calls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.hits)
}

// opened opens a launch in a browser nobody is signed in to, and returns the login.
func (a *app) opened(launch map[string]any) string {
	a.t.Helper()
	r := a.do("POST", "/api/launched", launch)
	if r.status != 201 {
		a.t.Fatalf("open the launch: %d %v", r.status, r.body)
	}
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
}

// unitRange launches the unit's Range as cookie and waits for it; it returns the Range and the flag in it.
func (a *app) unitRange(cookie, slug, key string) (float64, string) {
	a.t.Helper()
	before := a.ludus.Ranges()
	r := a.launchUnit(cookie, slug, key)
	if r.status != 202 {
		a.t.Fatalf("launch the Range: %d %v", r.status, r.body)
	}
	id := r.body["id"].(float64)
	state := func(want string) {
		a.t.Helper()
		eventually(a.t, "the Range is "+want, func() bool {
			return a.do("GET", fmt.Sprintf("/api/ranges/%v", id), nil, "Cookie", cookie).body["state"] == want
		})
	}
	state("deploying")
	root := ""
	for name, x := range a.ludus.Ranges() {
		if _, was := before[name]; !was && x.RangeState == "DEPLOYING" {
			_, flags := seededFlags(a.t, x.Config)
			root = flags["/root/flag.txt"]
			a.ludus.FinishDeploy(name, "SUCCESS")
		}
	}
	state("deployed")
	return id, root
}

func (a *app) submitFlags(cookie string, answers map[string]string) map[string]any {
	a.t.Helper()
	l := a.rangeLaunch(cookie, "flags", "one", "")
	if r := a.submitOn(cookie, l, newAction(), answers); r.status != 202 {
		a.t.Fatalf("submit: %d %v", r.status, r.body)
	}
	return a.delivered(cookie, l)
}

func (a *app) leave(cookie string) map[string]any {
	a.t.Helper()
	return a.must(200, a.do("POST", "/api/launched/leave", nil, "Cookie", cookie))
}

func allFlags(root string) map[string]string {
	return map[string]string{"fixed": "answer-abc", "not-decoy": "other", "seeded": root, "not-seeded": "other"}
}

// People Submit as often as here. A pass is reported at once; of failed ones the best, when the launch ends (cmi5 9.3).
func TestAnotherLMSLaunchesARangeUnitAndGetsItsResult(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	l.waitTold("kim", []string{"initialized"})
	_, root := a.unitRange(kim, "flags", "one")
	for _, answers := range []map[string]string{{"fixed": "answer-abc", "not-decoy": "other"}, {}} {
		if at := a.submitFlags(kim, answers); at["passed"] != false {
			t.Fatalf("the first try: %v", at)
		}
	}
	if v := a.do("GET", "/api/launched", nil, "Cookie", kim).body; v["state"] != "open" || v["waiting"] != 0.0 {
		t.Fatalf("after two failed Submits: %v", v)
	}
	l.waitTold("kim", []string{"initialized"})
	if v := a.leave(kim); v["state"] != "ended" || v["returnUrl"] != l.returns || v["returnHost"] != "return.example" || v["returnKnown"] != false {
		t.Fatalf("leaving: %v", v)
	}
	l.waitTold("kim", []string{"initialized", "failed", "terminated"})
	if s := l.scaled("kim", "failed"); s != 0.5 { // 20 of 40, the better one
		t.Fatalf("the failed score: %v", s)
	}
	if r := a.do("POST", "/api/learn/courses/flags/aus/0/launch", map[string]any{}, "Cookie", kim); r.status != 409 {
		t.Fatalf("a Submit after the end: %d %v", r.status, r.body)
	}

	// A new launch, the same person and Range.
	kim = a.opened(l.launch("kim", 0))
	if at := a.submitFlags(kim, allFlags(root)); at["passed"] != true {
		t.Fatalf("the pass: %v", at)
	}
	first := []string{"initialized", "failed", "terminated"}
	l.waitTold("kim", first, []string{"initialized", "completed", "passed"})
	a.submitFlags(kim, map[string]string{}) // changes nothing there any more
	a.leave(kim)
	l.waitTold("kim", first, []string{"initialized", "completed", "passed", "terminated"})
	if !l.regs["kim"].Satisfied || len(l.refused) != 0 {
		t.Fatalf("satisfied %v, refused %v", l.regs["kim"].Satisfied, l.refused)
	}
	// Once passed, a later launch reports no result (9.3: one passed a registration, no failed after it).
	kim = a.opened(l.launch("kim", 0))
	a.submitFlags(kim, allFlags(root))
	a.leave(kim)
	l.waitTold("kim", first, []string{"initialized", "completed", "passed", "terminated"}, []string{"initialized", "terminated"})
	var all []map[string]any
	eventually(t, "all is sent", func() bool { _, all = a.list(admin, "/api/lms/1/launches"); return all[0]["state"] == "sent" })
	if len(all) != 3 || all[1]["passed"] != true || all[2]["actor"] != "kim" {
		t.Fatalf("the Admin's list: %v", all)
	}
	if strings.Contains(a.logs.String(), "/fetch/") {
		t.Fatal("a fetch URL is in the log")
	}
}

// The first thing Guildhall does with a launch is look for its addresses on the list: before that it calls nobody.
func TestALaunchFromAnAddressNotOnTheListCallsNobody(t *testing.T) {
	t.Parallel()
	dialled := 0
	a, l, admin := lmsApp(t, func(a *app) {
		a.dialLMS = func(bool) func(context.Context, string, string) (net.Conn, error) {
			return func(ctx context.Context, n, address string) (net.Conn, error) {
				dialled++
				return new(net.Dialer).DialContext(ctx, n, address)
			}
		}
	})
	a.withFlags(l, admin)
	good := l.launch("kim", 0)
	with := func(key string, v any) map[string]any {
		m := map[string]any{}
		for k, x := range good {
			m[k] = x
		}
		m[key] = v
		return m
	}
	fetch := good["fetch"].(string)
	for _, bad := range []map[string]any{
		with("fetch", strings.Replace(fetch, "/fetch/", "/other/", 1)), with("fetch", strings.Replace(fetch, "http:", "https:", 1)),
		with("fetch", strings.Replace(fetch, "/fetch/", "/fetch/../xapi/", 1)), with("fetch", "http://127.0.0.1:1/fetch/1"),
		with("endpoint", l.url+"/fetch/"), with("endpoint", "http://169.254.169.254/xapi/"), with("endpoint", l.url+"/xapi/?a=1"),
		with("actor", `{"mbox":"mailto:admin@example.com"}`), with("actor", "x"), with("registration", "1"), with("release", "x"), with("unit", "two"),
	} {
		for _, path := range []string{"/api/launched/look", "/api/launched"} {
			if r := a.do("POST", path, bad); r.status != 409 || r.header.Get("Set-Cookie") != "" {
				t.Errorf("%s of %v: %d %v", path, bad, r.status, r.body)
			}
		}
	}
	if r := a.do("POST", "/api/launched/look", good); r.status != 200 || r.body["lms"] != "Campus" || r.body["unit"] != "One" {
		t.Fatalf("a look: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/launched", good, "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"); r.status != 403 {
		t.Fatalf("a launch another site sends: %d", r.status)
	}
	if dialled != 0 || l.calls() != 0 {
		t.Fatalf("%d connections, %d requests", dialled, l.calls())
	}
	a.opened(good) // the same launch, unchanged, is taken
	if r := a.do("POST", "/api/launched", good); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "opened already") {
		t.Fatalf("a launch used twice: %d %v", r.status, r.body)
	}
	l.waitTold("kim", []string{"initialized"}) // sent in the background, and not to be counted below
	n := l.calls()
	next := l.launch("kim", 0)
	a.must(204, a.do("POST", "/api/lms", map[string]any{"id": 1, "name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": false, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin))
	if r := a.do("POST", "/api/launched", next); r.status != 409 || l.calls() != n {
		t.Fatalf("an LMS that is off: %d, %d calls", r.status, l.calls()-n)
	}
}

// Without the tests' own way there, Guildhall never connects to its own machine, whatever an entry says.
func TestAnLMSOnThisMachineIsNeverCalled(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t, func(a *app) { a.dialLMS = nil })
	a.withFlags(l, admin)
	if r := a.do("POST", "/api/launched", l.launch("kim", 0)); r.status != 409 || l.calls() != 0 {
		t.Fatalf("%d %v, %d calls", r.status, r.body, l.calls())
	}
}

// What the LMS answers is not trusted either.
func TestALaunchTheLMSDoesNotBearOutIsRefused(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	refused := func(what, says string, launch map[string]any) {
		t.Helper()
		r := a.do("POST", "/api/launched", launch)
		if r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), says) || r.header.Get("Set-Cookie") != "" {
			t.Errorf("%s: %d %v", what, r.status, r.body)
		}
	}
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a redirect was followed") }))
	defer elsewhere.Close()
	for what, f := range map[string]func(w http.ResponseWriter, r *http.Request) bool{
		"a redirect": func(w http.ResponseWriter, r *http.Request) bool {
			http.Redirect(w, r, elsewhere.URL, 307)
			return true
		},
		"a long answer": func(w http.ResponseWriter, r *http.Request) bool {
			io.WriteString(w, `{"auth-token":"a"}`+strings.Repeat(" ", 70<<10))
			return true
		},
		"a token of two lines": func(w http.ResponseWriter, r *http.Request) bool {
			io.WriteString(w, `{"auth-token":"a\r\nX: y"}`)
			return true
		},
		"no launch data": func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasPrefix(r.URL.Path, "/xapi/") {
				w.WriteHeader(404)
				return true
			}
			return false
		},
	} {
		l.setAnswer(f)
		says := "no token"
		switch what {
		case "a long answer":
			says = "did not answer"
		case "no launch data":
			says = "no record of this launch"
		}
		refused(what, says, l.launch("kim", 0))
	}
	l.setAnswer(nil)
	// Another learner's launch data is not this one's.
	kim, lee := l.launch("kim", 0), l.launch("lee", 0)
	kim["actor"] = lee["actor"]
	refused("another's actor", "no record of this launch", kim)
	n := l.calls()
	refused("its fetch URL again", "opened already", kim)
	if l.calls() != n {
		t.Error("a fetch URL was used twice")
	}
	if n := a.count("SELECT count(*) FROM people WHERE lms_id IS NOT NULL"); n != 0 {
		t.Fatalf("%d accounts were made", n)
	}
	mark := 0.2
	l.mastery = &mark
	refused("another pass mark", "pass mark of 0.2", l.launch("max", 0))
	rows := sliceOf(a.do("GET", "/api/audit?action=lms.launch_refused", nil, "Cookie", admin).body["events"])
	if e := rows[0].(map[string]any); e["target"] != "lms:1" || !strings.Contains(fmt.Sprint(e["reason"]), "pass mark of 0.2") {
		t.Fatalf("the audit: %v", e)
	}
}

// An account of another LMS is that LMS's actor's and nobody else's, whatever its name.
func TestALaunchedPersonIsNeverAnotherAccountNorStaff(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	id := a.withFlags(l, admin)
	kim := a.opened(l.launch(adminEmail, 0))
	me := a.me(kim)
	if me["isAdmin"] != false || me["launched"] != true || me["email"] == adminEmail {
		t.Fatalf("a learner named as the Admin: %v", me)
	}
	var p map[string]any
	for _, x := range a.people(admin) {
		if x["email"] == me["email"] {
			p = x
		}
	}
	if p["lms"] != 1.0 || p["actor"] != adminEmail {
		t.Fatalf("the People page: %v", p)
	}
	path := fmt.Sprintf("/api/people/%v", p["id"])
	for _, role := range []string{"isAdmin", "isInstructor", "isAuthor"} {
		if r := a.do("POST", path, map[string]any{role: true}, "Cookie", admin); r.status != 409 {
			t.Errorf("%s: %d %v", role, r.status, r.body)
		}
	}
	if r := a.invite(admin, me["email"].(string)); r.body["state"] != "account" || r.body["url"] != nil {
		t.Errorf("an invite: %d", r.status)
	}
	if r := a.do("POST", path+"/reset-link", nil, "Cookie", admin); r.status != 409 {
		t.Errorf("a reset link: %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]any{"email": me["email"], "password": ""}); r.status != 401 {
		t.Errorf("a password sign-in: %d", r.status)
	}
	class := a.newClass(admin, "blue").body["id"]
	if r := a.joinClass(admin, p["id"], class); r.status < 400 {
		t.Errorf("a Class: %d", r.status)
	}
	if r := a.assign(admin, map[string]any{"kind": "course", "slug": "flags", "personIds": []any{p["id"]}}); r.status < 400 {
		t.Errorf("an Assignment: %d", r.status)
	}
	for _, set := range []string{"is_admin = true", "is_author = true", "password_hash = 'x'"} {
		if err := a.pool.Tx(t.Context(), func(tx *db.Tx) error {
			_, err := tx.ExecContext(t.Context(), "UPDATE people SET "+set+" WHERE lms_id IS NOT NULL")
			return err
		}); err == nil {
			t.Errorf("the database takes %s", set)
		}
	}
	// A login of theirs that no launch opened is nobody's.
	a.sql("UPDATE lms_sessions SET login = NULL")
	if r := a.do("GET", "/api/me", nil, "Cookie", kim); r.status != 401 {
		t.Errorf("a login with no launch: %d", r.status)
	}
	kim = a.opened(l.launch(adminEmail, 0))
	a.must(200, a.do("POST", path, map[string]any{"disabled": true}, "Cookie", admin))
	if r := a.do("GET", "/api/me", nil, "Cookie", kim); r.status != 401 {
		t.Errorf("a disabled account: %d", r.status)
	}
	if r := a.do("POST", "/api/launched", l.launch(adminEmail, 0)); r.status != 409 {
		t.Errorf("a launch of a disabled account: %d", r.status)
	}
	a.stillFor(l, admin, id)
}

// stillFor checks the limits of the LMS: accounts, and Ranges at once.
func (a *app) stillFor(l *otherLMS, admin string, course any) {
	a.t.Helper()
	limits := func(people, ranges int) {
		a.t.Helper()
		a.must(204, a.do("POST", "/api/lms", map[string]any{"id": 1, "name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": true, "maxPeople": people, "maxRanges": ranges}, "Cookie", admin))
	}
	limits(2, 1)
	lee := a.opened(l.launch("lee", 0))
	if r := a.do("POST", "/api/launched", l.launch("max", 0)); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "as many accounts") {
		a.t.Fatalf("one account too many: %d %v", r.status, r.body)
	}
	limits(3, 1)
	max := a.opened(l.launch("max", 0))
	if r := a.launchUnit(lee, "flags", "one"); r.status != 202 {
		a.t.Fatalf("the first Range: %d %v", r.status, r.body)
	}
	if r := a.launchUnit(max, "flags", "one"); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "Campus hold 1 Ranges") {
		a.t.Fatalf("one Range too many: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/lms/1/delete", nil, "Cookie", admin); r.status != 409 {
		a.t.Fatalf("deleting an LMS with accounts: %d", r.status)
	}
}

// Whoever is signed in stays so until they say otherwise: a launch URL alone signs nobody in over them.
func TestALaunchAsksBeforeItReplacesALogin(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	launch := l.launch("kim", 0)
	if r := a.do("POST", "/api/launched/look", launch, "Cookie", admin); r.body["signedIn"] != adminEmail {
		t.Fatalf("the look: %v", r.body)
	}
	if r := a.do("POST", "/api/launched", launch, "Cookie", admin); r.status != 409 || r.body["code"] != "signed_in" || r.header.Get("Set-Cookie") != "" || l.calls() != 0 {
		t.Fatalf("over an Admin's login: %d %v", r.status, r.body)
	}
	other := "__Host-Http-guildhall_session=" + sessionCookie(t, a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})).Value
	launch["replace"] = true
	r := a.do("POST", "/api/launched", launch, "Cookie", other)
	if r.status != 201 {
		t.Fatalf("replacing it: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", other); r.status != 401 {
		t.Fatalf("the replaced login: %d", r.status)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("the Admin's other login: %d", r.status)
	}
	// The page loaded again goes on, and the same person's next launch does not ask.
	kim := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	launch["replace"] = false
	if r := a.do("POST", "/api/launched", launch, "Cookie", kim); r.status != 201 || r.header.Get("Set-Cookie") != "" {
		t.Fatalf("loaded again: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/launched", l.launch("kim", 0), "Cookie", kim); r.status != 201 {
		t.Fatalf("the next launch: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/launched", l.launch("lee", 0), "Cookie", kim); r.status != 401 && r.status != 201 {
		t.Fatalf("lee, in a browser whose login ended: %d %v", r.status, r.body)
	}
}

// Every route Guildhall has is tried with a launched login, so a new one is closed to it until it is put on the list.
func TestALaunchedLoginReachesOnlyItsRangeUnit(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.approvedKali(admin)
	two := flagCourse()
	two["course.yml"] += strings.Replace(strings.SplitAfterN(two["course.yml"], "units:\n", 2)[1], "key: one", "key: two", 1)
	l.aus = exported(t, a.exportOf(admin, a.publicCourse(admin, "flags", two)))
	a.publicCourse(admin, "other", flagCourse())
	kim := a.opened(l.launch("kim", 0))
	mine, _ := a.unitRange(kim, "flags", "one")
	launch := a.rangeLaunch(kim, "flags", "one", "")
	course := a.learn(kim, "flags").body
	if units := sliceOf(course["units"]); len(units) != 1 {
		t.Fatalf("the Course shows %d units", len(units))
	}
	// The same person, launched into the other unit: what they have of the first is not part of it.
	kim2 := a.opened(l.launch("kim", 1))
	// Written out here again on purpose, with what is the launch's own.
	own := map[string]string{
		"GET /api/setup": "", "GET /api/me": "", "POST /api/logout": "", "POST /api/launched/look": "", "POST /api/launched": "", "GET /api/launched": "", "POST /api/launched/leave": "",
		"GET /api/learn/courses/{slug}": "/api/learn/courses/flags", "GET /api/courses/{id}/files/{path...}": fmt.Sprintf("/api/courses/%v/files/a.png", course["id"]),
		"POST /api/learn/courses/{slug}/units/{key}/launch": "/api/learn/courses/flags/units/one/launch", "POST /api/learn/courses/{slug}/aus/{index}/launch": "/api/learn/courses/flags/aus/0/launch",
		"POST /api/learn/courses/{slug}/units/{key}/hint":   "/api/learn/courses/flags/units/one/hint",
		"POST /api/learn/courses/{slug}/units/{key}/report": "/api/learn/courses/flags/units/one/report",
		"GET /api/learn/launches/{id}":                      "", "POST /api/learn/launches/{id}/start": "", "POST /api/learn/launches/{id}/submit": "", "POST /api/learn/launches/{id}/close": "",
		"GET /api/events": "", "GET /api/ranges/{id}": "", "POST /api/ranges/{id}/destroy": "", "POST /api/ranges/{id}/extend": "", "GET /api/ranges/{id}/topology": "", "POST /api/ranges/{id}/power": "",
		"POST /api/ranges/{id}/reset": "", "GET /api/ranges/{id}/rdp": "", "GET /api/ranges/{id}/wireguard": "", "POST /api/ranges/{id}/console": "", "GET /api/ranges/{id}/console/view": "",
		"POST /api/ranges/{id}/desktop": "", "GET /api/ranges/{id}/desktop/view": "",
	}
	seen := 0
	for _, route := range server.Routes() {
		method, path, ok := strings.Cut(regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(route, "9999"), " ")
		if !ok {
			method, path = "GET", method
		}
		if !strings.HasPrefix(path, "/api/") {
			continue // /xapi takes a reader's credential, and no login
		}
		at, listed := own[route]
		if listed {
			seen++
			if !strings.Contains(route, "{") {
				continue // no part of anything
			}
		}
		if res := a.do(method, path, map[string]any{}, "Cookie", kim2); res.status != 403 {
			t.Errorf("%s %s: %d %v", method, path, res.status, res.body)
		}
		if at != "" && strings.Contains(at, "courses/flags/") { // the unit launched before
			if res := a.do(method, at, map[string]any{}, "Cookie", kim2); res.status != 403 {
				t.Errorf("%s %s: %d", method, at, res.status)
			}
		}
	}
	if seen != len(own) {
		t.Fatalf("%d of the %d routes on the list are there", seen, len(own))
	}
	for _, path := range []string{fmt.Sprintf("/api/ranges/%v", mine), fmt.Sprintf("/api/ranges/%v/topology", mine), fmt.Sprintf("/api/learn/launches/%v", launch), "/api/learn/courses/other"} {
		if r := a.do("GET", path, nil, "Cookie", kim2); r.status != 403 {
			t.Errorf("%s from the other unit: %d", path, r.status)
		}
	}
	// Back in the first unit, all of it is theirs.
	kim = a.opened(l.launch("kim", 0))
	for _, path := range []string{fmt.Sprintf("/api/ranges/%v", mine), fmt.Sprintf("/api/ranges/%v/topology", mine), fmt.Sprintf("/api/learn/launches/%v", launch), "/api/learn/courses/flags"} {
		if r := a.do("GET", path, nil, "Cookie", kim); r.status != 200 {
			t.Errorf("%s from their own unit: %d %v", path, r.status, r.body)
		}
	}
	// An LMS turned off ends its logins at once.
	a.must(204, a.do("POST", "/api/lms", map[string]any{"id": 1, "name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": false, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin))
	if r := a.do("GET", "/api/me", nil, "Cookie", kim); r.status != 401 {
		t.Errorf("a login of an LMS that is off: %d", r.status)
	}
	for _, open := range []string{"GET /api/lms", "POST /api/lms", "POST /api/lms/1/delete", "GET /api/lms/1/launches", "POST /api/lms/launches/1/send", "GET /api/courses/1/export"} {
		method, path, _ := strings.Cut(open, " ")
		if r := a.do(method, path, map[string]any{}, "Cookie", a.addPerson(newAction()+"@example.com", false, false)); r.status != 403 {
			t.Errorf("%s for a Trainee: %d", open, r.status)
		}
	}
}

// A result reaches the LMS once and in order, through a store that is away, an answer that is lost, and a restart; one it
// refuses goes with the person's next launch.
func TestAResultReachesTheLMSOnceWhateverHappens(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	l.waitTold("kim", []string{"initialized"})
	var sealed []byte
	if err := a.pool.QueryRowContext(t.Context(), "SELECT token FROM lms_sessions").Scan(&sealed); err != nil || len(sealed) == 0 {
		t.Fatal(err)
	}
	_, root := a.unitRange(kim, "flags", "one")
	away := func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(503); return true }
	l.setAnswer(away)
	before := l.calls()
	a.submitFlags(kim, allFlags(root))
	state := func() map[string]any {
		_, all := a.list(admin, "/api/lms/1/launches")
		return all[0]
	}
	eventually(t, "the Admin sees it wait", func() bool {
		s := state()
		return l.calls() > before && s["state"] == "waiting" && s["problem"] == "the LMS answered 503"
	})
	// It takes the next one and loses the answer; then Guildhall starts again.
	lost := make(chan int, 1)
	l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != "PUT" {
			return false
		}
		rec := httptest.NewRecorder()
		l.answer = nil
		l.mu.Unlock()
		l.ServeHTTP(rec, r)
		l.mu.Lock()
		l.answer = away
		w.WriteHeader(504)
		lost <- rec.Code
		return true
	})
	a.start()
	// The retry can finish before start returns. Observe that PUT, not a later request.
	select {
	case code := <-lost:
		if code < 200 || code >= 300 {
			t.Fatalf("the LMS did not accept the PUT before losing the reply: %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the LMS never received the retried PUT")
	}
	l.setAnswer(nil)
	a.start()
	l.waitTold("kim", []string{"initialized", "completed", "passed"})
	// An LMS that is off gets nothing, until it is on again.
	turn := func(on bool) {
		t.Helper()
		a.must(204, a.do("POST", "/api/lms", map[string]any{"id": 1, "name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": on, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin))
	}
	turn(false)
	n := l.calls()
	a.must(200, a.do("POST", "/api/launched/leave", nil, "Cookie", kim))
	eventually(t, "it is held", func() bool { return state()["state"] == "held" })
	a.worked()
	a.rounds(lmsSweep)
	if l.calls() != n {
		t.Fatal("an LMS that is off was called")
	}
	turn(true)
	l.waitTold("kim", []string{"initialized", "completed", "passed", "terminated"})
	eventually(t, "all is sent", func() bool { s := state(); return s["state"] == "sent" && s["problem"] == "" })

	// lee's token ends before the pass can be sent.
	lee := a.opened(l.launch("lee", 0))
	l.waitTold("lee", []string{"initialized"})
	_, root = a.unitRange(lee, "flags", "one")
	l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(401); return true })
	a.submitFlags(lee, allFlags(root))
	eventually(t, "the refusal shows", func() bool {
		s := state()
		return s["state"] == "stopped" && s["problem"] == `the LMS answered 401 to "completed"`
	})
	again := fmt.Sprintf("/api/lms/launches/%v/send", state()["id"])
	a.must(204, a.do("POST", again, nil, "Cookie", admin))
	eventually(t, "it is refused again", func() bool { return state()["state"] == "stopped" })
	l.setAnswer(nil)
	a.opened(l.launch("lee", 0))
	l.waitTold("lee", []string{"initialized"}, []string{"initialized", "completed", "passed"})
	if r := a.do("POST", again, nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("sending a replaced launch again: %d", r.status)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for key := range l.regs["kim"].sessions {
		if token, ok := strings.CutPrefix(key, "Basic "); ok && (bytes.Contains(sealed, []byte(token)) || strings.Contains(a.logs.String(), token)) {
			t.Fatal("a token is kept or logged as it is")
		}
	}
	if len(l.refused) != 0 {
		t.Fatalf("the LMS refused %v", l.refused)
	}
}

// A failed result is told in one launch: a later one tells its own, or none.
func TestAFailedResultIsReportedOnce(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	a.unitRange(kim, "flags", "one")
	a.submitFlags(kim, map[string]string{"fixed": "answer-abc", "not-decoy": "other"}) // 20 of 40, and the tab is closed
	kim = a.opened(l.launch("kim", 0))
	a.leave(kim)
	told := [][]string{{"initialized"}, {"initialized", "failed", "terminated"}}
	l.waitTold("kim", told...)
	if s := l.scaled("kim", "failed"); s != 0.5 {
		t.Fatalf("the score of the launch before: %v", s)
	}
	kim = a.opened(l.launch("kim", 0))
	a.leave(kim)
	told = append(told, []string{"initialized", "terminated"})
	l.waitTold("kim", told...)
	kim = a.opened(l.launch("kim", 0))
	a.submitFlags(kim, map[string]string{"fixed": "answer-abc"})
	a.leave(kim)
	l.waitTold("kim", append(told, []string{"initialized", "failed", "terminated"})...)
	if s := l.scaled("kim", "failed"); s != 0.25 {
		t.Fatalf("a worse result of a later launch: %v", s)
	}
	// Nothing is left to say, so no token is kept.
	eventually(t, "the tokens are gone", func() bool { return a.count("SELECT count(*) FROM lms_sessions WHERE length(token) > 0") == 0 })
}

// A new launch waits for the statement that is on its way to the LMS, so a pass is not sent by both.
func TestAPassOnItsWayIsNotSentByTheNextLaunchToo(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	_, root := a.unitRange(kim, "flags", "one")
	arrived, release := make(chan struct{}), make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(b))
		if r.Method != "PUT" || !bytes.Contains(b, []byte(cmi5.VerbPassed)) {
			return false
		}
		l.answer = nil
		l.mu.Unlock()
		defer l.mu.Lock()
		l.ServeHTTP(httptest.NewRecorder(), r) // it is stored, and the answer takes a while
		close(arrived)
		<-release
		w.WriteHeader(204)
		return true
	})
	a.submitFlags(kim, allFlags(root))
	<-arrived
	next, opened := l.launch("kim", 0), make(chan resp, 1)
	tries := a.triesFor(fmt.Sprint("lms registration ", next["registration"]))
	go func() { opened <- a.do("POST", "/api/launched", next) }()
	eventually(t, "the launch waits for the statement", func() bool { return tries() > 0 })
	free()
	if r := <-opened; r.status != 201 {
		t.Fatalf("the next launch: %d %v", r.status, r.body)
	}
	l.waitTold("kim", []string{"initialized", "completed", "passed"}, []string{"initialized"})
	a.worked()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.refused) != 0 {
		t.Fatalf("the LMS refused %v", l.refused)
	}
}

// One LMS that hangs holds up no other's launches, and a whole class may open theirs at once.
func TestAnLMSThatHangsHoldsUpNoOther(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	slow := &otherLMS{t: t, regs: map[string]*lmsReg{}, mode: cmi5.Normal, aus: l.aus}
	srv := httptest.NewServer(slow)
	defer srv.Close()
	slow.url = srv.URL
	a.must(204, a.do("POST", "/api/lms", map[string]any{"name": "Slow", "fetchUrl": slow.url + "/fetch", "endpoint": slow.url + "/xapi", "private": true, "enabled": true, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin))
	var class []map[string]any
	for i := range 12 {
		class = append(class, slow.launch(fmt.Sprint("slow", i), 0))
	}
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	defer free() // before the server closes, also when the test fails
	slow.setAnswer(func(http.ResponseWriter, *http.Request) bool { <-release; return false })
	var wait sync.WaitGroup
	was := a.ran("LMSSessionByFetch")
	for _, x := range class {
		wait.Go(func() { a.do("POST", "/api/launched", x) })
	}
	eventually(t, "the class in line", func() bool { return a.ran("LMSSessionByFetch") >= was+len(class) }) // the last query before it
	began := time.Now()
	a.opened(l.launch("kim", 0))
	if took := time.Since(began); took > 5*time.Second { // a call that hangs is given up after 10
		t.Errorf("the other LMS's launch took %s", took)
	}
	free()
	wait.Wait()

	class = nil
	for i := range 12 {
		class = append(class, l.launch(fmt.Sprint("pupil", i), 0))
	}
	l.setAnswer(func(http.ResponseWriter, *http.Request) bool { time.Sleep(20 * time.Millisecond); return false })
	for _, x := range class {
		wait.Go(func() {
			if r := a.do("POST", "/api/launched", x); r.status != 201 {
				t.Errorf("one of a class: %d %v", r.status, r.body)
			}
		})
	}
	wait.Wait()
}

// Anyone may send a launch that is refused: it ends nothing of the browser's login, and only so many are kept in the audit.
func TestARefusedLaunchChangesNothingAndFillsNoAudit(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	a.writeCourse("basics", basicsFiles())
	a.must(200, a.upload(admin, "courses/basics"))
	preview := "/api/previews/" + a.pvStart(admin, "basics").body["id"].(string)
	bad := l.launch("kim", 0)
	bad["fetch"], bad["replace"] = "https://elsewhere.example/fetch/1", true
	if r := a.do("POST", "/api/launched", bad, "Cookie", admin); r.status != 409 {
		t.Fatalf("a launch from elsewhere: %d %v", r.status, r.body)
	}
	if r := a.do("GET", preview, nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("the Preview after a refused launch: %d %v", r.status, r.body)
	}
	for range 14 {
		a.do("POST", "/api/launched", bad)
	}
	rows := sliceOf(a.do("GET", "/api/audit?action=lms.launch_refused", nil, "Cookie", admin).body["events"])
	if len(rows) != 1 || rows[0].(map[string]any)["times"] != 15.0 || !strings.Contains(fmt.Sprint(rows[0]), "may not launch here") {
		t.Fatalf("%d refusals in the audit: %v", len(rows), rows)
	}
	// One more reason is one more line, on the page of the LMS it is about.
	other := l.launch("kim", 0)
	other["unit"] = "two"
	for range 12 { // the page asks what a launch would open first, and stops there
		a.do("POST", "/api/launched/look", other)
	}
	if n := a.count("SELECT count(*) FROM audit_events WHERE action = 'lms.launch_refused'"); n != 2 {
		t.Fatalf("%d events for refusals of two reasons in the audit", n)
	}
	_, all := a.list(admin, "/api/lms")
	if no := sliceOf(all[0]["refusals"]); len(no) != 1 || !strings.Contains(fmt.Sprint(no[0]), "no such Range Unit") || no[0].(map[string]any)["at"] == nil {
		t.Fatalf("the page of the LMS: %v", all[0])
	}
	good := l.launch("kim", 0) // from the same address, as from a school's
	good["replace"] = true
	if r := a.do("POST", "/api/launched", good, "Cookie", admin); r.status != 201 {
		t.Fatalf("a good launch after them: %d %v", r.status, r.body)
	}
}

// The address of a launch is the learner's to change, so the LMS has to say which unit of which release it launched.
func TestALaunchOpensOnlyWhatTheLMSLaunched(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.approvedKali(admin)
	two := flagCourse()
	two["course.yml"] += strings.Replace(strings.SplitAfterN(two["course.yml"], "units:\n", 2)[1], "key: one", "key: two", 1)
	old := exported(t, a.exportOf(admin, a.publicCourse(admin, "flags", two)))
	two["one.md"] = "Find all the flags.\n"
	l.aus = exported(t, a.exportOf(admin, a.publicCourse(admin, "flags", two)))
	for key, v := range map[string]string{"unit": "two", "release": strings.Split(old[0].URL, "/")[4]} {
		x := l.launch("kim", 0)
		if x[key] == v {
			t.Fatalf("the same %s", key)
		}
		x[key] = v
		if r := a.do("POST", "/api/launched", x); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "another unit") {
			t.Errorf("another %s: %d %v", key, r.status, r.body)
		}
	}
	a.opened(l.launch("kim", 0))
}

// Whoever a launch is of is read one way only: an LMS that overlooks what it does not know must not vouch for one person
// while Guildhall takes another.
func TestALaunchNamesOnePersonHoweverItIsRead(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	const me, victim = `{"homePage":"https://campus.example","name":"kim"}`, `{"homePage":"https://campus.example","name":"victim"}`
	var asked string
	l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool { // it reads the keys it knows, and leaves the others
		q := r.URL.Query()
		if !q.Has("agent") {
			return false
		}
		asked = q.Get("agent")
		var m struct {
			Account map[string]any `json:"account"`
		}
		json.NewDecoder(strings.NewReader(asked)).Decode(&m)
		if strings.Contains(asked, "kim") {
			q.Set("agent", `{"objectType":"Agent","account":`+me+`}`)
			r.URL.RawQuery = q.Encode()
		}
		return false
	})
	for _, actor := range []string{
		`{"account":` + me + `,"Account":` + victim + `}`, `{"account":` + me + `,"account":` + victim + `}`,
		`{"account":{"homePage":"https://campus.example","name":"kim","NAME":"victim"}}`, `{"account":{"homePage":"https://campus.example","name":"kim","name":"victim"}}`,
		`{"account":{"homePage":"https://other.example","name":"kim","homepage":"https://campus.example"}}`, `{"account":` + me + `}{"account":` + victim + `}`,
		`{"account":` + me + `,"mbox":"mailto:victim@example.com"}`, `{"account":` + me + `,"member":[{"account":` + victim + `}]}`,
		`{"account":` + me + `,"objectType":"Group"}`, `{"ACCOUNT":` + me + `}`, `[{"account":` + me + `}]`, `{"account":{"homePage":"https://campus.example","name":["kim"]}}`,
	} {
		n, x := l.calls(), l.launch("kim", 0)
		x["actor"] = actor
		if r := a.do("POST", "/api/launched", x); r.status != 409 || l.calls() != n {
			t.Errorf("%s: %d %v", actor, r.status, r.body)
		}
	}
	x := l.launch("kim", 0)
	x["actor"] = ` { "name" : "Kim \u0026 co", "account" : ` + me + ` } `
	a.opened(x)
	l.mu.Lock()
	defer l.mu.Unlock()
	if asked != `{"account":`+me+`,"name":"Kim \u0026 co"}` {
		t.Errorf("the LMS was asked about %s", asked)
	}
	if n := a.count("SELECT count(*) FROM people WHERE lms_id IS NOT NULL"); n != 1 {
		t.Errorf("%d accounts", n)
	}
}

// The launch data is read by its exact keys too, and a store may give a list of one as the one (xAPI 2.4.6.2).
func TestLaunchDataIsReadAsItIsWritten(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	var put []map[string]any
	try := func(data string) resp {
		t.Helper()
		l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Query().Get("stateId") == "LMS.LaunchData" {
				io.WriteString(w, data)
				return true
			}
			if r.Method == "PUT" {
				var st map[string]any
				json.NewDecoder(r.Body).Decode(&st)
				put = append(put, st)
				w.WriteHeader(204)
				return true
			}
			return false
		})
		return a.do("POST", "/api/launched", l.launch("kim", 0))
	}
	session := `"extensions":{"` + cmi5.SessionID + `":"s1"}`
	template := func(grouping string) string {
		return `"contextTemplate":{` + session + `,"contextActivities":{"grouping":` + grouping + `,"category":{"id":"https://campus.example/term"}}}`
	}
	id := `{"id":"` + l.aus[0].ID + `"}`
	if r := try(`{"launchMode":"Browse","LaunchMode":"Normal","LAUNCHMODE":"Normal",` + template("["+id+"]") + `}`); r.status != 201 || r.body["mode"] != "Browse" {
		t.Errorf("another spelling of launchMode: %d %v", r.status, r.body)
	}
	for what, data := range map[string]string{
		"a key twice":     `{"launchMode":"Browse","launchMode":"Normal",` + template("["+id+"]") + `}`,
		"another unit":    `{"launchMode":"Normal",` + template(`[{"id":"https://campus.example/x","ID":"`+l.aus[0].ID+`"}]`) + `}`,
		"a mark as words": `{"launchMode":"Normal","masteryScore":"0.1",` + template("["+id+"]") + `}`,
	} {
		if r := try(data); r.status != 409 {
			t.Errorf("%s: %d %v", what, r.status, r.body)
		}
	}
	put = nil
	if r := try(`{"launchMode":"Normal",` + template(id) + `}`); r.status != 201 {
		t.Fatalf("one grouping: %d %v", r.status, r.body)
	}
	eventually(t, "initialized arrives", func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(put) > 0 })
	l.mu.Lock()
	defer l.mu.Unlock()
	cats := fmt.Sprint(get(put[len(put)-1], "context", "contextActivities", "category"))
	if !strings.Contains(cats, "https://campus.example/term") || !strings.Contains(cats, cmi5.Category) {
		t.Errorf("the categories: %s", cats)
	}
}

// A pass whose answer was lost keeps its ID: the next launch sends that same one before anything of its own, and tells
// the pass itself only when the LMS does not have it.
func TestAPassWhoseAnswerWasLostIsSettledByTheNextLaunch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name           string
		arrives, crash bool
		leaves         bool
		want           [][]string
	}{
		{"it arrived", true, false, false, [][]string{{"initialized", "completed", "passed"}, {"initialized"}}},
		{"it arrived, and Guildhall stopped in the middle", true, true, false, [][]string{{"initialized", "completed", "passed"}, {"initialized"}}},
		{"it arrived, and then the token ended", true, false, false, [][]string{{"initialized", "completed", "passed"}, {"initialized"}}},
		{"it did not", false, false, false, [][]string{{"initialized", "completed"}, {"initialized", "passed"}}},
		{"it did not, and the next launch ended before the LMS was back", false, false, true, [][]string{{"initialized", "completed"}, {"initialized", "passed", "terminated"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, l, admin := lmsApp(t)
			a.withFlags(l, admin)
			kim := a.opened(l.launch("kim", 0))
			_, root := a.unitRange(kim, "flags", "one")
			lost, hold := make(chan struct{}), make(chan struct{})
			free := sync.OnceFunc(func() { close(hold) })
			defer free()
			ended := strings.HasSuffix(c.name, "token ended")
			away := func(w http.ResponseWriter, r *http.Request) bool {
				if ended {
					w.WriteHeader(401)
				} else if r.Method == "PUT" {
					w.WriteHeader(503)
				}
				return ended || r.Method == "PUT"
			}
			l.setAnswer(func(w http.ResponseWriter, r *http.Request) bool {
				b, _ := io.ReadAll(r.Body)
				r.Body = io.NopCloser(bytes.NewReader(b))
				if r.Method != "PUT" || !bytes.Contains(b, []byte(cmi5.VerbPassed)) {
					return false
				}
				l.answer = nil
				l.mu.Unlock()
				defer l.mu.Lock()
				if c.arrives {
					l.ServeHTTP(httptest.NewRecorder(), r)
				}
				l.setAnswer(away)
				close(lost)
				if c.crash {
					<-hold
				}
				w.WriteHeader(504)
				return true
			})
			a.submitFlags(kim, allFlags(root))
			<-lost
			if c.crash {
				a.start() // stops the old process in the middle of the PUT
				free()
			}
			if ended {
				a.start() // tries again at once
				eventually(t, "the launch is stopped", func() bool {
					_, all := a.list(admin, "/api/lms/1/launches")
					return all[0]["state"] == "stopped"
				})
				l.setAnswer(nil)
			}
			next := a.opened(l.launch("kim", 0))
			if c.leaves {
				a.leave(next)
			}
			l.setAnswer(nil)
			a.start() // tries again at once
			l.waitTold("kim", c.want...)
			eventually(t, "all is sent", func() bool {
				_, all := a.list(admin, "/api/lms/1/launches")
				return a.count("SELECT count(*) FROM lms_statements WHERE sent_at IS NULL") == 0 && all[0]["state"] != "stopped"
			})
			l.mu.Lock()
			defer l.mu.Unlock()
			if s := l.regs["kim"]; !s.Satisfied || slices.ContainsFunc(l.refused, func(r string) bool { return strings.Contains(r, "passed") }) {
				t.Errorf("satisfied %v, refused %v", s.Satisfied, l.refused)
			}
		})
	}
}

// A launch that finds a long line is refused at once, and not kept waiting with the rest.
func TestTheLineOfAnLMSHasAnEnd(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	var all []map[string]any
	for i := range 120 {
		all = append(all, l.launch(fmt.Sprint("pupil", i), 0))
	}
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	l.setAnswer(func(http.ResponseWriter, *http.Request) bool { <-release; return false })
	var wait sync.WaitGroup
	var answered atomic.Int64
	for _, x := range all[:119] {
		wait.Go(func() { a.do("POST", "/api/launched", x); answered.Add(1) })
	}
	eventually(t, "the line is full", func() bool { return answered.Load() >= 119-4-100 }) // four talk to the LMS, a hundred wait
	began := time.Now()
	r := a.do("POST", "/api/launched", all[119])
	if took := time.Since(began); r.status != 409 || took > 3*time.Second {
		t.Errorf("one past the end of the line: %d after %s", r.status, took)
	}
	free()
	wait.Wait()
}

// A launch from another LMS waits like any other while a test run has unpublished code on Ludus: its page says so, and
// the Range goes on by itself.
func TestALaunchFromAnLMSWaitsForThePublishedCode(t *testing.T) {
	t.Parallel()
	b, l, admin := lmsApp(t)
	a := loans{b, admin}
	ann := a.author("ann@example.com")
	a.publish(ann, "box", "one")
	l.aus = exported(t, a.exportOf(admin, a.privateCourse(admin, "boxed", map[string]string{"one.md": "Look around.\n",
		"course.yml": "title: Boxed\nunits:\n  - key: one\n    title: One\n    blueprint: box\n    instructions: one.md\n    checks:\n      - {key: fixed, kind: flag, description: The fixed answer, points: 10, answer: answer-abc}\n"})))
	rel := a.design(ann, "box", "two")
	a.letIn(rel)
	test := a.test(ann, rel)
	a.waitState(ann, test, "deploying")

	kim := a.opened(l.launch("kim", 0))
	id := a.must(202, a.launchUnit(kim, "boxed", "one"))["id"].(float64)
	mine := func() map[string]any { return a.do("GET", fmt.Sprintf("/api/ranges/%v", id), nil, "Cookie", kim).body }
	eventually(t, "the launch says what it waits for", func() bool {
		return strings.Contains(fmt.Sprint(mine()["error"]), "unpublished version of the role tool")
	})
	if got := mine()["state"]; got != "launching" {
		t.Fatalf("a launch that waits is %v", got)
	}
	a.finish(ann, test)
	if err := a.back(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "it goes on", func() bool { x := mine(); return x["state"] == "deploying" && x["error"] == "" })
	if a.holds() != "one" {
		t.Fatal("a learner's Range on unpublished code")
	}
}

// A learner at work in the Range has no page open: a hidden tab asks for nothing. Their launch waits as long as a login
// lasts, and then ends also with a Range that nothing else would end.
func TestALaunchWithARangeLivesAsLongAsALogin(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	_, bs := a.blueprints(admin)
	// Room for two Ranges beside the Admin's test of the design, and none has a Lifetime.
	if r := a.setSettings(admin, limitsOn(1, 3*bs["kali-desktop"]["ramGB"].(float64), 5)); r.status != 204 {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	open := func(want int) {
		t.Helper()
		a.rounds(lmsSweep)
		if n := a.count("SELECT count(*) FROM lms_sessions WHERE ended_at IS NULL"); n != want {
			t.Fatalf("%d launches are open, want %d", n, want)
		}
	}
	// kim fails and never comes back, mia works outside the browser, and lee waits in the Launch Queue and leaves.
	kim, mia, lee := a.opened(l.launch("kim", 0)), a.opened(l.launch("mia", 0)), a.opened(l.launch("lee", 0))
	kims, root := a.unitRange(kim, "flags", "one")
	_, mias := a.unitRange(mia, "flags", "one")
	if r := a.launchUnit(lee, "flags", "one"); r.status != 202 || r.body["state"] != "queued" {
		t.Fatalf("a Range with no room: %d %v", r.status, r.body)
	}
	a.submitFlags(kim, map[string]string{"fixed": "answer-abc", "not-decoy": "other"})
	a.offset.Store(int64(11 * time.Hour))
	open(3)
	a.submitFlags(mia, allFlags(mias))
	l.waitTold("mia", []string{"initialized", "completed", "passed"})

	a.offset.Store(int64(12*time.Hour + time.Minute))
	l.waitTold("kim", []string{"initialized", "failed", "terminated"})
	l.waitTold("lee", []string{"initialized", "terminated"})
	open(1)
	eventually(t, "their tokens are gone", func() bool { return a.count("SELECT count(*) FROM lms_sessions WHERE length(token) > 0") == 1 })
	// Back from the LMS, kim goes on with the Range that is still there.
	kim = a.opened(l.launch("kim", 0))
	if r := a.do("GET", fmt.Sprintf("/api/ranges/%v", kims), nil, "Cookie", kim); r.status != 200 || r.body["state"] != "deployed" {
		t.Fatalf("the Range of the launch before: %d %v", r.status, r.body)
	}
	a.submitFlags(kim, allFlags(root))
	l.waitTold("kim", []string{"initialized", "failed", "terminated"}, []string{"initialized", "completed", "passed"})

	// The end comes while the LMS is off, and is told once it is on again.
	turn := func(on bool) {
		t.Helper()
		a.must(204, a.do("POST", "/api/lms", map[string]any{"id": 1, "name": "Campus", "fetchUrl": l.url + "/fetch", "endpoint": l.url + "/xapi", "private": true, "enabled": on, "maxPeople": 20, "maxRanges": 5}, "Cookie", admin))
	}
	turn(false)
	a.offset.Store(int64(25 * time.Hour))
	eventually(t, "mia's launch ends", func() bool {
		return a.count("SELECT count(*) FROM lms_sessions WHERE ended_at IS NULL") == 0
	})
	a.worked()
	a.rounds(lmsSweep)
	l.waitTold("mia", []string{"initialized", "completed", "passed"})
	turn(true)
	l.waitTold("mia", []string{"initialized", "completed", "passed", "terminated"})
}

// A launch nobody ends is ended: after a while with nobody there, or once its Range is gone after a failed Submit. One
// still being graded holds the end back, and one given back is no result.
func TestALaunchEndsByItself(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	id, _ := a.unitRange(kim, "flags", "one")
	kimID := a.count("SELECT person_id FROM lms_sessions")
	a.holdGrades()
	at := a.rangeLaunch(kim, "flags", "one", "")
	a.must(202, a.submitOn(kim, at, newAction(), map[string]string{"fixed": "answer-abc"}))
	if v := a.leave(kim); v["state"] != "ending" {
		t.Fatalf("leaving while a Submit is graded: %v", v)
	}
	if r := a.do("POST", "/api/learn/courses/flags/aus/0/launch", map[string]any{}, "Cookie", kim); r.status != 409 {
		t.Fatalf("another Submit meanwhile: %d", r.status)
	}
	a.releaseGrades(kimID)
	l.waitTold("kim", []string{"initialized", "failed", "terminated"})

	// The Range destroyed before any result: they may launch it again. After a failed Submit, that is the end.
	kim = a.opened(l.launch("kim", 0))
	gone := func(id float64) {
		t.Helper()
		a.must(202, a.destroyRange(kim, id))
		eventually(t, "the Range is gone", func() bool { return a.count("SELECT count(*) FROM ranges WHERE person_id = $1", kimID) == 0 })
	}
	gone(id)
	a.rounds(lmsSweep)
	if v := a.do("GET", "/api/launched", nil, "Cookie", kim).body; v["state"] != "open" {
		t.Fatalf("with no Submit: %v", v)
	}
	id, _ = a.unitRange(kim, "flags", "one")
	if at := a.submitFlags(kim, map[string]string{"fixed": "answer-abc", "not-decoy": "other", "not-seeded": "other"}); at["passed"] != false || at["points"] != 25.0 {
		t.Fatalf("the required Check left out: %v", at)
	}
	gone(id)
	first := []string{"initialized", "failed", "terminated"}
	l.waitTold("kim", first, first)
	if s := l.scaled("kim", "failed"); s != nil { // it reached the mark, and failed on the required Check (9.3.5)
		t.Fatalf("the score: %v", s)
	}

	kim = a.opened(l.launch("kim", 0))
	l.waitTold("kim", first, first, []string{"initialized"})
	// One given back, here as its Range went while Guildhall could not reach it, is no result.
	id, _ = a.unitRange(kim, "flags", "one")
	at = a.rangeLaunch(kim, "flags", "one", "")
	a.vm.Set(func(vm *fakevm.VM) { vm.NoTunnel = silent() })
	a.must(202, a.submitOn(kim, at, newAction(), map[string]string{"fixed": "answer-abc"}))
	gone(id)
	eventually(t, "the Submit given back", func() bool { return a.count("SELECT count(*) FROM attempts WHERE given_back") == 1 })
	a.offset.Store(int64(2*time.Hour + time.Minute))
	l.waitTold("kim", first, first, []string{"initialized", "terminated"})
}

// A fenced Guildhall (GUILDHALL_FENCED) is a copy, which must not spend the real one's launches nor send its results.
func TestAFencedCopyTakesNoLaunchAndSendsNothing(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	kim := a.opened(l.launch("kim", 0))
	l.waitTold("kim", []string{"initialized"})
	a.fenced = true
	a.start()
	a.leave(kim)
	n := l.calls()
	if r := a.do("POST", "/api/launched", l.launch("lee", 0)); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "copy") {
		t.Fatalf("a launch: %d %v", r.status, r.body)
	}
	time.Sleep(200 * time.Millisecond) // a copy runs no job and no sweep, so only time shows
	if l.calls() != n {
		t.Fatal("it called the LMS")
	}
}

// Browse and Review look at a unit: no Range, no Submit, and only their beginning and end in the LMS (10.2.2).
func TestALaunchToLookAtRecordsNothing(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	a.withFlags(l, admin)
	for i, mode := range []string{cmi5.Browse, cmi5.Review} {
		l.mode = mode
		who := fmt.Sprint("kim", i)
		kim := a.opened(l.launch(who, 0))
		if r := a.launchUnit(kim, "flags", "one"); r.status != 409 {
			t.Errorf("%s: a Range: %d", mode, r.status)
		}
		if r := a.do("POST", "/api/learn/courses/flags/aus/0/launch", map[string]any{}, "Cookie", kim); r.status != 409 {
			t.Errorf("%s: a Submit: %d", mode, r.status)
		}
		if c := a.learn(kim, "flags"); c.status != 200 || unitByKey(c.body, "one")["text"] == "" {
			t.Errorf("%s: the text: %v", mode, c.body)
		}
		a.leave(kim)
		l.waitTold(who, []string{"initialized", "terminated"})
	}
}

// A package names its release for good, holds only what a learner may see before starting, and there is none of an Exam.
func TestAnExportedPackageHoldsNoAnswersAndNamesItsRelease(t *testing.T) {
	t.Parallel()
	a, l, admin := lmsApp(t)
	first := a.withFlags(l, admin)
	co, err := a.cat.Courses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pkg := a.exportOf(admin, first)
	z, _ := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	f, _ := z.File[0].Open()
	b, _ := io.ReadAll(f)
	text := string(b)
	for _, c := range co {
		for _, u := range c.Units {
			for _, k := range u.Checks {
				for _, s := range []string{k.Key, k.Description, k.Answer, strings.Join(k.Hints, " "), k.VM, k.Path, k.Command, k.Output, k.Pattern} {
					if len(s) > 4 && strings.Contains(text, s) {
						t.Errorf("the package holds %q", s)
					}
				}
			}
			if strings.Contains(text, u.Blueprint) {
				t.Errorf("the package names the Range design %q", u.Blueprint)
			}
		}
	}
	for _, d := range a.dbRows("SELECT range_config FROM blueprints") {
		for _, line := range strings.Split(d, "\n") {
			if line = strings.TrimSpace(line); len(line) > 8 && strings.Contains(text, line) {
				t.Errorf("the package holds %q of the Range config", line)
			}
		}
	}
	if len(l.aus) != 1 || !strings.HasPrefix(l.aus[0].URL, appURL+"/launch/") || l.aus[0].Mastery != 0.6 {
		t.Fatalf("its AUs: %v", l.aus)
	}
	next := flagCourse()
	next["one.md"] = "Something else.\n"
	second := a.newVersion(admin, "flags", next)
	kim := a.opened(l.launch("kim", 0))
	if c := a.learn(kim, "flags"); fmt.Sprint(c.body["id"]) != fmt.Sprint(first) {
		t.Fatalf("the package of release %v launched %v", first, c.body["id"])
	}
	l.aus = exported(t, a.exportOf(admin, second))
	l.regs = map[string]*lmsReg{}
	kim = a.opened(l.launch("kim", 0))
	if c := a.learn(kim, "flags"); fmt.Sprint(c.body["id"]) != fmt.Sprint(second) {
		t.Fatalf("the package of release %v launched %v", second, c.body["id"])
	}
	a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", second), nil, "Cookie", admin))
	if r := a.do("POST", "/api/launched", l.launch("lee", 0)); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "retired") {
		t.Fatalf("a retired Course for someone new: %d %v", r.status, r.body)
	}
	a.opened(l.launch("kim", 0)) // who started goes on
	bring := func() resp {
		return a.do("POST", fmt.Sprintf("/api/courses/%v/bring-back", second), map[string]any{"digest": ""}, "Cookie", admin)
	}
	if r := bring(); r.status >= 300 {
		t.Fatalf("bring the release back: %d %v", r.status, r.body)
	}
	a.opened(l.launch("lee", 0)) // its package opens again

	// Retired, with a newer release out: its package opens for nobody new, and says that a newer one is there.
	a.must(204, a.do("POST", fmt.Sprintf("/api/courses/%v/retire", second), nil, "Cookie", admin))
	next["one.md"] = "Something else again.\n"
	third := a.newVersion(admin, "flags", next)
	if r := a.do("POST", "/api/launched", l.launch("mia", 0)); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "newer release") {
		t.Fatalf("the package of a retired release for someone new: %d %v", r.status, r.body)
	}
	a.opened(l.launch("kim", 0))
	l.aus = exported(t, a.exportOf(admin, third))
	l.regs = map[string]*lmsReg{}
	a.opened(l.launch("mia", 0))

	exam := flagCourse()
	exam["course.yml"] = strings.Replace(exam["course.yml"], "title: Flags\n", "title: Flags\nstyle: exam\n", 1)
	x := a.privateCourse(admin, "final", exam)
	if status, _, _ := a.raw("GET", fmt.Sprintf("/api/courses/%v/export", x), admin); status != 409 {
		t.Fatalf("an Exam's package: %d", status)
	}
	// The Forge offers the package of the live release, where there is one.
	a.privateCourse(admin, "pages", pages("# One\n"))
	if p := a.must(200, a.do("GET", fmt.Sprintf("/api/courses/%v/package", x), nil, "Cookie", admin)); p["exports"] != false {
		t.Errorf("the Library offers an Exam's package: %v", p["exports"])
	}
	if p := a.must(200, a.do("GET", fmt.Sprintf("/api/courses/%v/package", third), nil, "Cookie", admin)); p["exports"] != true {
		t.Errorf("the Library does not offer the live release's package: %v", p["exports"])
	}
	for _, p := range sliceOf(a.must(200, a.do("GET", "/api/forge", nil, "Cookie", admin))["projects"]) {
		p := p.(map[string]any)
		for i, r := range sliceOf(a.must(200, a.do("GET", fmt.Sprintf("/api/forge/projects/%v", p["id"]), nil, "Cookie", admin))["releases"]) {
			if offered := r.(map[string]any)["exports"] == true; offered != (p["slug"] == "flags" && i == 0) {
				t.Errorf("release %d of %v offers a package: %v", i, p["slug"], offered)
			}
		}
	}
	bad := l.launch("lee", 0)
	bad["release"] = a.dbRows("SELECT activity_key FROM course_packages p JOIN courses c ON c.id = p.course_id WHERE c.slug = 'final'")[0]
	if r := a.do("POST", "/api/launched", bad); r.status != 409 || !strings.Contains(fmt.Sprint(r.body["error"]), "Exam") {
		t.Fatalf("an Exam launched: %d %v", r.status, r.body)
	}
}
