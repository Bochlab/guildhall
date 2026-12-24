package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

// A login lasts 12 hours on Guildhall's clock, then every way in refuses it: the API, an open event stream, and a new
// console handshake.

// later moves Guildhall's whole clock on: Range time and login time.
func (a *app) later(d time.Duration) {
	a.offset.Add(int64(d))
	a.loginOffset.Add(int64(d))
}

// stillIn reports whether cookie still opens the API.
func (a *app) stillIn(cookie string) bool {
	a.t.Helper()
	switch r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status {
	case 200:
		return true
	case 401:
		return false
	default:
		a.t.Fatalf("GET /api/me: %d %v", r.status, r.body)
		return false
	}
}

// handshakesRefused checks that a new console is refused for cookie before it reaches anything.
func (a *app) handshakesRefused(cookie string) {
	a.t.Helper()
	if res, _, _ := a.dialUpgrade("/api/ranges/1/console/view?ticket=t", cookie); res.StatusCode != 401 {
		a.t.Fatalf("new console: want 401, got %d", res.StatusCode)
	}
}

// streamEndsSoon waits for an event stream to close: at once when its login was ended.
func streamEndsSoon(t *testing.T, ch <-chan string) {
	t.Helper()
	streamEndsWithin(t, ch, 5*time.Second)
}

func streamEndsWithin(t *testing.T, ch <-chan string, within time.Duration) {
	t.Helper()
	timeout := time.After(within)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("the event stream is still open")
		}
	}
}

func TestALoginLastsTwelveHoursOnEveryWayIn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if c := sessionCookie(t, r); c.MaxAge != 12*60*60 {
		t.Fatalf("cookie Max-Age %d, want 12 hours", c.MaxAge)
	}
	stream := a.follow("/api/ranges", trainee)
	waitEvent(t, stream, "[")

	a.later(12*time.Hour - time.Minute)
	if !a.stillIn(admin) || !a.stillIn(trainee) {
		t.Fatal("a login ended before 12 hours")
	}
	a.later(2 * time.Minute)
	if a.stillIn(admin) || a.stillIn(trainee) {
		t.Fatal("a login outlived 12 hours")
	}
	if r := a.do("GET", "/api/people", nil, "Cookie", admin); r.status != 401 {
		t.Fatalf("an Admin route after expiry: want 401, got %d", r.status)
	}
	// Nothing was written, so the stream finds out when it next asks.
	streamEndsWithin(t, stream, 20*time.Second)
	a.handshakesRefused(admin)
	// A restart does not bring it back.
	a.start()
	if a.stillIn(admin) {
		t.Fatal("an expired login works after a restart")
	}
}

func TestAnAdminSignsEveryoneElseOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	adminElsewhere := a.adminLogin()
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)
	everyone := []string{admin, adminElsewhere, instructor, trainee}

	// Only an Admin may, and a refusal ends nothing.
	for c, want := range map[string]int{instructor: 403, trainee: 403, "__Host-Http-guildhall_session=nope": 401} {
		if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", c); r.status != want {
			t.Fatalf("revoke-all by a non-Admin: want %d, got %d %v", want, r.status, r.body)
		}
	}
	for _, c := range everyone {
		if !a.stillIn(c) {
			t.Fatal("a refused revoke-all ended a login")
		}
	}
	if slices.Contains(a.auditActions(), "sessions.revoke_all") {
		t.Fatal("a refused revoke-all wrote its audit line")
	}

	stream := a.follow("/api/ranges", trainee)
	waitEvent(t, stream, "[")
	if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin); r.status != 200 || r.body["ended"].(float64) < 3 { // addPerson signs the Admin in too
		t.Fatalf("revoke-all: %d %v", r.status, r.body)
	}
	// The Admin who did it stays in, so the last Admin is never locked out.
	if !a.stillIn(admin) {
		t.Fatal("revoke-all signed out the Admin who asked")
	}
	for _, c := range []string{adminElsewhere, instructor, trainee} {
		if a.stillIn(c) {
			t.Fatal("a login survived revoke-all")
		}
		a.handshakesRefused(c)
	}
	streamEndsSoon(t, stream)
	if !slices.Contains(a.auditActions(), "sessions.revoke_all") {
		t.Fatalf("no audit line: %v", a.auditActions())
	}
	// People sign in again; the old logins stay dead, also after a restart.
	if r := a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass}); r.status != 200 {
		t.Fatalf("sign in again: %d %v", r.status, r.body)
	}
	a.start()
	if a.stillIn(trainee) || a.stillIn(adminElsewhere) || !a.stillIn(admin) {
		t.Fatal("a restart changed who is signed in")
	}
	// The sole Admin can still sign in afresh with their password and act as Admin.
	fresh := a.adminLogin()
	if r := a.do("GET", "/api/people", nil, "Cookie", fresh); r.status != 200 {
		t.Fatalf("a fresh Admin login after revoke-all: %d %v", r.status, r.body)
	}
}

