package server_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/fakevm"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// newUnconnectedApp is an app that knows no Ludus: none in its environment, and none entered yet.
func newUnconnectedApp(t *testing.T) (a *app, admin string) {
	t.Helper()
	a = newUnstartedApp(t)
	a.cfg = ludus.Config{}
	a.sql("UPDATE ludus_connection SET trusted = '', seen = '', server = '', server_url = ''")
	a.start()
	return a, a.adminCookie()
}

// connect does what the setup page does: looks at the server, confirms the fingerprint it shows, and sends the key.
func (a *app) connect(admin, url, key string) resp {
	a.t.Helper()
	r := a.do("POST", "/api/ludus/look", map[string]string{"url": url}, "Cookie", admin)
	if r.status != 200 {
		return r
	}
	return a.do("POST", "/api/ludus", map[string]any{"url": r.body["url"], "apiKey": key, "fingerprint": r.body["fingerprint"]}, "Cookie", admin)
}

func errText(r resp) string { m, _ := r.body["error"].(string); return m }

func TestAnAdminConnectsLudusOnThePage(t *testing.T) {
	t.Parallel()
	a, admin := newUnconnectedApp(t)

	// Without Ludus the app works and says what is missing.
	page, states := a.link(admin)
	if page["url"] != "" || page["keyPresent"] != false || states["Reachable"] != "fail" || states["Admin key"] != "fail" {
		t.Fatalf("before setup: %v %v", page, states)
	}
	r := a.do("GET", "/api/status", nil, "Cookie", admin)
	if m, _ := r.body["ludusProblem"].(string); r.status != 200 || !strings.Contains(m, "not connected to Ludus yet") {
		t.Fatalf("status before setup: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": 1}, "Cookie", admin); r.status != 503 || !strings.Contains(errText(r), "not connected to Ludus yet") {
		t.Fatalf("a launch before setup: %d %v", r.status, r.body)
	}

	// The fingerprint comes before the key.
	r = a.do("POST", "/api/ludus/look", map[string]string{"url": " " + a.ludus.URL + "/ "}, "Cookie", admin)
	if r.status != 200 || r.body["fingerprint"] != a.ludus.Fingerprint() || r.body["public"] != false || r.body["known"] != false || r.body["url"] != a.ludus.URL {
		t.Fatalf("look: %d %v", r.status, r.body)
	}
	other := strings.Repeat("AB:", 31) + "AB"
	if r := a.do("POST", "/api/ludus", map[string]string{"url": a.ludus.URL, "apiKey": fakeludus.Key, "fingerprint": other}, "Cookie", admin); r.status != 409 || !strings.Contains(errText(r), "not the certificate you confirmed") {
		t.Fatalf("another fingerprint: %d %v", r.status, r.body)
	}
	for _, c := range a.ludus.Calls() {
		if c.KeyOK {
			t.Fatalf("the key was sent before the fingerprint was confirmed: %+v", c)
		}
	}
	if r := a.connect(admin, a.ludus.URL, " "+fakeludus.Key+"\n"); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	if page, states := a.link(admin); !allOK(states) || page["fingerprint"] != a.ludus.Fingerprint() || page["keyFromEnv"] != false {
		t.Fatalf("connected: %v %v", page, states)
	}
	if r := a.do("GET", "/api/status", nil, "Cookie", admin); r.body["ludusProblem"] != "" || r.body["ludusVersion"] == "" {
		t.Fatalf("status: %v", r.body)
	}

	// The key is kept, but encrypted, and is in no answer (link checks that) and no log.
	if row := fmt.Sprint(a.dbRows("SELECT * FROM ludus_connection")); !strings.Contains(row, a.ludus.URL) || strings.Contains(row, fakeludus.Key) {
		t.Fatalf("the stored row: %q", row)
	}
	a.start()
	if _, states := a.link(admin); !allOK(states) {
		t.Fatalf("after a restart: %v", states)
	}
	if strings.Contains(a.logs.String(), fakeludus.Key) {
		t.Fatal("the key is in the log")
	}
	if got := a.auditActions(); !slices.Contains(got, "ludus.connect") {
		t.Fatalf("audit: %v", got)
	}

	// With another key file the stored key is of no use: Guildhall still starts, and says what to do.
	a.secret = "another key file of thirty-two chars."
	a.start()
	r = a.do("GET", "/api/status", nil, "Cookie", admin)
	if m, _ := r.body["ludusProblem"].(string); !strings.Contains(m, "enters it again") {
		t.Fatalf("with another key file: %v", r.body)
	}
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("entered again: %d %v", r.status, r.body)
	}
}

