package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
	"github.com/Bochlab/guildhall/internal/ranges"
)

// addPerson invites a person as the first Admin, accepts the invite, grants the roles, and returns their cookie.
func (a *app) addPerson(email string, admin, instructor bool) string {
	a.t.Helper()
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		a.t.Fatalf("login as the Admin: %d %v", r.status, r.body)
	}
	adminCookie := "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
	return a.addPersonAs(adminCookie, email, admin, instructor)
}

func (a *app) addPersonAs(adminCookie, email string, admin, instructor bool) string {
	a.t.Helper()
	cookie, id := a.invited(adminCookie, email)
	if admin || instructor {
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isAdmin": admin, "isInstructor": instructor}, "Cookie", adminCookie); r.status != 200 {
			a.t.Fatalf("grant roles to %s: %d %v", email, r.status, r.body)
		}
	}
	return cookie
}

// invite invites one person, with a new link where they hold an open one, and answers with that person's entry.
func (a *app) invite(cookie, email string) resp {
	a.t.Helper()
	r := a.do("POST", "/api/invites", map[string]any{"list": email, "renew": true}, "Cookie", cookie)
	if people, _ := r.body["people"].([]any); len(people) == 1 {
		r.body = people[0].(map[string]any)
	}
	return r
}

// invited invites email as inviterCookie, sets a password from the link, and returns the new person's cookie and ID.
func (a *app) invited(inviterCookie, email string) (string, any) {
	a.t.Helper()
	r := a.invite(inviterCookie, email)
	if r.status != 201 {
		a.t.Fatalf("invite %s: %d %v", email, r.status, r.body)
	}
	_, token, _ := strings.Cut(r.body["url"].(string), "#")
	r = a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass})
	if r.status != 200 {
		a.t.Fatalf("accept invite for %s: %d %v", email, r.status, r.body)
	}
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value, a.personID(inviterCookie, email)
}

// personID finds a person's ID on the People page.
func (a *app) personID(cookie, email string) any {
	a.t.Helper()
	for _, p := range a.people(cookie) {
		if p["email"] == email {
			return p["id"]
		}
	}
	a.t.Fatalf("%s is not on the People page", email)
	return nil
}

func (a *app) people(cookie string) []map[string]any {
	a.t.Helper()
	req, _ := http.NewRequest("GET", a.url+"/api/people", nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var out []map[string]any
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&out) != nil {
		a.t.Fatalf("people: %d", res.StatusCode)
	}
	return out
}

// launch launches a Range as cookie. One of a Range design still in the Forge is a test run of its release, for which the
// first Admin lets its new code onto the Ludus server.
func (a *app) launch(cookie string, body map[string]any) map[string]any {
	a.t.Helper()
	r := a.tryLaunch(cookie, body)
	if r.status != 202 {
		a.t.Fatalf("launch: %d %v", r.status, r.body)
	}
	return r.body
}

// tryLaunch is launch whatever comes of it.
func (a *app) tryLaunch(cookie string, body map[string]any) resp {
	a.t.Helper()
	id := body["blueprintId"]
	var status string
	if err := a.pool.QueryRowContext(a.t.Context(), "SELECT status FROM blueprints WHERE id = "+fmt.Sprint(id)).Scan(&status); err != nil || status != "candidate" {
		return a.do("POST", "/api/ranges", body, "Cookie", cookie)
	}
	rel := a.releaseOf("blueprint_id", id)
	r := a.do("GET", fmt.Sprintf("/api/forge/releases/%v", rel), nil, "Cookie", cookie)
	if len(strs(r.body["code"])) > 0 && r.body["codeBy"] == "" {
		admin := "__Host-Http-guildhall_session=" + sessionCookie(a.t, <-a.loginAsync(adminEmail, adminPass)).Value
		if c := a.step(admin, rel, "code", map[string]any{"digest": r.body["digest"]}); c.status != 200 {
			a.t.Fatalf("let the code of release %d in: %d %v", rel, c.status, c.body)
		}
	}
	test := map[string]any{"unit": ""}
	if ws, ok := body["workstation"]; ok {
		test["workstation"] = ws
	}
	return a.do("POST", fmt.Sprintf("/api/forge/releases/%v/test", rel), test, "Cookie", cookie)
}

