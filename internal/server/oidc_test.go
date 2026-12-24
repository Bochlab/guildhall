package server_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/identity/fakeoidc"
)

// newOIDCApp starts Guildhall with OIDC set, as the OIDC_* variables would.
func newOIDCApp(t *testing.T, cfg identity.OIDCConfig) (*app, *fakeoidc.Server) {
	t.Helper()
	idp := fakeoidc.New(t)
	cfg.Issuer, cfg.ClientID, cfg.ClientSecret = idp.URL, fakeoidc.ClientID, fakeoidc.ClientSecret
	a := newUnstartedApp(t)
	a.oidc = &cfg
	a.start()
	return a, idp
}

// sso signs in through the provider as a browser does, as the person with these claims.
// It returns where Guildhall sent the browser in the end and the session cookie, if one was set.
func (a *app) sso(idp *fakeoidc.Server, claims map[string]any) (*url.URL, string) {
	a.t.Helper()
	return a.ssoFrom(idp, claims, "")
}

// ssoFrom is sso started from the login page of a signed-out page: start is the start link's query.
func (a *app) ssoFrom(idp *fakeoidc.Server, claims map[string]any, start string) (*url.URL, string) {
	a.t.Helper()
	if _, ok := claims["email_verified"]; !ok {
		claims["email_verified"] = true
	}
	idp.SignIn(claims)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(u, cookie string) *http.Response {
		req, _ := http.NewRequest("GET", u, nil)
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
		res, err := noFollow.Do(req)
		if err != nil {
			a.t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusFound {
			a.t.Fatalf("GET %s: want a redirect, got %d", u, res.StatusCode)
		}
		return res
	}
	begin := a.url + "/api/oidc/login"
	if start != "" {
		begin += "?" + start
	}
	startRes := get(begin, "")
	var flow []string
	for _, c := range startRes.Cookies() {
		// The prefix, so a publisher's page can plant none; a browser takes it only with these.
		if !strings.HasPrefix(c.Name, "__Host-Http-") || c.Path != "/" || !c.Secure || !c.HttpOnly {
			a.t.Fatalf("a sign-in cookie: %+v", c)
		}
		if c.MaxAge >= 0 {
			flow = append(flow, c.Name+"="+c.Value)
		}
	}
	back := get(startRes.Header.Get("Location"), "")
	// The provider sends the browser to GUILDHALL_URL; here that is the test server.
	cb, _ := url.Parse(back.Header.Get("Location"))
	if cb.Host != "guildhall.example.com" || cb.Path != "/api/oidc/callback" {
		a.t.Fatalf("callback URL: %s", cb)
	}
	end := get(a.url+cb.RequestURI(), strings.Join(flow, "; "))
	to, _ := url.Parse(end.Header.Get("Location"))
	for _, c := range end.Cookies() {
		if c.Name == "__Host-Http-guildhall_session" && c.Value != "" {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				a.t.Fatalf("cookie flags: %+v", c)
			}
			return to, "__Host-Http-guildhall_session=" + c.Value
		}
	}
	return to, ""
}

func TestSSOComesBackOnlyToAPageOfThisSite(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	a.adminCookie()
	page := "/courses/basics/final?v=3#au-2"
	to, cookie := a.ssoFrom(idp, map[string]any{"email": "pat@example.com"}, url.Values{"next": {page}}.Encode())
	if cookie == "" || to.Path != "/login" || to.Query().Get("next") != page {
		t.Fatalf("from a page: sent to %s, cookie %q", to, cookie)
	}
	for _, bad := range []string{"//evil.example/x", "/\\evil.example", "https://evil.example/", "javascript:alert(1)", "/login?next=/x", "/home", ""} {
		to, cookie := a.ssoFrom(idp, map[string]any{"email": "pat@example.com"}, url.Values{"next": {bad}}.Encode())
		if cookie == "" || to.String() != "/" {
			t.Fatalf("next %q: sent to %s", bad, to)
		}
	}
	// A refused sign-in still says why, and keeps no page.
	to, _ = a.ssoFrom(idp, map[string]any{"email": "eve@elsewhere.com"}, url.Values{"next": {page}}.Encode())
	if to.Path != "/login" || to.Query().Get("sso_error") != "not-allowed" || to.Query().Has("next") {
		t.Fatalf("refused: sent to %s", to)
	}
}