// Why Ludus is not connected (its certificate, how many Ranges there are, what to enter where) is for Admins. Everyone else
// reads a plain sentence.
func TestOnlyAdminsReadWhyLudusIsNotConnected(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee, instructor := a.addPerson("trainee@example.com", false, false), a.addPerson("instructor@example.com", false, true)
	a.approvedKali(admin)
	_, bs := a.blueprints(admin)
	launch := map[string]any{"blueprintId": bs["kali-desktop"]["id"]}
	id := a.launch(trainee, launch)["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")

	const plain = "he Ludus server is not connected right now"
	check := func(why string) {
		t.Helper()
		for name, cookie := range map[string]string{"a Trainee": trainee, "an Instructor": instructor, "an Admin": admin} {
			want, not := plain, why
			if cookie == admin {
				want, not = why, plain
			}
			got := map[string]string{"the status": fmt.Sprint(a.do("GET", "/api/status", nil, "Cookie", cookie).body["ludusProblem"])}
			calls := map[string]func() resp{"a launch": func() resp { return a.do("POST", "/api/ranges", launch, "Cookie", cookie) }}
			if cookie != instructor { // another's Range is not theirs to ask about
				path := fmt.Sprintf("/api/ranges/%v/", id)
				calls["the topology"] = func() resp { return a.do("GET", path+"topology", nil, "Cookie", cookie) }
				calls["the console"] = func() resp { return a.do("POST", path+"console", nil, "Cookie", cookie) }
			}
			for what, f := range calls {
				if r := f(); r.status != 503 && r.status != 502 {
					t.Errorf("%s for %s: %d %v", what, name, r.status, r.body)
				} else if r.status == 503 {
					got[what] = errText(r)
				}
			}
			for what, text := range got {
				if !strings.Contains(text, want) || strings.Contains(text, not) {
					t.Errorf("%s says to %s: %q", what, name, text)
				}
			}
		}
	}
	a.ludus.RotateCertificate(t)
	a.do("GET", "/api/status", nil, "Cookie", admin) // the handshake that finds out
	check("certificate changed")

	other := anotherLudus(t)
	a.cfg = ludus.Config{URL: other.URL, APIKey: fakeludus.Key, Fingerprint: other.Fingerprint()}
	a.start()
	a.do("GET", "/api/status", nil, "Cookie", admin)
	check("than the one Guildhall's Ranges are on")
}

