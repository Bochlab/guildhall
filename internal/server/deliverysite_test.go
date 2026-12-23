package server_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/server"
)

// appURL is Guildhall's address in these tests, siteOrigin the publisher site's, which is another port of it, and leaseCookie
// that site's cookie.
const (
	appURL      = "https://guildhall.example.com"
	leaseCookie = "guildhall-lease"
	siteOrigin  = appURL + ":" + hosting.Port
)

// serveDelivery serves the publisher site of this start, as cmd/guildhall does on its own listener, and points dclient at it.
// A restart replaces the server; the old one stops.
func (a *app) serveDelivery(h http.Handler, hst *hosting.Hosting) {
	a.t.Helper()
	if a.delivery != nil {
		a.delivery.Close()
	}
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = server.HTTPServer("", h, server.Stall)
	if a.deliveryListener != nil {
		srv.Listener.Close()
		srv.Listener = a.deliveryListener
	}
	if strings.HasPrefix(hst.Origin(), "https://") {
		srv.StartTLS()
	} else {
		srv.Start()
	}
	a.t.Cleanup(srv.Close)
	a.delivery = srv
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	if tr.TLSClientConfig != nil {
		tr.TLSClientConfig.ServerName = "example.com" // the name of httptest's certificate
	}
	a.dclient = &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// dresp is an answer of the publisher site.
type dresp struct {
	status int
	header http.Header
	body   string
}

// deliver asks the publisher site, holding lease when it is not empty; headers are name, value pairs. A
// handoff is opened with the login that launched it, as the browser that launched does, unless headers name another Cookie.
func (a *app) deliver(method, rawURL, lease string, headers ...string) dresp {
	a.t.Helper()
	req, err := http.NewRequest(method, rawURL, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	if lease != "" {
		req.Header.Set("Cookie", leaseCookie+"="+lease)
	}
	if cookie, ok := a.launchers.Load(rawURL); ok {
		req.Header.Set("Cookie", cookie.(string))
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := a.dclient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return dresp{res.StatusCode, res.Header, string(b)}
}

// openHandoff opens a launch's handoff URL and returns the lease cookie's value and the entry it redirects to.
func (a *app) openHandoff(handoff string) (lease, entry string) {
	a.t.Helper()
	r := a.deliver("GET", handoff, "")
	if r.status != http.StatusSeeOther {
		a.t.Fatalf("handoff: %d %q", r.status, r.body)
	}
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == leaseCookie {
			lease = c.Value
		}
	}
	if lease == "" {
		a.t.Fatalf("handoff set no lease: %v", r.header)
	}
	return lease, r.header.Get("Location")
}

// baseOf is where a launch is served, from any URL under it: the publisher site's origin and the launch's label.
func baseOf(u string) string {
	parts := strings.SplitN(u, "/", 5)
	return strings.Join(parts[:4], "/")
}