func TestLoginOffersSSOOnlyWhenOIDCIsSet(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if r := a.do("GET", "/api/setup", nil); r.body["sso"] != false {
		t.Fatalf("setup status without OIDC: %v", r.body)
	}
	if r := a.do("GET", "/api/oidc/login", nil); r.status != 404 {
		t.Fatalf("SSO without OIDC: want 404, got %d", r.status)
	}

	a, _ = newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	if r := a.do("GET", "/api/setup", nil); r.body["sso"] != true {
		t.Fatalf("setup status with OIDC: %v", r.body)
	}
	a.adminCookie() // local login keeps working
}

func TestFirstSSOSignInCreatesATraineeOnlyInTheAllowedDomain(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()

	to, cookie := a.sso(idp, map[string]any{"email": "Pat@Example.com", "email_verified": true})
	if to.Path != "/" || cookie == "" {
		t.Fatalf("sign-in: sent to %s, cookie %q", to, cookie)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status != 200 || r.body["email"] != "pat@example.com" ||
		r.body["isAdmin"] != false || r.body["isInstructor"] != false {
		t.Fatalf("me: %d %v", r.status, r.body)
	}
	// The second sign-in finds the same account.
	if _, cookie := a.sso(idp, map[string]any{"email": "pat@example.com"}); cookie == "" {
		t.Fatal("second sign-in failed")
	}
	if n := len(a.people(admin)); n != 2 {
		t.Fatalf("people: want the Admin and Pat, got %d", n)
	}

	to, cookie = a.sso(idp, map[string]any{"email": "eve@elsewhere.com", "email_verified": true})
	if cookie != "" || to.Path != "/login" || to.Query().Get("sso_error") != "not-allowed" {
		t.Fatalf("outside the domain: sent to %s, cookie %q", to, cookie)
	}
	// A claim that the address's domain is the organization's does not prove this person controls the address.
	for _, v := range []any{false, nil} {
		if to, cookie := a.sso(idp, map[string]any{"email": "sam@example.com", "email_verified": v, "xms_edov": true}); cookie != "" || to.Query().Get("sso_error") != "unverified" {
			t.Fatalf("email_verified %v with a domain claim: sent to %s, cookie %q", v, to, cookie)
		}
	}
	// An address the provider does not say is verified is refused: it could be someone else's.
	for _, v := range []any{false, nil} {
		if to, cookie := a.sso(idp, map[string]any{"email": adminEmail, "email_verified": v}); cookie != "" || to.Query().Get("sso_error") != "unverified" {
			t.Fatalf("email_verified %v: sent to %s, cookie %q", v, to, cookie)
		}
	}
	if n := len(a.people(admin)); n != 2 {
		t.Fatalf("people after refused sign-ins: %d", n)
	}
	if got := a.auditActions(); !strings.Contains(strings.Join(got, " "), "login.oidc") {
		t.Fatalf("audit lines: %v", got)
	}
}

func TestAdminGroupGrantsAdminUntilThePersonLeavesIt(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedGroup: "guildhall-users", AdminGroup: "guildhall-admins"})
	admin := a.adminCookie()
	me := func(cookie string) map[string]any {
		t.Helper()
		if cookie == "" {
			t.Fatal("sign-in failed")
		}
		return a.do("GET", "/api/me", nil, "Cookie", cookie).body
	}

	// The Admin group alone creates no account.
	if _, c := a.sso(idp, map[string]any{"email": "boss@corp.test", "groups": []string{"guildhall-admins"}}); c != "" {
		t.Fatal("the Admin group alone created an account")
	}
	// It grants Admin to someone allowed an account.
	_, c := a.sso(idp, map[string]any{"email": "boss@corp.test", "groups": []string{"guildhall-users", "guildhall-admins"}})
	if me(c)["isAdmin"] != true {
		t.Fatalf("Admin group member: %v", me(c))
	}
	if l := a.logLines("audit"); l[len(l)-1]["created"] != true || l[len(l)-1]["admin_changed"] != true {
		t.Fatalf("audit of a new Admin: %v", l[len(l)-1])
	}
	// Leaving the group removes Admin at the next sign-in.
	_, c = a.sso(idp, map[string]any{"email": "boss@corp.test", "groups": []string{"guildhall-users"}})
	if m := me(c); m["isAdmin"] != false || m["isInstructor"] != false {
		t.Fatalf("after leaving the Admin group: %v", m)
	}
	// No domain is allowed here, only the group.
	if _, c := a.sso(idp, map[string]any{"email": "temp@corp.test", "groups": []string{"other"}}); c != "" {
		t.Fatal("a person outside the allowed group signed in")
	}

	// Roles granted on the People page are Guildhall's: OIDC neither removes them nor grants Instructor.
	_, c = a.sso(idp, map[string]any{"email": "lee@corp.test", "groups": []string{"guildhall-users"}})
	me(c)
	id := a.personID(admin, "lee@corp.test")
	if p := a.person(admin, id); p["invited"] != false {
		t.Fatalf("an OIDC person is not invited: %v", p)
	}
	if r := a.do("POST", "/api/people/"+toS(id), map[string]any{"isAdmin": true, "isInstructor": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("grant roles to an OIDC person: %d %v", r.status, r.body)
	}
	_, c = a.sso(idp, map[string]any{"email": "lee@corp.test", "groups": []string{"guildhall-users"}})
	if m := me(c); m["isAdmin"] != true || m["isInstructor"] != true {
		t.Fatalf("People-page roles after an OIDC sign-in: %v", m)
	}
	// The first Admin, made locally and linked on purpose, keeps Admin when signing in through OIDC outside the Admin group.
	a.ssoLink(admin, a.personID(admin, adminEmail), true)
	_, c = a.sso(idp, map[string]any{"email": adminEmail, "groups": []string{"guildhall-users"}})
	if me(c)["isAdmin"] != true {
		t.Fatal("the local Admin lost Admin")
	}
}