func TestEachSetupFailureSaysWhatToFix(t *testing.T) {
	t.Parallel()
	a, admin := newUnconnectedApp(t)
	a.ludus.AddKey("trainee.key", "trainee", false)
	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "who are you", 401) }))
	defer web.Close()
	elsewhere := fakeludus.New(t)
	moved := httptest.NewTLSServer(http.RedirectHandler(elsewhere.URL+"/api/v2/", http.StatusTemporaryRedirect))
	defer moved.Close()
	const gone = "https://127.0.0.1:1" // a closed server's port may be taken again
	old := fakeludus.New(t)
	old.SetVersion("2.3.10+abc")
	for _, tc := range []struct{ name, url, key, want string }{
		{"no https", strings.Replace(a.ludus.URL, "https", "http", 1), fakeludus.Key, "must be an https:// address"},
		{"a login in the URL", strings.Replace(a.ludus.URL, "https://", "https://me:secret@", 1), fakeludus.Key, "must be an https:// address"},
		{"nothing there", gone, fakeludus.Key, "No answer from " + gone},
		{"not Ludus", web.URL, fakeludus.Key, "not the Ludus API"},
		{"a redirect", moved.URL, fakeludus.Key, "not the Ludus API (it answered 307)"},
		{"an old Ludus", old.URL, fakeludus.Key, "runs Ludus 2.3.10+abc, and Guildhall needs 2.3.11 or newer. Upgrade Ludus"},
		{"no key", a.ludus.URL, "", "Enter the API key"},
		{"a wrong key", a.ludus.URL, "guildhall.wrong", "Ludus refused the key (Invalid API key)"},
		{"a key of no admin", a.ludus.URL, "trainee.key", "belongs to the Ludus user trainee, which is not an admin"},
		{"the ROOT key", a.ludus.URL, fakeludus.RootKey, "ROOT key of the Ludus host"},
	} {
		if r := a.connect(admin, tc.url, tc.key); r.status != 422 || !strings.Contains(errText(r), tc.want) {
			t.Errorf("%s: %d %v", tc.name, r.status, r.body)
		}
	}
	if n := len(elsewhere.Calls()); n != 0 {
		t.Errorf("the redirect was followed: %d calls", n)
	}
	if page, _ := a.link(admin); page["url"] != "" || page["keyPresent"] != false {
		t.Errorf("a refused server was kept: %v", page)
	}
	if strings.Contains(a.logs.String(), "trainee.key") || strings.Contains(a.logs.String(), fakeludus.RootKey) {
		t.Error("a refused key is in the log")
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	for _, path := range []string{"/api/ludus", "/api/ludus/look", "/api/ludus/endpoint"} {
		if r := a.do("POST", path, map[string]string{"url": a.ludus.URL}, "Cookie", trainee); r.status != 403 {
			t.Errorf("%s as a Trainee: %d", path, r.status)
		}
	}
}

// A replaced key counts at once, without a restart; one that is refused changes nothing.
func TestAReplacedKeyIsUsedAtOnce(t *testing.T) {
	t.Parallel()
	a, admin := newUnconnectedApp(t)
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	if r := a.connect(admin, a.ludus.URL, "wrong"); r.status != 422 {
		t.Fatalf("a wrong key: %d %v", r.status, r.body)
	}
	if _, states := a.link(admin); !allOK(states) {
		t.Fatalf("after a refused key: %v", states)
	}
	a.ludus.AddKey("guildhallb.second", "guildhallb", true)
	if r := a.connect(admin, a.ludus.URL, "guildhallb.second"); r.status != 204 {
		t.Fatalf("the second key: %d %v", r.status, r.body)
	}
	a.ludus.DropKey(fakeludus.Key)
	page, states := a.link(admin)
	if !allOK(states) || !strings.Contains(fmt.Sprint(page["checks"]), "Ludus admin user guildhallb") {
		t.Fatalf("with the second key: %v", page)
	}
}

