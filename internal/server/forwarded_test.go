package server_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Bochlab/guildhall/internal/server"
)

func TestForwardedHeadersAreTrustedOnlyFromTrustedProxies(t *testing.T) {
	t.Parallel()
	trusted, err := server.TrustedProxies("172.18.0.0/16, 192.0.2.7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.TrustedProxies("not-a-network"); err == nil {
		t.Fatal("bad GUILDHALL_TRUSTED_PROXIES accepted")
	}
	var client, xff, fwdHost string
	h := server.Forwarded(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		client, _, _ = net.SplitHostPort(r.RemoteAddr)
		xff, fwdHost = r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Forwarded-Host")
	}), trusted)
	for _, c := range []struct{ peer, xff, want string }{
		{"203.0.113.5:1000", "1.2.3.4", "203.0.113.5"},        // a stranger cannot claim an address
		{"192.0.2.7:1000", "6.6.6.6, 1.2.3.4", "1.2.3.4"},     // only the hop the proxy saw counts
		{"172.18.0.2:1000", "1.2.3.4, 172.18.0.3", "1.2.3.4"}, // proxies in front of proxies
		{"172.18.0.2:1000", "", "172.18.0.2"},                 // no header: the peer
		{"[2001:db8::1]:1000", "1.2.3.4", "2001:db8::1"},
		{"192.0.2.7:1000", "1.2.3.4:5678", "1.2.3.4"},               // a hop with a port
		{"192.0.2.7:1000", "::ffff:1.2.3.4", "1.2.3.4"},             // IPv4-mapped
		{"192.0.2.7:1000", "1.2.3.4, junk", "192.0.2.7"},            // garbage: the proxy
		{"172.18.0.2:1000", "172.18.0.4, 172.18.0.3", "172.18.0.4"}, // all trusted: the leftmost      // IPv6 peer, untrusted
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-For", c.xff)
		r.Header.Set("X-Forwarded-Host", "evil.example")
		h.ServeHTTP(httptest.NewRecorder(), r)
		if client != c.want || xff != "" || fwdHost != "" {
			t.Errorf("peer %s, X-Forwarded-For %q: client %s (want %s), header left %q", c.peer, c.xff, client, c.want, xff)
		}
	}
}