// The count is of live logins only: an expired one goes too, but is not counted.
func TestRevokeAllCountsOnlyLiveLogins(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie() // expires below
	a.later(13 * time.Hour)
	admin, other := a.adminLogin(), a.adminLogin()
	if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin); r.status != 200 || r.body["ended"] != float64(1) {
		t.Fatalf("revoke-all with one other live login: %d %v", r.status, r.body)
	}
	if a.stillIn(other) {
		t.Fatal("the other login survived")
	}
	if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin); r.status != 200 || r.body["ended"] != float64(0) {
		t.Fatalf("revoke-all again: %d %v", r.status, r.body)
	}
	var ended []any
	for _, l := range a.logLines("audit") {
		if l["action"] == "sessions.revoke_all" {
			ended = append(ended, l["ended"])
		}
	}
	if fmt.Sprint(ended) != "[1 0]" {
		t.Fatalf("audit counts: %v", ended)
	}
}

// loginAsync signs email in with password and sends the answer once it comes. A transport failure fails the test.
func (a *app) loginAsync(email, password string) <-chan resp {
	ch := make(chan resp, 1)
	go func() {
		b, _ := json.Marshal(map[string]string{"email": email, "password": password})
		res, err := http.Post(a.url+"/api/login", "application/json", bytes.NewReader(b))
		if err != nil {
			a.t.Error(err)
			ch <- resp{}
			return
		}
		defer res.Body.Close()
		out := resp{status: res.StatusCode, header: res.Header}
		json.NewDecoder(res.Body).Decode(&out.body)
		ch <- out
	}()
	return ch
}

// signInHeldAtStorage starts a sign-in and waits until it has checked the password and is about to store its login.
func (a *app) signInHeldAtStorage(email, password string) (<-chan resp, func()) {
	a.t.Helper()
	reached, release := a.holdQuery("CreateSession")
	answer := a.loginAsync(email, password)
	a.awaitHold(reached, answer)
	return answer, release
}

// mustLogin signs email in and returns the cookie.
func (a *app) mustLogin(email, password string) string {
	a.t.Helper()
	r := a.do("POST", "/api/login", map[string]string{"email": email, "password": password})
	if r.status != 200 {
		a.t.Fatalf("login %s: %d %v", email, r.status, r.body)
	}
	return "__Host-Http-guildhall_session=" + sessionCookie(a.t, r).Value
}

// failSessionDeletes makes every deletion of logins fail, until the returned func.
func (a *app) failSessionDeletes() (stop func()) {
	a.t.Helper()
	var stops []func()
	for _, q := range []string{"EndSession", "DeletePersonSessions", "DeleteEveryOtherSession", "DeleteOtherSessions"} {
		stops = append(stops, a.failQuery(q, "test: logins cannot be deleted"))
	}
	return func() {
		for _, stop := range stops {
			stop()
		}
	}
}