// What the environment sets wins, and the page says so.
func TestTheEnvironmentWins(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.cfg.Endpoint = "ludus.example.com:51821"
	a.sql("UPDATE ludus_connection SET trusted = '', seen = '', server = '', server_url = '', url = 'https://stored.example:8080', endpoint = 'stored.example:1'")
	a.start()
	admin := a.adminCookie()
	page, states := a.link(admin)
	if page["url"] != a.ludus.URL || page["urlFromEnv"] != true || page["keyFromEnv"] != true || page["endpointFromEnv"] != true || page["endpoint"] != "ludus.example.com:51821" {
		t.Fatalf("page: %v", page)
	}
	// The certificate is still an Admin's to confirm, and until then no key is sent.
	if page["fingerprint"] != "" || page["newFingerprint"] != a.ludus.Fingerprint() || states["Certificate"] != "fail" || len(a.ludus.Calls()) != 0 {
		t.Fatalf("an unconfirmed certificate: %v %v, %d calls", page, states, len(a.ludus.Calls()))
	}
	if r := a.do("POST", "/api/ludus/trust", map[string]string{"fingerprint": a.ludus.Fingerprint()}, "Cookie", admin); r.status != 204 {
		t.Fatalf("confirm: %d %v", r.status, r.body)
	}
	if _, states := a.link(admin); !allOK(states) {
		t.Fatalf("confirmed: %v", states)
	}
	for path, body := range map[string]map[string]string{
		"/api/ludus/look":     {"url": "https://elsewhere.example:8080"},
		"/api/ludus":          {"url": a.ludus.URL, "apiKey": "another", "fingerprint": a.ludus.Fingerprint()},
		"/api/ludus/endpoint": {"endpoint": "elsewhere.example:51820"},
	} {
		if r := a.do("POST", path, body, "Cookie", admin); r.status != 409 || !strings.Contains(errText(r), "environment") {
			t.Errorf("%s: %d %v", path, r.status, r.body)
		}
	}
}

func TestTheWireGuardAddressIsAnAdminsToSet(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	for _, bad := range []string{"ludus.example.com", "ludus.example.com:0", "ludus.example.com:99999", ":51820", "a b:1"} {
		if r := a.do("POST", "/api/ludus/endpoint", map[string]string{"endpoint": bad}, "Cookie", admin); r.status != 422 {
			t.Errorf("%q: %d %v", bad, r.status, r.body)
		}
	}
	for _, good := range []string{"ludus.example.com:51821", "[2001:db8::1]:51820", ""} {
		if r := a.do("POST", "/api/ludus/endpoint", map[string]string{"endpoint": good}, "Cookie", admin); r.status != 204 {
			t.Fatalf("%q: %d %v", good, r.status, r.body)
		}
		a.start()
		if page, _ := a.link(admin); page["endpoint"] != good {
			t.Fatalf("kept %v, not %q", page["endpoint"], good)
		}
	}
}

// Pointed at another Ludus server, by the page or the environment, Guildhall would find none of its Ranges there and take
// them for destroyed. So it refuses while it has any, and starts afresh there once it has none.
func TestAnotherLudusServerIsRefusedWhileRangesExist(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	first := a.ludus
	a.approvedKali(admin) // its test deploy stays, on the first server
	var id float64
	for id = range a.ranges(admin) {
	}

	other := anotherLudus(t)
	fromEnv := a.cfg
	a.cfg = ludus.Config{}
	a.start()
	if r := a.connect(admin, first.URL, fakeludus.Key); r.status != 204 { // the same server
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	if r := a.connect(admin, other.URL, fakeludus.Key); r.status != 409 || !strings.Contains(errText(r), "another Ludus server than the one Guildhall's Ranges are on (1 there)") {
		t.Fatalf("another server on the page: %d %v", r.status, r.body)
	}
	if page, states := a.link(admin); page["url"] != first.URL || !allOK(states) {
		t.Fatalf("after the refusal: %v %v", page, states)
	}

	// By the environment, its certificate named there too, so nothing else stops the calls.
	a.cfg = ludus.Config{URL: other.URL, APIKey: fakeludus.Key, Fingerprint: other.Fingerprint()}
	a.start()
	r := a.do("GET", "/api/status", nil, "Cookie", admin)
	if m, _ := r.body["ludusProblem"].(string); !strings.Contains(m, "another Ludus server") {
		t.Fatalf("another server in the environment: %v", r.body)
	}
	a.advance(20 * time.Minute) // less than a test's Range stays once the test ended
	a.goesOn()
	if s := a.ranges(admin)[id]["state"]; s != "deployed" {
		t.Fatalf("the Range is %v", s)
	}
	for _, c := range other.Calls() {
		if c.Path != "/api/v2/" && c.Path != "/api/v2/user" && c.Path != "/api/v2/user/wireguard" {
			t.Fatalf("called the other server: %+v", c)
		}
	}

	a.cfg = fromEnv
	a.start()
	if r := a.destroyRange(admin, id); r.status >= 300 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(admin, id)
	a.cfg = ludus.Config{}
	a.start()
	if r := a.connect(admin, other.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("another server without Ranges: %d %v", r.status, r.body)
	}
	var left int
	if err := a.pool.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM people WHERE ludus_user_id IS NOT NULL) + (SELECT count(*) FROM dependencies WHERE installed_at IS NOT NULL)").Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d records of the first server left: %v", left, err)
	}
}

