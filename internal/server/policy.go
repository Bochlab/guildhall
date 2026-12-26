package server

import (
	"net/http"
	"net/url"
	"strings"
)

// appPolicy is the CSP of Guildhall's own pages and API: only Guildhall's own scripts, fonts, images, media and
// connections (its API, event streams and console sockets are all on its origin, which 'self' covers for ws: and wss:
// too), styles inline as the UI's components set them, no plugin, no worker, no frame in or of it. Publisher content
// never plays on this origin.
const appPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"media-src 'self' blob:; font-src 'self'; connect-src 'self'; frame-src 'none'; worker-src 'none'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// consolePolicy is appPolicy for the page of a Workstation's screen, which may also compile WebAssembly: the remote desktop
// client is made of it. It lets no text run as a script ('unsafe-eval' would), and holds for that page's own load only, so
// every way to it opens a tab.
var consolePolicy = strings.Replace(appPolicy, "script-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", 1)

// strictTransport is a month, renewed by each visit. It holds for every port of the host name, so a longer one, or one for
// the names below it, would reach into what else runs there; for an IP address a browser takes none.
const strictTransport = "max-age=2592000"

// withAppPolicy sends the app's policy on every answer of Guildhall's origin: its CSP, no framing, no referrer to
// another origin, no MIME sniffing, no loading into another origin's page (the publisher site's), and no
// cache for an API answer. A browser that came over HTTPS, with a certificate it trusts, comes back over nothing else
// (strictTransport). It sends no Cross-Origin-Opener-Policy: the publisher site's own keeps a package from holding a
// window of Guildhall's, and one here would tell another LMS that a unit it opened in a window is closed.
// A route that sets its own CSP or Cache-Control (a sandboxed download, an immutable file) keeps it, as it sets them after these.
func withAppPolicy(https bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", appPolicy)
		if strings.HasPrefix(r.URL.Path, "/console/") {
			h.Set("Content-Security-Policy", consolePolicy)
		}
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if https {
			h.Set("Strict-Transport-Security", strictTransport)
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// withSocketOrigin refuses a socket opened on Guildhall from another site's page, before any route or upstream sees it.
// A browser sends the page's Origin with every WebSocket upgrade, and the CSRF check passes a GET: Guildhall's own pages
// are on public (GUILDHALL_URL), or, with its scheme, on the host the request names, as a proxy that keeps Host serves
// them; the whole origin is compared, scheme, host and port. An upgrade with no Origin is no browser's and keeps every
// other check of its route.
func withSocketOrigin(public string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); r.Header.Get("Upgrade") != "" && o != "" && o != public {
			if u, err := url.Parse(public); err != nil || o != u.Scheme+"://"+r.Host {
				fail(w, http.StatusForbidden, "cross-origin socket refused")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