// codeOnly approves the new code of release id as an Admin while Guildhall fails before it installs any of it: the versions
// are approved and not installed, as a failed install leaves them, and an Admin installs them on the Admin page Roles and templates.
func (a *app) codeOnly(cookie string, id any) resp {
	a.t.Helper()
	stop := a.failQuery("GetDependency", "no install in this test")
	defer stop()
	r := a.step(cookie, id, "code", map[string]any{"digest": a.do("GET", fmt.Sprintf("/api/forge/releases/%v", id), nil, "Cookie", cookie).body["digest"]})
	if r.status == 500 || r.status == 200 { // It was installed before
		r.status = 204
	}
	return r
}

// approveDependency is codeOnly for the open release that brings Dependency version id.
func (a *app) approveDependency(cookie string, id any) resp {
	a.t.Helper()
	var rel int64
	if err := a.pool.QueryRowContext(a.t.Context(), `SELECT max(r.id) FROM releases r JOIN blueprint_dependencies d ON d.blueprint_id = r.blueprint_id
		WHERE r.state IN ('testing', 'review') AND d.dependency_id = `+fmt.Sprint(id)).Scan(&rel); err != nil {
		a.t.Fatalf("the release that brings Dependency %v: %v", id, err)
	}
	return a.codeOnly(cookie, rel)
}

// ranges are the Ranges a person sees by Guildhall Range ID: their own, and an Admin everyone's.
func (a *app) ranges(cookie string) map[float64]map[string]any {
	a.t.Helper()
	out := map[float64]map[string]any{}
	if me := a.do("GET", "/api/me", nil, "Cookie", cookie); me.status == 200 && me.body["isAdmin"] == true {
		for _, r := range a.page(cookie, "/api/ranges/page?limit=1000")["ranges"].(map[string]any)["items"].([]any) {
			out[r.(map[string]any)["id"].(float64)] = r.(map[string]any)
		}
		return out
	}
	_, list := a.list(cookie, "/api/ranges")
	for _, r := range list {
		out[r["id"].(float64)] = r
	}
	return out
}

func (a *app) waitState(cookie string, id float64, state string) map[string]any {
	a.t.Helper()
	var r map[string]any
	eventually(a.t, "Range state "+state, func() bool {
		r = a.ranges(cookie)[id]
		return r != nil && r["state"] == state
	})
	return r
}

func (a *app) waitGone(cookie string, id float64) {
	a.t.Helper()
	eventually(a.t, "Range gone", func() bool { return a.ranges(cookie)[id] == nil })
}

// events opens a server-sent event stream and returns each event's data.
func (a *app) events(path, cookie string) <-chan string {
	a.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	a.t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", a.url+path, nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		a.t.Fatalf("GET %s: %d %s", path, res.StatusCode, res.Header.Get("Content-Type"))
	}
	ch := make(chan string, 100)
	go func() {
		defer res.Body.Close()
		defer close(ch)
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				ch <- d
			} else if strings.HasPrefix(sc.Text(), "event: ") {
				ch <- sc.Text() // a named event, such as the log's end
			}
		}
	}()
	return ch
}

// follow is the answers of path as a page shows them: read again whenever the event stream says there is another. It
// closes when the stream ends.
func (a *app) follow(path, cookie string) <-chan string {
	a.t.Helper()
	news, ch := a.events("/api/events?on="+path, cookie), make(chan string, 100)
	go func() {
		defer close(ch)
		for range news {
			req, _ := http.NewRequest("GET", a.url+path, nil)
			req.Header.Set("Cookie", cookie)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode == 200 {
				ch <- string(b)
			}
		}
	}()
	return ch
}