func TestDisabledPersonCannotSignInThroughOIDC(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	if _, c := a.sso(idp, map[string]any{"email": "pat@example.com"}); c == "" {
		t.Fatal("sign-in failed")
	}
	id := a.personID(admin, "pat@example.com")
	if r := a.do("POST", "/api/people/"+toS(id), map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("disable: %d %v", r.status, r.body)
	}
	to, c := a.sso(idp, map[string]any{"email": "pat@example.com"})
	if c != "" || to.Query().Get("sso_error") != "disabled" {
		t.Fatalf("disabled sign-in: sent to %s, cookie %q", to, c)
	}
}

func TestSSOCallbackNeedsTheFlowThatStartedIt(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	idp.SignIn(map[string]any{"email": "pat@example.com"})
	// A callback with no flow cookie, as from a link someone else made, signs nobody in.
	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).
		Get(a.url + "/api/oidc/callback?code=x&state=y")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	to, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != 302 || to.Path != "/login" || to.Query().Get("sso_error") == "" {
		t.Fatalf("callback without a flow: %d %s", res.StatusCode, to)
	}
	for _, c := range res.Cookies() {
		if c.Name == "__Host-Http-guildhall_session" && c.Value != "" {
			t.Fatal("session set")
		}
	}
}

func toS(id any) string { return fmt.Sprint(id) }

func TestSSOWaitsForSetup(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AdminGroup: "guildhall-admins"})
	if to, c := a.sso(idp, map[string]any{"email": "boss@example.com", "groups": []string{"guildhall-admins"}}); c != "" || to.Path != "/login" {
		t.Fatalf("SSO before setup: sent to %s, cookie %q", to, c)
	}
	if r := a.do("GET", "/api/setup", nil); r.body["needed"] != true {
		t.Fatalf("setup closed by an SSO sign-in: %v", r.body)
	}
	if e := find(t, a.auditEvents(a.adminCookie(), nil), "login.oidc_refused", "", "sso"); e["outcome"] != "denied" {
		t.Fatalf("the refusal's event: %v", e)
	}
}

func TestTheAllowedGroupLimitsOnlyNewAccounts(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedGroup: "guildhall-users"})
	admin := a.adminCookie()
	a.ssoLink(admin, a.personID(admin, adminEmail), true)
	if _, c := a.sso(idp, map[string]any{"email": adminEmail, "groups": []string{"other"}}); c == "" {
		t.Fatal("an existing account outside the allowed group was refused")
	}
}