// anotherLudus is a second Ludus server, with a WireGuard key of its own.
func anotherLudus(t *testing.T) *fakeludus.Server {
	t.Helper()
	s := fakeludus.New(t)
	s.SetWireGuard(anotherServer)
	return s
}

const anotherServer = "[Interface]\nPrivateKey = x\n[Peer]\nPublicKey = another-server\n"

// giveUp connects the server at url as the page does once the Admin typed that the old one is gone.
func (a *app) giveUp(admin, url, typed string, anyway bool) resp {
	a.t.Helper()
	r := a.do("POST", "/api/ludus/look", map[string]string{"url": url}, "Cookie", admin)
	if r.status != 200 {
		return r
	}
	return a.do("POST", "/api/ludus", map[string]any{"url": url, "apiKey": fakeludus.Key, "fingerprint": r.body["fingerprint"], "oldServerGone": typed, "anyway": anyway}, "Cookie", admin)
}

// The Ludus server Guildhall's Ranges are on is gone for good, or was reinstalled. An Admin says so, and Guildhall gives its
// Ranges up without a call to any Ludus: an Exam's waiting Submit is given back, and nothing it knew of the old server
// is used on the new one, which has a user and a Range under the same IDs.
func TestAnAdminGivesUpALudusServerThatIsGone(t *testing.T) {
	t.Parallel()
	for _, reinstalled := range []bool{false, true} {
		t.Run(fmt.Sprintf("reinstalled %v", reinstalled), func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.cfg = ludus.Config{}
			a.start()
			admin := a.adminCookie()
			if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
				t.Fatalf("connect: %d %v", r.status, r.body)
			}
			trainee := a.addPerson("trainee@example.com", false, false)
			tid := a.personID(admin, "trainee@example.com")
			a.approvedKali(admin)
			// One more test deploy, still running.
			running := a.launch(admin, map[string]any{"blueprintId": a.submitted(admin)["ad-basic"]["id"]})["id"].(float64)
			a.waitState(admin, running, "deploying")
			course := a.privateCourse(admin, "exam", examStates())
			if r := a.assign(admin, map[string]any{"kind": "course", "slug": "exam", "personIds": []any{tid}, "opensOn": dayFrom(0), "closesOn": dayFrom(1)}); r.status != 201 {
				t.Fatalf("assign: %d %v", r.status, r.body)
			}
			id, _, _ := a.deployedUnit(trainee, "guildhallp2", "exam")
			lr := rangeOf(t, a.ludus, "guildhallp2")
			a.vm.Set(func(vm *fakevm.VM) { rightAnswers(vm); vm.Breaks = silent() })
			if r := a.submitUnit(trainee, "exam", "one", nil); r.status != 202 {
				t.Fatalf("submit: %d %v", r.status, r.body)
			}
			if r := a.do("POST", "/api/ludus/endpoint", map[string]string{"endpoint": "ludus.example.com:51821"}, "Cookie", admin); r.status != 204 {
				t.Fatalf("endpoint: %d %v", r.status, r.body)
			}
			const phrase = "the old server is gone"

			next := a.ludus
			if reinstalled {
				// The same address, with another certificate and WireGuard key, and none of the Ranges. The certificate
				// first: until it changes this is the old server, which Guildhall believes when it says a Range is gone.
				a.ludus.RotateCertificate(t)
				for id := range a.ludus.Ranges() {
					a.ludus.RemoveRange(id)
				}
				a.ludus.SetWireGuard(anotherServer)
			} else {
				next = anotherLudus(t)
				// While the old server answers it can still be cleaned up there, so giving it up takes one more word.
				for _, typed := range []string{"", phrase} {
					r := a.giveUp(admin, next.URL, typed, false)
					if r.status != 409 || r.body["code"] != "other_server" || r.body["answers"] != true || r.body["oldURL"] != a.ludus.URL {
						t.Fatalf("typed %q while the old server answers: %d %v", typed, r.status, r.body)
					}
				}
				a.ludus.Stop()
				next.AddUser("guildhallp2", false)
			}
			next.AddRange(lr.RangeID, lr.RangeNumber, "guildhallp2") // someone else's
			before := len(next.Calls())

			r := a.connect(admin, next.URL, fakeludus.Key)
			if r.status != 409 || r.body["code"] != "other_server" || r.body["answers"] != false || r.body["ranges"] != 3.0 || r.body["attempts"] != 1.0 {
				t.Fatalf("the refusal: %d %v", r.status, r.body)
			}
			if r := a.giveUp(admin, next.URL, "yes", false); r.status != 422 || !strings.Contains(errText(r), phrase) {
				t.Fatalf("the wrong words: %d %v", r.status, r.body)
			}
			if n := len(a.ranges(admin)); n != 3 {
				t.Fatalf("%d Ranges after the refusals", n)
			}
			if r := a.giveUp(admin, next.URL, "The old server is gone ", false); r.status != 204 {
				t.Fatalf("give up: %d %v", r.status, r.body)
			}

			if n := len(a.ranges(admin)); n != 0 {
				t.Fatalf("%d Ranges left", n)
			}
			eventually(t, "the Submit given back", func() bool {
				at := a.traineeUnits(admin, course, tid)["one"]["attempts"].([]any)[0].(map[string]any)
				return at["gradedAt"] != nil && at["givenBack"] == true
			})
			if u := a.examUnit(trainee, "one"); u["submitsUsed"] != nil {
				t.Fatalf("the unit after its Submit was given back: %v", u)
			}
			_, bs := a.blueprints(admin)
			if td := bs["ad-basic"]["testDeploy"].(map[string]any); td["state"] != "failed" || !strings.Contains(fmt.Sprint(td["error"]), "gone") {
				t.Fatalf("the test deploy: %v", td)
			}
			wantEndpoint := ""
			if reinstalled {
				wantEndpoint = "ludus.example.com:51821" // the same place
			}
			if page, _ := a.link(admin); page["endpoint"] != wantEndpoint || page["url"] != next.URL || page["otherServer"] != false {
				t.Fatalf("the page: %v", page)
			}
			var left int
			if err := a.pool.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM people WHERE ludus_user_id IS NOT NULL OR ludus_user_linked OR ludus_user_marker <> '')
				+ (SELECT count(*) FROM dependencies WHERE installed_at IS NOT NULL OR installed_unsure) + (SELECT count(*) FROM collection_receipts)
				+ (SELECT count(*) FROM ludus_keys_shown) + (SELECT count(*) FROM range_checks)`).Scan(&left); err != nil || left != 0 {
				t.Fatalf("%d records of the old server left: %v", left, err)
			}

			// Each Range has its last event, under the Admin's one request.
			gone := a.auditEvents(admin, url.Values{"action": {"ludus.old_server_gone"}})
			if len(gone) != 1 || gone[0]["principal"] != adminEmail {
				t.Fatalf("the audit: %v", gone)
			}
			if ev := a.auditEvents(admin, url.Values{"action": {"range.server_gone"}}); len(ev) != 3 || ev[0]["correlation"] != gone[0]["correlation"] {
				t.Fatalf("the Ranges in the audit: %v", ev)
			}
			if ev := a.rangeAudit(admin, id); len(ev) != 1 || ev[0]["action"] != "range.server_gone" || ev[0]["ownerId"] != tid || ev[0]["ludusRangeId"] != lr.RangeID {
				t.Fatalf("the Trainee's Range in the audit: %v", ev)
			}

			a.rounds(lifetimeSweep)
			a.worked()
			for _, c := range next.Calls()[before:] {
				if c.Method != "GET" || strings.Contains(c.Query.Encode(), "guildhallp2") || strings.Contains(c.Query.Encode(), lr.RangeID) {
					t.Fatalf("called the new server with what is the old one's: %+v", c)
				}
			}
			// The person starts afresh, as a Ludus user of their own, on a Range design that was the Exam's.
			a.sql(`UPDATE blueprint_settings SET public = true WHERE slug = 'kali-desktop'`)
			fresh, err := db.New(a.pool).GetPerson(t.Context(), int64(tid.(float64)))
			if err != nil || fresh.LudusUserID.Valid {
				t.Fatalf("the person: %+v %v", fresh, err)
			}
			if r := a.do("POST", "/api/ranges", map[string]any{"blueprintId": bs["kali-desktop"]["id"]}, "Cookie", trainee); r.status != 202 && r.status != 409 {
				t.Fatalf("a launch on the new server: %d %v", r.status, r.body)
			}
		})
	}
}

// Giving up a server that still answers leaves its Ranges running there, so it is the Admin's to say twice.
func TestAServerThatAnswersIsGivenUpOnlyAnyway(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cfg = ludus.Config{}
	a.start()
	admin := a.adminCookie()
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	a.approvedKali(admin)
	next := anotherLudus(t)
	if r := a.giveUp(admin, next.URL, "the old server is gone", true); r.status != 204 {
		t.Fatalf("give up: %d %v", r.status, r.body)
	}
	if n := len(a.ranges(admin)); n != 0 {
		t.Fatalf("%d Ranges left", n)
	}
	for _, c := range a.ludus.Calls() {
		if c.Method == "DELETE" {
			t.Fatalf("the old server was changed: %+v", c)
		}
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	if r := a.giveUp(trainee, next.URL, "the old server is gone", true); r.status != 403 {
		t.Fatalf("as a Trainee: %d", r.status)
	}
}

// leaving makes a person with a Ludus user and no Range, disabled, and starts the removal of that user, once before was
// run. It returns the user's ID.
func (a *app) leaving(admin string, before func()) string {
	a.t.Helper()
	trainee := a.addPerson("leaver@example.com", false, false)
	a.approvedKali(admin)
	for _, r := range a.ranges(admin) {
		a.destroyRange(admin, r["id"].(float64))
		a.waitGone(admin, r["id"].(float64))
	}
	_, bs := a.blueprints(admin)
	id := a.launch(trainee, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(trainee, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(a.t, a.ludus, "guildhallp2").RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.destroyRange(trainee, id)
	a.waitGone(trainee, id)
	pid := a.personID(admin, "leaver@example.com")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", pid), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		a.t.Fatalf("disable: %d %v", r.status, r.body)
	}
	before()
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", pid), nil, "Cookie", admin); r.status != 202 {
		a.t.Fatalf("delete-ludus-user: %d %v", r.status, r.body)
	}
	return "guildhallp2"
}

// spared checks that the new server's user under the old ID was left alone, and the person has none any more.
func (a *app) spared(admin string, next *fakeludus.Server, userID string) {
	a.t.Helper()
	eventually(a.t, "the person without a Ludus user", func() bool {
		for _, p := range a.people(admin) {
			if p["email"] == "leaver@example.com" {
				return p["ludusUserID"] == ""
			}
		}
		return false
	})
	eventually(a.t, "the end of the job", func() bool { return len(a.jobs("ludus_user")) == 0 })
	if _, ok := next.User(userID); !ok {
		a.t.Fatal("Guildhall deleted another's Ludus user on the new server")
	}
	for _, c := range next.Calls() {
		if c.Method != "GET" {
			a.t.Fatalf("changed the new server: %+v", c)
		}
	}
}

// Guildhall sets the moving flag before it waits for the old claims. There is no hook for that wait, so keep the
// old call open for a second and check both that the move has not answered and that other calls are refused.
func (a *app) waitsToMove(admin string, answer <-chan resp) {
	a.t.Helper()
	select {
	case r := <-answer:
		a.t.Fatalf("moved with a call to the old server under way: %d %v", r.status, r.body)
	case <-time.After(time.Second):
	}
	if m := fmt.Sprint(a.do("GET", "/api/status", nil, "Cookie", admin).body["ludusProblem"]); !strings.Contains(m, "moving to another Ludus server") {
		a.t.Fatalf("a call meanwhile: %q", m)
	}
}

// Work under way while an Admin connects another server read its IDs before: Guildhall lets it end, and no call of it
// reaches the new server.
func TestWorkUnderWayDoesNotFollowToAnotherServer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cfg = ludus.Config{}
	a.start()
	admin := a.adminCookie()
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	var reached <-chan struct{}
	release := func() {}
	user := a.leaving(admin, func() { reached, release = a.ludus.HoldRequest("GET", "/api/v2/user/all") })
	defer release()
	<-reached // the removal looks whether the old server has the user; its next call deletes it
	next := anotherLudus(t)
	next.AddUser(user, false)
	done := make(chan resp, 1)
	go func() { done <- a.connect(admin, next.URL, fakeludus.Key) }()
	a.waitsToMove(admin, done)
	release()
	if r := <-done; r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	a.spared(admin, next, user)
}

// A Ludus user made on the old server while an Admin connects another is not taken for one on the new.
func TestAUserMadeDuringTheMoveStaysBehind(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cfg = ludus.Config{}
	a.start()
	admin := a.adminCookie()
	if r := a.connect(admin, a.ludus.URL, fakeludus.Key); r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	for id := range a.ranges(admin) {
		a.destroyRange(admin, id)
		a.waitGone(admin, id)
	}
	_, bs := a.blueprints(admin)
	reached, release := a.ludus.HoldRequest("POST", "/api/v2/user")
	defer release()
	a.launch(trainee, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})
	<-reached
	next := anotherLudus(t)
	next.AddUser("guildhallp2", false) // another's
	done := make(chan resp, 1)
	go func() { done <- a.connect(admin, next.URL, fakeludus.Key) }()
	a.waitsToMove(admin, done)
	release()
	if r := <-done; r.status != 204 {
		t.Fatalf("connect: %d %v", r.status, r.body)
	}
	// The launch goes on, on the new server, as a user of the person's own there.
	eventually(t, "a Ludus user on the new server", func() bool { _, ok := next.User("guildhallp2v2"); return ok })
	for _, c := range next.Calls() {
		if c.Query.Get("userID") == "guildhallp2" {
			t.Fatalf("acted as another's Ludus user: %+v", c)
		}
	}
}

// The same when the environment names another server: the first call Guildhall makes there was meant for the old one.
func TestTheFirstCallToAnotherServerIsNotTheOldOnes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	user := a.leaving(admin, a.ludus.Stop)
	next := anotherLudus(t)
	next.AddUser(user, false)
	a.cfg = ludus.Config{URL: next.URL, APIKey: fakeludus.Key, Fingerprint: next.Fingerprint()}
	a.start()
	a.spared(admin, next, user)
}
