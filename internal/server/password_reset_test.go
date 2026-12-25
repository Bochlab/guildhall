package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
)

const newPass = "a brand new password"

// resetLink has an Admin make a reset link for the person, and returns its token.
func (a *app) resetLink(admin string, id any) string {
	a.t.Helper()
	link := a.must(201, a.do("POST", fmt.Sprintf("/api/people/%v/reset-link", id), nil, "Cookie", admin))
	token, ok := strings.CutPrefix(link["url"].(string), "https://guildhall.example.com/reset#")
	if !ok || token == "" {
		a.t.Fatalf("the reset link: %v", link)
	}
	return token
}

func (a *app) reset(token, password string) resp {
	a.t.Helper()
	return a.do("POST", "/api/reset/accept", map[string]string{"token": token, "password": password})
}

// A person who forgot their password sets a new one with a link from an Admin, once. Every login they had ends, a wrong
// hand's too, and what they are stays: roles, Class and API keys, which a password change leaves too.
func TestAResetLinkSetsANewPasswordOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	lost := a.author("ann@example.com")
	key := a.key(lost)
	id := a.personID(admin, "ann@example.com")
	class := a.must(201, a.do("POST", "/api/classes", map[string]any{"name": "SOC"}, "Cookie", admin))["id"]
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/class", id), map[string]any{"classId": class}, "Cookie", admin); r.status >= 300 {
		t.Fatalf("join the Class: %d %v", r.status, r.body)
	}
	other := a.mustLogin("ann@example.com", adminPass)
	before := a.person(admin, id)

	for range 10 { // who forgot a password tries what they remember
		a.do("POST", "/api/login", map[string]string{"email": "ann@example.com", "password": "was it this one?"})
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "ann@example.com", "password": adminPass}); r.status != 429 {
		t.Fatalf("a login after ten failures: %d", r.status)
	}
	old, token := a.resetLink(admin, id), a.resetLink(admin, id)
	if r := a.reset(old, newPass); r.status != 403 {
		t.Fatalf("a link a newer one replaced: %d", r.status)
	}
	if r := a.reset(token, "short"); r.status != 400 {
		t.Fatalf("a short password: %d", r.status)
	}
	if !a.stillIn(lost) {
		t.Fatal("a link nobody used ended a login")
	}
	r := a.reset(token, newPass)
	if r.status != 200 || r.body["email"] != "ann@example.com" {
		t.Fatalf("reset: %d %v", r.status, r.body)
	}
	if !a.stillIn("__Host-Http-guildhall_session=" + sessionCookie(t, r).Value) {
		t.Fatal("whoever used the link is not signed in")
	}
	if a.stillIn(lost) || a.stillIn(other) || !a.stillIn(admin) {
		t.Fatal("the reset ends the person's own logins, all of them and no other")
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "ann@example.com", "password": adminPass}); r.status != 401 {
		t.Fatalf("the old password: %d", r.status)
	}
	a.mustLogin("ann@example.com", newPass)
	if after := a.person(admin, id); fmt.Sprint(after) != fmt.Sprint(before) || after["classId"] != class || after["isAuthor"] != true {
		t.Fatalf("the person was %v and is %v", before, after)
	}
	if r := a.do("GET", "/api/forge", nil, "Authorization", "Bearer "+key); r.status != 200 {
		t.Fatalf("their API key: %d", r.status)
	}
	if r := a.reset(token, newPass+"!"); r.status != 403 {
		t.Fatalf("the link again: %d", r.status)
	}

	events := a.auditEvents(admin, url.Values{"action": {"person."}})
	find(t, events, "person.reset_password", "ann@example.com", "password")
	made, _ := json.Marshal(events)
	if got := actions(events); !slices.Contains(got, "person.reset_link") || !slices.Contains(got, "person.reset_password_refused") {
		t.Fatalf("the audit: %v", got)
	}
	kept := strings.Join(a.dbRows("SELECT email, password_hash, reset_hash FROM people"), "\n")
	for _, secret := range []string{old, token, newPass} {
		if strings.Contains(a.logs.String(), secret) || strings.Contains(string(made), secret) || strings.Contains(kept, secret) {
			t.Error("a link's token or the password is in the log, the audit or the database")
		}
	}
}

