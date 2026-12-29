package server

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Bochlab/guildhall/internal/identity"
)

// flowCookie holds the state, nonce, and PKCE verifier while the browser is at the provider. Its
// prefix keeps a publisher's package from planting one, and so from signing the person in as another, in the browsers
// that know it (sessionCookie).
const flowCookie = "__Host-Http-guildhall_oidc"

func setFlowCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}) // Lax: the provider's redirect back is a top-level GET
}

// nextCookie holds the page asked for while signed out, for the sign-in to come back to. Its prefix, as flowCookie's,
// needs the path to be /.
const nextCookie = "__Host-Http-guildhall_next"

// plainPage is a page not worth coming back to: the root, the login, setup or Home.
var plainPage = regexp.MustCompile(`^/(login|home|setup)?([?#]|$)`)

// localNext is where a sign-in may come back to: only a path on this site (the same rule as the UI's returnTo), never
// another origin, and never a plain page. A browser drops a tab or line break from an address, so one that holds any is none. Anything else is no return at all.
func localNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
		strings.ContainsFunc(next, unicode.IsControl) || plainPage.MatchString(next) {
		return ""
	}
	return next
}

// ssoStart sends the browser to the OIDC provider, keeping the page asked for (next) to come back to.
func (s *Server) ssoStart(w http.ResponseWriter, r *http.Request) {
	to, flow, err := s.id.SSOStart(r.Context())
	if errors.Is(err, identity.ErrNoOIDC) {
		fail(w, http.StatusNotFound, err.Error())
		return
	} else if err != nil {
		s.log.Error("single sign-on failed", "request", requestID(r), "err", diagnosticKind(err))
		loginError(w, r, "failed")
		return
	}
	setFlowCookie(w, flow, int((10 * time.Minute).Seconds()))
	next, age := localNext(r.URL.Query().Get("next")), int((10 * time.Minute).Seconds())
	if next == "" {
		age = -1 // no page to come back to: forget any an earlier start kept
	}
	http.SetCookie(w, &http.Cookie{Name: nextCookie, Value: url.QueryEscape(next), Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, to, http.StatusFound)
}

// ssoFinish is where the provider sends the browser back. It signs the person in and opens the app,
// or returns to the login with the reason.
func (s *Server) ssoFinish(w http.ResponseWriter, r *http.Request) {
	flow := ""
	if c, err := r.Cookie(flowCookie); err == nil {
		flow = c.Value
	}
	setFlowCookie(w, "", -1)
	next := ""
	if c, err := r.Cookie(nextCookie); err == nil {
		next, _ = url.QueryUnescape(c.Value)
		next = localNext(next)
	}
	http.SetCookie(w, &http.Cookie{Name: nextCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		s.log.Warn("single sign-on refused by the provider", "request", requestID(r))
		s.audit(r, "login.oidc_refused", "", "reason", "provider")
		loginError(w, r, "failed")
		return
	}
	token, p, was, err := s.id.SSOFinish(r.Context(), flow, q.Get("state"), q.Get("code"))
	switch {
	case errors.Is(err, identity.ErrNoOIDC):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, identity.ErrNotAllowed):
		s.audit(r, "login.oidc_refused", "", "reason", "not-allowed")
		loginError(w, r, "not-allowed")
	case errors.Is(err, identity.ErrUnverified):
		s.audit(r, "login.oidc_refused", "", "reason", "unverified")
		loginError(w, r, "unverified")
	case errors.Is(err, identity.ErrNotLinked):
		s.log.Warn("single sign-on refused: the account is not linked to this identity")
		s.audit(r, "login.oidc_refused", "", "reason", "not-linked")
		loginError(w, r, "not-linked")
	case errors.Is(err, identity.ErrNoClaims):
		s.log.Warn("single sign-on refused: the provider sent no subject or email")
		s.audit(r, "login.oidc_refused", "", "reason", "missing")
		loginError(w, r, "missing")
	case errors.Is(err, identity.ErrDisabled):
		s.audit(r, "login.oidc_refused", "", "reason", "disabled")
		loginError(w, r, "disabled")
	case errors.Is(err, identity.ErrSetupNeeded):
		s.audit(r, "login.oidc_refused", "", "reason", "setup-needed")
		loginError(w, r, "failed") // expected, so not logged as an error
	case err != nil:
		s.log.Error("single sign-on failed", "request", requestID(r), "err", diagnosticKind(err))
		s.audit(r, "login.oidc_refused", "", "reason", "failed")
		loginError(w, r, "failed")
	default:
		setCookie(w, token, int(identity.SessionTTL/time.Second))
		// One line for the sign-in and what it changed: a new account, a new link, or Admin granted or removed by the group.
		linked := was != nil && (was.OidcIssuer != p.OidcIssuer || was.OidcSubject != p.OidcSubject)
		s.audit(r, "login.oidc", p.Email, "created", was == nil, "linked", linked, "admin", p.IsAdmin, "admin_changed", was == nil && p.IsAdmin || was != nil && was.IsAdmin != p.IsAdmin)
		// Back through the app's login route, which opens the page asked for without launching anything on its own.
		if next != "" {
			http.Redirect(w, r, "/login?"+url.Values{"next": {next}}.Encode(), http.StatusFound)
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
	}
}

// loginError returns to the login with a reason code; the UI words it, so a crafted link cannot put text there.
func loginError(w http.ResponseWriter, r *http.Request, code string) {
	http.Redirect(w, r, "/login?"+url.Values{"sso_error": {code}}.Encode(), http.StatusFound)
}