// waitEvent reads events until one contains want.
func waitEvent(t *testing.T, ch <-chan string, want string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case d, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended before an event with %q", want)
			}
			if strings.Contains(d, want) {
				return
			}
		case <-timeout:
			t.Fatalf("no event with %q", want)
		}
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// rangeOf finds the Ludus Range Guildhall created for userID, ignoring a default range named after the user.
func rangeOf(t *testing.T, f *fakeludus.Server, userID string) fakeludus.Range {
	t.Helper()
	var found []fakeludus.Range
	for id, r := range f.Ranges() {
		if r.Owner == userID && id != userID {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one Ludus Range for %s, got %+v", userID, found)
	}
	return found[0]
}

// changes is every call that changes something in Ludus, in order, as "METHOD path".
func changes(calls []fakeludus.Call) []string {
	var out []string
	for _, c := range calls {
		if c.Method != "GET" {
			out = append(out, c.Method+" "+strings.TrimPrefix(c.Path, "/api/v2"))
		}
	}
	return out
}

// rangeCalls is every call Guildhall makes as a person: those naming a Range or creating one,
// but not Guildhall's own grants, which name their user in the path, nor the admin key asking who holds a Range.
func rangeCalls(calls []fakeludus.Call) []fakeludus.Call {
	var out []fakeludus.Call
	for _, c := range calls {
		grant := strings.HasPrefix(c.Path, "/api/v2/ranges/assign/") || strings.HasPrefix(c.Path, "/api/v2/ranges/revoke/")
		holders := strings.HasPrefix(c.Path, "/api/v2/ranges/") && strings.HasSuffix(c.Path, "/users") // who holds an outside Range, asked as the admin key
		if strings.HasPrefix(c.Path, "/api/v2/range") && c.Path != "/api/v2/range/all" && !grant && !holders {
			out = append(out, c)
		}
	}
	return out
}

func TestLaunchDeploysAndDestroyRemovesTheRange(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.reserved = "10.2.0.0/15"    // 10.2 and 10.3 are the operator's own networks
	a.ludus.SetReservedNumbers(4) // Ludus's reserved_range_numbers, which Guildhall cannot see
	a.ludus.SetCreateDefaultRange(true)
	a.ludus.AddRange("theirs", 1, "someone") // a Range Guildhall did not create
	a.start()
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	before := len(a.ludus.Calls())

	rg := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})
	id := rg["id"].(float64)
	list := a.follow("/api/ranges", cookie)
	waitEvent(t, list, `"state":"deploying"`)
	got := a.ranges(cookie)[id]
	// 1 is taken, the new user's default range took 2, 3 is reserved by network, Ludus refuses 4.
	if got["number"] != 5.0 || got["blueprint"] != bs["ad-basic"]["name"] || got["owner"] != adminEmail {
		t.Fatalf("Range: %v", got)
	}

	const user = "guildhallp1"
	if u, ok := a.ludus.User(user); !ok || u.IsAdmin {
		t.Fatalf("Ludus user: %+v %v", u, ok)
	}
	lr := rangeOf(t, a.ludus, user)
	if lr.RangeNumber != 5 || lr.Config != bs["ad-basic"]["rangeConfig"] || lr.RangeState != "DEPLOYING" {
		t.Fatalf("Ludus Range: %+v", lr)
	}
	// Guildhall is granted the Range before its first deploy: a powered-off router would refuse it later.
	grant := "/ranges/assign/guildhall/" + lr.RangeID
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{
		"POST /user", "POST /ranges/create", "POST /ranges/create", "PUT /range/config", "POST " + grant, "POST /range/deploy",
	}) {
		t.Fatalf("Ludus calls: %v", got)
	}
	if !slices.Equal(lr.Grants, []string{"guildhall"}) {
		t.Fatalf("grants: %v", lr.Grants)
	}
	looks := 0
	for _, c := range rangeCalls(a.ludus.Calls()) {
		// One read is Guildhall's own: which Range has our ID, once Ludus refused the create under number 4.
		if c.Method == "GET" && c.Path == "/api/v2/range" && c.Query.Get("userID") == "" && c.Query.Get("rangeID") == lr.RangeID {
			looks++
		} else if c.Query.Get("userID") != user {
			t.Fatalf("Range call not made as the person: %s %s?%s", c.Method, c.Path, c.Query.Encode())
		}
	}
	if looks != 1 {
		t.Fatalf("%d looks at which Range has the ID, want 1", looks)
	}

	log := a.events(fmt.Sprintf("/api/ranges/%d/log", int(id)), cookie)
	waitEvent(t, log, "PLAY [Set up a router VM]")
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	waitEvent(t, log, "PLAY RECAP SUCCESS")
	waitEvent(t, list, `"state":"deployed"`)
	if ad, kali := a.testDeployOf(cookie, "ad-basic"), a.testDeployOf(cookie, "kali-desktop"); ad["state"] != "passed" || kali["state"] != "none" {
		t.Fatalf("test deploys: ad-basic %v, kali-desktop %v", ad, kali)
	}

	before = len(a.ludus.Calls())
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(cookie, id)
	if got := changes(a.ludus.Calls()[before:]); !slices.Equal(got, []string{"DELETE /range/" + lr.RangeID + "/vms", "DELETE /ranges/revoke/guildhall/" + lr.RangeID, "DELETE /range"}) {
		t.Fatalf("destroy calls: %v", got)
	}
	left := a.ludus.Ranges()
	if _, ok := left[lr.RangeID]; ok || left["theirs"].RangeID == "" || left[user].RangeID == "" {
		t.Fatalf("Ludus Ranges after destroy: %v", left)
	}
	for _, c := range a.ludus.Calls() {
		if c.Query.Get("rangeID") == "theirs" || c.Query.Get("rangeID") == user {
			t.Fatalf("touched a Range Guildhall did not create: %+v", c)
		}
	}
	acts := a.auditActions()
	for _, want := range []string{"forge.test", "ludus.create_user", "ludus.create_range", "ludus.grant_grader", "ludus.deploy_range",
		"range.destroy", "ludus.delete_range", "range.destroyed"} {
		if !slices.Contains(acts, want) {
			t.Fatalf("no audit line %s in %v", want, acts)
		}
	}
}

func TestALostNumberRaceTriesTheNextNumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	a.ludus.LoseRaceFor(1)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64)
	if r := a.waitState(cookie, id, "deploying"); r["number"] != 2.0 {
		t.Fatalf("Range: %v", r)
	}
}

func TestAPersonWhoseEmailIsOnALudusUserCanLaunch(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.ludus.HoldEmail(adminEmail) // the operator's own Ludus user has the same email
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
}

func TestAFailedDeployCanBeDestroyedAndLaunchedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp1").RangeID, "ERROR")
	if r := a.waitState(cookie, id, "failed"); !strings.Contains(r["error"].(string), "ERROR") {
		t.Fatalf("failed Range: %v", r)
	}
	if td := a.testDeployOf(cookie, "kali-desktop"); td["state"] != "failed" {
		t.Fatalf("a failed deploy: %v", td)
	}
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(id)), nil, "Cookie", cookie)
	a.waitGone(cookie, id)

	again := a.launch(cookie, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(cookie, again, "deploying")
	if n := count(a.ludus.Calls(), "POST /api/v2/user"); n != 1 { // this person once
		t.Fatalf("Ludus users created: %d", n)
	}
}

func TestADeployInProgressSurvivesARestart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	bs := a.submitted(cookie)
	id := a.launch(cookie, map[string]any{"blueprintId": bs["ad-basic"]["id"]})["id"].(float64)
	a.waitState(cookie, id, "deploying")

	a.start() // the old process is gone; a new one picks the job up
	a.ludus.FinishDeploy(rangeOf(t, a.ludus, "guildhallp1").RangeID, "SUCCESS")
	a.waitState(cookie, id, "deployed")
	if n := count(a.ludus.Calls(), "POST /api/v2/range/deploy"); n != 1 {
		t.Fatalf("deployed %d times", n)
	}
}