func TestWithNoAllowedGroupOrDomainOnlyExistingAccountsUseSSO(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{})
	admin := a.adminCookie()
	if r := a.do("GET", "/api/setup", nil); r.body["sso"] != true {
		t.Fatalf("setup status: %v", r.body)
	}
	if to, c := a.sso(idp, map[string]any{"email": "stranger@example.com"}); c != "" || to.Query().Get("sso_error") != "not-allowed" {
		t.Fatalf("a stranger: sent to %s, cookie %q", to, c)
	}
	// An invited person signs in through SSO instead of setting a password, and the invite ends.
	if r := a.invite(admin, "pat@example.com"); r.status != 201 {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}
	_, c := a.sso(idp, map[string]any{"email": "pat@example.com"})
	if r := a.do("GET", "/api/me", nil, "Cookie", c); c == "" || r.body["isAdmin"] != false {
		t.Fatalf("invited person: cookie %q, me %v", c, r.body)
	}
	if p := a.person(admin, a.personID(admin, "pat@example.com")); p["invited"] != false {
		t.Fatalf("invite still open after SSO: %v", p)
	}
	if n := len(a.people(admin)); n != 2 {
		t.Fatalf("people: want the Admin and Pat, got %d", n)
	}
}

// ssoLink opens or closes the person's single sign-on link, as an Admin does on the People page.
func (a *app) ssoLink(cookie string, id any, open bool) resp {
	a.t.Helper()
	return a.do("POST", "/api/people/"+toS(id)+"/sso-link", map[string]any{"open": open}, "Cookie", cookie)
}

func (a *app) signedInAs(cookie string) string {
	a.t.Helper()
	if cookie == "" {
		a.t.Fatal("sign-in failed")
	}
	r := a.do("GET", "/api/me", nil, "Cookie", cookie)
	if r.status != 200 {
		a.t.Fatalf("me: %d %v", r.status, r.body)
	}
	return r.body["email"].(string)
}

func refused(t *testing.T, to *url.URL, cookie, code string) {
	t.Helper()
	if cookie != "" || to.Path != "/login" || to.Query().Get("sso_error") != code {
		t.Fatalf("want refused with %q: sent to %s, cookie %q", code, to, cookie)
	}
}

// OIDC Core 5.7: only issuer and subject identify a person; an email can change hands.
func TestAnEmailGivenToSomeoneElseAtTheProviderDoesNotOpenTheOldAccount(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	_, c := a.sso(idp, map[string]any{"email": "pat@example.com"})
	a.signedInAs(c)

	to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": "someone-new"})
	refused(t, to, c, "not-linked")
	if n := len(a.people(admin)); n != 2 {
		t.Fatalf("people: want the Admin and Pat, got %d", n)
	}
	// Pat's own subject still signs Pat in.
	if _, c := a.sso(idp, map[string]any{"email": "pat@example.com"}); a.signedInAs(c) != "pat@example.com" {
		t.Fatal("Pat signed in as someone else")
	}
}

func TestAChangedEmailAtTheProviderSignsInTheSamePerson(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	a.sso(idp, map[string]any{"email": "kim@example.com"})
	a.sso(idp, map[string]any{"email": "pat@example.com"})
	// Pat's address changes, even to Kim's: the subject still says Pat, and no account moves.
	for _, email := range []string{"pat.new@example.com", "kim@example.com"} {
		if _, c := a.sso(idp, map[string]any{"email": email, "sub": "sub-pat@example.com"}); a.signedInAs(c) != "pat@example.com" {
			t.Fatalf("with email %s signed in as someone else", email)
		}
	}
	// A provider that sends no email for a linked person still signs them in by subject.
	if _, c := a.sso(idp, map[string]any{"email": nil, "email_verified": nil, "sub": "sub-pat@example.com"}); a.signedInAs(c) != "pat@example.com" {
		t.Fatal("no email: signed in as someone else")
	}
	if n := len(a.people(admin)); n != 3 {
		t.Fatalf("people: want the Admin, Kim and Pat, got %d", n)
	}
}