// Who cannot get a link, and what ends one before it is used.
func TestAResetLinkIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	ben := a.addPerson("ben@example.com", false, false)
	id := a.personID(admin, "ben@example.com")
	path := fmt.Sprintf("/api/people/%v", id)
	refused := func(why string, status int, id any) {
		t.Helper()
		if r := a.do("POST", fmt.Sprintf("/api/people/%v/reset-link", id), nil, "Cookie", admin); r.status != status {
			t.Errorf("a link for %s: %d %v, want %d", why, r.status, r.body, status)
		}
	}
	ended := func(why, token string) {
		t.Helper()
		if r := a.reset(token, newPass); r.status != 403 {
			t.Errorf("a link after %s: %d %v", why, r.status, r.body)
		}
	}
	refused("the Admin who asks", 409, a.personID(admin, adminEmail))
	refused("nobody", 404, 4711)

	token := a.resetLink(admin, id)
	a.later(identity.ResetTTL + time.Second)
	ended("its hour", token)

	token = a.resetLink(admin, id)
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": "remembered it after all"}, "Cookie", ben); r.status != 204 {
		t.Fatalf("change the password: %d %v", r.status, r.body)
	}
	ended("a password change", token)

	token = a.resetLink(admin, id)
	a.must(200, a.do("POST", path, map[string]any{"disabled": true}, "Cookie", admin))
	ended("a disable", token)
	refused("a disabled person", 409, id)
	a.must(200, a.do("POST", path, map[string]any{"disabled": false}, "Cookie", admin))
	ended("a disable and an Enable", token)
	a.mustLogin("ben@example.com", "remembered it after all")

	// As while a job removes what they have in Ludus. Set in the database, so that the link is there still.
	token = a.resetLink(admin, id)
	a.sql("UPDATE people SET deleting = $1 WHERE email = $2", true, "ben@example.com")
	ended("a Delete", token)
	refused("someone being deleted", 409, id)

	// Whoever signed in at a provider Guildhall no longer uses, and has no password, gets back in with a link. (At the
	// one in use: TestLinkingAnIdentityEndsThePasswordOfTheInvite.)
	a.addPerson("dee@example.com", false, false)
	a.sql("UPDATE people SET password_hash = '', oidc_issuer = 'https://idp.example.com', oidc_subject = 'dee' WHERE email = $1", "dee@example.com")
	a.must(200, a.reset(a.resetLink(admin, a.personID(admin, "dee@example.com")), newPass))

	// Whoever never used their invite gets a new one.
	a.must(201, a.invite(admin, "cat@example.com"))
	refused("an invited person", 409, a.personID(admin, "cat@example.com"))
	_, invite, _ := strings.Cut(a.must(201, a.invite(admin, "cat@example.com"))["url"].(string), "#")
	ended("being an invite's", invite)
	a.must(200, a.do("POST", "/api/invite/accept", map[string]string{"token": invite, "password": adminPass}))
}