func TestAPersonCannotReachAnotherPersonsRange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	test := a.testDeploy(admin, bs["kali-desktop"]["id"])
	if r := a.approveBlueprint(admin, bs["kali-desktop"]["id"], "E"); r.status != 200 {
		t.Fatalf("approve: %d %v", r.status, r.body)
	}
	a.installAll(admin)
	a.do("POST", fmt.Sprintf("/api/ranges/%d/destroy", int(test)), nil, "Cookie", admin)
	a.waitGone(admin, test)
	alice := a.addPerson("alice@example.com", false, false) // person 2
	bob := a.addPerson("bob@example.com", false, false)     // person 3
	aliceRange := a.launch(alice, map[string]any{"blueprintId": bs["kali-desktop"]["id"]})["id"].(float64)
	a.waitState(alice, aliceRange, "deploying")
	bobEvents := a.follow("/api/ranges", bob)
	waitEvent(t, bobEvents, "[]")

	// Bob cannot see, open, power, read the log of, or destroy Alice's Range, nor fetch
	// her WireGuard config, .rdp file, or console.
	if got := a.ranges(bob); len(got) != 0 {
		t.Fatalf("Bob sees: %v", got)
	}
	path := fmt.Sprintf("/api/ranges/%d", int(aliceRange))
	for _, req := range [][2]string{{"GET", path}, {"GET", path + "/log"}, {"POST", path + "/destroy"}, {"GET", path + "/topology"},
		{"POST", path + "/power"}, {"GET", path + "/wireguard"}, {"GET", path + "/rdp"}, {"POST", path + "/console"},
		{"GET", path + "/console/view?ticket=x"}, {"POST", path + "/desktop"}, {"GET", path + "/desktop/view?ticket=x"}} {
		if r := a.do(req[0], req[1], map[string]any{"on": false}, "Cookie", bob); r.status != 404 {
			t.Fatalf("Bob %s %s: %d %v", req[0], req[1], r.status, r.body)
		}
	}
	for _, c := range a.ludus.Calls() {
		if (c.Path == "/api/v2/user/wireguard" && c.Query.Get("userID") != "guildhall") || strings.HasPrefix(c.Path, "/api/v2/vm/console/") {
			t.Fatalf("Bob's requests reached Ludus: %+v", c)
		}
	}
	if r := a.do("GET", path, nil, "Cookie", alice); r.status != 200 {
		t.Fatalf("Alice opens her Range: %d", r.status)
	}

	// No request field names another person's Ludus user: Bob's Range is Bob's.
	bobRange := a.launch(bob, map[string]any{
		"blueprintId": bs["kali-desktop"]["id"], "userID": "guildhallp2", "userId": "guildhallp2", "personId": 2, "owner": "alice@example.com",
	})["id"].(float64)
	a.waitState(bob, bobRange, "deploying")
	if got := a.ranges(bob); len(got) != 1 || got[bobRange]["owner"] != "bob@example.com" {
		t.Fatalf("Bob's Ranges: %v", got)
	}
	rangeOf(t, a.ludus, "guildhallp3")
	alices := rangeOf(t, a.ludus, "guildhallp2")
	for _, c := range rangeCalls(a.ludus.Calls()) {
		if c.Query.Get("rangeID") == alices.RangeID && c.Query.Get("userID") != "guildhallp2" {
			t.Fatalf("Alice's Range called as someone else: %+v", c)
		}
	}
	select {
	case d := <-bobEvents:
		if strings.Contains(d, "alice@") {
			t.Fatalf("Bob's stream showed Alice's Range: %s", d)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Bob's stream did not show his own launch")
	}

	// An Admin sees and may destroy any Range Guildhall created.
	if got := a.ranges(admin); len(got) != 2 {
		t.Fatalf("Admin sees: %v", got)
	}
	if r := a.do("POST", path+"/destroy", nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("Admin destroy: %d", r.status)
	}
	a.waitGone(alice, aliceRange)
	if _, ok := a.ludus.Ranges()[alices.RangeID]; ok {
		t.Fatal("Alice's Range is still in Ludus")
	}
}