func TestAnAccountMadeBeforeSSOLinksOnlyWhenAnAdminAllowsIt(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	adminID := a.personID(admin, adminEmail)
	// The provider vouches for the email, but the account has a password and never chose this sign-in.
	to, c := a.sso(idp, map[string]any{"email": adminEmail})
	refused(t, to, c, "not-linked")
	if p := a.person(admin, adminID); p["ssoLinked"] != false || p["ssoLinkOpen"] != false {
		t.Fatalf("before the link: %v", p)
	}

	// Only an Admin opens a link.
	if r := a.invite(admin, "ina@example.com"); r.status != 201 {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}
	_, ic := a.sso(idp, map[string]any{"email": "ina@example.com"})
	inaID := a.personID(admin, "ina@example.com")
	if r := a.do("POST", "/api/people/"+toS(inaID), map[string]any{"isInstructor": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("make Instructor: %d %v", r.status, r.body)
	}
	if r := a.ssoLink(ic, adminID, true); r.status != 403 {
		t.Fatalf("an Instructor opened a link: %d %v", r.status, r.body)
	}
	if r := a.ssoLink(admin, 999999, true); r.status != 404 {
		t.Fatalf("link for nobody: %d %v", r.status, r.body)
	}

	if r := a.ssoLink(admin, adminID, true); r.status != 200 || r.body["ssoLinkOpen"] != true || r.body["ssoLinked"] != false {
		t.Fatalf("open the link: %d %v", r.status, r.body)
	}
	if l := a.logLines("audit"); l[len(l)-1]["action"] != "person.sso_link" || l[len(l)-1]["open"] != true {
		t.Fatalf("audit of the link: %v", l[len(l)-1])
	}
	// An unverified email does not use the open link.
	to, c = a.sso(idp, map[string]any{"email": adminEmail, "email_verified": false})
	refused(t, to, c, "unverified")
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": adminEmail})) != adminEmail {
		t.Fatal("the open link did not sign the Admin in")
	}
	if p := a.person(admin, adminID); p["ssoLinked"] != true || p["ssoLinkOpen"] != false || p["isAdmin"] != true {
		t.Fatalf("after linking: %v", p)
	}
	// The link was used once: another subject with the same email stays out.
	to, c = a.sso(idp, map[string]any{"email": adminEmail, "sub": "another"})
	refused(t, to, c, "not-linked")
	// Local login still works beside it.
	if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass}); r.status != 200 {
		t.Fatalf("local login after linking: %d %v", r.status, r.body)
	}

	// A link closed before use admits nobody.
	a.ssoLink(admin, adminID, true)
	if r := a.ssoLink(admin, adminID, false); r.status != 200 || r.body["ssoLinkOpen"] != false || r.body["ssoLinked"] != true {
		t.Fatalf("close the link: %d %v", r.status, r.body)
	}
	to, c = a.sso(idp, map[string]any{"email": adminEmail, "sub": "another"})
	refused(t, to, c, "not-linked")
}

func TestSwitchingTheIssuerNeedsEachPersonLinkedAgain(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	patID := a.personID(admin, "pat@example.com")
	// An Admin allows a relink under this provider, and it is not used before the switch.
	a.ssoLink(admin, patID, true)

	// The organization moves to another provider; the subject there is the same string, but another issuer's.
	idp2 := fakeoidc.New(t)
	cfg := *a.oidc
	cfg.Issuer = idp2.URL
	a.oidc = &cfg
	a.start()
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		t.Fatalf("login after restart: %d %v", r.status, r.body)
	}
	admin = "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	// The link allowed under the old provider does not admit the new one, and shows closed; Pat's identity there no
	// longer signs in, so Pat does not show linked either.
	if p := a.person(admin, patID); p["ssoLinkOpen"] != false || p["ssoLinked"] != false {
		t.Fatalf("Pat after the switch: %v", p)
	}
	to, c := a.sso(idp2, map[string]any{"email": "pat@example.com"})
	refused(t, to, c, "not-linked")
	if n := len(a.people(admin)); n != 2 {
		t.Fatalf("people after the refused sign-in: %d", n)
	}
	a.ssoLink(admin, patID, true)
	if a.signedInAs(a.ssoCookie(idp2, map[string]any{"email": "pat@example.com"})) != "pat@example.com" {
		t.Fatal("the relinked person signed in as someone else")
	}
	if p := a.person(admin, patID); p["ssoLinked"] != true || p["ssoLinkOpen"] != false {
		t.Fatalf("after relinking: %v", p)
	}
}

