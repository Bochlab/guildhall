// Package hosting is the publisher site: the separate origin a publisher's cmi5 package plays from, never Guildhall's own.
// A package runs its own scripts, and a browser keeps one origin's scripts from another's pages, answers and storage
// (docs/architecture.md, "Publisher packages"). By default it is a second port on Guildhall's own address, with Guildhall's
// certificate, so it needs no DNS name or certificate of its own.
package hosting

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Port is the publisher site's port on Guildhall's address, and the one it listens on, unless set otherwise.
const Port = "8444"

type Hosting struct {
	origin, host string
	shared       bool // SharesHost
	mu           sync.Mutex
	reason       string // why no package is served; empty is ready
}

// New is the publisher site at deliveryURL (GUILDHALL_DELIVERY_URL), or on Port of appURL (GUILDHALL_URL) when it is empty.
// An address that is no origin, is Guildhall's own, or is http:// beside an https:// Guildhall blocks it: Reason says why, and built-in Courses go on playing.
func New(appURL, deliveryURL string) *Hosting {
	app, err := origin(appURL)
	if err != nil {
		return &Hosting{reason: "GUILDHALL_URL " + err.Error()}
	}
	if deliveryURL == "" {
		deliveryURL = app.Scheme + "://" + net.JoinHostPort(app.Hostname(), Port)
	}
	site, err := origin(deliveryURL)
	if err != nil {
		return &Hosting{reason: "GUILDHALL_DELIVERY_URL " + err.Error()}
	}
	if site.String() == app.String() {
		return &Hosting{reason: fmt.Sprintf("the publisher site is Guildhall's own address (%s): give GUILDHALL_DELIVERY_URL another port or host, so a package's scripts cannot act as the person", app)}
	}
	if app.Scheme == "https" && site.Scheme == "http" {
		return &Hosting{reason: fmt.Sprintf("GUILDHALL_DELIVERY_URL must be https:// as GUILDHALL_URL is, not %q: over http:// a browser drops the cookie each launch needs", deliveryURL)}
	}
	return &Hosting{origin: site.String(), host: site.Host, shared: strings.EqualFold(site.Hostname(), app.Hostname())}
}

// origin is raw as a browser writes an origin: lower case, without its scheme's own port.
func origin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("must be http:// or https:// with a host and an optional port alone, such as https://content.example.net, not %q", raw)
	}
	return &url.URL{Scheme: u.Scheme, Host: trimPort(u.Scheme, u.Host)}, nil
}

func trimPort(scheme, host string) string {
	return strings.TrimSuffix(strings.ToLower(host), map[string]string{"https": ":443", "http": ":80"}[scheme])
}

// Serve serves the site with srv until srv closes, over HTTPS with the certificate and key when they are given. A
// listener that fails otherwise, such as on a port already taken, blocks the site from then on, so Service health
// shows it.
func (h *Hosting) Serve(srv *http.Server, cert, key string) error {
	var err error
	if cert != "" {
		err = srv.ListenAndServeTLS(cert, key)
	} else {
		err = srv.ListenAndServe()
	}
	if !errors.Is(err, http.ErrServerClosed) {
		h.mu.Lock()
		h.reason = "its listener on " + srv.Addr + " stopped (" + err.Error() + "); Guildhall serves it again after a restart"
		h.mu.Unlock()
	}
	return err
}

// Reason says why the site is blocked; empty is ready.
func (h *Hosting) Reason() string {
	if h == nil {
		return "it is not set up"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reason
}

// Ready reports whether publisher packages may be delivered.
func (h *Hosting) Ready() bool { return h.Reason() == "" }

// SharesHost reports whether the site is on Guildhall's own host name, on whatever port. Cookies do not tell ports apart, so
// there a package's script has Guildhall's cookies in reach, and only the browser's __Host-Http- rule keeps it from
// planting one: catalog.Launch then asks for a browser that has the rule, and catalog.Handoff for the login that
// launched. Any other host name is apart, a subdomain or the parent of Guildhall's too: no page can set a __Host- cookie
// for a name that is not its own, and Guildhall answers nothing on the site's name (Claims).
func (h *Hosting) SharesHost() bool { return h.shared }

// Claims reports whether a request's Host header has the site's host name, on any port, while Guildhall has another. That
// name may reach Guildhall's own listener too (one machine, two names; a name and its IP address), and a package can plant a
// login for it, so Guildhall must not answer there. The names are compared as the browser sends them: it keeps cookies by
// the same spelling, and Serves takes no other for the site.
func (h *Hosting) Claims(host string) bool {
	if h == nil || h.host == "" || h.shared {
		return false
	}
	name := func(host string) string { return strings.ToLower((&url.URL{Host: host}).Hostname()) }
	return name(host) == name(h.host)
}

// Origin is the site's origin, as a browser sends it.
func (h *Hosting) Origin() string { return h.origin }

// Launch is the address everything of the launch with this label is served under.
func (h *Hosting) Launch(label string) string { return h.origin + "/" + label }

// Serves reports whether a request's Host header names the site.
func (h *Hosting) Serves(host string) bool {
	scheme, _, _ := strings.Cut(h.origin, "://")
	return h.host != "" && trimPort(scheme, host) == h.host
}