func TestLogoutEndsTheLoginForGoodOrSaysItDidNot(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.createAdmin()
	cookie := a.mustLogin(adminEmail, adminPass)
	stream := a.follow("/api/ranges", cookie)
	waitEvent(t, stream, "[")

	// A store that cannot end the login answers an error to retry, and the login still works.
	stop := a.failSessionDeletes()
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie); r.status != 500 {
		t.Fatalf("logout that could not end the login: want 500, got %d", r.status)
	}
	if !a.stillIn(cookie) {
		t.Fatal("a failed logout ended the login after all")
	}
	stop()
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie); r.status != 204 || sessionCookie(t, r).MaxAge >= 0 {
		t.Fatalf("logout: %d", r.status)
	}
	streamEndsSoon(t, stream)
	fresh := a.mustLogin(adminEmail, adminPass)
	a.start()
	if a.stillIn(cookie) || !a.stillIn(fresh) {
		t.Fatal("after a restart the logout did not hold, or ended another login")
	}
	a.handshakesRefused(cookie)
	if r := a.do("POST", "/api/logout", nil, "Cookie", cookie); r.status != 204 {
		t.Fatalf("a second logout: %d", r.status)
	}
	n := 0
	for _, act := range a.auditActions() {
		if act == "logout" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("logout audit lines: want 1 (only the logout that ended the login), got %d", n)
	}
}

func TestASignInRacingAPasswordChangeStoresNoLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	changer, other := a.mustLogin("trainee@example.com", adminPass), a.mustLogin("trainee@example.com", adminPass)
	const newPass = "a much better passphrase"

	answer, release := a.signInHeldAtStorage("trainee@example.com", adminPass)
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": newPass}, "Cookie", changer); r.status != 204 {
		t.Fatalf("change: %d %v", r.status, r.body)
	}
	release()
	if r := <-answer; r.status != 401 || r.body["error"] != "wrong email or password" {
		t.Fatalf("the sign-in that checked the old password: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass}); r.status != 401 {
		t.Fatalf("the old password after the change: %d", r.status)
	}
	a.start()
	if !a.stillIn(changer) || a.stillIn(other) {
		t.Fatal("after a restart: the changer must stay in and the other login stay ended")
	}
	a.mustLogin("trainee@example.com", newPass)
}

func TestASignInRacingADisableStoresNoLogin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	id := a.personID(admin, "trainee@example.com")
	setDisabled := func(on bool) {
		t.Helper()
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": on}, "Cookie", admin); r.status != 200 {
			t.Fatalf("disabled=%v: %d %v", on, r.status, r.body)
		}
	}
	before := a.mustLogin("trainee@example.com", adminPass)
	stream := a.follow("/api/ranges", before)
	waitEvent(t, stream, "[")

	// Held after its password check, the sign-in loses to the disable.
	answer, release := a.signInHeldAtStorage("trainee@example.com", adminPass)
	setDisabled(true)
	streamEndsSoon(t, stream)
	release()
	if r := <-answer; r.status != 403 || r.body["error"] != "this account is disabled" {
		t.Fatalf("the sign-in racing the disable: %d %v", r.status, r.body)
	}
	a.start()
	setDisabled(false)
	if a.stillIn(before) {
		t.Fatal("a login from before the disable works again after a restart and enabling")
	}
	a.handshakesRefused(before)

	// Disabled and enabled again while one waits: it stores a login made now, with the right password, for an
	// enabled person, as a sign-in started after the enable would. Logins from before stay dead.
	older := a.mustLogin("trainee@example.com", adminPass)
	answer, release = a.signInHeldAtStorage("trainee@example.com", adminPass)
	setDisabled(true)
	setDisabled(false)
	release()
	r := <-answer
	if r.status != 200 {
		t.Fatalf("the sign-in pending across a disable and enable: %d %v", r.status, r.body)
	}
	a.start()
	if a.stillIn(older) || !a.stillIn("__Host-Http-guildhall_session="+sessionCookie(t, r).Value) {
		t.Fatal("after a restart: the older login must stay dead, the new one work")
	}
}