func TestAnInviteLinksOnlyThePersonWhoseEmailItNames(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{})
	admin := a.adminCookie()
	for _, e := range []string{"kim@example.com", "pat@example.com"} {
		if r := a.invite(admin, e); r.status != 201 {
			t.Fatalf("invite: %d %v", r.status, r.body)
		}
	}
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "kim@example.com"}))
	// Kim's provider email becomes Pat's while Pat's invite is open: Kim stays Kim and Pat's invite stays Pat's.
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com", "sub": "sub-kim@example.com"})) != "kim@example.com" {
		t.Fatal("Kim took Pat's invite")
	}
	patID := a.personID(admin, "pat@example.com")
	if p := a.person(admin, patID); p["invited"] != true || p["ssoLinked"] != false {
		t.Fatalf("Pat after Kim's sign-in: %v", p)
	}
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"})) != "pat@example.com" {
		t.Fatal("Pat's own sign-in failed")
	}
	if p := a.person(admin, patID); p["invited"] != false || p["ssoLinked"] != true {
		t.Fatalf("Pat after the invite was used: %v", p)
	}
	// An invite cannot be sent again to take over a linked account.
	if r := a.invite(admin, "pat@example.com"); r.body["state"] != "account" || r.body["url"] != nil {
		t.Fatalf("re-invite a linked person: %d %v", r.status, r.body)
	}
	if n := len(a.people(admin)); n != 3 {
		t.Fatalf("people: %d", n)
	}
}

func TestADisabledPersonStaysOutEvenWithAnOpenLink(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	id := a.personID(admin, "pat@example.com")
	a.do("POST", "/api/people/"+toS(id), map[string]any{"disabled": true}, "Cookie", admin)
	a.ssoLink(admin, id, true)
	for _, sub := range []string{"sub-pat@example.com", "other"} {
		to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": sub})
		refused(t, to, c, "disabled")
	}
}

func TestSignInWithoutTheNeededClaimsIsRefused(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": nil})
	refused(t, to, c, "missing")
	to, c = a.sso(idp, map[string]any{"email": nil, "sub": "someone"})
	refused(t, to, c, "missing")
	if n := len(a.people(admin)); n != 1 {
		t.Fatalf("people: %d", n)
	}
}

// ssoCookie signs in and returns the session cookie, or "" when refused.
func (a *app) ssoCookie(idp *fakeoidc.Server, claims map[string]any) string {
	a.t.Helper()
	_, c := a.sso(idp, claims)
	return c
}

// An account with no link to a single sign-on identity is never linked by its email: the recovery Admin signs in with
// their password and allows each link, and the roles granted before stay.
func TestTheLocalAdminAllowsEachLinkOfAnUnlinkedAccount(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com", AdminGroup: "guildhall-admins"})
	admin := a.adminCookie()
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	if r := a.do("POST", "/api/people/"+toS(a.personID(admin, "pat@example.com")), map[string]any{"isAdmin": true}, "Cookie", admin); r.status != 200 {
		t.Fatalf("make Pat Admin: %d %v", r.status, r.body)
	}
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "boss@example.com", "groups": []string{"guildhall-admins"}}))
	if r := a.invite(admin, "ina@example.com"); r.status != 201 {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}

	a.sql("UPDATE people SET oidc_issuer = NULL, oidc_subject = NULL")
	r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	if r.status != 200 {
		t.Fatalf("local Admin login: %d %v", r.status, r.body)
	}
	admin = "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	patID := a.personID(admin, "pat@example.com")
	if p := a.person(admin, patID); p["ssoLinked"] != false || p["ssoLinkOpen"] != false {
		t.Fatalf("Pat, no longer linked: %v", p)
	}
	// Whoever holds Pat's address at the provider now, Pat or not, is refused until an Admin decides.
	for _, sub := range []string{"someone-else", "sub-pat@example.com"} {
		to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": sub})
		refused(t, to, c, "not-linked")
	}
	if r := a.ssoLink(admin, patID, true); r.status != 200 {
		t.Fatalf("allow Pat's link: %d %v", r.status, r.body)
	}
	_, c := a.sso(idp, map[string]any{"email": "pat@example.com"})
	if m := a.do("GET", "/api/me", nil, "Cookie", c).body; c == "" || m["email"] != "pat@example.com" || m["isAdmin"] != true {
		t.Fatalf("Pat after the allowed link: %v", m)
	}
	if p := a.person(admin, patID); p["ssoLinked"] != true || p["ssoLinkOpen"] != false {
		t.Fatalf("Pat after the first sign-in: %v", p)
	}
	to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": "someone-else"})
	refused(t, to, c, "not-linked")
	// The Admin group still grants and removes its own Admin.
	a.ssoLink(admin, a.personID(admin, "boss@example.com"), true)
	_, c = a.sso(idp, map[string]any{"email": "boss@example.com"})
	if m := a.do("GET", "/api/me", nil, "Cookie", c).body; c == "" || m["isAdmin"] != false {
		t.Fatalf("group Admin after leaving the group: %v", m)
	}
	// The invite still links the invited person; the password account waits for an Admin.
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "ina@example.com"})) != "ina@example.com" {
		t.Fatal("the invited person could not sign in")
	}
	to, c = a.sso(idp, map[string]any{"email": adminEmail})
	refused(t, to, c, "not-linked")
}