// What comes at once is decided one after the other: a link counts once, and a disable or a newer link that came first
// ends it, while one that came after finds the new password set.
func TestAResetLinkUsedWhileSomethingElseChanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.addPerson("ann@example.com", false, false)
	id := a.personID(admin, "ann@example.com")
	path := fmt.Sprintf("/api/people/%v", id)

	// both sends two requests that wait for a write under way, and so take their turns in this order.
	both := func(first, second func() resp) (resp, resp) {
		t.Helper()
		open, letGo, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		go func() {
			held <- a.pool.Write(context.Background(), func(*db.Queries) error { close(open); <-letGo; return nil })
		}()
		<-open
		one, two := make(chan resp, 1), make(chan resp, 1)
		go func() { one <- first() }()
		eventually(t, "the first waits", func() bool { return a.waiting() == 1 })
		go func() { two <- second() }()
		eventually(t, "the second waits", func() bool { return a.waiting() == 2 })
		close(letGo)
		if err := <-held; err != nil {
			t.Fatal(err)
		}
		return <-one, <-two
	}
	use := func(token string) func() resp { return func() resp { return a.reset(token, newPass) } }
	newer := func() resp { return a.do("POST", path+"/reset-link", nil, "Cookie", admin) }
	disable := func() resp { return a.do("POST", path, map[string]any{"disabled": true}, "Cookie", admin) }
	enable := func() { a.must(200, a.do("POST", path, map[string]any{"disabled": false}, "Cookie", admin)) }

	token := a.resetLink(admin, id)
	if one, two := both(use(token), use(token)); one.status != 200 || two.status != 403 {
		t.Errorf("two uses: %d and %d", one.status, two.status)
	}
	token = a.resetLink(admin, id)
	if made, used := both(newer, use(token)); made.status != 201 || used.status != 403 {
		t.Errorf("a newer link, then the use: %d and %d", made.status, used.status)
	}
	token = a.resetLink(admin, id)
	if used, made := both(use(token), newer); used.status != 200 || made.status != 201 {
		t.Errorf("the use, then a newer link: %d and %d", used.status, made.status)
	}
	token = a.resetLink(admin, id)
	if off, used := both(disable, use(token)); off.status != 200 || used.status != 403 {
		t.Errorf("a disable, then the use: %d and %d", off.status, used.status)
	}
	enable()
	token = a.resetLink(admin, id)
	used, off := both(use(token), disable)
	if used.status != 200 || off.status != 200 {
		t.Fatalf("the use, then a disable: %d and %d", used.status, off.status)
	}
	enable()
	if a.stillIn("__Host-Http-guildhall_session=" + sessionCookie(t, used).Value) {
		t.Error("the login the link made outlived the disable")
	}
}

// guildhall reset-link lets a lone Admin back in while Guildhall runs. The link is all it prints to stdout.
func TestTheHostMakesAResetLinkForAnAdmin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	command := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := identity.ResetLinkCommand(context.Background(), args, a.dbURL, a.dataDir, "https://guildhall.example.com/", &out, &errs)
		return code, out.String(), errs.String()
	}
	// It waits for a write of the running Guildhall.
	open, letGo, held := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- a.pool.Write(context.Background(), func(*db.Queries) error { close(open); <-letGo; return nil })
	}()
	<-open
	time.AfterFunc(300*time.Millisecond, func() { close(letGo) })
	code, out, said := command(" Admin@Example.com ")
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	token, ok := strings.CutPrefix(strings.TrimSpace(out), "https://guildhall.example.com/reset#")
	if code != 0 || !ok || strings.Contains(said, token) || !strings.Contains(said, adminEmail) {
		t.Fatalf("reset-link: %d, a link: %v, %q", code, ok, said)
	}
	if r := a.reset(token, newPass); r.status != 200 {
		t.Fatalf("the link: %d %v", r.status, r.body)
	}
	if a.stillIn(admin) {
		t.Fatal("the Admin's old login still works")
	}
	admin = a.mustLogin(adminEmail, newPass)
	events := a.auditEvents(admin, url.Values{"action": {"person."}})
	find(t, events, "person.reset_link", "operator", "person:"+adminEmail)
	find(t, events, "person.reset_password", adminEmail, "password")
	if kept, _ := json.Marshal(events); strings.Contains(string(kept), token) || strings.Contains(a.logs.String(), token) {
		t.Fatal("the token is in the audit or the log")
	}

	a.invited(admin, "ann@example.com")
	for _, args := range [][]string{{"ann@example.com"}, {"nobody@example.com"}, {"no address"}} {
		if code, out, said := command(args...); code != 1 || out != "" || said == "" {
			t.Errorf("reset-link %v: %d %q %q", args, code, out, said)
		}
	}
	if _, _, said := command("nobody@example.com"); !strings.Contains(said, "Admins: "+adminEmail) {
		t.Errorf("a wrong address does not name the Admins: %q", said)
	}
	if code, out, said := command(); code != 2 || out != "" || !strings.Contains(said, "usage") {
		t.Errorf("reset-link alone: %d %q %q", code, out, said)
	}
}