func TestPickNumberSkipsUsedAndReservedNetworks(t *testing.T) {
	t.Parallel()
	reserved, _ := ludus.ParseNetworks("10.0.0.0/14, 10.6.1.0/24") // 10.0-10.3, and a /24 inside 10.6
	for _, c := range []struct {
		start int
		used  []int
		want  int
	}{{1, nil, 4}, {1, []int{4, 5}, 7}, {8, nil, 8}, {ludus.MaxRangeNumber, nil, ludus.MaxRangeNumber}} {
		if n, ok := ranges.PickNumber(c.start, c.used, reserved); !ok || n != c.want {
			t.Errorf("PickNumber(%d, %v) = %d, %v; want %d", c.start, c.used, n, ok, c.want)
		}
	}
	if _, ok := ranges.PickNumber(ludus.MaxRangeNumber+1, nil, nil); ok {
		t.Error("picked a number above the limit")
	}
}

// Ludus 2.3.11 brings a new Range's bridge up with ifup inside its create call; two creations at once can
// leave one bridge down, and that Range's deploy fails. Guildhall creates Ranges one at a time.
func TestRangesAreCreatedInLudusOneAtATime(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.ludus.SlowCreates(2 * time.Second) // long enough that the two would overlap
	cookie := a.adminCookie()
	other := a.addPerson("second@example.com", true, false) // two people, so neither waits on the other's lock
	bs := a.submitted(cookie)
	var wg sync.WaitGroup
	for i, c := range []string{cookie, other} {
		slug := []string{"ad-basic", "kali-desktop"}[i]
		wg.Go(func() { a.launch(c, map[string]any{"blueprintId": bs[slug]["id"]}) })
	}
	wg.Wait()
	list := a.follow("/api/ranges", cookie)
	waitEvent(t, list, `"state":"deploying"`)
	deadline := time.Now().Add(10 * time.Second)
	for creates := 0; creates < 2 && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		creates = 0
		for _, c := range a.ludus.Calls() {
			if c.Method == "POST" && c.Path == "/api/v2/ranges/create" {
				creates++
			}
		}
	}
	if n := a.ludus.MostCreatesAtOnce(); n != 1 {
		t.Fatalf("Range creations in flight at once: %d", n)
	}
}

// unitRange launches the starter Course's flags unit for a Trainee and returns the app, the Trainee's cookie, the Range's
// Guildhall ID and its Ludus Range. lifetimeOn turns Range Lifetime on first.
func unitRange(t *testing.T, lifetimeOn bool, opts ...func(*ludus.Config)) (a *app, trainee string, id float64, lr fakeludus.Range) {
	a = newApp(t, opts...)
	admin := a.adminCookie()
	if lifetimeOn {
		if r := a.setSettings(admin, map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 4, "rangeLifetimeOn": true}); r.status != 204 {
			t.Fatalf("settings: %d %v", r.status, r.body)
		}
	}
	trainee = a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	id = a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	a.waitState(trainee, id, "deploying")
	return a, trainee, id, rangeOf(t, a.ludus, "guildhallp2")
}

// replace removes the Range in Ludus and makes another under the same ID and number for owner, named as Guildhall names
// its Ranges but without the marker it drew, as someone reusing the ID by accident would. It returns how many calls
// the fake had then.
func (a *app) replace(lr fakeludus.Range, owner string) int {
	a.t.Helper()
	f := strings.Fields(lr.Name)
	if len(f) != 4 {
		a.t.Fatalf("no marker in the name %q", lr.Name)
	}
	a.ludus.ReplaceRange(lr.RangeID, lr.RangeNumber, owner, strings.Join(f[:3], " "))
	return len(a.ludus.Calls())
}