func TestAnSSOLinkNeedsSingleSignOnSetUp(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	if r := a.ssoLink(admin, a.personID(admin, adminEmail), true); r.status != 404 {
		t.Fatalf("open a link without OIDC: %d %v", r.status, r.body)
	}
}

func TestAnExpiredInviteDoesNotLinkASignIn(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{})
	admin := a.adminCookie()
	if r := a.invite(admin, "pat@example.com"); r.status != 201 {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}
	// Seven days pass; the clock is the database's.
	a.sql("UPDATE people SET invite_expires_at = $1 WHERE email = 'pat@example.com'", db.At(time.Now().Add(-time.Minute)))
	to, c := a.sso(idp, map[string]any{"email": "pat@example.com"})
	refused(t, to, c, "not-linked")
	// A fresh invite links them.
	if r := a.invite(admin, "pat@example.com"); r.status != 201 {
		t.Fatalf("invite again: %d %v", r.status, r.body)
	}
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"})) != "pat@example.com" {
		t.Fatal("the fresh invite did not link Pat")
	}
}

// Whoever used an invite's link holds a password to the account. Once the person it names links their own identity, that
// password, its logins, its reset link and its API keys are worth nothing.
func TestLinkingAnIdentityEndsThePasswordOfTheInvite(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	teacher := a.addPerson("teacher@example.com", false, true)
	_, token, _ := strings.Cut(a.must(201, a.invite(teacher, "pat@example.com"))["url"].(string), "#")
	const pass = "a password of the inviter"
	r := a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": pass})
	held := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value
	id := a.personID(admin, "pat@example.com")
	if p := a.person(admin, id); p["invitedBy"] != "teacher@example.com" {
		t.Fatalf("People does not say who invited Pat: %v", p)
	}
	a.must(200, a.do("POST", "/api/people/"+toS(id), map[string]any{"isAuthor": true}, "Cookie", admin))
	key := a.key(held)
	reset := a.must(201, a.do("POST", "/api/people/"+toS(id)+"/reset-link", nil, "Cookie", admin))["url"].(string)

	a.ssoLink(admin, id, true)
	pat := a.ssoCookie(idp, map[string]any{"email": "pat@example.com"})
	if a.signedInAs(pat) != "pat@example.com" {
		t.Fatal("Pat's own identity did not link")
	}
	if a.stillIn(held) || a.do("GET", "/api/me", nil, "Authorization", "Bearer "+key).status != 401 {
		t.Fatal("a login or key made with the invite's password still works")
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "pat@example.com", "password": pass}); r.status != 401 {
		t.Fatalf("the invite's password still signs in: %d", r.status)
	}
	_, token, _ = strings.Cut(reset, "#")
	if r := a.do("POST", "/api/reset/accept", map[string]string{"token": token, "password": pass}); r.status != 403 {
		t.Fatalf("the reset link from before still works: %d %v", r.status, r.body)
	}
	if r := a.do("POST", "/api/people/"+toS(id)+"/reset-link", nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("a link past the identity provider: %d %v", r.status, r.body)
	}
	// Pat's next sign-in with the same identity ends nothing.
	key = a.must(201, a.do("POST", "/api/me/keys", map[string]any{"name": "agent", "days": 90}, "Cookie", pat))["key"].(string)
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	if !a.stillIn(pat) || a.do("GET", "/api/me", nil, "Authorization", "Bearer "+key).status != 200 {
		t.Fatal("signing in again ended Pat's own login or key")
	}
	// A key follows Pat's access at the provider: it stops 30 days after the last sign-in there, and goes on after the next.
	a.later(31 * 24 * time.Hour)
	if s := a.do("GET", "/api/me", nil, "Authorization", "Bearer "+key).status; s != 401 {
		t.Fatalf("the key 31 days after the last single sign-on: %d", s)
	}
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	if s := a.do("GET", "/api/me", nil, "Authorization", "Bearer "+key).status; s != 200 {
		t.Fatalf("the key after the next single sign-on: %d", s)
	}
}