// A disable or password change either happens with the end of the logins it promises, or not at all.
func TestADisableOrPasswordChangeThatCannotEndLoginsChangesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	id := a.personID(admin, "trainee@example.com")
	changer, other := a.mustLogin("trainee@example.com", adminPass), a.mustLogin("trainee@example.com", adminPass)
	const newPass = "a much better passphrase"

	stop := a.failSessionDeletes()
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin); r.status != 500 {
		t.Fatalf("a disable that could not end the logins: want 500, got %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": newPass}, "Cookie", changer); r.status != 500 {
		t.Fatalf("a password change that could not end the logins: want 500, got %d %v", r.status, r.body)
	}
	stop()
	a.start()
	if a.person(admin, id)["disabled"] != false {
		t.Fatal("the failed disable was kept")
	}
	if !a.stillIn(changer) || !a.stillIn(other) {
		t.Fatal("a failed change ended a login")
	}
	a.mustLogin("trainee@example.com", adminPass) // the failed password change was not kept

	// Retried, both work and their logins end.
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": newPass}, "Cookie", changer); r.status != 204 {
		t.Fatalf("change again: %d %v", r.status, r.body)
	}
	a.start()
	if !a.stillIn(changer) || a.stillIn(other) {
		t.Fatal("after the change and a restart: the changer stays in, the other login ends")
	}
	for _, on := range []bool{true, false} {
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": on}, "Cookie", admin); r.status != 200 {
			t.Fatalf("disabled=%v: %d %v", on, r.status, r.body)
		}
	}
	a.start()
	if a.stillIn(changer) {
		t.Fatal("a login from before the disable works after enabling")
	}
}

// Every new console checks the login before it reaches Ludus: after revoke-all and after expiry, a ticket handed out
// before opens nothing and sends nothing on.
func TestEndedLoginsOpenNoNewConsole(t *testing.T) {
	t.Parallel()
	a, trainee, id, _ := workstationRange(t)
	admin := a.adminLogin()
	refused := func(cookie, console, what string) {
		t.Helper()
		before := len(a.ludus.Calls())
		if status := a.redeem(console, cookie); status != 401 {
			t.Fatalf("%s: %d", what, status)
		}
		if len(a.ludus.Calls()) != before {
			t.Fatalf("%s: a refused handshake reached Ludus", what)
		}
	}
	if status := a.redeem(a.ticket(trainee, id), trainee); status != 101 {
		t.Fatalf("positive control: %d", status)
	}
	console := a.ticket(trainee, id)
	if r := a.do("POST", "/api/sessions/revoke", nil, "Cookie", admin); r.status != 200 {
		t.Fatalf("revoke-all: %d", r.status)
	}
	refused(trainee, console, "after revoke-all")

	again := a.mustLogin("trainee@example.com", adminPass)
	console = a.ticket(again, id)
	a.loginOffset.Add(int64(12*time.Hour + time.Minute)) // the login's clock alone: the console's own minute has not passed
	refused(again, console, "after expiry")
}

// Two browsers change the same password at once: the one that checked a password already replaced is refused and
// ends nothing.
func TestTwoPasswordChangesAtOnceOneWins(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	a.addPerson("trainee@example.com", false, false)
	first, second := a.mustLogin("trainee@example.com", adminPass), a.mustLogin("trainee@example.com", adminPass)
	const firstPass, secondPass = "the first new passphrase", "the second new passphrase"

	reached, release := a.holdQuery("turn")
	firstAnswer := make(chan resp, 1)
	go func() {
		firstAnswer <- a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": firstPass}, "Cookie", first)
	}()
	a.awaitHold(reached, firstAnswer)
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": secondPass}, "Cookie", second); r.status != 204 {
		t.Fatalf("the second change: %d %v", r.status, r.body)
	}
	release()
	if r := <-firstAnswer; r.status != 409 {
		t.Fatalf("the change that checked the replaced password: want 409, got %d %v", r.status, r.body)
	}
	a.start()
	if !a.stillIn(second) || a.stillIn(first) {
		t.Fatal("after a restart the winner must stay in and the other stay out")
	}
	for pass, want := range map[string]int{adminPass: 401, firstPass: 401, secondPass: 200} {
		if r := a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": pass}); r.status != want {
			t.Fatalf("login with %q: want %d, got %d", pass, want, r.status)
		}
	}
}

// waitsForWriter waits, at most ten seconds, until a new HTTP request waits for the write under way.
func (a *app) waitsForWriter(before int64, answer <-chan resp) {
	a.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		select {
		case r := <-answer:
			a.t.Fatalf("it did not wait for the write under way: %d %v", r.status, r.body)
		default:
		}
		if a.queries.waitingHTTP.Load() > before {
			return
		}
	}
	a.t.Fatal("no write waited")
}