// leftAlone checks Guildhall changed nothing of the Range under rangeID in Ludus since call before, the other Range is
// there, and Guildhall forgot its own.
func (a *app) leftAlone(cookie string, id float64, rangeID string, before int) {
	a.t.Helper()
	a.waitGone(cookie, id)
	for _, c := range a.ludus.Calls()[before:] {
		if c.Method != "GET" && (c.Query.Get("rangeID") == rangeID || strings.HasSuffix(c.Path, "/"+rangeID)) {
			a.t.Fatalf("Guildhall changed a Range it did not make: %s %s?%s", c.Method, c.Path, c.Query.Encode())
		}
	}
	if _, ok := a.ludus.Ranges()[rangeID]; !ok {
		a.t.Fatal("the other Range was destroyed")
	}
	if !slices.Contains(a.auditActions(), "range.not_ours") {
		a.t.Fatalf("no audit line for the Range left alone: %v", a.auditActions())
	}
}

func TestARangeUnderTheOldIDIsLeftAloneByPower(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	before := a.replace(lr, lr.Owner)
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/power", id), map[string]any{"on": false}, "Cookie", trainee); r.status != 404 {
		t.Fatalf("power: %d %v", r.status, r.body)
	}
	a.leftAlone(trainee, id, lr.RangeID, before)
}

func TestARangeUnderTheOldIDIsLeftAloneByReset(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	before := a.replace(lr, lr.Owner)
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/reset", id), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	a.leftAlone(trainee, id, lr.RangeID, before)
}

func TestARangeUnderTheOldIDIsLeftAloneByDestroy(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		owner func(string) string
	}{{"same owner", func(u string) string { return u }}, {"another owner", func(string) string { return "someone" }}} {
		t.Run(c.name, func(t *testing.T) {
			a, trainee, id, lr := unitRange(t, false)
			a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
			a.waitState(trainee, id, "deployed")
			before := a.replace(lr, c.owner(lr.Owner))
			if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", id), nil, "Cookie", trainee); r.status != 202 {
				t.Fatalf("destroy: %d %v", r.status, r.body)
			}
			a.leftAlone(trainee, id, lr.RangeID, before)
		})
	}
}

func TestARangeUnderTheOldIDIsLeftAloneAtTheEndOfItsLifetime(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, true)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	before := a.replace(lr, lr.Owner)
	a.advance(5 * time.Hour)
	a.leftAlone(trainee, id, lr.RangeID, before)
}

func TestADeployReportedByARangeUnderTheOldIDDoesNotCount(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	before := a.replace(lr, lr.Owner)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS") // the other Range says SUCCESS
	a.leftAlone(trainee, id, lr.RangeID, before)
	if slices.Contains(a.auditActions(), "ludus.snapshot_range") {
		t.Fatal("snapshot taken of the other Range")
	}
}

func TestALaunchResumedAfterItsRangeWasReplacedSendsItNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	a.approvedKali(admin)
	a.publicCourse(admin, "flags", flagCourse())
	// The launch stops after the Range is created: Ludus fails its config once, and the job runs again later.
	a.ludus.FailOnce("PUT", "/api/v2/range/config", "guildhallp2")
	id := a.launchUnit(trainee, "flags", "one").body["id"].(float64)
	eventually(t, "the failed config", func() bool {
		return slices.ContainsFunc(a.ludus.Calls(), func(c fakeludus.Call) bool {
			return c.Method == "PUT" && c.Path == "/api/v2/range/config" && c.Query.Get("userID") == "guildhallp2"
		})
	})
	before := a.replace(rangeOf(t, a.ludus, "guildhallp2"), "guildhallp2")
	a.leftAlone(trainee, id, rangeOf(t, a.ludus, "guildhallp2").RangeID, before)
}