// An invite lets a first single sign-on in only while whoever made it may still invite.
func TestAnInviteOfADemotedInstructorLetsNoSignOnIn(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{})
	admin := a.adminCookie()
	ina := a.addPerson("ina@example.com", false, true)
	a.must(201, a.invite(ina, "pat@example.com"))
	a.must(200, a.do("POST", "/api/people/"+toS(a.personID(admin, "ina@example.com")), map[string]any{"isInstructor": false}, "Cookie", admin))
	if to, _ := a.sso(idp, map[string]any{"email": "pat@example.com"}); to.Query().Get("sso_error") == "" {
		t.Fatalf("the invited person got in: %s", to)
	}
	a.must(201, a.invite(admin, "pat@example.com"))
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"})) != "pat@example.com" {
		t.Fatal("the Admin's invite let nobody in")
	}
}

// The linked identity signing in as usual leaves an Admin's allowed replacement waiting for its new identity.
func TestTheOldIdentitySigningInKeepsAnAllowedReplacement(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	patID := a.personID(admin, "pat@example.com")
	a.ssoLink(admin, patID, true)
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": nil, "email_verified": nil, "sub": "sub-pat@example.com"})) != "pat@example.com" {
		t.Fatal("the old identity signed in as someone else")
	}
	if p := a.person(admin, patID); p["ssoLinkOpen"] != true {
		t.Fatalf("the allowed replacement after the old identity signed in: %v", p)
	}
	// A domain claim alone does not use it either.
	to, c := a.sso(idp, map[string]any{"email": "pat@example.com", "sub": "pat-new", "email_verified": false, "xms_edov": true})
	refused(t, to, c, "unverified")
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com", "sub": "pat-new"})) != "pat@example.com" {
		t.Fatal("the replacement did not link")
	}
	to, c = a.sso(idp, map[string]any{"email": "pat@example.com"})
	refused(t, to, c, "not-linked")
	if p := a.person(admin, patID); p["ssoLinked"] != true || p["ssoLinkOpen"] != false {
		t.Fatalf("after the replacement: %v", p)
	}
}

// A callback that found its subject linked, then lost the race: a verified replacement linked a new identity and an
// Admin allowed another replacement before its write. HTTP cannot pause a callback between its lookup and its write,
// so the test makes that write itself, as the stale callback would, with no verified email.
func TestAStaleSignInCannotTakeBackAReplacedAccount(t *testing.T) {
	t.Parallel()
	a, idp := newOIDCApp(t, identity.OIDCConfig{AllowedDomain: "example.com"})
	admin := a.adminCookie()
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com"}))
	patID := a.personID(admin, "pat@example.com")
	a.ssoLink(admin, patID, true)
	a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com", "sub": "pat-new"}))
	a.ssoLink(admin, patID, true)

	_, err := db.New(a.pool).OIDCSignIn(context.Background(), db.OIDCSignInParams{ID: int64(patID.(float64)),
		Issuer: sql.NullString{String: idp.URL, Valid: true}, Subject: sql.NullString{String: "sub-pat@example.com", Valid: true}})
	if err != sql.ErrNoRows {
		t.Fatalf("the stale sign-in's write: %v", err)
	}
	if p := a.person(admin, patID); p["ssoLinked"] != true || p["ssoLinkOpen"] != true {
		t.Fatalf("Pat after the stale write: %v", p)
	}
	if a.signedInAs(a.ssoCookie(idp, map[string]any{"email": "pat@example.com", "sub": "pat-new"})) != "pat@example.com" {
		t.Fatal("the replacement no longer signs in")
	}
	if p := a.person(admin, patID); p["ssoLinkOpen"] != true {
		t.Fatalf("the allowance after the replacement signed in again: %v", p)
	}
}