// Two Admins disable each other at once: one is refused, so an enabled Admin always remains.
func TestTwoAdminsDisablingEachOtherLeaveOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.adminCookie()
	a.addPerson("second@example.com", true, false)
	second := a.mustLogin("second@example.com", adminPass)
	firstID, secondID := a.personID(first, adminEmail), a.personID(first, "second@example.com")

	reached, release := a.holdQuery("SetRoles")
	firstAnswer := make(chan resp, 1)
	go func() {
		firstAnswer <- a.do("POST", fmt.Sprintf("/api/people/%v", secondID), map[string]any{"isAdmin": true, "disabled": true}, "Cookie", first)
	}()
	a.awaitHold(reached, firstAnswer)
	secondAnswer := make(chan resp, 1)
	waiting := a.queries.waitingHTTP.Load()
	go func() {
		secondAnswer <- a.do("POST", fmt.Sprintf("/api/people/%v", firstID), map[string]any{"isAdmin": true, "disabled": true}, "Cookie", second)
	}()
	a.waitsForWriter(waiting, secondAnswer)
	release()
	if r := <-firstAnswer; r.status != 200 {
		t.Fatalf("the first disable: %d %v", r.status, r.body)
	}
	if r := <-secondAnswer; r.status != 403 {
		t.Fatalf("the disable by an Admin disabled meanwhile: want 403, got %d %v", r.status, r.body)
	}
	a.start()
	fresh := a.adminLogin()
	if r := a.do("GET", "/api/people", nil, "Cookie", fresh); r.status != 200 {
		t.Fatalf("the remaining Admin after a restart: %d", r.status)
	}
	if a.person(fresh, firstID)["disabled"] != false || a.person(fresh, secondID)["disabled"] != true {
		t.Fatal("the refused disable changed something")
	}
}

// Logins and API keys that ran out go by themselves: a login after a day, and a key once its owner has seen it as expired
// for a month. What still works stays, and so do the places of a person who signs in there.
func TestWhatRanOutIsDeletedAfterAWhile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	ann := a.author("ann@example.com")
	for _, days := range []int{7, 60} {
		a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": fmt.Sprintf("for %d days", days), "days": days}, "Cookie", ann))
	}
	rows := func(table string) (n int) {
		t.Helper()
		if err := a.pool.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// swept moves the clock on, starts Guildhall again, whose sweep then runs, and counts what is left. Ann then signs in.
	swept := func(d time.Duration, sessions, keys, places int) (names []string) {
		t.Helper()
		a.later(d)
		a.queries.take()
		a.start()
		for end := time.Now().Add(10 * time.Second); a.queries.take()["ForgetSignInPlaces"] == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("nothing swept")
			}
		}
		a.sql("UPDATE settings SET range_limit = range_limit") // which waits for the sweep's transaction
		if got, want := [3]int{rows("sessions"), rows("api_keys"), rows("sign_in_places")}, [3]int{sessions, keys, places}; got != want {
			t.Fatalf("after %s, logins, keys and places left: %v, not %v", d, got, want)
		}
		r := a.do("POST", "/api/login", map[string]string{"email": "ann@example.com", "password": adminPass})
		a.must(200, r)
		ann = "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
		for _, k := range a.doList("GET", "/api/me/keys", ann) {
			names = append(names, k["name"].(string))
		}
		return names
	}
	both, logins := []string{"for 7 days", "for 60 days"}, rows("sessions")
	// They ran out 23 hours ago. The Admin signed in with a password, and Ann set one by her invite.
	if got := swept(35*time.Hour, logins, 2, 2); !slices.Equal(got, both) || logins < 2 {
		t.Fatalf("the keys: %v, with %d logins", got, logins)
	}
	// And 25 hours ago: only Ann's new one is left.
	if got := swept(2*time.Hour, 1, 2, 2); !slices.Equal(got, both) {
		t.Fatalf("the keys: %v", got)
	}
	// The first key ended 28 days ago, and its owner still sees it. Nobody signed in for a month.
	if got := swept(34*24*time.Hour, 0, 2, 0); !slices.Equal(got, both) {
		t.Fatalf("the keys: %v", got)
	}
	if got := swept(2*24*time.Hour, 0, 1, 1); !slices.Equal(got, both[1:]) {
		t.Fatalf("the keys: %v", got)
	}
}