func TestARangeItsOwnerLostAccessToIsKept(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	a.ludus.SetOwner(lr.RangeID, "someone") // the Trainee's Ludus user no longer reaches it: Ludus answers 403
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/power", id), map[string]any{"on": false}, "Cookie", trainee); r.status/100 == 2 || r.status == 404 {
		t.Fatalf("power: %d %v", r.status, r.body)
	}
	a.worked()
	a.rounds(lifetimeSweep)
	if _, ok := a.ranges(trainee)[id]; !ok {
		t.Fatal("Guildhall forgot a Range that is still its own")
	}
	if _, ok := a.ludus.Ranges()[lr.RangeID]; !ok || slices.Contains(a.auditActions(), "range.not_ours") {
		t.Fatalf("Range %v, audit %v", ok, a.auditActions())
	}
}

func TestASnapshotResumedAfterItsRangeWasReplacedIsNotTaken(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	// The snapshot fails once, and the job runs again later.
	a.ludus.FailOnce("POST", "/api/v2/snapshots/create", lr.Owner)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	eventually(t, "the failed snapshot", func() bool {
		return slices.ContainsFunc(a.ludus.Calls(), func(c fakeludus.Call) bool { return c.Path == "/api/v2/snapshots/create" })
	})
	before := a.replace(lr, lr.Owner)
	a.leftAlone(trainee, id, lr.RangeID, before)
	if slices.Contains(a.auditActions(), "ludus.snapshot_range") {
		t.Fatal("snapshot taken of the other Range")
	}
}

func TestARangeLeftOutOfLudussListIsStillKnown(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	a.waitState(trainee, id, "deployed")
	// Ludus could not read its VMs, so /range/all leaves it out, though it is there.
	a.ludus.HideFromList(lr.RangeID)
	if r := a.do("POST", fmt.Sprintf("/api/ranges/%v/destroy", id), nil, "Cookie", trainee); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(trainee, id)
	if _, ok := a.ludus.Ranges()[lr.RangeID]; ok {
		t.Fatal("Guildhall forgot its Range and left it in Ludus")
	}
}

func TestASnapshotWhoseRangeLudusWouldNotShowIsTriedAgain(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	// Ludus refuses the service key once as the snapshot step looks the Range up. That says nothing about the Range,
	// so the Range is not let in as deployed: the step tries again, and by then another Range has the ID. It gets it
	// before the refusal is answered, as the next look follows at once.
	a.ludus.RefuseOnce("GET", "/api/v2/range/all", "")
	reached, refuse := a.ludus.HoldRequest("GET", "/api/v2/range/all")
	defer refuse()
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	<-reached
	before := a.replace(lr, lr.Owner)
	again, show := a.ludus.HoldRequest("GET", "/api/v2/range/all")
	defer show()
	refuse()
	eventually(t, "the next look", func() bool {
		select {
		case <-again:
			return true
		default:
			return false
		}
	})
	if r := a.ranges(trainee)[id]; r == nil || r["state"] == "deployed" {
		t.Fatalf("after a refused look: %v", r)
	}
	show()
	a.leftAlone(trainee, id, lr.RangeID, before)
	if slices.Contains(a.auditActions(), "ludus.snapshot_range") {
		t.Fatal("snapshot taken of the other Range")
	}
}

// A Destroy has a job of its own: it starts at once, however long the job that moved the Range on still has to wait.
func TestADestroyWaitsForNoOtherJobsPause(t *testing.T) {
	t.Parallel()
	a, trainee, id, lr := unitRange(t, false)
	a.ludus.FailOnce("POST", "/api/v2/snapshots/create", lr.Owner)
	a.ludus.FinishDeploy(lr.RangeID, "SUCCESS")
	eventually(t, "the failed snapshot", func() bool { left := a.jobs("range"); return len(left) == 1 && left[0].Attempts == 1 })
	a.sql("UPDATE jobs SET run_at = $1", db.At(time.Now().Add(time.Hour)))
	if r := a.destroyRange(trainee, id); r.status != 202 {
		t.Fatalf("destroy: %d %v", r.status, r.body)
	}
	a.waitGone(trainee, id)
}

func count(calls []fakeludus.Call, methodPath string) int {
	n := 0
	for _, c := range calls {
		if c.Method+" "+c.Path == methodPath {
			n++
		}
	}
	return n
}
